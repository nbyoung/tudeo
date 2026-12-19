package text

import (
	"image/color"
	"os"
)

// theme holds the slots the text form reads. It stands in for the Env.Theme that task a214 adds: a214's theme
// replaces standIn, and the margin, the colours and the lockup then come from the series' theme and brand.
type theme struct {
	Background color.RGBA
	Heading    color.RGBA // card and list headings
	Text       color.RGBA // points
	Emphasis   color.RGBA // subheading and bullets
	Margin     float64    // the fraction of the frame kept clear on every side
	Lockup     string     // a file path to the brand's lockup (an SVG), "" for none
}

// lockupEnv names the stand-in's lockup file; the demonstration sets it. A brand will name its lockup in its own
// record (DESCRIPTION.md § 6: `logo: { lockup: brand/logo-flat.svg }`).
const lockupEnv = "TUDEO_TEXT_LOCKUP"

// standIn returns the Tableaux technical theme's values, as the second composite cut's make.py gives them:
// sheet-paper-dark ground, rule-ink-dark text, provenance-plum-dark emphasis, a 6% margin.
func standIn() theme {
	return theme{
		Background: color.RGBA{0x21, 0x23, 0x26, 0xff},
		Heading:    color.RGBA{0xE6, 0xE6, 0xE3, 0xff},
		Text:       color.RGBA{0xE6, 0xE6, 0xE3, 0xff},
		Emphasis:   color.RGBA{0xC8, 0xA6, 0xDD, 0xff},
		Margin:     0.06,
		Lockup:     os.Getenv(lockupEnv),
	}
}
