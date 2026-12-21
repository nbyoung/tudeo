package theme

import (
	"image"
	"math"
	"os"
	"path/filepath"
	"testing"
)

const fixture = "../../testdata/theme"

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

// T1: the ratio and the luminance (D4).
func TestT1Ratio(t *testing.T) {
	black, white := Colour{}, Colour{255, 255, 255}
	if r := Ratio(black, white); math.Abs(r-21) > 1e-9 {
		t.Errorf("black on white %v", r)
	}
	c := Colour{0x12, 0x34, 0x56}
	if r := Ratio(c, c); r != 1 {
		t.Errorf("a colour on itself %v", r)
	}
	g := Colour{0x77, 0x77, 0x77}
	if r := Ratio(g, white); math.Abs(r-4.48) > 0.005 {
		t.Errorf("#777777 on white %v", r)
	}
	if Ratio(white, c) != Ratio(c, white) {
		t.Error("the ratio depends on the order")
	}
	// Channel values 10 and 11 lie above WCAG 2.2's threshold of 0.04045 (10.3 of 255): 10 gives the linear branch.
	want := func(u float64) float64 {
		v := u / 255
		if v <= 0.04045 {
			return v / 12.92
		}
		return math.Pow((v+0.055)/1.055, 2.4)
	}
	for _, u := range []uint8{10, 11} {
		got := Colour{u, u, u}.Luminance()
		if math.Abs(got-want(float64(u))) > 1e-12 {
			t.Errorf("luminance of %d: %v, want %v", u, got, want(float64(u)))
		}
	}
	if (Colour{10, 10, 10}).Luminance() >= (Colour{11, 11, 11}).Luminance() {
		t.Error("luminance does not rise from 10 to 11")
	}
}

// T2: colour parsing and spellings (D4).
func TestT2ParseColour(t *testing.T) {
	for _, s := range []string{"#aBcDeF", "#ABCDEF", "#abcdef"} {
		c, ok := ParseColour(s)
		if !ok || c != (Colour{0xab, 0xcd, 0xef}) {
			t.Errorf("%s: %v %v", s, c, ok)
		}
	}
	for _, s := range []string{"#abc", "#abcdefg", "red", "", "abcdef", "#abcdef0"} {
		if _, ok := ParseColour(s); ok {
			t.Errorf("%q parses", s)
		}
	}
	c := Colour{0xAB, 0x0C, 0xEF}
	if c.Hex() != "#ab0cef" || c.FFmpeg() != "0xab0cef" {
		t.Errorf("%s %s", c.Hex(), c.FFmpeg())
	}
	if got := c.RGBA(); got.R != 0xab || got.G != 0x0c || got.B != 0xef || got.A != 255 {
		t.Errorf("%v", got)
	}
}

// T3: the default theme (D3, D5, D13).
func TestT3Default(t *testing.T) {
	d := Default()
	for slot, hex := range map[string]string{"background": "#1e2430", "text": "#f2f2f2", "heading": "#f2f2f2",
		"emphasis": "#8ab4f8", "muted": "#8a93a6", "panel": "#11151d", "rule": "#8a93a6", "terminal.background": "#11151d",
		"terminal.text": "#f2f2f2", "terminal.prompt": "#8ab4f8"} {
		if c, ok := d.Slot(slot); !ok || c.Hex() != hex {
			t.Errorf("%s is %s, want %s", slot, c.Hex(), hex)
		}
	}
	if _, ok := d.Slot("saturation"); ok {
		t.Error("an unknown slot answers")
	}
	if len(ColourSlots) != 10 || len(FaceSlots) != 3 {
		t.Error("the slot lists")
	}
	if d.Contrast != "normal" || d.Floor != 4.5 || d.Margin != 0.06 || d.Logo != "none" || d.Lockup != "" || d.Faces != (Faces{}) ||
		!d.Terminal.Stock || d.Name != "" || d.Brand != "" {
		t.Errorf("%+v", d)
	}
	if d.Terminal.ANSI[0].Hex() != "#2e3436" || d.Terminal.ANSI[15].Hex() != "#eeeeec" {
		t.Error("the stock palette")
	}
	for _, p := range d.Pairs() {
		if !passes(p.Ratio, Floors["normal"]) {
			t.Errorf("the default fails normal: %+v", p)
		}
	}
	if r := d.Pairs()[6]; r.Text != "muted" || r.Ground != "background" || math.Abs(r.Ratio-5.04) > 0.005 {
		t.Errorf("muted on background: %+v", r)
	}
	high, below := Floors["high"], 0
	for _, p := range d.Pairs() {
		if !passes(p.Ratio, high) {
			below++
			if p.Text != "muted" {
				t.Errorf("%s fails high", p.Text)
			}
		}
	}
	if below != 2 {
		t.Errorf("muted fails high %d times, want 2", below)
	}
	const golden = "d195396f7fd87a9a"
	if d.Digest != golden {
		t.Errorf("digest %s, want %s", d.Digest, golden)
	}
	other := Default()
	other.Background = Colour{1, 2, 3}
	other.Terminal.ANSI[3] = Colour{}
	if Default().Background != d.Background || Default().Terminal.ANSI[3] != d.Terminal.ANSI[3] || Default().Digest != d.Digest {
		t.Error("two calls share state")
	}
}

