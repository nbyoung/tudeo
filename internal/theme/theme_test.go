package theme

import (
	"image"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const fixture = "../../testdata/theme"

func has(ws []Warning, sub string) bool {
	for _, w := range ws {
		if strings.Contains(w.Msg, sub) {
			return true
		}
	}
	return false
}

func TestRatio(t *testing.T) {
	black, white := Colour{}, Colour{255, 255, 255}
	if r := Ratio(black, white); math.Abs(r-21) > 1e-9 {
		t.Errorf("black on white %v", r)
	}
	if Ratio(white, black) != Ratio(black, white) {
		t.Error("the ratio depends on the order")
	}
}

func TestDefaultIsComplete(t *testing.T) {
	d := Default()
	if d.Digest == "" || d.Floor != 4.5 || d.Logo != "none" {
		t.Fatalf("%+v", d)
	}
	for _, w := range d.CheckContrast("default") {
		t.Errorf("the built-in theme breaks its own floor: %s", w)
	}
	t1, ws := Load(fixture, "")
	if t1 == nil || len(ws) != 0 || t1.Digest != d.Digest {
		t.Errorf("an empty name is not the defaults: %v", ws)
	}
}

func TestLoadCalm(t *testing.T) {
	th, ws := Load(fixture, "calm")
	if len(ws) != 0 {
		t.Fatalf("warnings: %v", ws)
	}
	if th.Background.Hex() != "#f4f1ea" || th.Heading.Hex() != "#0b3c5d" || th.Terminal.Prompt.Hex() != "#e8743b" {
		t.Errorf("slots: %+v", th)
	}
	if th.Panel.Hex() != "#e4dfd0" || th.Floor != 3 {
		t.Errorf("panel %s floor %v", th.Panel.Hex(), th.Floor)
	}
	// The margin measures from the stage: 6% of 1920 and of 1080.
	if got, want := th.Inset(image.Rect(0, 0, 1920, 1080)), image.Rect(115, 65, 1805, 1015); got != want {
		t.Errorf("inset %v, want %v", got, want)
	}
	if th.Terminal.CustomANSI {
		t.Error("the stock palette is marked custom")
	}
}

func TestContrastFloor(t *testing.T) {
	th, ws := Load(fixture, "murky")
	if !has(ws, "muted on panel") || !has(ws, "text on background") || !has(ws, "terminal.prompt on terminal.background") {
		t.Errorf("expected the low pairs to warn: %v", ws)
	}
	for _, w := range ws {
		if strings.Contains(w.Msg, "heading on background") {
			t.Errorf("a passing pair warns: %s", w)
		}
	}
	if !has(ws, `unknown field "saturation"`) { // M3: the parameter goes
		t.Errorf("saturation is accepted: %v", ws)
	}
	// The pair draws as chosen.
	if th.Text.Hex() != "#8a9099" || th.Background.Hex() != "#9aa0a8" {
		t.Errorf("the theme altered a colour: %s on %s", th.Text.Hex(), th.Background.Hex())
	}
}

func TestPairsCoverSlotsAndExemptStockPalette(t *testing.T) {
	th := Default()
	n := map[string]bool{}
	for _, p := range th.Pairs() {
		n[p.Text+"/"+p.Ground] = true
	}
	for _, text := range []string{"text", "heading", "emphasis", "muted"} {
		for _, g := range []string{"background", "panel"} {
			if !n[text+"/"+g] {
				t.Errorf("no pair %s on %s", text, g)
			}
		}
	}
	if !n["terminal.text/terminal.background"] || !n["terminal.prompt/terminal.background"] {
		t.Error("the terminal's own pairs are missing")
	}
	if len(th.Pairs()) != 10 {
		t.Errorf("the stock ANSI palette is checked: %d pairs", len(th.Pairs()))
	}
	th.Terminal.CustomANSI = true
	if len(th.Pairs()) != 26 {
		t.Errorf("a custom palette is not checked: %d pairs", len(th.Pairs()))
	}
}

func TestBadNamesFallBackToDefaults(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, "motifs/b.brand.yaml", "brand: b\ncolours: { red: '#ff0000', odd: 'red' }\n")
	write(t, dir, "motifs/t.theme.yaml", "theme: t\nbrand: b\nbackground: nosuch\ntext: red\ncontrast: extreme\nframing: { margin: 80% }\nmystery: 1\n")
	th, ws := Load(dir, "t")
	for _, sub := range []string{`names "nosuch"`, "not low, normal or high", "not a percentage", `unknown field "mystery"`, `colour "odd"`} {
		if !has(ws, sub) {
			t.Errorf("no warning with %q: %v", sub, ws)
		}
	}
	if th.Background != Default().Background || th.Text.Hex() != "#ff0000" || th.Contrast != "normal" {
		t.Errorf("fallbacks: %+v", th)
	}
	if th2, ws := Load(dir, "absent"); th2 == nil || !has(ws, "unreadable") {
		t.Errorf("a missing theme: %v", ws)
	}
	if th3, ws := Load(dir, "../x"); th3 == nil || len(ws) != 1 {
		t.Errorf("an unsafe name: %v", ws)
	}
}

