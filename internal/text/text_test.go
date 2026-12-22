package text

import (
	"context"
	"errors"
	"fmt"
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
	"github.com/nbyoung/tudeo/internal/theme"
)

type env struct {
	scene.Env
	warnings []string
}

func newEnv(t *testing.T, th *theme.Theme, withFFmpeg bool) *env {
	t.Helper()
	e := &env{}
	e.Work = t.TempDir()
	e.Theme = th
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

func rgbaOf(t *testing.T, path string) *image.RGBA {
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
	if img.Bounds() != image.Rect(0, 0, 1920, 1080) {
		t.Fatalf("bounds %v", img.Bounds())
	}
	out := image.NewRGBA(img.Bounds())
	for y := 0; y < 1080; y++ {
		for x := 0; x < 1920; x++ {
			out.Set(x, y, img.At(x, y))
		}
	}
	return out
}

func render(t *testing.T, e *env, s scene.Scene) *image.RGBA {
	t.Helper()
	out, err := Renderer{}.Render(context.Background(), s, e.Env)
	if err != nil {
		t.Fatal(err)
	}
	return rgbaOf(t, out.Path)
}

func vis(kv ...any) map[string]any {
	m := map[string]any{}
	for i := 0; i < len(kv); i += 2 {
		m[kv[i].(string)] = kv[i+1]
	}
	return m
}

func pts(n int, f func(i int) string) []any {
	var out []any
	for i := 0; i < n; i++ {
		out = append(out, f(i))
	}
	return out
}

// themeOf returns a fixture theme: a light ground with distinct slots, a given margin.
func themeOf(margin float64) *theme.Theme {
	th := theme.Default()
	th.Background = theme.Colour{R: 0xF4, G: 0xF1, B: 0xEA}
	th.Heading = theme.Colour{R: 0x0B, G: 0x3C, B: 0x5D}
	th.Emphasis = theme.Colour{R: 0xE8, G: 0x74, B: 0x3B}
	th.Text = theme.Colour{R: 0x10, G: 0x11, B: 0x14}
	th.Margin = margin
	return th
}

func withLockup(th *theme.Theme, file string) *theme.Theme {
	th.Logo, th.Lockup = "lockup", filepath.Join("testdata", file)
	if abs, err := filepath.Abs(th.Lockup); err == nil {
		th.Lockup = abs
	}
	return th
}

// outside reports the first pixel outside box that differs from the ground.
func outside(img *image.RGBA, box image.Rectangle, bg color.RGBA) (image.Point, bool) {
	for y := 0; y < 1080; y++ {
		for x := 0; x < 1920; x++ {
			if p := image.Pt(x, y); !p.In(box) && img.RGBAAt(x, y) != bg {
				return p, true
			}
		}
	}
	return image.Point{}, false
}

// inkBox returns the bounding box of the pixels inside box that differ from the ground.
func inkBox(img *image.RGBA, bg color.RGBA) image.Rectangle {
	var r image.Rectangle
	for y := 0; y < 1080; y++ {
		for x := 0; x < 1920; x++ {
			if img.RGBAAt(x, y) != bg {
				r = r.Union(image.Rect(x, y, x+1, y+1))
			}
		}
	}
	return r
}

// T1: Check reports the fields the form does not know, sorted.
func TestCheck(t *testing.T) {
	s := scene.Scene{Form: "text", Visual: vis("heading", "H", "subheading", "S", "points", []any{"a"}, "zz-probe", 1, "layout", "list", "kicker", "k", "cite", "c")}
	if got, want := (Renderer{}).Check(s), []string{"cite", "kicker", "layout", "zz-probe"}; !reflect.DeepEqual(got, want) {
		t.Errorf("Check %v, want %v", got, want)
	}
	if got := (Renderer{}).Check(scene.Scene{Visual: vis("heading", "H", "subheading", "S", "points", []any{})}); len(got) != 0 {
		t.Errorf("known fields: %v", got)
	}
}

// T2: registration, name and interfaces.
func TestRegistration(t *testing.T) {
	if r, f := scene.Lookup("text", scene.Rendered, nil); r.Name() != "text/2" || f != scene.Rendered {
		t.Errorf("rendered: %s %v", r.Name(), f)
	}
	if r, f := scene.Lookup("text", scene.Final, nil); r.Name() != "text/2" || f != scene.Rendered { // Rendered serves Final
		t.Errorf("final: %s %v", r.Name(), f)
	}
	if r, f := scene.Lookup("text", scene.Sketch, nil); r.Name() != "proxy/1" || f != scene.Proxy {
		t.Errorf("sketch: %s %v", r.Name(), f)
	}
	var r scene.Renderer = Renderer{}
	if _, ok := r.(scene.Prober); ok {
		t.Error("the text renderer implements Prober")
	}
	if _, ok := r.(scene.Timer); ok {
		t.Error("the text renderer implements Timer")
	}
}

// T3: Read.
func TestRead(t *testing.T) {
	var warns []string
	warn := func(p, m string) { warns = append(warns, p+": "+m) }
	c := Read(vis("heading", 42, "subheading", true, "points", nil), warn)
	if !reflect.DeepEqual(c.Heading, []string{"42"}) || !reflect.DeepEqual(c.Subheading, []string{"true"}) || c.List() || len(warns) != 0 {
		t.Errorf("number and Boolean: %+v %v", c, warns)
	}
	c = Read(vis("heading", map[string]any{"a": 1}, "points", []any{"one", map[string]any{"x": 1}, "  ", 2.5, []any{"n"}, nil, "two"}), warn)
	if c.Heading != nil || !reflect.DeepEqual(c.Points, [][]string{{"one"}, {"2.5"}, {"two"}}) || len(warns) != 0 {
		t.Errorf("invalid items: %+v %v", c, warns)
	}
	if c = Read(vis("heading", " \n\t ", "subheading", "\n"), warn); !c.Empty() {
		t.Errorf("white space alone: %+v", c)
	}
	for name, v := range map[string]map[string]any{
		"empty list":   vis("heading", "H", "points", []any{}),
		"invalid list": vis("heading", "H", "points", []any{1.0 + 0, map[string]any{}}[1:]),
		"not a list":   vis("heading", "H", "points", "a, b"),
	} {
		if c := Read(v, warn); c.List() {
			t.Errorf("%s gives a list: %+v", name, c)
		}
	}
	warns = nil
	c = Read(vis("heading", "H", "subheading", "S", "points", []any{"a"}), warn)
	if c.Subheading != nil || !c.List() || len(warns) != 1 || !strings.HasPrefix(warns[0], "subheading: a list draws no subheading") {
		t.Errorf("list with subheading: %+v %v", c, warns)
	}
	warns = nil
	if c = Read(vis("points", []any{"a"}), warn); len(warns) != 0 || c.Heading != nil || !c.List() {
		t.Errorf("no heading: %+v %v", c, warns)
	}
	if c = Read(nil, warn); !c.Empty() {
		t.Errorf("nil visual: %+v", c)
	}
}

// T4: lines.
func TestLines(t *testing.T) {
	for _, c := range []struct {
		in   string
		want []string
	}{
		{"One\nTwo words\n", []string{"One", "Two words"}},             // a literal block scalar
		{"A folded line of text\n", []string{"A folded line of text"}}, // a folded scalar
		{"  many   inner \t spaces  ", []string{"many inner spaces"}},
		{"a\n\n  \n b", []string{"a", "b"}},
		{"a\r\nb", []string{"a", "b"}},
	} {
		if got := lines(c.in); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%q: %q, want %q", c.in, got, c.want)
		}
	}
}

