package capture

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

func render(t *testing.T, v map[string]any) (string, []string, error) {
	t.Helper()
	env, warns := testEnv(t)
	out, err := (Renderer{}).Render(context.Background(), sc(v), env)
	return out.Path, *warns, err
}

// T8: each {port} is replaced, and each rule of D1 has its message.
func TestURLsAndRules(t *testing.T) {
	line, view := compose("a {port} && b --addr 127.0.0.1:{port}", "/tableau", "4321")
	if line != "a 4321 && b --addr 127.0.0.1:4321" || view != "http://127.0.0.1:4321/tableau" {
		t.Errorf("compose = %q, %q", line, view)
	}
	const needs = "the visual needs a url"
	const noPort = "serve names no {port}, so the server cannot listen where tudeo looks"
	const path = "with serve, url is a path such as /tableau"
	const abs = "without serve, url is an absolute http or https URL"
	for _, c := range []struct{ serve, url, want string }{
		{"s {port}", "", needs},
		{"", "", needs},
		{"tableaud serve", "/", noPort},
		{"s {port}", "http://example.org/", path},
		{"", "/tableau", abs},
		{"", "file:///etc/hosts", abs},
		{"", "ftp://example.org/x", abs},
		{"", "http:x", abs},
	} {
		v := map[string]any{"url": c.url}
		if c.serve != "" {
			v["serve"] = c.serve
		}
		if _, _, err := render(t, v); err == nil || err.Error() != c.want {
			t.Errorf("serve %q url %q: %v, want %q", c.serve, c.url, err, c.want)
		}
	}
}

func shorten(t *testing.T, ready, browser time.Duration) {
	t.Helper()
	a, b := readyLimit, browserLimit
	readyLimit, browserLimit = ready, browser
	t.Cleanup(func() { readyLimit, browserLimit = a, b })
}

// T9: the wait for the view.
func TestReadiness(t *testing.T) {
	var hits int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/late":
			if hits++; hits < 3 {
				w.WriteHeader(503)
			}
		case "/moved":
			http.Redirect(w, r, "/", http.StatusFound)
		case "/missing":
			w.WriteHeader(404)
		}
	}))
	defer srv.Close()
	ctx := context.Background()
	running := func() (bool, string) { return false, "" }
	if err := waitReady(ctx, srv.URL+"/late", running); err != nil || hits != 3 {
		t.Errorf("503 then 200: %v after %d", err, hits)
	}
	if err := waitReady(ctx, srv.URL+"/moved", running); err != nil {
		t.Errorf("redirect: %v", err)
	}
	start := time.Now()
	err := waitReady(ctx, srv.URL+"/missing", running)
	if err == nil || err.Error() != srv.URL+"/missing answers 404, not 200" || time.Since(start) > 2*time.Second {
		t.Errorf("404: %v", err)
	}
	if err := check(ctx, srv.URL+"/missing"); err == nil || !strings.Contains(err.Error(), "answers 404") {
		t.Errorf("absolute 404: %v", err)
	}
	if err := waitReady(ctx, "http://127.0.0.1:1/", func() (bool, string) { return true, "boom" }); err == nil ||
		err.Error() != "serve exits before the view answers: boom" {
		t.Errorf("exit: %v", err)
	}
	shorten(t, 600*time.Millisecond, time.Minute)
	if err := waitReady(ctx, "http://127.0.0.1:1/", running); err == nil || err.Error() != "http://127.0.0.1:1/ does not answer 200 within 600ms" {
		t.Errorf("no answer: %v", err)
	}
}

// T9: a serve that exits fails with its log's tail.
func TestServeThatExitsFails(t *testing.T) {
	privatePath(t)
	use(t, newFake(t, "browser", 1920, 1080).path)
	pid := filepath.Join(t.TempDir(), "pid")
	_, _, err := render(t, map[string]any{"serve": "echo $$ >'" + pid + "'; echo no-server {port}; exit 3", "url": "/"})
	if err == nil || !strings.HasPrefix(err.Error(), "serve exits before the view answers: no-server ") {
		t.Errorf("err = %v", err)
	}
	p := pids(pid)
	if len(p) != 1 {
		t.Fatal("serve wrote no process id")
	}
	gone(t, p[0])
}

