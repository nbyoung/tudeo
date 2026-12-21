package theme

import (
	"fmt"
	"image/color"
	"math"
	"regexp"
	"strconv"
)

// Colour is an opaque sRGB colour.
type Colour struct{ R, G, B uint8 }

var hexRE = regexp.MustCompile(`^#([0-9A-Fa-f]{6})$`)

// ParseColour reads "#rrggbb", its digits in either case (6d63 D3's colour definition).
func ParseColour(s string) (Colour, bool) {
	m := hexRE.FindStringSubmatch(s)
	if m == nil {
		return Colour{}, false
	}
	v, _ := strconv.ParseUint(m[1], 16, 32)
	return Colour{uint8(v >> 16), uint8(v >> 8), uint8(v)}, true
}

// Hex returns "#rrggbb" in lower case.
func (c Colour) Hex() string { return fmt.Sprintf("#%02x%02x%02x", c.R, c.G, c.B) }

// FFmpeg returns the colour as ffmpeg spells it, "0xrrggbb".
func (c Colour) FFmpeg() string { return "0x" + c.Hex()[1:] }

// RGBA returns the colour with alpha 255.
func (c Colour) RGBA() color.RGBA { return color.RGBA{c.R, c.G, c.B, 255} }

// lin linearises one channel with WCAG 2.2's threshold of 0.04045. The WCAG 2.0 threshold of 0.03928 gives the same
// value for every 8-bit channel, since no channel value lies between the two.
func lin(u uint8) float64 {
	c := float64(u) / 255
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

// Luminance returns the relative luminance of WCAG 2.2.
func (c Colour) Luminance() float64 { return 0.2126*lin(c.R) + 0.7152*lin(c.G) + 0.0722*lin(c.B) }

// Ratio returns the contrast ratio of WCAG 2.2, (L1 + 0.05) / (L2 + 0.05) with L1 the lighter, from 1 to 21.
func Ratio(a, b Colour) float64 {
	x, y := a.Luminance(), b.Luminance()
	if x < y {
		x, y = y, x
	}
	return (x + 0.05) / (y + 0.05)
}
