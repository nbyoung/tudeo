package capture

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/nbyoung/tudeo/internal/scene"
)

// T1: Check names the fields outside describe, serve and url.
func TestCheckNamesUnknownFields(t *testing.T) {
	s := sc(map[string]any{"describe": "d", "serve": "x", "url": "/", "steps": []any{}, "session": 1})
	if got, want := (Renderer{}).Check(s), []string{"session", "steps"}; !reflect.DeepEqual(got, want) {
		t.Errorf("Check = %v, want %v", got, want)
	}
}

// T2: a sketch request gets the proxy card; rendered and final the renderer.
func TestRegisteredAtRenderedAlone(t *testing.T) {
	if r, f := scene.Lookup("screen-capture", scene.Sketch, nil); f != scene.Proxy || r.Name() == "capture/2" {
		t.Errorf("a sketch request gets %s at %v, want the proxy card", r.Name(), f)
	}
	for _, want := range []scene.Fidelity{scene.Rendered, scene.Final} {
		if r, f := scene.Lookup("screen-capture", want, nil); f != scene.Rendered || r.Name() != "capture/2" {
			t.Errorf("a %v request gets %s at %v", want, r.Name(), f)
		}
	}
}

func findErr(t *testing.T) string {
	t.Helper()
	b, err := Find(context.Background())
	if err == nil {
		t.Fatalf("Find = %+v, want an error", b)
	}
	return err.Error()
}

// T3: the key and the search of PATH, and each error's text.
func TestFind(t *testing.T) {
	dir := privatePath(t)
	named := script(t, filepath.Join(dir, "mybrowser"), "echo Mine 1\n")
	use(t, named)
	if b, err := Find(context.Background()); err != nil || b.Path != named || b.Version != "Mine 1" || b.Windows || b.Interop != "" {
		t.Errorf("a file: %+v, %v", b, err)
	}
	use(t, "mybrowser")
	if b, err := Find(context.Background()); err != nil || b.Path != named {
		t.Errorf("a program: %+v, %v", b, err)
	}
	use(t, "/nonesuch/browser")
	if got := findErr(t); got != "the browser key names /nonesuch/browser, which is not there" {
		t.Error(got)
	}
	use(t, "nonesuch-browser")
	if got := findErr(t); got != "the browser key names nonesuch-browser, which is not on PATH" {
		t.Error(got)
	}
	use(t, "")
	if got := findErr(t); got != "no browser key and none of chromium, chromium-browser, google-chrome-stable, google-chrome, chrome "+
		"is on PATH; install one (sudo apt install chromium) or set the browser key" {
		t.Error(got)
	}
	// The search order: each name gives way to the ones before it.
	for i := len(names) - 1; i >= 0; i-- {
		script(t, filepath.Join(dir, names[i]), "echo "+names[i]+"\n")
		if b, err := Find(context.Background()); err != nil || filepath.Base(b.Path) != names[i] {
			t.Errorf("search with %s: %+v, %v", names[i], b, err)
		}
	}
}

// interopFakes points the discovery at fake sockets and a fake cmd.exe that answers through `good` alone.
func interopFakes(t *testing.T, good string, socks ...string) string {
	t.Helper()
	dir := t.TempDir()
	for _, s := range socks {
		if err := os.WriteFile(filepath.Join(dir, s), nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	cmd := script(t, filepath.Join(dir, "cmd.exe"), `case "$WSL_INTEROP" in */`+good+`) exit 0;; esac; exit 1`+"\n")
	oldGlob, oldCmd := interopGlob, cmdExe
	interopGlob, cmdExe, found.socket = filepath.Join(dir, "*_interop"), cmd, ""
	t.Cleanup(func() { interopGlob, cmdExe, found.socket = oldGlob, oldCmd, "" })
	return dir
}

// T4: a Windows browser and its interop socket.
func TestFindWindows(t *testing.T) {
	privatePath(t)
	for _, name := range []string{"browser.exe", "browser.EXE"} {
		f := newFake(t, name, 0, 0)
		use(t, f.path)
		socks := interopFakes(t, "2_interop", "1_interop", "2_interop", "3_interop")
		live := filepath.Join(socks, "3_interop")
		t.Setenv("WSL_INTEROP", live)
		if b, err := Find(context.Background()); err != nil || !b.Windows || b.Interop != live {
			t.Errorf("%s with a live socket of the caller: %+v, %v", name, b, err)
		}
		t.Setenv("WSL_INTEROP", "/nonesuch_interop")
		if b, err := Find(context.Background()); err != nil || b.Interop != filepath.Join(socks, "2_interop") {
			t.Errorf("%s with a dead socket: %+v, %v", name, b, err)
		}
		t.Setenv("WSL_INTEROP", "")
		interopFakes(t, "none", "1_interop")
		want := "the browser " + f.path + " is a Windows program and no WSL interop socket answers; " +
			"run tudeo from a WSL terminal, or set WSL_INTEROP"
		if got := findErr(t); got != want {
			t.Error(got)
		}
	}
}

// T5: --version runs once per process for each path, and an empty version fails.
func TestFindRunsVersionOnce(t *testing.T) {
	privatePath(t)
	f := newFake(t, "browser", 0, 0)
	use(t, f.path)
	for range 3 {
		if b, err := Find(context.Background()); err != nil || b.Version != "Fake Browser 1.0" {
			t.Fatalf("%+v, %v", b, err)
		}
	}
	if n := f.count("versions"); n != 1 {
		t.Errorf("--version ran %d times", n)
	}
	g := newFake(t, "browser", 0, 0)
	g.put("version", "")
	use(t, g.path)
	if got := findErr(t); !strings.Contains(got, "--version prints nothing") {
		t.Error(got)
	}
	if n := g.count("versions"); n != 1 {
		t.Errorf("another path: --version ran %d times", n)
	}
}
