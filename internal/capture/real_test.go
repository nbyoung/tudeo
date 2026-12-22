package capture

import (
	"context"
	"image"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/nbyoung/tudeo/internal/config"
	"github.com/nbyoung/tudeo/internal/scene"
	"github.com/nbyoung/tudeo/internal/theme"
	"github.com/nbyoung/tudeo/internal/workspace"
)

// needBrowser runs a test only where the machine configuration names a browser. A browser found on PATH alone
// is not enough: Chrome on CI's Ubuntu runners finds its sandbox refused and crashes (D5).
func needBrowser(t *testing.T) {
	t.Helper()
	if cfg, _, err := config.Load(); err != nil || cfg.Browser == "" {
		t.Skip("no browser key in the machine configuration")
	}
	if _, err := Find(context.Background()); err != nil {
		t.Skip("no usable browser: " + err.Error())
	}
}

// html serves one page from the test process. A Windows browser reaches it on WSL2's 127.0.0.1.
func html(t *testing.T, body string) string {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Write([]byte("<!doctype html><meta charset=utf-8>" + body))
	}))
	t.Cleanup(srv.Close)
	return srv.URL
}

func still(t *testing.T, v map[string]any, th *theme.Theme) image.Image {
	t.Helper()
	env, warns := testEnv(t)
	env.Theme = th
	out, err := (Renderer{}).Render(context.Background(), sc(v), env)
	if err != nil {
		t.Fatal(err)
	}
	if len(*warns) != 0 {
		t.Error(*warns)
	}
	f, err := os.Open(out.Path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	img, err := png.Decode(f)
	if err != nil {
		t.Fatal(err)
	}
	if img.Bounds() != scene.Stage {
		t.Fatalf("the still is %v", img.Bounds())
	}
	return img
}

// flat reports the first pixel of the points that is not the colour, within a small tolerance.
func flat(t *testing.T, img image.Image, r, g, b uint32, points ...image.Point) {
	t.Helper()
	near := func(a, want uint32) bool { return a+4 >= want && a <= want+4 }
	for _, p := range points {
		ar, ag, ab, _ := img.At(p.X, p.Y).RGBA()
		if !near(ar>>8, r) || !near(ag>>8, g) || !near(ab>>8, b) {
			t.Errorf("pixel %v is %d %d %d, want %d %d %d", p, ar>>8, ag>>8, ab>>8, r, g, b)
			return
		}
	}
}

var corners = []image.Point{{0, 0}, {1919, 0}, {0, 1079}, {1919, 1079}, {960, 540}}

// T14: the page's ground fills the whole frame, under the default theme and under a fixture theme.
func TestT14PageFillsFrame(t *testing.T) {
	needBrowser(t)
	root, err := filepath.Abs("../../testdata/theme")
	if err != nil {
		t.Fatal(err)
	}
	series, _ := (workspace.Workspace{Root: root}).Series("p", "calm", workspace.Place{})
	fixture, _ := theme.Load(root, series.Theme, theme.Ref{})
	if fixture.Digest == theme.Default().Digest {
		t.Fatal("the fixture theme is the default")
	}
	// A short page: its ground fills the frame below its content.
	url := html(t, `<body style="margin:0;background:#c80000"><div style="height:40px"></div>`)
	var all []image.Point
	for y := 0; y < 1080; y++ {
		for x := 0; x < 1920; x++ {
			all = append(all, image.Pt(x, y))
		}
	}
	for _, th := range []*theme.Theme{theme.Default(), fixture} {
		flat(t, still(t, map[string]any{"url": url}, th), 200, 0, 0, all...)
	}
}

// T15: a serve line gives the still and leaves no process of its group.
func TestT15ServedPage(t *testing.T) {
	needBrowser(t)
	pid := filepath.Join(t.TempDir(), "pid")
	img := still(t, map[string]any{"serve": "echo $$ >'" + pid + "'; " + helper(t), "url": "/"}, theme.Default())
	if img.Bounds().Dx() != 1920 {
		t.Error("no still")
	}
	p := pids(pid)
	if len(p) != 1 {
		t.Fatal("serve wrote no process id")
	}
	gone(t, p[0])
}

// T16: nothing of one run's local storage reaches the next.
func TestT16NoProfile(t *testing.T) {
	needBrowser(t)
	url := html(t, `<body style="margin:0"><script>
var seen = localStorage.getItem("seen"); localStorage.setItem("seen", "1");
document.body.style.background = seen ? "#c80000" : "#00a000";
</script>`)
	for range 2 {
		flat(t, still(t, map[string]any{"url": url}, theme.Default()), 0, 160, 0, corners...)
	}
}

// T17: the page shows its dark ground.
func TestT17DarkScheme(t *testing.T) {
	needBrowser(t)
	url := html(t, `<style>body{margin:0;background:#c80000}
@media (prefers-color-scheme: dark){body{background:#0000c8}}</style><body>`)
	flat(t, still(t, map[string]any{"url": url}, theme.Default()), 0, 0, 200, corners...)
}