// T10: the key holds the browser's version and the flags.
func TestKey(t *testing.T) {
	privatePath(t)
	f := newFake(t, "browser", 0, 0)
	use(t, f.path)
	env, _ := testEnv(t)
	k, err := (Renderer{}).Key(context.Background(), sc(nil), env)
	if err != nil || k != "Fake Browser 1.0 window 1280x720 scale 1.5 dark" {
		t.Errorf("Key = %q, %v", k, err)
	}
	g := newFake(t, "browser", 0, 0)
	g.put("version", "Fake Browser 2.0\n")
	use(t, g.path)
	if k2, err := (Renderer{}).Key(context.Background(), sc(nil), env); err != nil || k2 == k {
		t.Errorf("Key = %q, %v, want another", k2, err)
	}
}

// page serves 200 at every path.
func page(t *testing.T) string {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	t.Cleanup(srv.Close)
	return srv.URL
}

// T11: a still of another size, no still, and a browser that runs too long.
func TestBadStills(t *testing.T) {
	privatePath(t)
	url := map[string]any{"url": page(t)}

	small := newFake(t, "browser", 1280, 720)
	use(t, small.path)
	want := "the browser wrote a 1280×720 still, not 1920×1080; it ignored --window-size or --force-device-scale-factor"
	if _, _, err := render(t, url); err == nil || err.Error() != want {
		t.Errorf("size: %v", err)
	}
	small.gone()

	mute := newFake(t, "browser", 0, 0)
	mute.put("err", "Page load failed: net::ERR_CONNECTION_REFUSED\n")
	use(t, mute.path)
	if _, _, err := render(t, url); err == nil ||
		err.Error() != "the browser wrote no still: Page load failed: net::ERR_CONNECTION_REFUSED" {
		t.Errorf("no still: %v", err)
	}
	mute.gone()

	win := newFake(t, "browser.exe", 0, 0)
	win.put("err", "Page load failed: net::ERR_CONNECTION_REFUSED\n")
	script(t, filepath.Join(os.Getenv("PATH"), "wslpath"), `echo "W:$2"`+"\n")
	sock := filepath.Join(t.TempDir(), "1_interop")
	os.WriteFile(sock, nil, 0o644)
	t.Setenv("WSL_INTEROP", sock)
	use(t, win.path)
	if _, _, err := render(t, url); err == nil || !strings.HasSuffix(err.Error(),
		"ERR_CONNECTION_REFUSED; a Windows browser reaches WSL2's 127.0.0.1 only under mirrored networking or localhost forwarding") {
		t.Errorf("Windows: %v", err)
	}
	win.gone()

	slow := newFake(t, "browser", 1920, 1080)
	slow.put("hang", "")
	use(t, slow.path)
	shorten(t, time.Minute, 300*time.Millisecond)
	if _, _, err := render(t, url); err == nil || err.Error() != "the browser runs past 300ms" {
		t.Errorf("limit: %v", err)
	}
	slow.gone()
}

