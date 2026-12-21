package proxy

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/nbyoung/tudeo/internal/fonts"
	"github.com/nbyoung/tudeo/internal/media"
	"github.com/nbyoung/tudeo/internal/scene"
)

func sc(form string, v map[string]any) scene.Scene {
	return scene.Scene{ID: "s1", Form: form, Visual: v}
}

// T10: Check per form, nested steps included, and the body text per form.
func TestCheck(t *testing.T) {
	steps := []any{map[string]any{"type": "x", "wait": "1s"}, map[string]any{"type": "y", "pause": 1}}
	cases := []struct {
		s    scene.Scene
		want []string
	}{
		{sc("text", map[string]any{"heading": "h", "subheading": "s", "points": []any{"p"}}), nil},
		{sc("text", map[string]any{"heading": "h", "lines": []any{}, "zeta": 1}), []string{"lines", "zeta"}},
		{sc("terminal-static", map[string]any{"lines": []any{"a"}, "heading": "x"}), []string{"heading"}},
		{sc("terminal-interactive", map[string]any{"steps": steps}), []string{"steps[1].pause"}},
		{sc("terminal-interactive", map[string]any{"steps": steps, "extra": 1}), []string{"extra", "steps[1].pause"}},
		{sc("vector", map[string]any{"describe": "d", "source": "s"}), nil},
		{sc("hologram", map[string]any{"describe": "d", "points": 1}), []string{"points"}},
		{sc("text", nil), nil},
		// S16: a screen capture's schema names no source, so the proxy card reads describe alone.
		{sc("screen-capture", map[string]any{"describe": "d", "source": "s"}), []string{"source"}},
		{sc("photograph", map[string]any{"describe": "d", "source": "s"}), nil},
	}
	for _, c := range cases {
		if got := (Renderer{}).Check(c.s); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s %v: %v want %v", c.s.Form, c.s.Visual, got, c.want)
		}
	}
}

type warned struct{ msgs []string }

func (w *warned) env() scene.Env {
	return scene.Env{Warn: func(path, msg string) { w.msgs = append(w.msgs, path+": "+msg) }}
}

func TestBody(t *testing.T) {
	cases := []struct {
		name  string
		s     scene.Scene
		paras []string
		face  fonts.Face
		size  int
		warns int
	}{
		{"text", sc("text", map[string]any{"heading": "H", "subheading": "S", "points": []any{"a", 2}}),
			[]string{"H", "", "S", "", "•  a", "", "•  2"}, fonts.Sans, 64, 0},
		{"text without subheading", sc("text", map[string]any{"heading": "H"}), []string{"H"}, fonts.Sans, 64, 0},
		{"text with nothing", sc("text", map[string]any{}), []string{"s1"}, fonts.Sans, 64, 1},
		{"terminal-static", sc("terminal-static", map[string]any{"lines": []any{"$ ls", "  a b", true}}),
			[]string{"$ ls", "  a b", "true"}, fonts.Mono, 44, 0},
		{"terminal-static empty", sc("terminal-static", nil), []string{"s1"}, fonts.Mono, 44, 1},
		{"terminal-interactive", sc("terminal-interactive", map[string]any{"steps": []any{
			map[string]any{"type": "tabloio queue"}, map[string]any{"wait": "3s"}}}),
			[]string{"$ tabloio queue", "", "[a scripted terminal session]"}, fonts.Mono, 48, 0},
		{"terminal-interactive bare", sc("terminal-interactive", nil),
			[]string{"", "[a scripted terminal session]"}, fonts.Mono, 48, 0},
		{"describe", sc("vector", map[string]any{"describe": "A diagram", "source": "x.svg"}), []string{"A diagram"}, fonts.Sans, 52, 0},
		{"source", sc("photograph", map[string]any{"source": "x.jpg"}), []string{"source: x.jpg"}, fonts.Sans, 52, 0},
		{"id", sc("video", nil), []string{"s1"}, fonts.Sans, 52, 1},
		{"unknown form", sc("hologram", map[string]any{"describe": "D"}), []string{"D"}, fonts.Sans, 52, 0},
		{"wrong shapes", sc("text", map[string]any{"heading": map[string]any{"a": 1}, "points": []any{map[string]any{}, "ok"}}),
			[]string{"", "", "•  ok"}, fonts.Sans, 64, 2},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var w warned
			paras, face, size := Body(w.env(), c.s)
			if !reflect.DeepEqual(paras, c.paras) || face != c.face || size != c.size || len(w.msgs) != c.warns {
				t.Errorf("got %q %v %d warnings %q", paras, face, size, w.msgs)
			}
		})
	}
	var w warned
	Body(w.env(), sc("text", map[string]any{"heading": []any{"x"}, "points": "no"}))
	if len(w.msgs) < 2 || !strings.HasPrefix(w.msgs[0], "heading:") {
		t.Errorf("shape warnings %q", w.msgs)
	}
}

// S16: the generic card of a screen capture shows its description, and never a source.
func TestBodyOfScreenCapture(t *testing.T) {
	var w warned
	paras, _, _ := Body(w.env(), sc("screen-capture", map[string]any{"describe": "A page", "source": "x.png"}))
	if !reflect.DeepEqual(paras, []string{"A page"}) {
		t.Errorf("paras %v", paras)
	}
	paras, _, _ = Body(w.env(), sc("screen-capture", map[string]any{"source": "x.png"}))
	if !reflect.DeepEqual(paras, []string{"s1"}) {
		t.Errorf("a source alone shows %v, want the scene's id", paras)
	}
	paras, _, _ = Body(w.env(), sc("photograph", map[string]any{"source": "x.png"}))
	if !reflect.DeepEqual(paras, []string{"source: x.png"}) {
		t.Errorf("a photograph's source shows %v", paras)
	}
}

func TestHeader(t *testing.T) {
	s := sc("text", nil)
	if h := Header(s); h != "s1 · text · proxy" {
		t.Error(h)
	}
	s.Fidelity = scene.Sketch
	if h := Header(s); h != "s1 · text · proxy (sketch requested)" {
		t.Error(h)
	}
}

func TestRegistered(t *testing.T) {
	if r, f := scene.Lookup("anything", scene.Final, nil); r.Name() != "proxy/1" || f != scene.Proxy {
		t.Errorf("%v %v", r, f)
	}
	if k, err := (Renderer{}).Key(context.Background(), scene.Scene{}, scene.Env{}); k != "" || err != nil {
		t.Error(k, err)
	}
}

func TestRender(t *testing.T) {
	ctx := context.Background()
	ff, err := media.Probe(ctx)
	if err != nil {
		t.Skip("no ffmpeg")
	}
	set, err := fonts.Install(filepath.Join(t.TempDir(), "fonts"))
	if err != nil {
		t.Fatal(err)
	}
	long := strings.Repeat("word ", 1500)
	for _, form := range []string{"text", "terminal-static", "terminal-interactive", "vector"} {
		work := t.TempDir()
		var w warned
		env := w.env()
		env.Fonts, env.FFmpeg, env.Work = set, ff, work
		v := map[string]any{"heading": "H", "lines": []any{long}, "describe": long}
		out, err := (Renderer{}).Render(ctx, sc(form, v), env)
		if err != nil {
			t.Fatalf("%s: %v", form, err)
		}
		if st, err := os.Stat(out.Path); err != nil || st.Size() < 1000 || out.Duration != 0 {
			t.Errorf("%s: %v", form, err)
		}
		if form == "terminal-static" && len(w.msgs) != 1 {
			t.Errorf("a truncated body warns: %q", w.msgs)
		}
	}
}