var box0 = theme.Default().Inset(scene.Stage)

// The first piece's four text scenes.
func firstPiece() map[string]Content {
	return map[string]Content{
		"title":       Read(vis("heading", "A plan that lives in Git", "subheading", "Tableaux, part 1"), nil),
		"one-history": Read(vis("heading", "One repository", "points", []any{"One history", "One set of branches", "One set of identities"}), nil),
		"agents":      Read(vis("heading", "Agents join as contributors", "points", []any{"Each agent has an identity", "Each gate names its model", "Reviewers read the diff"}), nil),
		"close":       Read(vis("heading", "Start with one task", "subheading", "github.com/nbyoung/tableaux"), nil),
	}
}

// T5: Lay over the first piece's scenes under the default margin.
func TestLayGolden(t *testing.T) {
	cs := firstPiece()
	title := Lay(cs["title"], box0, 0)
	// A card: one-line heading at 112 px, the block centred on its extent.
	if len(title.Lines) != 2 {
		t.Fatalf("title: %+v", title.Lines)
	}
	h, s := title.Lines[0], title.Lines[1]
	if h.Face != fonts.Bold || h.Size != 112 || h.Slot != "heading" || s.Face != fonts.Sans || s.Size != 56 || s.Slot != "emphasis" {
		t.Errorf("title faces: %+v %+v", h, s)
	}
	if s.Base-h.Base != 106 { // 1.9 × 56, rounded
		t.Errorf("subheading drop %d", s.Base-h.Base)
	}
	extent := 112 + 106
	if want := 65 + (950-extent)/2 + 112; h.Base != want {
		t.Errorf("heading baseline %d, want %d", h.Base, want)
	}
	if !title.Lockup.Empty() || title.Cut {
		t.Errorf("title: %+v", title)
	}
	// With a square lockup: its box is 150 px at the top, the heading 70 px below it.
	lk := Lay(cs["title"], box0, 1)
	extent += 220
	top := 65 + (950-extent)/2
	if lk.Lockup != image.Rect(115, top, 115+150, top+150) || lk.Lines[0].Base != top+150+70+112 {
		t.Errorf("lockup %v heading %d, top %d", lk.Lockup, lk.Lines[0].Base, top)
	}
	// A list.
	l := Lay(cs["one-history"], box0, 5) // the mark is ignored
	if !l.Lockup.Empty() || len(l.Bullets) != 3 || l.Shown != 3 || l.Cut {
		t.Fatalf("list: %+v", l)
	}
	if len(l.Lines) != 4 {
		t.Fatalf("list lines %+v", l.Lines)
	}
	head, p1, p2, p3 := l.Lines[0], l.Lines[1], l.Lines[2], l.Lines[3]
	if head.Size != 84 || head.Face != fonts.Bold || p1.Size != 60 || p1.Face != fonts.Sans || p1.Slot != "text" || p1.X != 115+90 {
		t.Errorf("list type: %+v %+v", head, p1)
	}
	if p1.Base-head.Base != 76+114 || p2.Base-p1.Base != 114 || p3.Base-p2.Base != 114 { // 0.9 × 84 + 1.9 × 60; 1.9 × 60
		t.Errorf("list baselines %d %d %d %d", head.Base, p1.Base, p2.Base, p3.Base)
	}
	b := l.Bullets[0]
	if b.Dx() != 25 || b.Dy() != 25 || b.Min.X != 119 || (b.Min.Y+b.Max.Y)/2 != p1.Base-22 && (b.Min.Y+b.Max.Y+1)/2 != p1.Base-22 {
		t.Errorf("bullet %v for baseline %d", b, p1.Base)
	}
	// Golden values: every line, bullet and lockup box of the four scenes. A heading's pen lies left of the margin
	// by its first glyph's side bearing; a negative bearing moves another line's pen right.
	bold := func(size, x, base int, text string) Line { return Line{fonts.Bold, size, x, base, text, "heading"} }
	sub := func(x, base int, text string) Line { return Line{fonts.Sans, 56, x, base, text, "emphasis"} }
	point := func(base int, text string) Line { return Line{fonts.Sans, 60, 205, base, text, "text"} }
	bullets := []image.Rectangle{image.Rect(119, 529, 144, 554), image.Rect(119, 643, 144, 668), image.Rect(119, 757, 144, 782)}
	card := func(lockup image.Rectangle, x int, head string, sx int, under string, base int) Layout {
		return Layout{Lines: []Line{bold(112, x, base, head), sub(sx, base+106, under)}, Lockup: lockup}
	}
	list := func(x int, head string, points ...string) Layout {
		l := Layout{Lines: []Line{bold(84, x, 373, head)}, Bullets: bullets, Shown: len(points)}
		for i, p := range points {
			l.Lines = append(l.Lines, point(563+114*i, p))
		}
		return l
	}
	mk := image.Rect(115, 321, 265, 471) // the square lockup's box on a card of two lines
	for _, g := range []struct {
		scene string
		mark  float64
		want  Layout
	}{
		{"title", 0, card(image.Rectangle{}, 115, "A plan that lives in Git", 116, "Tableaux, part 1", 543)},
		{"title", 1, card(mk, 115, "A plan that lives in Git", 116, "Tableaux, part 1", 653)},
		{"one-history", 0, list(111, "One repository", "One history", "One set of branches", "One set of identities")},
		{"agents", 0, list(115, "Agents join as contributors", "Each agent has an identity", "Each gate names its model", "Reviewers read the diff")},
		{"close", 0, card(image.Rectangle{}, 107, "Start with one task", 115, "github.com/nbyoung/tableaux", 543)},
		{"close", 1, card(mk, 107, "Start with one task", 115, "github.com/nbyoung/tableaux", 653)},
	} {
		if got := Lay(cs[g.scene], box0, g.mark); !reflect.DeepEqual(got, g.want) {
			t.Errorf("%s, mark %v:\n got %+v\nwant %+v", g.scene, g.mark, got, g.want)
		}
	}
}