// T12: the browser's command line and environment.
func TestBrowserRun(t *testing.T) {
	dir := privatePath(t)
	script(t, filepath.Join(dir, "wslpath"), `[ "$1" = -w ] && echo "W:$2"`+"\n")
	sock := filepath.Join(t.TempDir(), "1_interop")
	os.WriteFile(sock, nil, 0o644)
	address := page(t) + "/view"
	for _, name := range []string{"browser", "browser.exe"} {
		t.Setenv("WSL_INTEROP", "")
		if name == "browser.exe" {
			t.Setenv("WSL_INTEROP", sock)
		}
		f := newFake(t, name, 1920, 1080)
		use(t, f.path)
		path, warns, err := render(t, map[string]any{"url": address})
		if err != nil || len(warns) != 0 {
			t.Fatal(err, warns)
		}
		f.gone()
		arg := path
		if name == "browser.exe" {
			arg = "W:" + path
		}
		want := []string{"--headless=new", "--disable-gpu", "--no-first-run", "--hide-scrollbars", "--force-dark-mode",
			"--window-size=1280,720", "--force-device-scale-factor=1.5", "--screenshot=" + arg, address}
		if got := strings.Split(strings.TrimSpace(f.read("args")), "\n"); !slices.Equal(got, want) {
			t.Errorf("%s: arguments %q, want %q", name, got, want)
		}
		env := environment(f.read("env"))
		if !strings.HasSuffix(env["HOME"], "/session/home") || env["TZ"] != "UTC" || env["LANG"] != "C.UTF-8" {
			t.Errorf("%s: environment %v", name, env)
		}
		if name == "browser.exe" && env["WSL_INTEROP"] != sock {
			t.Errorf("WSL_INTEROP = %q", env["WSL_INTEROP"])
		}
	}
}

// environment reads the output of env, less the names that a shell sets for itself.
func environment(out string) map[string]string {
	m := map[string]string{}
	for _, l := range strings.Split(strings.TrimSpace(out), "\n") {
		if k, v, ok := strings.Cut(l, "="); ok && k != "PWD" && k != "OLDPWD" && k != "SHLVL" && k != "_" {
			m[k] = v
		}
	}
	return m
}

func keys(m map[string]string) []string {
	var out []string
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// T13: a serve that detaches its server warns at serve, and the still stands.
func TestServerThatOutlives(t *testing.T) {
	privatePath(t, "setsid")
	use(t, newFake(t, "browser", 1920, 1080).path)
	pid := filepath.Join(t.TempDir(), "pid")
	serve := "echo $$ >'" + pid + ".sh'; setsid " + helper(t) + " '" + pid + "' </dev/null >/dev/null 2>&1 & sleep 30"
	path, warns, err := render(t, map[string]any{"serve": serve, "url": "/"})
	if p := pids(pid); len(p) == 1 {
		defer func() {
			syscall.Kill(p[0], syscall.SIGKILL)
			gone(t, p[0])
		}()
	} else {
		t.Error("the server wrote no process id")
	}
	if err != nil || path == "" {
		t.Fatal(err)
	}
	if len(warns) != 1 || !strings.HasPrefix(warns[0], "serve: the server still answers on port ") ||
		!strings.HasSuffix(warns[0], " after serve stopped; run it in the foreground") {
		t.Errorf("warnings %q", warns)
	}
	gone(t, pids(pid + ".sh")[0])
}

// T18: serve and the browser see the same variables, and none of the caller's beyond D2's list.
func TestEnvironmentsAgree(t *testing.T) {
	privatePath(t)
	t.Setenv("TUDEO_SECRET_SAMPLE", "1")
	t.Setenv("WSL_INTEROP", "")
	f := newFake(t, "browser", 1920, 1080)
	use(t, f.path)
	served := filepath.Join(t.TempDir(), "serve-env")
	_, warns, err := render(t, map[string]any{"serve": "env >'" + served + "'; echo $$ >'" + served + ".pid'; exec " + helper(t), "url": "/"})
	if err != nil || len(warns) != 0 {
		t.Fatal(err, warns)
	}
	b, err := os.ReadFile(served)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"HOME", "LANG", "PATH", "TUDEO_PIECE_DIR", "TZ"}
	for who, env := range map[string]map[string]string{"serve": environment(string(b)), "browser": environment(f.read("env"))} {
		if got := keys(env); !slices.Equal(got, want) {
			t.Errorf("%s sees %v, want %v", who, got, want)
		}
	}
	n, _ := strconv.Atoi(strings.TrimSpace(func() string { b, _ := os.ReadFile(served + ".pid"); return string(b) }()))
	gone(t, n)
}
