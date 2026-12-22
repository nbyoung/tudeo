package capture

import (
	"flag"
	"image"
	"image/png"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/nbyoung/tudeo/internal/fonts"
	_ "github.com/nbyoung/tudeo/internal/proxy"
	"github.com/nbyoung/tudeo/internal/scene"
)

// TestHelperServer is not a test: it is the subject that the tests' serve lines start, since a session's empty
// environment passes no variable to a helper. It serves 200 on the port that follows `--`, and writes its process id
// to the file that follows the port.
func TestHelperServer(t *testing.T) {
	a := flag.Args()
	if len(a) == 0 {
		return
	}
	if len(a) > 1 {
		if err := os.WriteFile(a[1], []byte(strconv.Itoa(os.Getpid())), 0o644); err != nil {
			os.Exit(1)
		}
	}
	http.ListenAndServe("127.0.0.1:"+a[0], http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Write([]byte("<!doctype html><p>subject"))
	}))
	os.Exit(1)
}

// helper is the shell command that runs the subject on {port}.
func helper(t *testing.T) string {
	t.Helper()
	bin, err := filepath.Abs(os.Args[0])
	if err != nil {
		t.Fatal(err)
	}
	return "'" + bin + "' -test.run='^TestHelperServer$' -- {port}"
}

// privatePath makes a PATH of one directory that holds links to the named tools alone, so that no browser of the
// host is on it. It skips the test where a tool is absent.
func privatePath(t *testing.T, tools ...string) string {
	t.Helper()
	dir := t.TempDir()
	for _, n := range append([]string{"sh", "cat", "cp", "env", "sleep"}, tools...) {
		p, err := exec.LookPath(n)
		if err != nil {
			t.Skipf("%s is not on PATH", n)
		}
		if err := os.Symlink(p, filepath.Join(dir, n)); err != nil && !os.IsExist(err) {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", dir)
	return dir
}

func script(t *testing.T, path, body string) string {
	t.Helper()
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"+body), 0o755); err != nil {
		t.Fatal(err)
	}
	return path
}

// fake is a fake browser: a shell script that records its arguments and environment, and writes the PNG that its
// directory holds, if any, at the --screenshot path.
type fake struct {
	t         *testing.T
	dir, path string
}

func newFake(t *testing.T, name string, w, h int) fake {
	t.Helper()
	dir := t.TempDir()
	f := fake{t: t, dir: dir, path: filepath.Join(dir, name)}
	f.put("version", "Fake Browser 1.0 \r\n")
	if w > 0 {
		writePNG(t, filepath.Join(dir, "still.png"), w, h)
	}
	script(t, f.path, `d='`+dir+`'
if [ "$1" = --version ]; then echo v >>"$d/versions"; cat "$d/version"; exit 0; fi
printf '%s\n' "$@" >"$d/args"
env >"$d/env"
echo run >>"$d/runs"
echo $$ >>"$d/pids"
for a in "$@"; do case "$a" in --screenshot=*) p=${a#--screenshot=}; p=${p#W:};; esac; done
if [ -f "$d/hang" ]; then sleep 30; fi
if [ -f "$d/err" ]; then cat "$d/err" >&2; fi
if [ -f "$d/still.png" ]; then cp "$d/still.png" "$p"; fi
`)
	return f
}

func (f fake) put(name, content string) {
	f.t.Helper()
	if err := os.WriteFile(filepath.Join(f.dir, name), []byte(content), 0o644); err != nil {
		f.t.Fatal(err)
	}
}

func (f fake) read(name string) string {
	b, _ := os.ReadFile(filepath.Join(f.dir, name))
	return string(b)
}

func (f fake) count(name string) int { return strings.Count(f.read(name), "\n") }

// gone checks that no process group of the fake's runs as a browser remains. The session starts each in a group of
// its own, so the script's process id names the group.
func (f fake) gone() {
	f.t.Helper()
	p := pids(filepath.Join(f.dir, "pids"))
	if len(p) == 0 {
		f.t.Error("the fake browser ran no render")
	}
	for _, n := range p {
		gone(f.t, n)
	}
}

// use points the configuration's browser key at the value; "" writes no key.
func use(t *testing.T, key string) {
	t.Helper()
	p := filepath.Join(t.TempDir(), "config.yaml")
	body := ""
	if key != "" {
		body = "browser: '" + key + "'\n"
	}
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("TUDEO_CONFIG", p)
}

func writePNG(t *testing.T, path string, w, h int) {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for i := 0; i < len(img.Pix); i += 4 {
		copy(img.Pix[i:], []byte{0, 90, 160, 255})
	}
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		t.Fatal(err)
	}
}

// testEnv returns an Env with installed fonts, a work directory and collected warnings.
func testEnv(t *testing.T) (scene.Env, *[]string) {
	t.Helper()
	fs, err := fonts.Install(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	var warns []string
	return scene.Env{Fonts: fs, Work: t.TempDir(), Warn: func(p, m string) { warns = append(warns, p+": "+m) }}, &warns
}

func sc(v map[string]any) scene.Scene {
	return scene.Scene{ID: "s1", Form: "screen-capture", Visual: v}
}

// gone waits for the process group to be empty.
func gone(t *testing.T, pgid int) {
	t.Helper()
	for end := time.Now().Add(8 * time.Second); ; {
		if syscall.Kill(-pgid, 0) != nil {
			return
		}
		if time.Now().After(end) {
			syscall.Kill(-pgid, syscall.SIGKILL)
			t.Fatalf("the process group %d is still there", pgid)
		}
		time.Sleep(50 * time.Millisecond)
	}
}

// pids reads the process ids that serve lines wrote to the file, one a line, the first field of each.
func pids(path string) []int {
	b, _ := os.ReadFile(path)
	var out []int
	for _, l := range strings.Split(strings.TrimSpace(string(b)), "\n") {
		if f := strings.Fields(l); len(f) > 0 {
			if n, err := strconv.Atoi(f[0]); err == nil {
				out = append(out, n)
			}
		}
	}
	return out
}