// T6: width.
func TestWidth(t *testing.T) {
	sixty := strings.Repeat("abcdefghi ", 6)
	c := Content{Heading: lines(sixty)}
	for _, m := range []float64{0, 0.06, 0.2} {
		th := theme.Default()
		th.Margin = m
		box := th.Inset(scene.Stage)
		w := box.Dx() - rightSlack
		l := Lay(c, box, 0)
		if len(l.Lines) < 2 || l.Lines[0].Size != 80 {
			t.Errorf("margin %v: %d lines at %d px", m, len(l.Lines), l.Lines[0].Size)
		}
		for _, ln := range l.Lines {
			if fonts.Width(ln.Face, ln.Size, ln.Text) > w {
				t.Errorf("margin %v: %q is %d wide, over %d", m, ln.Text, fonts.Width(ln.Face, ln.Size, ln.Text), w)
			}
		}
		// The subheading fits the box's width, and each point the width right of its bullet.
		for _, content := range []Content{
			{Heading: []string{"H"}, Subheading: lines(sixty + sixty)},
			{Heading: []string{"H"}, Points: [][]string{lines(sixty + sixty), {strings.Repeat("W", 100)}}},
		} {
			for _, ln := range Lay(content, box, 0).Lines {
				limit := w
				if ln.Slot == "text" {
					limit -= bulletIndent
				}
				if got := fonts.Width(ln.Face, ln.Size, ln.Text); got > limit {
					t.Errorf("margin %v: %q is %d wide, over %d", m, ln.Text, got, limit)
				}
			}
		}
		word := Lay(Content{Heading: []string{strings.Repeat("W", 100)}}, box, 0)
		if len(word.Lines) < 2 {
			t.Errorf("margin %v: a long word does not break", m)
		}
		for _, ln := range word.Lines {
			if fonts.Width(ln.Face, ln.Size, ln.Text) > w {
				t.Errorf("margin %v: %q overflows", m, ln.Text)
			}
		}
	}
	// A heading a little too wide shrinks in 2 px steps, and does not wrap.
	wide := "A plan"
	for fonts.Width(fonts.Bold, 112, wide) <= box0.Dx()-rightSlack {
		wide += " that"
	}
	if fonts.Width(fonts.Bold, 80, wide) > box0.Dx()-rightSlack {
		t.Fatalf("the fixture heading %q does not fit at 80 px", wide)
	}
	l := Lay(Content{Heading: []string{wide}}, box0, 0)
	if len(l.Lines) != 1 || l.Lines[0].Size >= 112 || l.Lines[0].Size < 80 || l.Lines[0].Size%2 != 0 {
		t.Errorf("shrunk heading: %+v", l.Lines)
	}
	// The points share one size.
	l = Lay(Content{Heading: []string{"H"}, Points: [][]string{{"short"}, {"a point that is a good deal longer than the others in its list"}}}, box0, 0)
	if l.Lines[1].Size != l.Lines[2].Size {
		t.Errorf("point sizes %d %d", l.Lines[1].Size, l.Lines[2].Size)
	}
}

