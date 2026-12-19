package capture

import (
	"context"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/nbyoung/tudeo/internal/config"
	_ "github.com/nbyoung/tudeo/internal/proxy"
	"github.com/nbyoung/tudeo/internal/scene"
)

// needBrowser runs a test only where the machine configuration names a browser. A browser found on PATH alone
// is not enough: Chrome on CI's Ubuntu runners finds its sandbox refused and crashes, which the design settles.
func needBrowser(t *testing.T) {
	t.Helper()
	if cfg, _, err := config.Load(); err != nil || cfg.Browser == "" {
		t.Skip("no browser key in the machine configuration")
	}
	if err := (Renderer{}).Probe(context.Background(), scene.Env{}); err != nil {
		t.Skip("no usable browser: " + err.Error())
	}
}

func decode(t *testing.T, p string) image.Image {
	t.Helper()
	f, err := os.Open(p)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	img, err := png.Decode(f)
	if err != nil {
		t.Fatal(err)
	}
	return img
}

func TestCheckNamesUnknownFields(t *testing.T) {
	s := scene.Scene{Visual: map[string]any{"describe": "d", "serve": "x", "url": "/", "steps": []any{}, "border": 1}}
	if got, want := (Renderer{}).Check(s), []string{"border", "steps"}; !reflect.DeepEqual(got, want) {
		t.Errorf("Check = %v, want %v", got, want)
	}
}

func TestRegisteredAtRenderedAlone(t *testing.T) {
	if r, f := scene.Lookup("screen-capture", scene.Sketch, nil); f != scene.Proxy || r.Name() == "capture/1" {
		t.Errorf("a sketch request gets %s at %v, want the proxy card", r.Name(), f)
	}
	if r, f := scene.Lookup("screen-capture", scene.Rendered, nil); f != scene.Rendered || r.Name() != "capture/1" {
		t.Errorf("a rendered request gets %s at %v", r.Name(), f)
	}
}

func TestFitToFrame(t *testing.T) {
	dir := t.TempDir()
	small := image.NewRGBA(image.Rect(0, 0, 100, 50))
	for x := 0; x < 100; x++ {
		for y := 0; y < 50; y++ {
			small.Set(x, y, color.RGBA{R: 200, A: 255})
		}
	}
	in := filepath.Join(dir, "in.png")
	f, _ := os.Create(in)
	png.Encode(f, small)
	f.Close()
	out := filepath.Join(dir, "out.png")
	if err := fitToFrame(in, out); err != nil {
		t.Fatal(err)
	}
	if b := decode(t, out).Bounds(); b.Dx() != 1920 || b.Dy() != 1080 {
		t.Errorf("frame is %v", b)
	}
}

const page = `<!doctype html><meta charset=utf-8><body style="margin:0;background:#c80000"><h1 style="color:#fff">Sample</h1>`

// The page is served by this process; no serve command runs.
func TestStillOfAbsoluteURL(t *testing.T) {
	needBrowser(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte(page)) }))
	defer srv.Close()
	// A Windows browser reaches the test server through localhost forwarding; httptest listens on 127.0.0.1.
	checkStill(t, scene.Scene{ID: "a", Form: "screen-capture", Visual: map[string]any{"url": srv.URL}})
}

// The serve command starts a server on a free port and the renderer stops it.
func TestStillOfServedPage(t *testing.T) {
	needBrowser(t)
	if _, err := exec.LookPath("python3"); err != nil {
		t.Skip("python3 is absent")
	}
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "index.html"), []byte(page), 0o644)
	// A chain: setup first, then the server, as the series' builder precedes tableaud serve (M5).
	serve := "mkdir -p sub && cd sub && python3 -m http.server {port} --bind 127.0.0.1 --directory " + dir
	checkStill(t, scene.Scene{ID: "b", Form: "screen-capture", Visual: map[string]any{"serve": serve, "url": "/"}})
}

func checkStill(t *testing.T, s scene.Scene) {
	t.Helper()
	env := scene.Env{Work: t.TempDir()}
	out, err := (Renderer{}).Render(context.Background(), s, env)
	if err != nil {
		t.Fatal(err)
	}
	img := decode(t, out.Path)
	if b := img.Bounds(); b.Dx() != 1920 || b.Dy() != 1080 {
		t.Fatalf("still is %v, want 1920x1080", b)
	}
	// The page's own red ground fills the frame: the whole frame, no margin.
	for _, p := range []image.Point{{2, 2}, {1900, 1060}, {960, 800}} {
		r, g, b, _ := img.At(p.X, p.Y).RGBA()
		if r>>8 < 180 || g>>8 > 60 || b>>8 > 60 {
			t.Errorf("pixel %v is not the page's red: %d %d %d", p, r>>8, g>>8, b>>8)
		}
	}
	k, err := (Renderer{}).Key(context.Background(), s, env)
	if err != nil || !strings.Contains(k, "scale 1.5") {
		t.Errorf("Key = %q, %v", k, err)
	}
}

func TestServeThatExitsFails(t *testing.T) {
	needBrowser(t)
	s := scene.Scene{ID: "c", Form: "screen-capture", Visual: map[string]any{"serve": "echo no-server; exit 3", "url": "/"}}
	_, err := (Renderer{}).Render(context.Background(), s, scene.Env{Work: t.TempDir()})
	if err == nil || !strings.Contains(err.Error(), "no-server") {
		t.Errorf("err = %v, want the serve log", err)
	}
}
