package vector

import (
	"context"
	"encoding/base64"
	"errors"
	"image"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/nbyoung/tudeo/internal/media"
	_ "github.com/nbyoung/tudeo/internal/proxy"
	"github.com/nbyoung/tudeo/internal/scene"
	"github.com/nbyoung/tudeo/internal/theme"
)

// T1: the vector renderer serves rendered and final, the proxy sketch and proxy, and it reads no Timing.
func TestRegistration(t *testing.T) {
	for want, fids := range map[scene.Fidelity][]scene.Fidelity{
		scene.Rendered: {scene.Rendered, scene.Final},
		scene.Proxy:    {scene.Proxy, scene.Sketch},
	} {
		for _, f := range fids {
			r, got := scene.Lookup("vector", f, nil)
			if _, ours := r.(Renderer); got != want || ours != (want == scene.Rendered) {
				t.Errorf("at %v: %s at %v", f, r.Name(), got)
			}
		}
	}
	var r any = Renderer{}
	if _, ok := r.(scene.Timer); ok {
		t.Error("the renderer is a Timer")
	}
	if _, ok := r.(scene.Prober); !ok {
		t.Error("the renderer is no Prober")
	}
	if (Renderer{}).Name() != "vector/2" {
		t.Error((Renderer{}).Name())
	}
}

// T2: Check returns the unknown fields, sorted.
func TestCheck(t *testing.T) {
	s := scene.Scene{Form: "vector", Visual: map[string]any{"source": "a.dot", "describe": "x", "steps": 1, "camera": 2}}
	if got := (Renderer{}).Check(s); !reflect.DeepEqual(got, []string{"camera", "steps"}) {
		t.Errorf("Check = %v", got)
	}
}

// T3: bound and resolve.
func TestBoundAndResolve(t *testing.T) {
	top := t.TempDir()
	top, _ = filepath.EvalSymlinks(top)
	root := filepath.Join(top, "ws")
	pieces := filepath.Join(root, "pieces")
	write(t, root, "programme.yaml", "programme: p\n")
	write(t, root, "pieces/a.dot", "digraph{}")
	write(t, root, "diagrams/b.dot", "digraph{}")
	write(t, root, "pieces/sub/c.dot", "digraph{}")
	write(t, top, "out.dot", "digraph{}")
	if err := os.Symlink(filepath.Join(top, "out.dot"), filepath.Join(pieces, "leak.dot")); err != nil {
		t.Fatal(err)
	}
	if b := bound(pieces); b != root {
		t.Fatalf("bound %s, want %s", b, root)
	}
	for _, c := range []struct {
		ref, want string
		err       error
	}{
		{"a.dot", "ws/pieces/a.dot", nil},
		{"../diagrams/b.dot", "ws/diagrams/b.dot", nil},
		{"../../out.dot", "", errOutside},
		{filepath.Join(pieces, "a.dot"), "", errOutside},
		{"leak.dot", "", errOutside},
		{"none.dot", "", os.ErrNotExist},
		{"sub", "", errDir},
	} {
		got, err := resolve(bound(pieces), pieces, c.ref)
		if !errors.Is(err, c.err) || (c.err == nil && got != filepath.Join(top, c.want)) {
			t.Errorf("%s: %q, %v", c.ref, got, err)
		}
	}
	// A piece outside every workspace takes its own directory as the bound.
	lone := filepath.Join(top, "lone")
	write(t, top, "lone/a.dot", "digraph{}")
	if b := bound(lone); b != lone {
		t.Fatalf("bound %s, want %s", b, lone)
	}
	if _, err := resolve(bound(lone), lone, "a.dot"); err != nil {
		t.Error(err)
	}
	if _, err := resolve(bound(lone), lone, "../out.dot"); !errors.Is(err, errOutside) {
		t.Errorf("climbing out of the piece's directory: %v", err)
	}
}

// T4: bodyStart.
func TestBodyStart(t *testing.T) {
	for _, src := range []string{
		"digraph g {a}",
		"strict graph {a}",
		"digraph \"x{\\\"{\" {a}",
		"digraph <<b>{</b>> {a}",
		"// {\n/* { */ digraph {a}",
		"# {\ndigraph {a}",
	} {
		if i := bodyStart(src); i < 0 || !strings.HasPrefix(src[i:], "a}") {
			t.Errorf("bodyStart(%q) = %d", src, i)
		}
	}
	for _, src := range []string{"digraph", "digraph /* { */", "// {", "digraph \"{\""} {
		if i := bodyStart(src); i != -1 {
			t.Errorf("bodyStart(%q) = %d, want -1", src, i)
		}
	}
}