// T7: height.
func TestHeight(t *testing.T) {
	long := "a point that is long enough to take two lines in the margin box at its larger sizes, and a bit more"
	c := Content{Heading: []string{"Twelve"}}
	for i := 0; i < 12; i++ {
		c.Points = append(c.Points, lines(fmt.Sprintf("%s %d", long, i)))
	}
	l := Lay(c, box0, 0)
	size := l.Lines[1].Size
	if l.Cut || size < 24 || size > 60 || l.Shown != 12 {
		t.Errorf("twelve points: size %d cut %v shown %d", size, l.Cut, l.Shown)
	}
	last := l.Lines[len(l.Lines)-1]
	if last.Base+fonts.Open(last.Face, last.Size).Metrics().Descent.Ceil() > box0.Max.Y {
		t.Errorf("the list leaves the box: %+v", last)
	}
	// Thirty points are cut short.
	c = Content{Heading: []string{"Thirty"}}
	for i := 0; i < 30; i++ {
		c.Points = append(c.Points, []string{fmt.Sprintf("point number %d", i)})
	}
	l = Lay(c, box0, 0)
	if !l.Cut || l.Shown >= 30 || l.Shown < 1 || l.Lines[1].Size != 24 {
		t.Errorf("thirty points: cut %v shown %d size %d", l.Cut, l.Shown, l.Lines[1].Size)
	}
	if got := l.Lines[len(l.Lines)-1].Text; !strings.HasSuffix(got, "…") {
		t.Errorf("last line %q", got)
	}
	if len(l.Bullets) != l.Shown {
		t.Errorf("%d bullets for %d points", len(l.Bullets), l.Shown)
	}
	e := newEnv(t, theme.Default(), false)
	render(t, e, scene.Scene{Form: "text", Visual: vis("heading", "Thirty", "points", pts(30, func(i int) string { return fmt.Sprintf("point number %d", i) }))})
	want := fmt.Sprintf("points: the points do not fit inside the margin at 24 px; %d of 30 points show, the last cut short", l.Shown)
	if len(e.warnings) != 1 || e.warnings[0] != want {
		t.Errorf("warnings %q, want %q", e.warnings, want)
	}
	// A card of 400 words is cut short and warns once.
	e = newEnv(t, theme.Default(), false)
	words := strings.Repeat("word ", 400)
	img := render(t, e, scene.Scene{Form: "text", Visual: vis("heading", words, "subheading", "sub")})
	if len(e.warnings) != 1 || !strings.Contains(e.warnings[0], "the card's text does not fit inside the margin; it is cut short") {
		t.Errorf("card warnings %q", e.warnings)
	}
	if p, bad := outside(img, box0, theme.Default().Background.RGBA()); bad {
		t.Errorf("ink outside the margin at %v", p)
	}
	lc := Lay(Content{Heading: lines(words)}, box0, 0)
	if !lc.Cut || !strings.HasSuffix(lc.Lines[len(lc.Lines)-1].Text, "…") {
		t.Errorf("card cut %v, last %q", lc.Cut, lc.Lines[len(lc.Lines)-1].Text)
	}
}

