package terminal

import "fmt"

// Theme holds the slots the terminal forms read. It is a stand-in for the theme that a214 adds to scene.Env: its
// values are the Tableaux technical theme's, from the second composite cut's make.py (BRAND and THEME).
type Theme struct {
	Background string // the terminal ground
	Text       string // text and cursor
	Prompt     string // the shell prompt's colour
	Selection  string
	Palette    map[string]string // the stock Tango palette (a214 M9), by VHS's theme key
}

// standIn returns the stand-in theme.
func standIn() Theme {
	return Theme{
		Background: "#212326", // sheet-paper-dark
		Text:       "#E6E6E3", // rule-ink-dark
		Prompt:     "#C8A6DD", // provenance-plum-dark
		Selection:  "#555753",
		Palette: map[string]string{
			"black": "#2E3436", "red": "#CC0000", "green": "#4E9A06", "yellow": "#C4A000", "blue": "#3465A4",
			"magenta": "#75507B", "cyan": "#06989A", "white": "#D3D7CF", "brightBlack": "#555753",
			"brightRed": "#EF2929", "brightGreen": "#8AE234", "brightYellow": "#FCE94F", "brightBlue": "#729FCF",
			"brightMagenta": "#AD7FA8", "brightCyan": "#34E2E2", "brightWhite": "#EEEEEC",
		},
	}
}

// promptRGB returns the prompt colour as the "r;g;b" of an SGR sequence.
func (t Theme) promptRGB() string {
	var r, g, b int
	if _, err := fmt.Sscanf(t.Prompt, "#%02x%02x%02x", &r, &g, &b); err != nil {
		return "255;255;255"
	}
	return fmt.Sprintf("%d;%d;%d", r, g, b)
}