// T5: the three statements under the default theme and calm.
func TestDefaults(t *testing.T) {
	for _, th := range []*theme.Theme{theme.Default(), calm(t)} {
		bg, tx, pn, ru := th.Background.Hex(), th.Text.Hex(), th.Panel.Hex(), th.Rule.Hex()
		want := `graph [bgcolor="` + bg + `", color="` + ru + `", fillcolor="` + pn + `", fontcolor="` + tx + `", fontname="DejaVu Sans", fontsize=26, pad=0];` + "\n" +
			`node [style=filled, fillcolor="` + pn + `", color="` + ru + `", fontcolor="` + tx + `", fontname="DejaVu Sans", fontsize=26];` + "\n" +
			`edge [color="` + ru + `", fontcolor="` + tx + `", fontname="DejaVu Sans", fontsize=24];` + "\n"
		if got := defaults(th); got != want {
			t.Errorf("%s:\n%s\nwant\n%s", th.Name, got, want)
		}
	}
}

// shape returns the fill and stroke of the first polygon or ellipse of the group titled title.
func shape(t *testing.T, svg, title string) (fill, stroke string) {
	t.Helper()
	re := regexp.MustCompile(`(?s)<title>` + regexp.QuoteMeta(title) + `</title>\s*<(?:polygon|ellipse|path) fill="([^"]*)" stroke="([^"]*)"`)
	m := re.FindStringSubmatch(svg)
	if m == nil {
		t.Fatalf("no shape for %s in %s", title, svg)
	}
	return m[1], m[2]
}