// T8: the margin holds for every pixel, at 0%, 6% and 20%.
func TestMargin(t *testing.T) {
	long := strings.Repeat("an extremely long heading that cannot fit one line ffffjjjj ", 8)
	ptsMany := pts(14, func(i int) string {
		return "a point that is long enough to need more room than the frame gives it across one line ffff " + strings.Repeat("x", i*8)
	})
	forms := map[string]map[string]any{
		"long card":  vis("heading", long, "subheading", long),
		"long list":  vis("heading", long, "points", ptsMany),
		"short card": vis("heading", "Of the offal fjf", "subheading", "ffff jjjj"),
		"many":       vis("heading", "Many", "points", pts(40, func(i int) string { return fmt.Sprint("point ", i) })),
	}
	for _, m := range []float64{0, 0.06, 0.2} {
		th := themeOf(m)
		box := th.Inset(scene.Stage)
		bg := th.Background.RGBA()
		for name, v := range forms {
			e := newEnv(t, th, false)
			img := render(t, e, scene.Scene{Form: "text", Visual: v})
			if p, bad := outside(img, box, bg); bad {
				t.Errorf("margin %v, %s: ink outside the box %v at %v", m, name, box, p)
			}
		}
		e := newEnv(t, withLockup(themeOf(m), "lockup-square.svg"), true)
		img := render(t, e, scene.Scene{Form: "text", Bookend: true, Visual: vis("heading", "Title", "subheading", "Sub")})
		if p, bad := outside(img, box, bg); bad {
			t.Errorf("margin %v, bookend card: ink outside the box at %v", m, p)
		}
		if len(e.warnings) != 0 {
			t.Errorf("warnings %v", e.warnings)
		}
	}
}

// T9: the slots.
func TestSlots(t *testing.T) {
	for name, th := range map[string]*theme.Theme{"default": theme.Default(), "fixture": themeOf(0.06)} {
		bg, hd, em, tx := th.Background.RGBA(), th.Heading.RGBA(), th.Emphasis.RGBA(), th.Text.RGBA()
		e := newEnv(t, th, false)
		card := render(t, e, scene.Scene{Form: "text", Visual: vis("heading", "HHHH", "subheading", "IIII")})
		list := render(t, e, scene.Scene{Form: "text", Visual: vis("heading", "HHHH", "points", []any{"IIII"})})
		count := func(img *image.RGBA, c color.RGBA) (n int) {
			for y := 0; y < 1080; y++ {
				for x := 0; x < 1920; x++ {
					if img.RGBAAt(x, y) == c {
						n++
					}
				}
			}
			return n
		}
		if img := card; img.RGBAAt(0, 0) != bg || img.RGBAAt(1919, 1079) != bg || count(img, hd) < 1000 || count(img, em) < 500 || hd != tx && count(img, tx) != 0 {
			t.Errorf("%s card: heading %d emphasis %d text %d", name, count(img, hd), count(img, em), count(img, tx))
		}
		if img := list; img.RGBAAt(0, 0) != bg || count(img, hd) < 1000 || count(img, em) < 500 || count(img, tx) < 200 {
			t.Errorf("%s list: heading %d bullets %d text %d", name, count(img, hd), count(img, em), count(img, tx))
		}
		// no colour outside the four slots and their blends: each pixel's channels lie between two slot colours
		for _, img := range []*image.RGBA{card, list} {
			bad := 0
			for y := 0; y < 1080 && bad == 0; y++ {
				for x := 0; x < 1920; x++ {
					p := img.RGBAAt(x, y)
					if p.A != 255 || !blend(p, bg, hd) && !blend(p, bg, em) && !blend(p, bg, tx) {
						bad++
						t.Errorf("%s: stray pixel %v at (%d,%d)", name, p, x, y)
						break
					}
				}
			}
		}
	}
}

