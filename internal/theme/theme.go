// Package theme resolves a series' theme against its programme's brand and checks it for legibility (a214).
//
// A brand names colours, typefaces and a lockup freely. A theme fills fixed slots with the brand's names, so renderers
// read only the resolved Theme, which is never nil in a cut: every slot has a built-in default.
package theme

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"image"
	"math"
	"os"
	"strconv"
)

// Theme is a resolved theme. Every colour slot holds a colour. A renderer reads it and never changes it: one Theme
// serves every worker of a cut.
type Theme struct {
	Name, Brand string // as the files name them; both "" for Default; for messages alone

	Background Colour // D3
	Text       Colour
	Heading    Colour
	Emphasis   Colour
	Muted      Colour
	Panel      Colour
	Rule       Colour
	Terminal   Terminal

	Margin   float64 // the fraction of the stage kept clear on each side, of its width and of its height (D7)
	Contrast string  // low, normal or high (D5)
	Floor    float64 // the ratio Contrast names: 3, 4.5 or 7

	Logo   string // none or lockup; lockup only when Lockup is set (D8)
	Lockup string // the lockup's file, absolute; "" unless Logo is lockup

	Faces  Faces  // D9
	Digest string // 16 hexadecimal digits over what renderers read (D13)
}

// Terminal holds the terminal forms' colours (M9).
type Terminal struct {
	Background, Text, Prompt Colour
	ANSI                     [16]Colour // in ANSI order: black, red, green, yellow, blue, magenta, cyan, white, then the bright eight
	Stock                    bool       // ANSI is the stock palette, Tango (D6)
}

// Faces holds a brand's font files, absolute; "" means the embedded DejaVu face of the slot (D9).
type Faces struct{ Heading, Body, Mono string }

// Floors maps each contrast value to its ratio (M4).
var Floors = map[string]float64{"low": 3, "normal": 4.5, "high": 7}

// Tango is the stock terminal palette, as GNOME Terminal ships it (D6).
var Tango = [16]string{"#2e3436", "#cc0000", "#4e9a06", "#c4a000", "#3465a4", "#75507b", "#06989a", "#d3d7cf",
	"#555753", "#ef2929", "#8ae234", "#fce94f", "#729fcf", "#ad7fa8", "#34e2e2", "#eeeeec"}

// ColourSlots lists the colour slots in the order of D3, by their spelling in the theme file.
var ColourSlots = []string{"background", "text", "heading", "emphasis", "muted", "panel", "rule",
	"terminal.background", "terminal.text", "terminal.prompt"}

// FaceSlots lists the face slots in the order of D9.
var FaceSlots = []string{"faces.heading", "faces.body", "faces.mono"}

// The defaults of D3.
const (
	defaultMargin   = 0.06
	defaultContrast = "normal"
)

var defaultColours = map[string]string{
	"background": "#1e2430", "text": "#f2f2f2", "heading": "#f2f2f2", "emphasis": "#8ab4f8", "muted": "#8a93a6",
	"panel": "#11151d", "rule": "#8a93a6", "terminal.background": "#11151d", "terminal.text": "#f2f2f2",
	"terminal.prompt": "#8ab4f8",
}

func mustColour(s string) Colour {
	c, ok := ParseColour(s)
	if !ok {
		panic("theme: bad built-in colour " + s)
	}
	return c
}

// stockPalette returns Tango as colours.
func stockPalette() (p [16]Colour) {
	for i, s := range Tango {
		p[i] = mustColour(s)
	}
	return p
}

// Default returns a fresh copy of the built-in theme, every slot at its default (D3). It passes its own floor.
func Default() *Theme {
	t := &Theme{Margin: defaultMargin, Contrast: defaultContrast, Logo: "none"}
	t.Floor = Floors[t.Contrast]
	for _, s := range ColourSlots {
		*t.slot(s) = mustColour(defaultColours[s])
	}
	t.Terminal.ANSI, t.Terminal.Stock = stockPalette(), true
	t.seal()
	return t
}

// slot returns a pointer to the colour of a colour slot, or nil.
func (t *Theme) slot(name string) *Colour {
	switch name {
	case "background":
		return &t.Background
	case "text":
		return &t.Text
	case "heading":
		return &t.Heading
	case "emphasis":
		return &t.Emphasis
	case "muted":
		return &t.Muted
	case "panel":
		return &t.Panel
	case "rule":
		return &t.Rule
	case "terminal.background":
		return &t.Terminal.Background
	case "terminal.text":
		return &t.Terminal.Text
	case "terminal.prompt":
		return &t.Terminal.Prompt
	}
	return nil
}

// Slot returns the colour of a slot that ColourSlots names; ok is false for any other name.
func (t *Theme) Slot(name string) (c Colour, ok bool) {
	if p := t.slot(name); p != nil {
		return *p, true
	}
	return Colour{}, false
}

// Inset returns the box inside the theme's margin, measured from the stage: on 1920×1080 at 6%, (115, 65)–(1805, 1015).
func (t *Theme) Inset(stage image.Rectangle) image.Rectangle {
	dx := int(math.Round(t.Margin * float64(stage.Dx())))
	dy := int(math.Round(t.Margin * float64(stage.Dy())))
	return image.Rect(stage.Min.X+dx, stage.Min.Y+dy, stage.Max.X-dx, stage.Max.Y-dy)
}

// digestVersion rises when the digest's content changes (D13).
const digestVersion = "theme/1"

// seal computes the digest over what renderers read: the resolved values and the bytes of the files they open (D13).
func (t *Theme) seal() {
	h := sha256.New()
	put := func(k, v string) { fmt.Fprintf(h, "%s=%s\n", k, v) }
	fileSum := func(path string) string {
		b, err := os.ReadFile(path)
		if err != nil {
			return "missing"
		}
		sum := sha256.Sum256(b)
		return hex.EncodeToString(sum[:])
	}
	put("version", digestVersion)
	for _, s := range ColourSlots {
		put(s, t.slot(s).Hex())
	}
	for i, c := range t.Terminal.ANSI {
		put(fmt.Sprintf("ansi%d", i), c.Hex())
	}
	put("margin", strconv.FormatFloat(t.Margin, 'f', 6, 64))
	put("logo", t.Logo)
	if t.Logo == "lockup" {
		put("lockup", fileSum(t.Lockup))
	}
	for _, f := range []struct{ k, path string }{{"face.heading", t.Faces.Heading}, {"face.body", t.Faces.Body}, {"face.mono", t.Faces.Mono}} {
		if f.path != "" {
			put(f.k, fileSum(f.path))
		}
	}
	t.Digest = hex.EncodeToString(h.Sum(nil))[:16]
}

// Pair is a text colour on a ground that the slots can form.
type Pair struct {
	Text, Ground string // slot names, as ColourSlots spells them
	Ratio        float64
}

// passes reports whether a ratio meets a floor: at least the floor less 1e-9 (D5).
func passes(ratio, floor float64) bool { return ratio >= floor-1e-9 }

// Pairs returns the ten pairs of D5 in their order: text, heading, emphasis and muted, each on background and then on
// panel, then the terminal's text and prompt on its ground.
func (t *Theme) Pairs() []Pair {
	var out []Pair
	add := func(text, ground string) {
		c, _ := t.Slot(text)
		g, _ := t.Slot(ground)
		out = append(out, Pair{Text: text, Ground: ground, Ratio: Ratio(c, g)})
	}
	for _, tx := range []string{"text", "heading", "emphasis", "muted"} {
		add(tx, "background")
		add(tx, "panel")
	}
	add("terminal.text", "terminal.background")
	add("terminal.prompt", "terminal.background")
	return out
}