func laid(t *testing.T, th *theme.Theme, name string) string {
	t.Helper()
	conf, err := installed(t).WriteConfig(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	out, err := layout(context.Background(), th, read(t, "testdata/pieces/diagrams/"+name), "testdata/pieces/diagrams", conf,
		func(m string) { t.Log(m) })
	if err != nil {
		t.Fatal(err)
	}
	return string(out)
}

// T6: the theme's defaults reach the drawing, and the source's own statements win.
func TestLayout(t *testing.T) {
	needDot(t)
	th := calm(t)
	bg, tx, pn, ru := th.Background.Hex(), th.Text.Hex(), th.Panel.Hex(), th.Rule.Hex()
	svg := laid(t, th, "theme.dot")
	check := func(svg, title, fill, stroke string) {
		t.Helper()
		if f, s := shape(t, svg, title); f != fill || s != stroke {
			t.Errorf("%s: fill %s stroke %s, want %s %s", title, f, s, fill, stroke)
		}
	}
	check(svg, "plain", pn, ru)
	check(svg, "cluster_bare", bg, ru) // an unfilled cluster inherits the ground
	check(svg, "cluster_filled", pn, ru)
	check(svg, "cluster_own", "#00aa00", "#0000aa")
	if !regexp.MustCompile(`(?s)<title>plain&#45;&gt;other</title>\s*<path fill="none" stroke="` + ru + `"`).MatchString(svg) {
		t.Errorf("the edge does not take the rule colour:\n%s", svg)
	}
	if !regexp.MustCompile(`<polygon fill="` + bg + `" stroke="transparent"`).MatchString(svg) {
		t.Errorf("the ground is not the background:\n%s", svg)
	}
	texts := regexp.MustCompile(`<text [^>]*>`).FindAllString(svg, -1)
	if len(texts) < 7 {
		t.Fatalf("%d labels", len(texts))
	}
	for _, l := range texts {
		if !strings.Contains(l, `font-family="DejaVu Sans"`) || !strings.Contains(l, `fill="`+tx+`"`) {
			t.Errorf("label %s", l)
		}
	}

	svg = laid(t, th, "wins.dot")
	check(svg, "red", "#ff0000", ru)
	check(svg, "own", "#0000ff", ru)
	for _, want := range []string{`<polygon fill="#123456" stroke="transparent"`, `fill="#222222"`, `font-family="DejaVu Sans Mono"`, `stroke="#00ff00"`} {
		if !strings.Contains(svg, want) {
			t.Errorf("the source's own %s does not win:\n%s", want, svg)
		}
	}
}

// T9: smallest, and the warning's threshold.
func TestSmallest(t *testing.T) {
	doc := func(inner string) []byte {
		return []byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 100 100">` + inner + `</svg>`)
	}
	for _, c := range []struct {
		inner string
		want  float64
	}{
		{`<text font-size="26.00">a</text><text font-size="24.00">b</text>`, 24},
		{`<text font-size="30" style="fill:red; font-size: 12px">a</text>`, 12},
		{`<text style="font-size:12pt">a</text>`, 16},
		{`<g id="graph0" class="graph" transform="scale(0.5 0.5) rotate(0) translate(4 4)"><g><text font-size="26">a</text></g></g>`, 13},
		{`<g transform="scale(0.5)"><text font-size="26">a</text></g>`, 26},
		{`<rect width="4"/>`, 0},
		{`<g style="font-size:12px"><path d="M0 0h4v4z"/></g>`, 0},
		{`<text font-size="2em">a</text>`, 0},
	} {
		if got := smallest(doc(c.inner)); got != c.want {
			t.Errorf("%s: %g, want %g", c.inner, got, c.want)
		}
	}
	needDot(t)
	conf, err := installed(t).WriteConfig(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	out, err := layout(context.Background(), theme.Default(), []byte(`digraph{size="1,1"; a->b->c->d}`), ".", conf, func(string) {})
	if err != nil {
		t.Fatal(err)
	}
	if got := smallest(out); got <= 0 || got >= 24 {
		t.Errorf("dot's size attribute leaves %g", got)
	}
}

// T9: the warning fires under 24 px and not at 24.
func TestTypeWarning(t *testing.T) {
	// The box is 1690×950, so a 1690-unit drawing scales by one.
	for size, want := range map[string]string{"24": "", "18.56": "lands at 18.5 px, under 24 px; draw it for the frame's shape or split it across scenes"} {
		dir := t.TempDir()
		write(t, dir, "a.svg", `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 1690 950"><text x="0" y="40" font-size="`+size+`">a</text></svg>`)
		env, w := renderEnv(t, theme.Default())
		if _, err := (Renderer{}).Render(context.Background(), vscene(dir, "a.svg"), env); err != nil {
			t.Fatal(err)
		}
		if want == "" && len(w.list) != 0 || want != "" && (len(w.list) != 1 || !w.has(want)) {
			t.Errorf("at %s: %v", size, w.list)
		}
	}
}

// T10: references and inline.
func TestReferencesAndInline(t *testing.T) {
	root := fixture(t)
	dir := filepath.Join(root, "pieces")
	dot := `digraph { // SRC="commented.svg"
		a [label=<<TABLE><TR><TD>http://x</TD><TD><IMG SRC="one.svg"/></TD></TR></TABLE>>, data-src="no.svg"];
		/* image="commented.png" */ b [image="two.png", URL="http://y"]; c [image="one.svg"]; d [image="data:image/png;base64,AA=="] }`
	if got := references([]byte(dot), true); !reflect.DeepEqual(got, []string{"one.svg", "two.png"}) {
		t.Errorf("DOT references %q", got)
	}
	svg := `<svg xmlns="http://www.w3.org/2000/svg" xmlns:xlink="http://www.w3.org/1999/xlink"><!-- <image href="no.svg"/> --><image href="a.png"/><image xlink:href='b.jpg'/><image href="data:image/png;base64,AA=="/><a href="c.svg"/></svg>`
	if got := references([]byte(svg), false); !reflect.DeepEqual(got, []string{"a.png", "b.jpg"}) {
		t.Errorf("SVG references %q", got)
	}

	doc := func(ref string) []byte {
		return []byte(`<svg xmlns:xlink="http://www.w3.org/1999/xlink"><image width="4" xlink:href="` + ref + `" height="4"/></svg>`)
	}
	none := func(m string) { t.Error(m) }
	write(t, root, "brand/emoji/p.png", "png")
	write(t, root, "brand/emoji/j.JPEG", "jpeg")
	write(t, root, "brand/emoji/g.gif", "gif")
	write(t, filepath.Dir(root), filepath.Base(root)+"-outside.svg", "<svg/>")
	for ref, kind := range map[string]string{
		"../brand/emoji/good.svg": "image/svg+xml",
		"../brand/emoji/p.png":    "image/png",
		"../brand/emoji/j.JPEG":   "image/jpeg",
	} {
		out, err := inline(doc(ref), dir, root, []string{ref}, none)
		data := read(t, filepath.Join(dir, ref))
		want := `xlink:href="data:` + kind + `;base64,` + base64.StdEncoding.EncodeToString(data) + `" height="4"`
		if err != nil || !strings.Contains(string(out), want) || strings.Contains(string(out), ref) {
			t.Errorf("%s: %v %s", ref, err, out)
		}
	}
	for ref, want := range map[string]string{
		"../../" + filepath.Base(root) + "-outside.svg":   "lies outside the workspace",
		filepath.Join(root, "brand", "emoji", "good.svg"): "lies outside the workspace",
		"../brand/emoji/none.svg":                         "does not exist",
		"../brand/emoji":                                  "is a directory",
		"../brand/emoji/g.gif":                            `suffix ".gif"`,
	} {
		_, err := inline(doc(ref), dir, root, []string{ref}, none)
		if err == nil || !strings.Contains(err.Error(), want) || !strings.Contains(err.Error(), ref) {
			t.Errorf("%s: %v, want %q", ref, err, want)
		}
	}
	_, err := inline(doc("../brand/emoji/good.svg"), dir, root, nil, none)
	if err == nil || err.Error() != "the image ../brand/emoji/good.svg lies where tudeo cannot key it; name it by a path relative to the piece's directory" {
		t.Errorf("unkeyed: %v", err)
	}
	var warns []string
	in := []byte(`<svg><style>rect { fill: url( "pat.svg#p" ) }</style><use href="other.svg#a"/><use href="#b"/><rect fill="url(#c)" style="filter:url(f.svg#f)"/></svg>`)
	out, err := inline(in, dir, root, nil, func(m string) { warns = append(warns, m) })
	if err != nil || string(out) != string(in) {
		t.Errorf("%v: %s", err, out)
	}
	want := []string{"pat.svg#p", "other.svg#a", "f.svg#f"}
	if len(warns) != len(want) {
		t.Fatalf("warnings %q", warns)
	}
	for i, w := range want {
		if warns[i] != w+": an external reference in <use> or url() draws nothing; inline it in the source" {
			t.Errorf("warning %q", warns[i])
		}
	}
}

// T11: an SVG image without an XML declaration fails before dot runs.
func TestXMLDeclaration(t *testing.T) {
	root := fixture(t)
	dir := filepath.Join(root, "pieces")
	write(t, dir, "a.dot", `digraph { a [image="../brand/emoji/bare.svg"] }`)
	set := installed(t)
	fake(t, map[string]string{"dot": "echo dot ran >&2; exit 3"})
	_, err := (Renderer{}).Render(context.Background(), vscene(dir, "a.dot"), scene.Env{Fonts: set, Work: t.TempDir(), Theme: theme.Default()})
	want := `a.dot: the image ../brand/emoji/bare.svg needs an XML declaration as its first line, <?xml version="1.0" encoding="UTF-8"?>, before dot can load it`
	if err == nil || err.Error() != want {
		t.Errorf("error %v", err)
	}
	for data, ok := range map[string]bool{
		"\xef\xbb\xbf \n<?xml version=\"1.0\"?><svg/>": true,
		"<?xml-stylesheet href=\"a\"?><svg/>":          false,
		"<svg/>":                                       false,
	} {
		if hasXMLDeclaration([]byte(data)) != ok {
			t.Errorf("%q", data)
		}
	}
}

// T11: an SVG image whose <svg shares a line with its XML declaration, which dot would draw as nothing, fails.
func TestSharedLine(t *testing.T) {
	root := fixture(t)
	dir := filepath.Join(root, "pieces")
	write(t, root, "brand/emoji/line.svg", `<?xml version="1.0"?><svg xmlns="http://www.w3.org/2000/svg" width="4" height="4"/>`)
	write(t, dir, "a.dot", `digraph { a [image="../brand/emoji/line.svg"] }`)
	_, err := (Renderer{}).Render(context.Background(), vscene(dir, "a.dot"), scene.Env{Fonts: installed(t), Work: t.TempDir(), Theme: theme.Default()})
	want := "a.dot: the image ../brand/emoji/line.svg has <svg on the line of its XML declaration, where dot draws nothing; put <svg on the next line"
	if err == nil || err.Error() != want {
		t.Errorf("error %v", err)
	}
	for data, shared := range map[string]bool{
		"<?xml version=\"1.0\"?> <svg/>":    true,
		"<?xml version=\"1.0\"?>\n<svg/>":   false,
		"<?xml version=\"1.0\"?>\r\n<svg/>": false,
	} {
		if sharesLine([]byte(data)) != shared {
			t.Errorf("%q", data)
		}
	}
}

// D5: a label that dot measures in the mono face draws in it, inside its box.
func TestMonoFits(t *testing.T) {
	needDot(t)
	th := theme.Default()
	for _, face := range []string{"Courier", "Courier-Bold", "DejaVu Sans Mono Bold"} {
		dir := t.TempDir()
		write(t, dir, "a.dot", `digraph { node [shape=box, fontname="`+face+`"]; "mmmmmmmmmmmmmmmmmmmm" }`)
		env, _ := renderEnv(t, th)
		out, err := (Renderer{}).Render(context.Background(), vscene(dir, "a.dot"), env)
		if err != nil {
			t.Fatal(err)
		}
		p := still(t, out.Path)
		box, _ := p.drawn(th.Background, th.Rule)
		var label image.Rectangle
		for y := box.Min.Y; y < box.Max.Y; y++ {
			for x := box.Min.X; x < box.Max.X; x++ {
				if p.at(x, y) == th.Text {
					label = label.Union(image.Rect(x, y, x+1, y+1))
				}
			}
		}
		if label.Empty() || label.Min.X < box.Min.X+10 || label.Max.X > box.Max.X-10 {
			t.Errorf("%s: the label %v reaches the edges of the box %v", face, label, box)
		}
	}
}

// T12: what the key changes with.
func TestKey(t *testing.T) {
	root := fixture(t)
	dir := filepath.Join(root, "pieces")
	write(t, dir, "a.dot", `digraph { a [image="../brand/emoji/good.svg"] }`)
	setDotVersion("dot one")
	t.Cleanup(func() { setDotVersion("") })
	s := vscene(dir, "a.dot")
	env := scene.Env{FFmpeg: &media.FFmpeg{Version: "ffmpeg one"}, Theme: theme.Default()}
	seen := map[string]bool{}
	key := func(changed bool, why string) {
		t.Helper()
		k, err := (Renderer{}).Key(context.Background(), s, env)
		if err != nil || len(k) != 64 {
			t.Fatalf("%s: %q %v", why, k, err)
		}
		if seen[k] == changed {
			t.Errorf("%s: changed is %v", why, !seen[k])
		}
		seen[k] = true
	}
	key(true, "first")
	key(false, "again")
	env.Theme = calm(t)
	key(false, "another theme")
	write(t, dir, "a.dot", `digraph { b [image="../brand/emoji/good.svg"] }`)
	key(true, "the source's bytes")
	write(t, root, "brand/emoji/good.svg", "<svg/>")
	key(true, "the image's bytes")
	setDotVersion("dot two")
	key(true, "dot's version")
	env.FFmpeg = &media.FFmpeg{Version: "ffmpeg two"}
	key(true, "ffmpeg's version")
	os.Remove(filepath.Join(root, "brand/emoji/good.svg"))
	key(true, "a missing image")
	s = vscene(dir, "none.dot")
	key(true, "a missing source")
	s = vscene(dir, "../../a.dot")
	key(false, "an outside source keys as missing")
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := (Renderer{}).Key(ctx, s, env); !errors.Is(err, context.Canceled) {
		t.Errorf("a cancelled key: %v", err)
	}
}

// T13: the probe's three failures.
func TestProbe(t *testing.T) {
	needDot(t)
	ff := needSVG(t)
	set := installed(t)
	t.Cleanup(func() { setDotVersion("") })
	ctx := context.Background()
	env := scene.Env{Fonts: set, FFmpeg: ff}
	setDotVersion("")
	if err := (Renderer{}).Probe(ctx, env); err != nil {
		t.Fatalf("Probe: %v", err)
	}
	if v := dotVersion(ctx); !strings.HasPrefix(v, "dot - graphviz version ") {
		t.Errorf("version %q", v)
	}
	probe := func(env scene.Env, want string) {
		t.Helper()
		if err := (Renderer{}).Probe(ctx, env); err == nil || err.Error() != want {
			t.Errorf("Probe: %v, want %q", err, want)
		}
	}
	t.Run("no dot", func(t *testing.T) {
		fake(t, nil)
		probe(env, "dot is not on PATH")
	})
	t.Run("no text layout plugin", func(t *testing.T) {
		fake(t, map[string]string{"dot": "echo 'dot - graphviz version 2.42.4 (0)' >&2"})
		probe(env, "dot cannot measure DejaVu Sans; its text layout plugin is missing")
	})
	t.Run("no SVG decoder", func(t *testing.T) {
		tools := t.TempDir()
		for name, body := range map[string]string{"ffmpeg": `[ "$1" = -version ] && echo fake && exit 0; exit 1`, "ffprobe": "exit 0"} {
			if err := os.WriteFile(filepath.Join(tools, name), []byte("#!/bin/sh\n"+body+"\n"), 0o755); err != nil {
				t.Fatal(err)
			}
		}
		path := os.Getenv("PATH")
		t.Setenv("PATH", tools)
		bad, err := media.Probe(ctx)
		if err != nil {
			t.Fatal(err)
		}
		t.Setenv("PATH", path)
		probe(scene.Env{Fonts: set, FFmpeg: bad}, "ffmpeg cannot decode SVG; it needs the librsvg decoder")
	})
}

// T15: a face that is not DejaVu's draws as DejaVu Sans does, and each way to ask for bold draws the bold face.
func TestFaces(t *testing.T) {
	needDot(t)
	dir := t.TempDir()
	draw := func(source string) string {
		t.Helper()
		write(t, dir, "a.dot", source)
		env, _ := renderEnv(t, theme.Default())
		out, err := (Renderer{}).Render(context.Background(), vscene(dir, "a.dot"), env)
		if err != nil {
			t.Fatal(err)
		}
		return string(read(t, out.Path))
	}
	named := func(face string) string {
		return draw(`digraph { node [fontname="` + face + `"]; "Quick brown fox 0123" -> jumps }`)
	}
	sans := named("DejaVu Sans")
	for _, face := range []string{"Helvetica", "Nonesuch"} {
		if named(face) != sans {
			t.Errorf("%s and DejaVu Sans draw differently", face)
		}
	}
	if named("DejaVu Sans Mono") == sans {
		t.Error("the mono face draws as DejaVu Sans")
	}
	bold := named("DejaVu Sans Bold")
	if bold == sans {
		t.Error("DejaVu Sans Bold draws as the regular face")
	}
	tagged := draw(`digraph { "Quick brown fox 0123" [label=<<B>Quick brown fox 0123</B>>]; "Quick brown fox 0123" -> jumps; jumps [label=<<B>jumps</B>>] }`)
	if tagged == sans {
		t.Error("<B> draws as the regular face")
	}
	const in = `<text font-family="DejaVu Sans Bold" font-weight="bold">a</text><text font-family="DejaVu Sans Mono">b</text>`
	const want = `<text font-family="DejaVu Sans" font-weight="bold">a</text><text font-family="DejaVu Sans Mono">b</text>`
	if got := string(embolden([]byte(in))); got != want {
		t.Errorf("embolden: %s", got)
	}
	work := t.TempDir()
	conf, err := installed(t).WriteConfig(work)
	if err != nil {
		t.Fatal(err)
	}
	cmd := command(context.Background(), conf, "-v", "-Tsvg")
	cmd.Stdin = strings.NewReader(`digraph{a[fontname="DejaVu Sans"]}`)
	var errb strings.Builder
	cmd.Stderr = &errb
	if err := cmd.Run(); err != nil || !resolved(errb.String(), work) {
		t.Errorf("dot resolves DejaVu Sans outside %s: %v\n%s", work, err, errb.String())
	}
}

// T17: a DOT render under two themes.
func TestRenderDOT(t *testing.T) {
	needDot(t)
	dir := t.TempDir()
	write(t, dir, "a.dot", `digraph { node [shape=box, width=2, height=1]; a -> b }`)
	for _, th := range []*theme.Theme{theme.Default(), calm(t)} {
		env, w := renderEnv(t, th)
		out, err := (Renderer{}).Render(context.Background(), vscene(dir, "a.dot"), env)
		if err != nil {
			t.Fatal(err)
		}
		if out.Duration != 0 || out.Path != filepath.Join(env.Work, "vector.png") || len(w.list) != 0 {
			t.Errorf("%+v %v", out, w.list)
		}
		box := th.Inset(scene.Stage)
		got, panel := still(t, out.Path).drawn(th.Background, th.Panel)
		if !got.In(box) {
			t.Errorf("%q: the drawing %v leaves the box %v", th.Name, got, box)
		}
		if got.Dx() < box.Dx()-4 && got.Dy() < box.Dy()-4 {
			t.Errorf("%q: the drawing %v fills neither axis of %v", th.Name, got, box)
		}
		if panel < 10000 {
			t.Errorf("%q: %d panel pixels", th.Name, panel)
		}
	}
}

// T18: a row of ten gates, each with an emoji image from the brand's directory.
func TestRenderGates(t *testing.T) {
	needDot(t)
	root := fixture(t)
	env, w := renderEnv(t, theme.Default())
	out, err := (Renderer{}).Render(context.Background(), vscene(filepath.Join(root, "pieces"), "diagrams/gates.dot"), env)
	// The source lies under diagrams/, and its images resolve against the piece's directory.
	if err != nil {
		t.Fatal(err)
	}
	th := env.Theme
	p := still(t, out.Path)
	got, red := p.drawn(th.Background, theme.Colour{R: 255})
	box := th.Inset(scene.Stage)
	if !got.In(box) || got.Dx() < box.Dx()-4 {
		t.Errorf("the row %v does not fill the width of %v", got, box)
	}
	if red < 1000 {
		t.Errorf("%d pixels of the emoji", red)
	}
	cells := 0 // runs of emoji columns
	inside := false
	for x := 0; x < 1920; x++ {
		on := false
		for y := got.Min.Y; y < got.Max.Y && !on; y++ {
			on = p.at(x, y) == (theme.Colour{R: 255})
		}
		if on && !inside {
			cells++
		}
		inside = on
	}
	if cells != 10 || len(w.list) != 0 {
		t.Errorf("%d emoji cells, warnings %v", cells, w.list)
	}
}

// T19: a plain SVG draws on the background, its translucent fill blended over it; small type warns once.
func TestRenderSVG(t *testing.T) {
	root := fixture(t)
	dir := filepath.Join(root, "pieces")
	th := theme.Default()
	env, w := renderEnv(t, th)
	out, err := (Renderer{}).Render(context.Background(), vscene(dir, "diagrams/translucent.svg"), env)
	if err != nil {
		t.Fatal(err)
	}
	p := still(t, out.Path)
	blend := func(c, g uint8) int { return int(0.31*float64(c) + 0.69*float64(g) + 0.5) }
	got := p.at(960, 540)
	plum, g := theme.Colour{R: 0x66, G: 0x3d, B: 0x80}, th.Background
	for _, d := range []int{int(got.R) - blend(plum.R, g.R), int(got.G) - blend(plum.G, g.G), int(got.B) - blend(plum.B, g.B)} {
		if d < -2 || d > 2 {
			t.Errorf("the fill is %s", got.Hex())
		}
	}
	for _, at := range []image.Point{{0, 0}, {120, 70}, {960, 1079}} {
		if p.at(at.X, at.Y) != g {
			t.Errorf("%v is %s", at, p.at(at.X, at.Y).Hex())
		}
	}
	if len(w.list) != 0 {
		t.Error(w.list)
	}
	env, w = renderEnv(t, th)
	if _, err := (Renderer{}).Render(context.Background(), vscene(dir, "diagrams/small.svg"), env); err != nil {
		t.Fatal(err)
	}
	if len(w.list) != 1 || !w.has("source: the diagram's smallest type lands at") {
		t.Errorf("warnings %v", w.list)
	}
}

// T22: a cancelled context stops dot and ffmpeg and returns the context's error.
func TestCancel(t *testing.T) {
	needDot(t)
	needSVG(t)
	dir := t.TempDir()
	write(t, dir, "a.dot", `digraph { a }`)
	write(t, dir, "a.svg", `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 4 4"/>`)
	// Each tool in turn hangs, so that only the context ends the render.
	for name, source := range map[string]string{"dot": "a.dot", "ffmpeg": "a.svg"} {
		t.Run(name, func(t *testing.T) {
			env, _ := renderEnv(t, theme.Default())
			mark := filepath.Join(t.TempDir(), "ran")
			hang := ": >'" + mark + "'; exec /bin/sleep 60"
			if name == "dot" {
				fake(t, map[string]string{"dot": hang})
			} else {
				fake(t, map[string]string{"ffmpeg": `[ "$1" = -version ] && echo fake && exit 0; ` + hang, "ffprobe": "exit 0"})
				var err error
				if env.FFmpeg, err = media.Probe(context.Background()); err != nil {
					t.Fatal(err)
				}
			}
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			go func() {
				for start := time.Now(); time.Since(start) < 20*time.Second; time.Sleep(10 * time.Millisecond) {
					if _, err := os.Stat(mark); err == nil {
						break
					}
				}
				cancel()
			}()
			start := time.Now()
			_, err := (Renderer{}).Render(ctx, vscene(dir, source), env)
			if !errors.Is(err, context.Canceled) {
				t.Errorf("error %v", err)
			}
			if _, err := os.Stat(mark); err != nil {
				t.Error("the tool never ran")
			}
			if d := time.Since(start); d > 30*time.Second {
				t.Errorf("the render took %v", d)
			}
		})
	}
}

// T23: two graphs in one file fail; dot's warning reaches env.Warn and the still draws.
func TestDotProblems(t *testing.T) {
	needDot(t)
	dir := t.TempDir()
	write(t, dir, "two.dot", "digraph { a }\ndigraph { b }\n")
	write(t, dir, "warn.dot", "digraph { a [shape=nosuch] }")
	env, w := renderEnv(t, theme.Default())
	_, err := (Renderer{}).Render(context.Background(), vscene(dir, "two.dot"), env)
	if err == nil || err.Error() != "two.dot: the DOT source holds more than one graph; a file holds one" {
		t.Errorf("error %v", err)
	}
	out, err := (Renderer{}).Render(context.Background(), vscene(dir, "warn.dot"), env)
	if err != nil {
		t.Fatal(err)
	}
	still(t, out.Path)
	if !w.has("source: dot: Warning: using box for unknown shape nosuch") {
		t.Errorf("warnings %v", w.list)
	}
}

// D16: each failure names its cause.
func TestRenderErrors(t *testing.T) {
	root := fixture(t)
	dir := filepath.Join(root, "pieces")
	write(t, dir, "none.dot", "digraph")
	write(t, dir, "bad.dot", "digraph { a -> }")
	write(t, dir, "em.svg", `<svg width="10em" height="10em"/>`)
	write(t, dir, "path.dot", `digraph { graph [imagepath="../brand/emoji"]; a [image="good.svg"] }`)
	write(t, filepath.Dir(root), filepath.Base(root)+"-outside.dot", "digraph{}")
	env, _ := renderEnv(t, theme.Default())
	cases := []struct{ source, want string }{
		{"", "the vector scene states no source"},
		{"a.gv", "`source` must be a relative path ending .dot or .svg"},
		{"missing.dot", "no file missing.dot"},
		{"diagrams/../diagrams/x.svg", "no file diagrams/../diagrams/x.svg"},
		{"../../a.dot", "no file ../../a.dot"},
		{filepath.Join(dir, "none.dot"), "lies outside the workspace"},
		{"../../" + filepath.Base(root) + "-outside.dot", "-outside.dot lies outside the workspace"},
		{"none.dot", "none.dot: the DOT source holds no graph body"},
		{"em.svg", "em.svg: the root's width"},
	}
	if _, err := exec.LookPath("dot"); err == nil {
		cases = append(cases, []struct{ source, want string }{
			{"bad.dot", "bad.dot: dot: exit status 1: Error"},
			{"path.dot", "path.dot: the image good.svg lies where tudeo cannot key it"},
		}...)
	} else {
		t.Log("dot is not on PATH: the cases that run it are left out")
	}
	for _, c := range cases {
		_, err := (Renderer{}).Render(context.Background(), vscene(dir, c.source), env)
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%q: %v, want %q", c.source, err, c.want)
		}
	}
}
