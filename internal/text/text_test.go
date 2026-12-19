package text

import (
	"context"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/nbyoung/tudeo/internal/fonts"
	"github.com/nbyoung/tudeo/internal/media"
	_ "github.com/nbyoung/tudeo/internal/proxy"
	"github.com/nbyoung/tudeo/internal/scene"
)

type env struct {
	scene.Env
	warnings []string
}

func newEnv(t *testing.T, withFFmpeg bool) *env {
	e := &env{}
	e.Work = t.TempDir()
	e.Warn = func(path, msg string) { e.warnings = append(e.warnings, path+": "+msg) }
	if withFFmpeg {
		ff, err := media.Probe(context.Background())
		if err != nil {
			t.Skip("ffmpeg is absent")
		}
		e.FFmpeg = ff
	}
	return e
}

func render(t *testing.T, e *env, s scene.Scene) *image.RGBA {
	t.Helper()
	out, err := Renderer{}.Render(context.Background(), s, e.Env)
	if err != nil {
		t.Fatal(err)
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
	if img.Bounds() != image.Rect(0, 0, 1920, 1080) {
		t.Fatalf("bounds %v", img.Bounds())
	}
	rgba := image.NewRGBA(img.Bounds())
	for y := 0; y < 1080; y++ {
		for x := 0; x < 1920; x++ {
			rgba.Set(x, y, img.At(x, y))
		}
	}
	return rgba
}

func vis(kv ...any) map[string]any {
	m := map[string]any{}
	for i := 0; i < len(kv); i += 2 {
		m[kv[i].(string)] = kv[i+1]
	}
	return m
}

// ink returns the bounding box of the pixels that differ from the theme's background.
func ink(img *image.RGBA) image.Rectangle {
	bg := standIn().Background
	var r image.Rectangle
	for y := 0; y < 1080; y++ {
		for x := 0; x < 1920; x++ {
			if img.At(x, y).(color.RGBA) != bg {
				r = r.Union(image.Rect(x, y, x+1, y+1))
			}
		}
	}
	return r
}

// The form has no layout, kicker, cite or reveal field (M3, M5, M8); the proxy knows none of them either.
func TestUnknownFields(t *testing.T) {
	s := scene.Scene{Form: "text", Visual: vis("heading", "H", "points", []any{"a"}, "layout", "list", "kicker", "k", "cite", "c", "reveal", true)}
	want := []string{"cite", "kicker", "layout", "reveal"}
	if got := (Renderer{}).Check(s); !reflect.DeepEqual(got, want) {
		t.Errorf("Check %v", got)
	}
	if got := scene.Unknown(s); !reflect.DeepEqual(got, want) {
		t.Errorf("Unknown %v", got)
	}
}

// M2: rendered alone; a sketch request gets the proxy card.
func TestFidelity(t *testing.T) {
	if r, f := scene.Lookup("text", scene.Rendered, nil); r.Name() != "text/1" || f != scene.Rendered {
		t.Errorf("rendered: %s %v", r.Name(), f)
	}
	if r, f := scene.Lookup("text", scene.Sketch, nil); r.Name() != "proxy/1" || f != scene.Proxy {
		t.Errorf("sketch: %s %v", r.Name(), f)
	}
}

// M1: the fields present choose the layout; the bold heading is wider than the regular one.
func TestLayouts(t *testing.T) {
	card := render(t, newEnv(t, false), scene.Scene{Form: "text", Visual: vis("heading", "One repository", "subheading", "Part 1")})
	list := render(t, newEnv(t, false), scene.Scene{Form: "text", Visual: vis("heading", "One repository", "points", []any{"one", "two", "three"})})
	cb, lb := ink(card), ink(list)
	if cb.Empty() || lb.Empty() {
		t.Fatal("a layout is blank")
	}
	if cb.Min.X >= 115 || lb.Min.X != 115+4 && lb.Min.X != 115 {
		t.Errorf("left edges card %v list %v", cb, lb)
	}
	if lb.Dy() <= cb.Dy() {
		t.Errorf("the list (%d high) is not taller than the card (%d)", lb.Dy(), cb.Dy())
	}
	if fonts.Width(fonts.Bold, 84, "One repository") <= fonts.Width(fonts.Sans, 84, "One repository") {
		t.Error("the bold face is not wider than the regular")
	}
}

// Text fits by measured width and height and stays inside the theme's margin (115 and 65 px at 1920×1080).
func TestFitsMargin(t *testing.T) {
	long := strings.Repeat("an extremely long heading that cannot fit one line ", 8)
	var pts []any
	for i := 0; i < 12; i++ {
		pts = append(pts, "a point that is long enough to need more room than the frame gives it across one line "+strings.Repeat("x", i*8))
	}
	for name, v := range map[string]map[string]any{
		"card": vis("heading", long, "subheading", long),
		"list": vis("heading", long, "points", pts),
	} {
		e := newEnv(t, false)
		box := ink(render(t, e, scene.Scene{Form: "text", Visual: v}))
		if box.Min.X < 115-6 || box.Max.X > 1920-115 || box.Min.Y < 65 || box.Max.Y > 1080-65 {
			t.Errorf("%s: ink %v leaves the margin box", name, box)
		}
	}
	// An ordinary heading takes the full size and one line.
	e := newEnv(t, false)
	box := ink(render(t, e, scene.Scene{Form: "text", Visual: vis("heading", "A plan that lives in Git")}))
	if box.Dy() > 140 {
		t.Errorf("a short heading wraps or shrinks wrongly: %v", box)
	}
}

func TestWrongShapes(t *testing.T) {
	e := newEnv(t, false)
	render(t, e, scene.Scene{Form: "text", Visual: vis("heading", []any{"x"}, "points", "no", "subheading", 3)})
	got := strings.Join(e.warnings, "\n")
	for _, w := range []string{"heading: `heading` is not text", "points: `points` is not a list", "a text scene needs a `heading`"} {
		if !strings.Contains(got, w) {
			t.Errorf("no warning %q in\n%s", w, got)
		}
	}
	e = newEnv(t, false)
	render(t, e, scene.Scene{Form: "text", Visual: vis("heading", "H", "subheading", "S", "points", []any{"a"})})
	if len(e.warnings) != 1 || !strings.Contains(e.warnings[0], "a list has no `subheading`") {
		t.Errorf("warnings %v", e.warnings)
	}
}

const mark = `<svg xmlns="http://www.w3.org/2000/svg" width="300" height="300"><rect width="300" height="300" fill="#ff0000"/></svg>`

func isRed(c color.RGBA) bool { return c.R > 200 && c.G < 60 && c.B < 60 }

func redIn(img *image.RGBA, r image.Rectangle) bool {
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			if isRed(img.At(x, y).(color.RGBA)) {
				return true
			}
		}
	}
	return false
}