// T5, in part: the floors table and the pass rule (D5). The resolver's cases join in step 2.
func TestT5Floors(t *testing.T) {
	if Floors["low"] != 3 || Floors["normal"] != 4.5 || Floors["high"] != 7 || len(Floors) != 3 {
		t.Errorf("%v", Floors)
	}
	if !passes(4.5, 4.5) || !passes(4.5-1e-10, 4.5) || passes(4.49, 4.5) {
		t.Error("the pass rule")
	}
}

// T6, in part: the ten pairs in order (D5).
func TestT6Pairs(t *testing.T) {
	var got []string
	for _, p := range Default().Pairs() {
		got = append(got, p.Text+"/"+p.Ground)
	}
	want := []string{"text/background", "text/panel", "heading/background", "heading/panel", "emphasis/background",
		"emphasis/panel", "muted/background", "muted/panel", "terminal.text/terminal.background", "terminal.prompt/terminal.background"}
	if len(got) != len(want) {
		t.Fatalf("%v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("pair %d is %s, want %s", i, got[i], want[i])
		}
	}
	th := Default()
	th.Terminal.Stock = false
	if len(th.Pairs()) != 10 {
		t.Error("a palette joins a pair")
	}
}

// T9, in part: Inset (D7).
func TestT9Inset(t *testing.T) {
	if got, want := Default().Inset(image.Rect(0, 0, 1920, 1080)), image.Rect(115, 65, 1805, 1015); got != want {
		t.Errorf("inset %v, want %v", got, want)
	}
	th := Default()
	th.Margin = 0
	if got := th.Inset(image.Rect(0, 0, 1920, 1080)); got != image.Rect(0, 0, 1920, 1080) {
		t.Errorf("no margin: %v", got)
	}
}

// T12, in part: what enters the digest, at the level of the resolved theme (D13). The resolver's cases join in step 2.
func TestT12Digest(t *testing.T) {
	base := Default().Digest
	changed := func(name string, f func(*Theme)) {
		t.Helper()
		th := Default()
		f(th)
		th.seal()
		if th.Digest == base {
			t.Errorf("%s leaves the digest", name)
		}
	}
	for _, s := range ColourSlots {
		changed(s, func(th *Theme) { *th.slot(s) = Colour{9, 9, 9} })
	}
	for i := range 16 {
		changed("ansi", func(th *Theme) { th.Terminal.ANSI[i] = Colour{9, 9, 9} })
	}
	changed("margin", func(th *Theme) { th.Margin = 0.07 })
	same := func(name string, f func(*Theme)) {
		t.Helper()
		th := Default()
		f(th)
		th.seal()
		if th.Digest != base {
			t.Errorf("%s changes the digest", name)
		}
	}
	same("name", func(th *Theme) { th.Name, th.Brand = "x", "y" })
	same("contrast", func(th *Theme) { th.Contrast, th.Floor = "high", 7 })
	// A lockup enters by its bytes only when the logo is lockup.
	dir := t.TempDir()
	write(t, dir, "l.svg", "<svg/>")
	lock := filepath.Join(dir, "l.svg")
	th := Default()
	th.Logo, th.Lockup = "lockup", lock
	th.seal()
	a := th.Digest
	if a == base {
		t.Error("the logo leaves the digest")
	}
	write(t, dir, "l.svg", "<svg id='2'/>")
	th.seal()
	if th.Digest == a {
		t.Error("the lockup's bytes leave the digest")
	}
	th = Default()
	th.Lockup = lock
	th.seal()
	if th.Digest != base {
		t.Error("an unused lockup enters the digest")
	}
	th = Default()
	th.Logo, th.Lockup = "lockup", filepath.Join(dir, "absent.svg")
	th.seal()
	if th.Digest == a || th.Digest == base {
		t.Error("a missing lockup")
	}
	th = Default()
	th.Faces.Body = lock
	th.seal()
	if th.Digest == base {
		t.Error("a face file leaves the digest")
	}
}