// blend reports whether p lies on the line from a to b, within two levels a channel.
func blend(p, a, b color.RGBA) bool {
	pc, ac, bc := [3]int{int(p.R), int(p.G), int(p.B)}, [3]int{int(a.R), int(a.G), int(a.B)}, [3]int{int(b.R), int(b.G), int(b.B)}
	k := 0
	for i := range pc {
		if abs(bc[i]-ac[i]) > abs(bc[k]-ac[k]) {
			k = i
		}
	}
	f := 0.0
	if bc[k] != ac[k] {
		f = float64(pc[k]-ac[k]) / float64(bc[k]-ac[k])
	}
	for i := range pc {
		if abs(pc[i]-(ac[i]+int(f*float64(bc[i]-ac[i])+0.5*sign(f*float64(bc[i]-ac[i]))))) > 2 {
			return false
		}
	}
	return f > -0.02 && f < 1.02
}

func sign(v float64) float64 {
	if v < 0 {
		return -1
	}
	return 1
}

func abs(a int) int {
	if a < 0 {
		return -a
	}
	return a
}

// T10: the bold face.
func TestBold(t *testing.T) {
	l := Lay(Content{Heading: []string{"One repository"}}, box0, 0)
	h := l.Lines[0]
	if h.Face != fonts.Bold {
		t.Fatal("the heading is not bold")
	}
	if fonts.Width(fonts.Bold, h.Size, h.Text) == fonts.Width(fonts.Sans, h.Size, h.Text) {
		t.Error("the bold face measures as the regular")
	}
	e := newEnv(t, theme.Default(), false)
	for _, head := range []string{"One repository", "Agents join", "Fjord", "ÄÖ"} {
		img := render(t, e, scene.Scene{Form: "text", Visual: vis("heading", head)})
		ink := inkBox(img, theme.Default().Background.RGBA())
		if ink.Min.X < box0.Min.X || ink.Min.X > box0.Min.X+1 {
			t.Errorf("%q: leftmost ink at %d, want %d", head, ink.Min.X, box0.Min.X)
		}
	}
}

// T11: missing glyphs.
func TestMissingGlyphs(t *testing.T) {
	e := newEnv(t, theme.Default(), false)
	render(t, e, scene.Scene{Form: "text", Visual: vis("heading", "Pin 📌 here", "subheading", "Café Ελληνικά Кириллица", "points", nil)})
	if len(e.warnings) != 1 || e.warnings[0] != "heading: heading holds characters that DejaVu lacks (U+1F4CC); each draws as a box" {
		t.Errorf("warnings %q", e.warnings)
	}
	e = newEnv(t, theme.Default(), false)
	render(t, e, scene.Scene{Form: "text", Visual: vis("heading", "H", "points", []any{"📌📍📎📏 four"})})
	if len(e.warnings) != 1 || !strings.Contains(e.warnings[0], "points: points holds characters") || strings.Contains(e.warnings[0], "U+1F4CF") {
		t.Errorf("up to three runes: %q", e.warnings)
	}
}

// T12: the key.
func TestKey(t *testing.T) {
	card := vis("heading", "Title")
	list := vis("heading", "L", "points", []any{"a"})
	key := func(s scene.Scene) string {
		k, err := Renderer{}.Key(context.Background(), s, scene.Env{})
		if err != nil {
			t.Fatal(err)
		}
		return k
	}
	if k := key(scene.Scene{Form: "text", Visual: card, Bookend: true}); k != "bookend" {
		t.Errorf("bookend card %q", k)
	}
	for name, s := range map[string]scene.Scene{
		"middle card": {Form: "text", Visual: card},
		"list":        {Form: "text", Visual: list, Bookend: true},
		"no visual":   {Form: "text"},
	} {
		if k := key(s); k != "" {
			t.Errorf("%s %q", name, k)
		}
	}
	proxied, f := scene.Lookup("text", scene.Proxy, nil)
	if k, err := proxied.Key(context.Background(), scene.Scene{Form: "text", Visual: card, Bookend: true}, scene.Env{}); f != scene.Proxy || k != "" || err != nil {
		t.Errorf("card at proxy %q %v", k, err)
	}
	e := newEnv(t, theme.Default(), false)
	if _, err := (Renderer{}).Key(context.Background(), scene.Scene{Visual: vis("heading", "H", "subheading", "S", "points", []any{"a"}), Bookend: true}, e.Env); err != nil || len(e.warnings) != 0 {
		t.Errorf("Key warned: %v %v", err, e.warnings)
	}
}