// The lockup bookends the piece: the first and last scenes when each is a card, never a list or a middle card.
func TestLockup(t *testing.T) {
	path := filepath.Join(t.TempDir(), "mark.svg")
	if err := os.WriteFile(path, []byte(mark), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv(lockupEnv, path)
	card := vis("heading", "Title", "subheading", "Sub")
	listV := vis("heading", "L", "points", []any{"a"})
	top := image.Rect(100, 0, 400, 540)
	for _, c := range []struct {
		name string
		s    scene.Scene
		want bool
	}{
		{"first card", scene.Scene{Form: "text", Visual: card, Index: 0, Count: 4}, true},
		{"last card", scene.Scene{Form: "text", Visual: card, Index: 3, Count: 4}, true},
		{"middle card", scene.Scene{Form: "text", Visual: card, Index: 1, Count: 4}, false},
		{"first list", scene.Scene{Form: "text", Visual: listV, Index: 0, Count: 4}, false},
		{"unplaced card", scene.Scene{Form: "text", Visual: card}, false},
	} {
		e := newEnv(t, true)
		img := render(t, e, c.s)
		if got := redIn(img, top); got != c.want {
			t.Errorf("%s: lockup drawn %v, want %v (warnings %v)", c.name, got, c.want, e.warnings)
		}
		if len(e.warnings) != 0 {
			t.Errorf("%s: warnings %v", c.name, e.warnings)
		}
	}
	// The key follows the lockup file for a bookend card alone.
	first := scene.Scene{Form: "text", Visual: card, Index: 0, Count: 4}
	mid := scene.Scene{Form: "text", Visual: card, Index: 1, Count: 4}
	k1, _ := Renderer{}.Key(context.Background(), first, scene.Env{})
	m1, _ := Renderer{}.Key(context.Background(), mid, scene.Env{})
	os.WriteFile(path, []byte(strings.Replace(mark, "ff0000", "00ff00", 1)), 0o644)
	k2, _ := Renderer{}.Key(context.Background(), first, scene.Env{})
	m2, _ := Renderer{}.Key(context.Background(), mid, scene.Env{})
	if k1 == k2 || m1 != m2 {
		t.Errorf("keys: bookend %q %q, middle %q %q", k1, k2, m1, m2)
	}
}

// A lockup that fails to load warns, and the card draws without it.
func TestLockupFails(t *testing.T) {
	bad := filepath.Join(t.TempDir(), "bad.svg")
	os.WriteFile(bad, []byte("not an svg"), 0o644)
	for name, path := range map[string]string{"missing": filepath.Join(t.TempDir(), "none.svg"), "corrupt": bad, "unnamed": ""} {
		t.Setenv(lockupEnv, path)
		e := newEnv(t, true)
		img := render(t, e, scene.Scene{Form: "text", Visual: vis("heading", "Title"), Index: 0, Count: 2})
		if ink(img).Empty() {
			t.Errorf("%s: no card", name)
		}
		if len(e.warnings) != 1 || !strings.Contains(e.warnings[0], "the card draws without it") {
			t.Errorf("%s: warnings %v", name, e.warnings)
		}
	}
}
