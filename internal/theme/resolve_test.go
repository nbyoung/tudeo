package theme

import (
	"fmt"
	"image"
	"path/filepath"
	"strings"
	"testing"
)

const brandYAML = `brand: b
colours:
  ink: '#101114'
  bone: '#F4F1EA'
  slate: '#2B2F36'
  red: '#FF0000'
  blue: '#0000FF'
  odd: red
typefaces:
  sans: { file: fonts/sans.ttf, licence: fonts/LICENCE }
logo: { lockup: brand/lockup.svg }
`

// workspace writes a brand and a theme into a fresh root and returns the root.
func workspace(t *testing.T, brand, themeYAML string) string {
	t.Helper()
	dir := t.TempDir()
	if brand != "" {
		write(t, dir, "motifs/b.brand.yaml", brand)
	}
	write(t, dir, "motifs/t.theme.yaml", themeYAML)
	return dir
}

func load(t *testing.T, brand, themeYAML string) (*Theme, []string) {
	t.Helper()
	dir := workspace(t, brand, themeYAML)
	th, fs := Load(dir, "t", Ref{"series/s.yaml", 4, 8})
	var out []string
	for _, f := range fs {
		out = append(out, fmt.Sprintf("%s:%d:%d: %s", filepath.Base(f.File), f.Line, f.Col, f.Msg))
	}
	return th, out
}