func TestCustomANSIAndLockupAndFaces(t *testing.T) {
	dir := t.TempDir()
	ansi := strings.Repeat(" red,", 16)
	write(t, dir, "motifs/b.brand.yaml", "brand: b\nlogo: { lockup: brand/l.svg }\ncolours: { red: '#ff0000', ink: '#000000', bone: '#ffffff' }\n"+
		"typefaces: { mine: { file: brand/m.ttf, licence: brand/LICENCE }, bare: { file: brand/m.ttf } }\n")
	write(t, dir, "brand/l.svg", "<svg/>")
	write(t, dir, "brand/m.ttf", "not a font, but a file")
	write(t, dir, "motifs/t.theme.yaml", "theme: t\nbrand: b\nbackground: ink\ntext: bone\nframing: { logo: lockup }\nfaces: { body: mine, heading: bare }\n"+
		"terminal: { background: ink, text: bone, prompt: bone, ansi: ["+strings.TrimSuffix(ansi, ",")+"] }\n")
	th, ws := Load(dir, "t")
	if th.Lockup == "" || th.Logo != "lockup" || th.Faces.Body == "" || th.Faces.Heading != "" {
		t.Errorf("lockup %q logo %s faces %+v", th.Lockup, th.Logo, th.Faces)
	}
	if !has(ws, `typeface "bare"`) || !th.Terminal.CustomANSI {
		t.Errorf("warnings %v custom %v", ws, th.Terminal.CustomANSI)
	}
	d1 := th.Digest
	write(t, dir, "brand/m.ttf", "another file")
	if th2, _ := Load(dir, "t"); th2.Digest == d1 {
		t.Error("the digest ignores a brand's font file")
	}
}

func TestDigestFollowsTheBrand(t *testing.T) {
	dir := t.TempDir()
	copyTree(t, fixture, dir)
	a, _ := Load(dir, "calm")
	b, _ := Load(dir, "calm")
	if a.Digest != b.Digest {
		t.Fatal("the digest is not stable")
	}
	p := filepath.Join(dir, "motifs/acme.brand.yaml")
	data, _ := os.ReadFile(p)
	os.WriteFile(p, []byte(strings.Replace(string(data), "#E8743B", "#E8743C", 1)), 0o644)
	c, _ := Load(dir, "calm")
	if c.Digest == a.Digest {
		t.Error("a brand colour change leaves the digest")
	}
	// A colour no slot uses changes the file but not the resolved theme; the digest still follows the files.
}

func TestForSeries(t *testing.T) {
	th, _ := ForSeries(fixture, "murky")
	if th.Name != "murky" {
		t.Errorf("series murky gives %s", th.Name)
	}
	if th, ws := ForSeries(fixture, ""); th.Name != "default" || len(ws) != 0 {
		t.Errorf("no series: %s %v", th.Name, ws)
	}
	if th, _ := ForSeries(fixture, "absent"); th == nil {
		t.Error("nil theme")
	}
}

func write(t *testing.T, dir, name, s string) {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(s), 0o644); err != nil {
		t.Fatal(err)
	}
}

func copyTree(t *testing.T, from, to string) {
	t.Helper()
	filepath.Walk(from, func(p string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() {
			return err
		}
		rel, _ := filepath.Rel(from, p)
		b, _ := os.ReadFile(p)
		write(t, to, rel, string(b))
		return nil
	})
}