// Lockup cards: T13.
func TestLockupBox(t *testing.T) {
	bg := themeOf(0.06).Background.RGBA()
	for _, c := range []struct {
		file string
		w, h int
	}{{"lockup-square.svg", 150, 150}, {"lockup-bar.svg", 600, 150}, {"lockup-column.svg", 75, 150}, {"lockup-mm.svg", 150, 150}, {"lockup-wide.svg", 1690 /* the box's width */, 1690 / 40}} {
		e := newEnv(t, withLockup(themeOf(0.06), c.file), true)
		s := scene.Scene{Form: "text", Bookend: true, Visual: vis("heading", "Title", "subheading", "Sub")}
		img := render(t, e, s)
		if len(e.warnings) != 0 {
			t.Fatalf("%s: warnings %v", c.file, e.warnings)
		}
		// find the red box
		var red image.Rectangle
		for y := 0; y < 1080; y++ {
			for x := 0; x < 1920; x++ {
				if p := img.RGBAAt(x, y); p.R > 240 && p.G < 20 && p.B < 20 {
					red = red.Union(image.Rect(x, y, x+1, y+1))
				}
			}
		}
		if red.Dx() != c.w || red.Dy() < c.h-1 || red.Dy() > c.h+1 || red.Min.X != 115 {
			t.Errorf("%s: lockup drawn at %v, want %d×%d at x 115", c.file, red, c.w, c.h)
		}
		ink := inkBox(img, bg)
		if abs(ink.Min.Y-red.Min.Y) > 1 {
			t.Errorf("%s: block top %d, lockup top %d", c.file, ink.Min.Y, red.Min.Y)
		}
		// the heading's first line sits 70 px below the lockup: its cap ink starts under the gap.
		first := Lay(Read(s.Visual, nil), box0, float64(c.w)/float64(c.h)).Lines[0]
		l := Lay(Read(s.Visual, nil), box0, float64(c.w)/float64(c.h))
		if first.Base-112 != l.Lockup.Max.Y+70 {
			t.Errorf("%s: heading top %d, lockup bottom %d", c.file, first.Base-112, l.Lockup.Max.Y)
		}
	}
}

func redIn(img *image.RGBA, r image.Rectangle) bool {
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			if p := img.RGBAAt(x, y); p.R > 240 && p.G < 20 && p.B < 20 {
				return true
			}
		}
	}
	return false
}

// T14: the bookend rule, as a renderer sees it.
func TestBookendRule(t *testing.T) {
	th := withLockup(themeOf(0.06), "lockup-square.svg")
	card, list := vis("heading", "Title", "subheading", "Sub"), vis("heading", "L", "points", []any{"a", "b"})
	top := image.Rect(100, 0, 600, 600)
	for _, c := range []struct {
		name string
		th   *theme.Theme
		s    scene.Scene
		want bool
	}{
		{"first card", th, scene.Scene{Form: "text", Visual: card, Bookend: true}, true},
		{"last card", th, scene.Scene{Form: "text", Visual: card, Bookend: true}, true},
		{"middle card", th, scene.Scene{Form: "text", Visual: card}, false},
		{"bookend list", th, scene.Scene{Form: "text", Visual: list, Bookend: true}, false},
		{"logo none", themeOf(0.06), scene.Scene{Form: "text", Visual: card, Bookend: true}, false},
		{"default theme", theme.Default(), scene.Scene{Form: "text", Visual: card, Bookend: true}, false},
		{"no theme", nil, scene.Scene{Form: "text", Visual: card, Bookend: true}, false},
	} {
		e := newEnv(t, c.th, true)
		img := render(t, e, c.s)
		if got := redIn(img, top); got != c.want {
			t.Errorf("%s: lockup drawn %v, want %v", c.name, got, c.want)
		}
		if len(e.warnings) != 0 {
			t.Errorf("%s: warnings %v", c.name, e.warnings)
		}
	}
}