func want(t *testing.T, got []string, lines ...string) {
	t.Helper()
	if strings.Join(got, "\n") != strings.Join(lines, "\n") {
		t.Errorf("findings:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(lines, "\n"))
	}
}

// T4: Resolve over calm.
func TestT4ResolveCalm(t *testing.T) {
	th, ff := Load(fixture, "calm", Ref{})
	if len(ff) != 0 {
		t.Fatalf("findings: %v", ff)
	}
	for slot, hex := range map[string]string{"background": "#f4f1ea", "text": "#101114", "heading": "#0b3c5d", "emphasis": "#0b3c5d",
		"muted": "#2b2f36", "panel": "#e4dfd0", "rule": "#8a9099", "terminal.background": "#2b2f36", "terminal.text": "#f4f1ea",
		"terminal.prompt": "#e8743b"} {
		if c, _ := th.Slot(slot); c.Hex() != hex {
			t.Errorf("%s is %s, want %s", slot, c.Hex(), hex)
		}
	}
	if th.Name != "calm" || th.Brand != "acme" || th.Floor != 3 || th.Contrast != "low" || th.Margin != 0.06 || !th.Terminal.Stock || th.Logo != "none" {
		t.Errorf("%+v", th)
	}
	// A slot left out takes its default.
	th, fs := load(t, brandYAML, "theme: t\nbrand: b\nbackground: ink\ntext: bone\n")
	if bg, _ := th.Slot("background"); bg.Hex() != "#101114" {
		t.Error("background")
	}
	if h, _ := th.Slot("heading"); h != Default().Heading || th.Panel != Default().Panel || th.Terminal.Background != Default().Terminal.Background {
		t.Error("a slot left out takes another value than its default")
	}
	if len(fs) != 0 {
		t.Errorf("%v", fs)
	}
	if th.Digest == Default().Digest {
		t.Error("the digest ignores the slots")
	}
}

// T5: the floors through the resolver.
func TestT5Contrast(t *testing.T) {
	for _, c := range []struct {
		v     string
		floor float64
	}{{"low", 3}, {"normal", 4.5}, {"high", 7}, {"", 4.5}, {"extreme", 4.5}, {"7", 4.5}} {
		y := "theme: t\nbrand: b\n"
		if c.v != "" {
			y += "contrast: " + c.v + "\n"
		}
		th, _ := load(t, brandYAML, y)
		if th.Floor != c.floor {
			t.Errorf("contrast %q: floor %v, want %v", c.v, th.Floor, c.floor)
		}
	}
	// A pair at exactly 4.5:1 passes: black on a grey whose ratio is 4.5 does not exist in 8 bits, so this checks the
	// rule on a pair a hair below.
	y := "theme: t\nbrand: b\nbackground: ink\ntext: bone\n"
	_, fs := load(t, brandYAML, y)
	want(t, fs)
	// The printed ratio rounds down: 4.49x prints 4.49.
	br := "brand: b\ncolours: { g: '#777777', w: '#ffffff' }\n"
	_, fs = load(t, br, "theme: t\nbrand: b\nbackground: w\ntext: g\npanel: w\n")
	var hit string
	for _, f := range fs {
		if strings.Contains(f, "text g (#777777) on background w") {
			hit = f
		}
	}
	if !strings.Contains(hit, "has contrast 4.47:1, below the normal floor of 4.5:1") {
		t.Errorf("%q", hit)
	}
}

// T6: the findings' positions through the fallbacks, and the golden messages. The fourth fallback, the `theme` key, is
// unreachable through Resolve: with no slot and no valid `contrast` stated, every default pair passes `normal`.
func TestT6Positions(t *testing.T) {
	br := "brand: b\ncolours: { fog: '#8a9099', haze: '#9aa0a8', ink: '#101114', bone: '#f4f1ea' }\n"
	_, fs := load(t, br, "theme: t\nbrand: b\nbackground: haze\ntext: fog\nheading: ink\nemphasis: ink\nmuted: ink\npanel: bone\n")
	want(t, fs,
		"t.theme.yaml:4:7: text: text fog (#8a9099) on background haze (#9aa0a8) has contrast 1.22:1, below the normal floor of 4.5:1; it draws as chosen",
		"t.theme.yaml:4:7: text: text fog (#8a9099) on panel bone (#f4f1ea) has contrast 2.85:1, below the normal floor of 4.5:1; it draws as chosen")
	_, fs = load(t, br, "theme: t\nbrand: b\nbackground: bone\n")
	want(t, fs,
		"t.theme.yaml:3:13: background: text (default #f2f2f2) on background bone (#f4f1ea) has contrast 1.00:1, below the normal floor of 4.5:1; it draws as chosen",
		"t.theme.yaml:3:13: background: heading (default #f2f2f2) on background bone (#f4f1ea) has contrast 1.00:1, below the normal floor of 4.5:1; it draws as chosen",
		"t.theme.yaml:3:13: background: emphasis (default #8ab4f8) on background bone (#f4f1ea) has contrast 1.86:1, below the normal floor of 4.5:1; it draws as chosen",
		"t.theme.yaml:3:13: background: muted (default #8a93a6) on background bone (#f4f1ea) has contrast 2.73:1, below the normal floor of 4.5:1; it draws as chosen")
	_, fs = load(t, br, "theme: t\nbrand: b\nterminal: { background: ink, text: ink, prompt: bone }\n")
	want(t, fs, "t.theme.yaml:3:36: terminal.text: terminal.text ink (#101114) on terminal.background ink (#101114) has contrast 1.00:1, below the normal floor of 4.5:1; it draws as chosen")
	_, fs = load(t, br, "theme: t\nbrand: b\ncontrast: high\n")
	want(t, fs,
		"t.theme.yaml:3:11: contrast: muted (default #8a93a6) on background (default #1e2430) has contrast 5.03:1, below the high floor of 7:1; it draws as chosen",
		"t.theme.yaml:3:11: contrast: muted (default #8a93a6) on panel (default #11151d) has contrast 5.92:1, below the high floor of 7:1; it draws as chosen")
	_, fs2 := Load(fixture, "murky", Ref{})
	if len(fs2) != 8 || fs2[0].Msg != "text: text fog (#8a9099) on background haze (#9aa0a8) has contrast 1.22:1, below the high floor of 7:1; it draws as chosen" ||
		fs2[0].Line != 5 || fs2[0].Col != 7 {
		t.Errorf("murky: %v", fs2)
	}
	for i := 1; i < len(fs2); i++ {
		if a, b := fs2[i-1], fs2[i]; a.Line > b.Line || a.Line == b.Line && a.Col > b.Col {
			t.Errorf("unsorted: %v then %v", a, b)
		}
	}
}

// T7: the palette.
func TestT7Palette(t *testing.T) {
	th, fs := load(t, brandYAML, "theme: t\nbrand: b\n")
	if !th.Terminal.Stock || len(fs) != 0 || th.Terminal.ANSI[1].Hex() != "#cc0000" {
		t.Errorf("absent: %+v %v", th.Terminal, fs)
	}
	th, fs = load(t, brandYAML, "theme: t\nbrand: b\nterminal: { palette: dark }\n")
	if !th.Terminal.Stock || len(fs) != 0 {
		t.Errorf("dark: %v", fs)
	}
	names := func(n int, bad string) string {
		var s []string
		for i := range n {
			s = append(s, []string{"ink", "bone", "red", "blue"}[i%4])
		}
		if bad != "" {
			s[3] = bad
		}
		return "[" + strings.Join(s, ", ") + "]"
	}
	th, fs = load(t, brandYAML, "theme: t\nbrand: b\nterminal: { palette: "+names(16, "")+" }\n")
	if th.Terminal.Stock || th.Terminal.ANSI[2].Hex() != "#ff0000" || th.Terminal.ANSI[3].Hex() != "#0000ff" || len(fs) != 0 {
		t.Errorf("own: %+v %v", th.Terminal, fs)
	}
	th, fs = load(t, brandYAML, "theme: t\nbrand: b\nterminal:\n  palette: "+names(16, "nosuch")+"\n")
	want(t, fs, "t.theme.yaml:4:"+fmt.Sprint(strings.Index("  palette: "+names(16, "nosuch"), "nosuch")+1)+": terminal.palette[3]: no colour nosuch in brand b (motifs/b.brand.yaml); the stock palette stands")
	if !th.Terminal.Stock {
		t.Error("the stock palette does not stand")
	}
	_, fs = load(t, brandYAML, "theme: t\nbrand: b\nterminal:\n  palette: "+names(16, "odd")+"\n")
	if len(fs) != 1 || !strings.Contains(fs[0], "terminal.palette[3]: colour odd of brand b is not a colour; the stock palette stands") {
		t.Errorf("%v", fs)
	}
	th, fs = load(t, brandYAML, "theme: t\nbrand: b\nterminal: { palette: "+names(15, "")+" }\n")
	if !th.Terminal.Stock || len(fs) != 0 {
		t.Errorf("fifteen: %v", fs)
	}
}

// T8: a light ground under the stock palette.
func TestT8LightGround(t *testing.T) {
	th, fs := load(t, brandYAML, "theme: t\nbrand: b\nterminal:\n  background: bone\n  text: ink\n  prompt: ink\n")
	want(t, fs, "t.theme.yaml:4:15: terminal.background: bone (#f4f1ea) is a light ground, and the stock palette suits a dark one; some program output may be illegible")
	if th.Terminal.Background.Hex() != "#f4f1ea" {
		t.Error("the ground does not draw as chosen")
	}
	own := "[" + strings.TrimSuffix(strings.Repeat("ink, ", 16), ", ") + "]"
	_, fs = load(t, brandYAML, "theme: t\nbrand: b\nterminal:\n  background: bone\n  text: ink\n  prompt: ink\n  palette: "+own+"\n")
	want(t, fs)
	_, fs = load(t, brandYAML, "theme: t\nbrand: b\nterminal:\n  background: ink\n  text: bone\n  prompt: bone\n")
	want(t, fs)
}

// T9: the margin.
func TestT9Margin(t *testing.T) {
	stage := image.Rect(0, 0, 1920, 1080)
	for v, m := range map[string]float64{"0%": 0, "6.5%": 0.065, "20%": 0.2, "6%": 0.06} {
		th, fs := load(t, brandYAML, "theme: t\nbrand: b\nframing: { margin: "+v+" }\n")
		if th.Margin != m || len(fs) != 0 {
			t.Errorf("%s: %v %v", v, th.Margin, fs)
		}
	}
	th, _ := load(t, brandYAML, "theme: t\nbrand: b\n")
	if got, want := th.Inset(stage), image.Rect(115, 65, 1805, 1015); got != want {
		t.Errorf("%v", got)
	}
	th, fs := load(t, brandYAML, "theme: t\nbrand: b\nframing:\n  margin: 20.5%\n")
	want(t, fs, `t.theme.yaml:4:11: framing.margin: "20.5%" is not from 0% to 20%; 6% stands`)
	if th.Margin != 0.06 {
		t.Error("6% does not stand")
	}
	for _, v := range []string{"'six'", "6", "'-3%'", "[1]"} {
		th, fs = load(t, brandYAML, "theme: t\nbrand: b\nframing: { margin: "+v+" }\n")
		if th.Margin != 0.06 || len(fs) != 0 {
			t.Errorf("%s: %v %v", v, th.Margin, fs)
		}
	}
}

// T10: the logo.
func TestT10Logo(t *testing.T) {
	th, fs := load(t, brandYAML, "theme: t\nbrand: b\n")
	if th.Logo != "none" || th.Lockup != "" || len(fs) != 0 {
		t.Errorf("%v %v", th.Logo, fs)
	}
	dir := workspace(t, brandYAML, "theme: t\nbrand: b\nframing: { logo: lockup }\n")
	th, ff := Load(dir, "t", Ref{})
	abs, _ := filepath.Abs(dir)
	if th.Logo != "lockup" || th.Lockup != filepath.Join(abs, "brand/lockup.svg") || len(ff) != 0 {
		t.Errorf("a lockup that does not exist: %q %q %v", th.Logo, th.Lockup, ff)
	}
	d1 := th.Digest
	write(t, dir, "brand/lockup.svg", "<svg/>")
	th, _ = Load(dir, "t", Ref{})
	if th.Digest == d1 {
		t.Error("the digest ignores the lockup's bytes")
	}
	noLock := strings.Replace(brandYAML, "logo: { lockup: brand/lockup.svg }\n", "", 1)
	for _, c := range []struct{ brand, msg string }{
		{noLock, "framing.logo: brand b names no lockup; title cards draw without it"},
		{strings.Replace(brandYAML, "brand/lockup.svg", "../out.svg", 1), "framing.logo: the lockup of brand b lies outside the workspace; title cards draw without it"},
		{strings.Replace(brandYAML, "brand/lockup.svg", "/etc/hostname", 1), "framing.logo: the lockup of brand b lies outside the workspace; title cards draw without it"},
	} {
		th, fs = load(t, c.brand, "theme: t\nbrand: b\nframing: { logo: lockup }\n")
		want(t, fs, "t.theme.yaml:3:18: "+c.msg)
		if th.Logo != "none" || th.Lockup != "" {
			t.Errorf("%+v", th)
		}
	}
}

// T11: faces.
func TestT11Faces(t *testing.T) {
	th, fs := load(t, brandYAML, "theme: t\nbrand: b\nfaces:\n  heading: sans\n  body: nosuch\n  mono: sans\n")
	want(t, fs,
		"t.theme.yaml:4:12: faces.heading: brand faces are not drawn yet; DejaVu Sans Bold stands",
		"t.theme.yaml:5:9: faces.body: no typeface nosuch in brand b (motifs/b.brand.yaml); DejaVu stands",
		"t.theme.yaml:6:9: faces.mono: brand faces are not drawn yet; DejaVu Sans Mono stands")
	if th.Faces != (Faces{}) {
		t.Errorf("%+v", th.Faces)
	}
	_, fs = load(t, brandYAML, "theme: t\nbrand: b\nfaces: { body: sans }\n")
	want(t, fs, "t.theme.yaml:3:16: faces.body: brand faces are not drawn yet; DejaVu Sans stands")
}

// T12: the digest through the resolver.
func TestT12DigestFiles(t *testing.T) {
	base := "theme: t\nbrand: b\nbackground: ink\ntext: bone\nheading: bone\n"
	a, _ := load(t, brandYAML, base)
	same := func(label, brand, th string) {
		t.Helper()
		b, _ := load(t, brand, th)
		if b.Digest != a.Digest {
			t.Errorf("%s changes the digest", label)
		}
	}
	same("a comment", brandYAML, "# a comment\n"+base)
	same("the formatting", brandYAML, "theme:    t\nbrand: b\nbackground:   ink\ntext: 'bone'\nheading: bone\n\n")
	same("contrast", brandYAML, base+"contrast: low\n")
	same("an unused brand colour", strings.Replace(brandYAML, "blue: '#0000FF'", "blue: '#0000EE'", 1), base)
	same("the name", brandYAML, strings.Replace(base, "theme: t", "theme: renamed", 1))
	// Two names for one colour.
	twin := strings.Replace(brandYAML, "bone: '#F4F1EA'", "bone: '#F4F1EA'\n  paper: '#F4F1EA'", 1)
	b, _ := load(t, twin, strings.Replace(base, "text: bone", "text: paper", 1))
	if b.Digest != a.Digest {
		t.Error("two themes that resolve alike differ")
	}
	differs := func(label, brand, th string) {
		t.Helper()
		b, _ := load(t, brand, th)
		if b.Digest == a.Digest {
			t.Errorf("%s leaves the digest", label)
		}
	}
	differs("a colour slot", brandYAML, strings.Replace(base, "heading: bone", "heading: red", 1))
	differs("a brand colour", strings.Replace(brandYAML, "'#F4F1EA'", "'#F4F1EB'", 1), base)
	differs("the margin", brandYAML, base+"framing: { margin: 7% }\n")
	differs("the logo", brandYAML, base+"framing: { logo: lockup }\n")
	own := "[" + strings.TrimSuffix(strings.Repeat("ink, ", 16), ", ") + "]"
	differs("a palette", brandYAML, base+"terminal: { palette: "+own+" }\n")
}

// T13: Resolve with no brand, and a brand colour that is not a colour.
func TestT13NoBrand(t *testing.T) {
	th, fs := load(t, "", "theme: t\nbrand: b\nbackground: ink\nframing: { logo: lockup }\n")
	want(t, fs, "t.theme.yaml:2:8: brand: no brand b (motifs/b.brand.yaml); every slot takes its default")
	if th.Digest != Default().Digest {
		t.Error("not the default")
	}
	if th.Background != Default().Background || th.Logo != "none" {
		t.Errorf("%+v", th)
	}
	th, fs = load(t, brandYAML, "theme: t\nbrand: b\ntext: odd\nheading: nosuch\n")
	want(t, fs,
		"t.theme.yaml:3:7: text: colour odd of brand b is not a colour; the slot's default stands",
		"t.theme.yaml:4:10: heading: no colour nosuch in brand b (motifs/b.brand.yaml); the slot's default stands")
	if th.Text != Default().Text {
		t.Error("the default does not stand")
	}
}

// T14: what the schemas report, Resolve passes over.
func TestT14PassOver(t *testing.T) {
	th, fs := load(t, brandYAML, "theme: t\nbrand: b\nmystery: 1\nbackground: {a: b}\ncontrast: extreme\nframing: { logo: corner, margin: wide }\nsaturation: 0.8\nfaces: [a]\nterminal: { palette: 7 }\ntext: Upper\n")
	want(t, fs)
	d := Default()
	if th.Background != d.Background || th.Contrast != "normal" || th.Logo != "none" || th.Margin != d.Margin || th.Text != d.Text || th.Digest != d.Digest {
		t.Errorf("%+v", th)
	}
}

// T15: Load.
func TestT15Load(t *testing.T) {
	ref := Ref{"series/s.yaml", 4, 8}
	th, fs := Load(t.TempDir(), "", ref)
	if th.Digest != Default().Digest || len(fs) != 0 {
		t.Error("an empty name")
	}
	one := func(root, name, msg string, line, col int, file string) {
		t.Helper()
		th, fs := Load(root, name, ref)
		if th == nil || th.Digest != Default().Digest {
			t.Errorf("%s: not the default", name)
		}
		if len(fs) != 1 {
			t.Fatalf("%s: %v", name, fs)
		}
		if f := fs[0]; f.Msg != msg || f.Line != line || f.Col != col || !strings.HasSuffix(f.File, file) {
			t.Errorf("%s: %v\nwant %s:%d:%d: %s", name, f, file, line, col, msg)
		}
	}
	dir := t.TempDir()
	one(dir, "../x", "theme: ../x is not a name; every scene takes the default theme", 4, 8, "series/s.yaml")
	one(dir, "Bad", "theme: Bad is not a name; every scene takes the default theme", 4, 8, "series/s.yaml")
	one(dir, "absent", "theme: no theme absent (motifs/absent.theme.yaml); every scene takes the default theme", 4, 8, "series/s.yaml")
	write(t, dir, "motifs/dup.theme.yaml", "theme: a\ntheme: b\n")
	one(dir, "dup", `the key "theme" repeats the key at line 1, column 1; every scene takes the default theme`, 2, 1, "motifs/dup.theme.yaml")
	write(t, dir, "motifs/empty.theme.yaml", "")
	one(dir, "empty", "the file is empty, not a mapping; every scene takes the default theme", 1, 1, "motifs/empty.theme.yaml")
	write(t, dir, "motifs/dir.theme.yaml/x", "")
	if th, fs := Load(dir, "dir", ref); th == nil || len(fs) != 1 || fs[0].Line != 1 || !strings.HasSuffix(fs[0].Msg, "; every scene takes the default theme") {
		t.Errorf("unreadable: %v", fs)
	}
	write(t, dir, "motifs/nb.theme.yaml", "theme: nb\nbrand: gone\nbackground: ink\n")
	th, fs = Load(dir, "nb", ref)
	if len(fs) != 1 || fs[0].Line != 2 || fs[0].Col != 8 || !strings.HasSuffix(fs[0].File, "nb.theme.yaml") ||
		fs[0].Msg != "brand: no brand gone (motifs/gone.brand.yaml); every slot takes its default" {
		t.Errorf("no brand: %v", fs)
	}
	if th.Background != Default().Background {
		t.Error("no brand: a slot is not its default")
	}
	write(t, dir, "motifs/bad.brand.yaml", "brand: bad\ncolours: [1\n")
	write(t, dir, "motifs/mb.theme.yaml", "theme: mb\nbrand: bad\n")
	th, fs = Load(dir, "mb", ref)
	if len(fs) != 1 || !strings.HasSuffix(fs[0].File, "bad.brand.yaml") || !strings.HasSuffix(fs[0].Msg, "; every slot takes its default") {
		t.Errorf("malformed brand: %v", fs)
	}
	if th.Digest != Default().Digest {
		t.Error("malformed brand")
	}
	// A second document is the decoding's non-fatal issue; Load reports it as tudeo check does.
	write(t, dir, "motifs/two.theme.yaml", "theme: two\nbrand: bad\n---\nx: 1\n")
	th, fs = Load(dir, "two", ref)
	found := false
	for _, f := range fs {
		found = found || strings.HasSuffix(f.File, "two.theme.yaml") && strings.Contains(f.Msg, "second YAML document")
	}
	if th == nil || !found {
		t.Errorf("a second document: %v", fs)
	}
}
