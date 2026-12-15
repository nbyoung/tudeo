package cut

import (
	"fmt"
	"strings"

	"github.com/nbyoung/tudeo/internal/piece"
)

// Fonts are hard-coded for the functional prototype; discovery waits for the design.
const (
	fontSans = "/usr/share/fonts/truetype/dejavu/DejaVuSans.ttf"
	fontMono = "/usr/share/fonts/truetype/dejavu/DejaVuSansMono.ttf"
)

// card returns the proxy card's body text, font and size: the intended visual, built from the form's
// visual block (M1).
func card(s piece.Scene) (text, font string, size int) {
	v := s.Visual
	switch s.Form {
	case "text":
		lines := []string{str(v["heading"])}
		if sub := str(v["subheading"]); sub != "" {
			lines = append(lines, "", sub)
		}
		for _, p := range list(v["points"]) {
			lines = append(lines, "", "•  "+str(p))
		}
		return strings.Join(lines, "\n"), fontSans, 64
	case "terminal-static":
		var lines []string
		for _, l := range list(v["lines"]) {
			lines = append(lines, str(l))
		}
		return strings.Join(lines, "\n"), fontMono, 44
	case "terminal-interactive":
		var lines []string
		for _, st := range list(v["steps"]) {
			if m, ok := st.(map[string]any); ok {
				if t, ok := m["type"]; ok {
					lines = append(lines, "$ "+str(t))
				}
			}
		}
		lines = append(lines, "", "[a scripted terminal session]")
		return strings.Join(lines, "\n"), fontMono, 48
	}
	d := str(v["describe"])
	if d == "" {
		d = s.ID
	}
	return strings.Join(wrap(d, 48), "\n"), fontSans, 52
}

func str(x any) string {
	if x == nil {
		return ""
	}
	return fmt.Sprint(x)
}

func list(x any) []any {
	l, _ := x.([]any)
	return l
}

// wrap breaks text at word boundaries into lines of at most width runes (a long word keeps its own line).
func wrap(text string, width int) []string {
	var lines []string
	cur := ""
	for _, w := range strings.Fields(text) {
		switch {
		case cur == "":
			cur = w
		case len([]rune(cur))+1+len([]rune(w)) <= width:
			cur += " " + w
		default:
			lines = append(lines, cur)
			cur = w
		}
	}
	if cur != "" {
		lines = append(lines, cur)
	}
	return lines
}