// T15: a lockup that fails to load warns once and the card draws without it.
func TestLockupFailures(t *testing.T) {
	dir := t.TempDir()
	write := func(name string, data []byte, mode os.FileMode) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, data, mode); err != nil {
			t.Fatal(err)
		}
		return p
	}
	var pngBytes []byte
	{
		f := filepath.Join(dir, "x.png")
		w, _ := os.Create(f)
		png.Encode(w, image.NewRGBA(image.Rect(0, 0, 4, 4)))
		w.Close()
		pngBytes, _ = os.ReadFile(f)
	}
	abs := func(name string) string { p, _ := filepath.Abs(filepath.Join("testdata", name)); return p }
	unreadable := write("unreadable.svg", []byte("<svg/>"), 0o000)
	cases := map[string]string{
		"missing":     filepath.Join(dir, "none.svg"),
		"png":         write("mark.svg", pngBytes, 0o644),
		"no geometry": abs("lockup-nogeometry.svg"),
		"ffmpeg":      abs("lockup-broken.svg"),
	}
	if f, err := os.Open(unreadable); err != nil {
		cases["unreadable"] = unreadable
	} else {
		f.Close() // running as a user that reads anything
	}
	s := scene.Scene{Form: "text", Bookend: true, Visual: vis("heading", "Title", "subheading", "Sub")}
	plain := render(t, newEnv(t, themeOf(0.06), true), s)
	for name, file := range cases {
		th := themeOf(0.06)
		th.Logo, th.Lockup = "lockup", file
		e := newEnv(t, th, true)
		img := render(t, e, s)
		if len(e.warnings) != 1 || !strings.HasPrefix(e.warnings[0], ": the lockup "+file+" does not load: ") || !strings.HasSuffix(e.warnings[0], "; the card draws without it") {
			t.Errorf("%s: warnings %q", name, e.warnings)
		}
		if !reflect.DeepEqual(img.Pix, plain.Pix) {
			t.Errorf("%s: the frame differs from the same card with no lockup", name)
		}
	}
	// an ffmpeg that is absent
	th := withLockup(themeOf(0.06), "lockup-square.svg")
	e := newEnv(t, th, false)
	img := render(t, e, s)
	if len(e.warnings) != 1 || !reflect.DeepEqual(img.Pix, plain.Pix) {
		t.Errorf("no ffmpeg: %q", e.warnings)
	}
}

// An interrupt keeps only finished cache entries (fcb6 D12): a cancelled render fails rather than drawing the card
// without its lockup, which the cut would cache.
func TestLockupCancelled(t *testing.T) {
	e := newEnv(t, withLockup(themeOf(0.06), "lockup-square.svg"), true)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	out, err := Renderer{}.Render(ctx, scene.Scene{Form: "text", Bookend: true, Visual: vis("heading", "Title")}, e.Env)
	if !errors.Is(err, context.Canceled) || out.Path != "" || len(e.warnings) != 0 {
		t.Errorf("output %q, err %v, warnings %q", out.Path, err, e.warnings)
	}
}

// T19: determinism, and a scene without text.
func TestDeterminism(t *testing.T) {
	cs := []map[string]any{ // the four scenes of T5
		vis("heading", "A plan that lives in Git", "subheading", "Tableaux, part 1"),
		vis("heading", "One repository", "points", []any{"One history", "One set of branches", "One set of identities"}),
		vis("heading", "Agents join as contributors", "points", []any{"Each agent has an identity", "Each gate names its model", "Reviewers read the diff"}),
		vis("heading", "Start with one task", "subheading", "github.com/nbyoung/tableaux"),
	}
	for i, v := range cs {
		var first []byte
		for n := 0; n < 2; n++ {
			e := newEnv(t, themeOf(0.06), false)
			out, err := Renderer{}.Render(context.Background(), scene.Scene{Form: "text", Visual: v}, e.Env)
			if err != nil {
				t.Fatal(err)
			}
			b, _ := os.ReadFile(out.Path)
			if n == 0 {
				first = b
			} else if string(b) != string(first) {
				t.Errorf("scene %d renders differently twice", i)
			}
		}
	}
	e := newEnv(t, theme.Default(), false)
	for _, v := range []map[string]any{nil, vis(), vis("heading", " "), vis("points", []any{})} {
		if _, err := (Renderer{}).Render(context.Background(), scene.Scene{Form: "text", Visual: v}, e.Env); err == nil || err.Error() != "the scene has no heading, subheading or points" {
			t.Errorf("%v: err %v", v, err)
		}
	}
}
