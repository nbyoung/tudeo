package text

import (
	"fmt"
	"strings"
)

// Content is what the renderer reads of a visual block.
type Content struct {
	Heading    []string   // the heading's lines as the author breaks them; nil when absent
	Subheading []string   // nil when absent, and nil for a list (D4)
	Points     [][]string // each point's lines; nil when absent
}

// List reports the list layout: at least one point (D4).
func (c Content) List() bool { return len(c.Points) > 0 }

// Empty reports a scene with no text to draw.
func (c Content) Empty() bool {
	return len(c.Heading) == 0 && len(c.Subheading) == 0 && len(c.Points) == 0
}

// Read takes the fields from a visual block. It reports through warn only what no schema states: a list's subheading.
// It passes over a value of the wrong type in silence; the schema reports it (D3).
func Read(visual map[string]any, warn func(path, msg string)) Content {
	var c Content
	c.Heading = lines(visual["heading"])
	c.Subheading = lines(visual["subheading"])
	if items, ok := visual["points"].([]any); ok {
		for _, it := range items {
			if l := lines(it); len(l) > 0 {
				c.Points = append(c.Points, l)
			}
		}
	}
	if c.List() && c.Subheading != nil {
		if warn != nil {
			warn("subheading", "a list draws no subheading; it is ignored")
		}
		c.Subheading = nil
	}
	return c
}

// lines reads a text value: a string as written, a number or a Boolean as its text, anything else as absent. It splits
// at line breaks, trims each line, collapses inner white space to one space and drops empty lines (D3).
func lines(v any) []string {
	var s string
	switch x := v.(type) {
	case string:
		s = x
	case int, int64, uint64, float64, bool:
		s = fmt.Sprint(x)
	default:
		return nil
	}
	var out []string
	for _, l := range strings.Split(strings.ReplaceAll(s, "\r", ""), "\n") {
		if f := strings.Fields(l); len(f) > 0 {
			out = append(out, strings.Join(f, " "))
		}
	}
	return out
}
