package vector

import (
	"context"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nbyoung/tudeo/internal/fonts"
	"github.com/nbyoung/tudeo/internal/media"
	"github.com/nbyoung/tudeo/internal/scene"
)

func need(t *testing.T, tools ...string) {
	t.Helper()
	for _, tool := range tools {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skip(tool + " is not on PATH")
		}
	}
}

func env(t *testing.T, warns *[]string) scene.Env {
	t.Helper()
	need(t, "ffmpeg", "ffprobe")
	ff, err := media.Probe(context.Background())
	if err != nil {
		t.Skip(err)
	}
	fs, err := fonts.Install(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return scene.Env{Fonts: fs, FFmpeg: ff, Work: t.TempDir(), Warn: func(p, m string) {
		if warns != nil {
			*warns = append(*warns, p+": "+m)
		}
	}}
}

func write(t *testing.T, dir, name, text string) {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func vscene(dir, source string) scene.Scene {
	return scene.Scene{ID: "d", Form: "vector", Fidelity: scene.Rendered, Dir: dir,
		Visual: map[string]any{"source": source, "describe": "d"}}
}

func TestRegistered(t *testing.T) {
	r, f := scene.Lookup("vector", scene.Final, nil)
	if _, ok := r.(Renderer); !ok || f != scene.Rendered {
		t.Fatalf("vector at final: %T at %v", r, f)
	}
	if _, f := scene.Lookup("vector", scene.Sketch, nil); f != scene.Proxy {
		t.Errorf("a sketch request gets %v, want the proxy card", f)
	}
}

func TestCheck(t *testing.T) {
	s := scene.Scene{Form: "vector", Visual: map[string]any{"source": "a.dot", "describe": "x", "camera": 1, "animate": 2}}
	got := Renderer{}.Check(s)
	if strings.Join(got, ",") != "animate,camera" {
		t.Errorf("Check = %v", got)
	}
}

func TestBodyStart(t *testing.T) {
	for _, src := range []string{
		"digraph g {a}",
		"// {\n/* { */ strict digraph \"x{\" {a}",
		"# {\ndigraph <<b>{</b>> {a}",
	} {
		i := bodyStart(src)
		if i < 0 || !strings.HasPrefix(src[i:], "a}") {
			t.Errorf("bodyStart(%q) = %d", src, i)
		}
	}
	if bodyStart("digraph") != -1 {
		t.Error("a graph without a body")
	}
}

// fill returns the fill of the polygon that follows the title of a node.
func fill(t *testing.T, svg, node string) string {
	t.Helper()
	i := strings.Index(svg, "<title>"+node+"</title>")
	if i < 0 {
		t.Fatalf("no node %s in %s", node, svg)
	}
	rest := svg[i:]
	j := strings.Index(rest, `fill="`)
	return rest[j+6 : j+6+strings.IndexByte(rest[j+6:], '"')]
}

// The M3 amendment: the theme reaches dot as defaults that the source's own statements override.
func TestThemeDefaultsAndSourceWins(t *testing.T) {
	need(t, "dot")
	e := env(t, nil)
	conf, err := fontConfig(t.TempDir(), filepath.Dir(e.Fonts.Path(fonts.Sans)))
	if err != nil {
		t.Fatal(err)
	}
	th := standIn()
	src := `digraph g {
  node [shape=box];
  plain;
  node [fillcolor="#ff0000", fontname="DejaVu Sans Mono"];
  red;
  own [fillcolor="#00ff00"];
  plain -> red -> own;
}`
	out, err := layout(context.Background(), th, src, t.TempDir(), conf, func(string) {})
	if err != nil {
		t.Fatal(err)
	}
	svg := strings.ToLower(string(out))
	if got := fill(t, svg, "plain"); got != strings.ToLower(th.Panel) {
		t.Errorf("a node the source leaves alone fills %s, want the theme's panel %s", got, th.Panel)
	}
	if got := fill(t, svg, "red"); got != "#ff0000" {
		t.Errorf("a node under the source's own node statement fills %s, want #ff0000", got)
	}
	if got := fill(t, svg, "own"); got != "#00ff00" {
		t.Errorf("a node's own attribute fills %s, want #00ff00", got)
	}
	for _, want := range []string{`font-family="dejavu sans"`, `font-family="dejavu sans mono"`, `stroke="` + strings.ToLower(th.Rule) + `"`, `fill="` + strings.ToLower(th.Background) + `"`} {
		if !strings.Contains(svg, strings.ToLower(want)) {
			t.Errorf("the SVG lacks %s", want)
		}
	}
	// A graph statement of the source overrides the theme's ground.
	out, err = layout(context.Background(), th, `digraph g { bgcolor="#123456"; a }`, t.TempDir(), conf, func(string) {})
	if err != nil || !strings.Contains(string(out), `fill="#123456"`) {
		t.Errorf("the source's bgcolor does not win: %v", err)
	}
}

func TestFitNeverOverflows(t *testing.T) {
	for _, g := range []geometry{{W: 100, H: 50}, {W: 5000, H: 100}, {W: 100, H: 5000}, {W: 1690, H: 950}} {
		s, w, h := fit(g, 1690, 950)
		if w > 1690 || h > 950 || s <= 0 {
			t.Errorf("%v fits as %d×%d at %g", g, w, h, s)
		}
	}
}

func TestInlineImages(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, "e/a.svg", `<?xml version="1.0"?><svg xmlns="http://www.w3.org/2000/svg" width="4" height="4"/>`)
	write(t, filepath.Dir(dir), filepath.Base(dir)+"-outside.svg", "<svg/>")
	out, err := inlineImages(`<svg><image xlink:href="e/a.svg" width="4"/></svg>`, dir)
	if err != nil || !strings.Contains(out, `xlink:href="data:image/svg+xml;base64,`) || strings.Contains(out, "e/a.svg") {
		t.Errorf("not inlined: %v %s", err, out)
	}
	if _, err := inlineImages(`<svg><image xlink:href="../`+filepath.Base(dir)+`-outside.svg"/></svg>`, dir); err == nil {
		t.Error("an image outside the piece's directory was accepted")
	}
}

func TestKey(t *testing.T) {
	need(t, "dot")
	dir := t.TempDir()
	write(t, dir, "a.dot", `digraph { a [image="e.svg"] }`)
	write(t, dir, "e.svg", "<svg/>")
	s := vscene(dir, "a.dot")
	key := func() string {
		k, err := Renderer{}.Key(context.Background(), s, scene.Env{})
		if err != nil {
			t.Fatal(err)
		}
		return k
	}
	k0 := key()
	if key() != k0 {
		t.Error("the key is not stable")
	}
	write(t, dir, "e.svg", "<svg><g/></svg>")
	k1 := key()
	if k1 == k0 {
		t.Error("an edited image leaves the key")
	}
	write(t, dir, "a.dot", `digraph { b [image="e.svg"] }`)
	if key() == k1 {
		t.Error("an edited source leaves the key")
	}
	if _, err := (Renderer{}).Key(context.Background(), vscene(dir, "../x.dot"), scene.Env{}); err == nil {
		t.Error("a source outside the piece's directory has a key")
	}
}

func TestProbe(t *testing.T) {
	need(t, "dot", "ffmpeg")
	if err := (Renderer{}).Probe(context.Background(), scene.Env{}); err != nil {
		t.Errorf("Probe: %v", err)
	}
}

func still(t *testing.T, path string) (w, h int, at func(x, y int) [3]uint32) {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	img, err := png.Decode(f)
	if err != nil {
		t.Fatal(err)
	}
	b := img.Bounds()
	return b.Dx(), b.Dy(), func(x, y int) [3]uint32 {
		r, g, bl, _ := img.At(x, y).RGBA()
		return [3]uint32{r >> 8, g >> 8, bl >> 8}
	}
}

// A DOT scene with an emoji image draws as one stage-sized still, on the theme's ground, inside the margin.
func TestRenderDOTWithEmoji(t *testing.T) {
	need(t, "dot", "ffmpeg")
	dir := t.TempDir()
	write(t, dir, "emoji/red.svg", `<?xml version="1.0" encoding="UTF-8"?>
<svg width="32" height="32" viewBox="0 0 32 32" xmlns="http://www.w3.org/2000/svg"><rect width="32" height="32" fill="#ff0000"/></svg>`)
	write(t, dir, "d.dot", `digraph g { rankdir=LR; node [shape=plain];
  a [style="", label=<<TABLE BORDER="0" CELLSPACING="0" CELLPADDING="0"><TR><TD FIXEDSIZE="TRUE" WIDTH="120" HEIGHT="120"><IMG SRC="emoji/red.svg" SCALE="TRUE"/></TD></TR><TR><TD>Alpha</TD></TR></TABLE>>];
  a -> b; }`)
	var warns []string
	e := env(t, &warns)
	out, err := Renderer{}.Render(context.Background(), vscene(dir, "d.dot"), e)
	if err != nil {
		t.Fatal(err)
	}
	w, h, at := still(t, out.Path)
	if w != 1920 || h != 1080 || out.Duration != 0 {
		t.Fatalf("still is %d×%d, duration %v", w, h, out.Duration)
	}
	if bg := at(2, 2); bg != [3]uint32{0x21, 0x23, 0x26} {
		t.Errorf("corner is %x, want the ground", bg)
	}
	red := 0
	for y := 65; y < 1015; y += 2 {
		for x := 115; x < 1805; x += 2 {
			if p := at(x, y); p[0] > 0xe0 && p[1] < 0x20 && p[2] < 0x20 {
				red++
			}
		}
	}
	if red == 0 {
		t.Error("the inlined emoji does not appear")
	}
	for x := 0; x < 115; x += 3 { // nothing but the ground in the margin
		for y := 0; y < 1080; y += 7 {
			if at(x, y) != [3]uint32{0x21, 0x23, 0x26} {
				t.Fatalf("the margin holds a mark at %d,%d", x, y)
			}
		}
	}
}

// A plain SVG draws as written, on the theme's ground, and a small type size draws a warning.
func TestRenderSVG(t *testing.T) {
	need(t, "ffmpeg")
	dir := t.TempDir()
	write(t, dir, "p.svg", `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 4000 500"><rect x="0" y="0" width="4000" height="500" fill="#ff0000"/><text x="10" y="40" font-size="12" font-family="DejaVu Sans">tiny</text></svg>`)
	var warns []string
	e := env(t, &warns)
	out, err := Renderer{}.Render(context.Background(), vscene(dir, "p.svg"), e)
	if err != nil {
		t.Fatal(err)
	}
	w, h, at := still(t, out.Path)
	if w != 1920 || h != 1080 {
		t.Fatalf("still is %d×%d", w, h)
	}
	if at(960, 540) != [3]uint32{0xff, 0, 0} || at(5, 5) != [3]uint32{0x21, 0x23, 0x26} {
		t.Errorf("centre %x, corner %x", at(960, 540), at(5, 5))
	}
	if len(warns) != 1 || !strings.Contains(warns[0], "under 24 px") {
		t.Errorf("warnings %v", warns)
	}
}

func TestRenderErrors(t *testing.T) {
	need(t, "ffmpeg")
	dir := t.TempDir()
	write(t, dir, "a.png", "x")
	write(t, dir, "none.dot", "digraph")
	e := env(t, nil)
	for _, c := range []struct {
		s    scene.Scene
		want string
	}{
		{scene.Scene{Form: "vector", Dir: dir, Visual: map[string]any{"describe": "d"}}, "no `source`"},
		{vscene(dir, "missing.dot"), "does not exist"},
		{vscene(dir, "a.png"), "neither a .dot nor a .svg"},
	} {
		if _, err := (Renderer{}).Render(context.Background(), c.s, e); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%v: error %v, want %q", c.s.Visual, err, c.want)
		}
	}
	need(t, "dot")
	if _, err := (Renderer{}).Render(context.Background(), vscene(dir, "none.dot"), e); err == nil {
		t.Error("a DOT file without a body rendered")
	}
}
