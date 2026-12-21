package takes

import (
	"fmt"
	"strings"
	"time"

	"github.com/nbyoung/tudeo/internal/piece"
)

// String names the state as tudeo voice reports it and the recording script shows it.
func (s State) String() string {
	switch s {
	case Silent:
		return "silent"
	case Unrecorded:
		return "unrecorded"
	case Placed:
		return "placed"
	case Rebound:
		return "rebound"
	case Stale:
		return "stale"
	}
	return "?"
}

// Fidelity returns the narration's fidelity as D6 states it: a placed or rebound take reads at rendered fidelity, a
// final mark raises it to final, and a scene the synthetic voice reads stays synthetic unless accepted.
func (s Status) Fidelity() string {
	switch {
	case s.State == Silent:
		return "-"
	case s.Final:
		return "final"
	case s.State == Placed || s.State == Rebound:
		return "rendered"
	}
	return "synthetic"
}

// Script returns the recording script (M7): the piece's title and name; the takes directory; the guidance; then, for
// each scene in order, its number and id, the next attempt's file name, what shows on screen, the words with a ▸ at
// each cue, the word count and FoldDigest, the synthetic voice's length where the narration cache holds it, and the
// scene's state, take and fidelity. A silent scene shows that it has no narration.
func Script(p *piece.Piece, title, dir string, sts []Status, pace map[string]time.Duration) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# Recording script: %s\n\nPiece `%s`, %d scenes. Takes directory: `%s`\n\n", title, p.Name, len(p.Scenes), dir)
	b.WriteString("- Save each take in the takes directory under the name shown, in any audio format that `ffprobe` reads.\n")
	b.WriteString("- Record every take of a piece with one microphone in one quiet room.\n")
	b.WriteString("- Leave about half a second of silence before and after the words; `tudeo` trims it and levels every take.\n")
	b.WriteString("- A later attempt takes the next number and serves in place of the earlier one.\n")
	b.WriteString("- Run `tudeo voice` after recording and before editing the words.\n")
	b.WriteString("- A ▸ marks a cue, where the picture changes; a short beat there helps.\n\n")
	for i, s := range p.Scenes {
		st := sts[i]
		if st.State == Silent {
			fmt.Fprintf(&b, "## %d. %s\n\nOn screen: %s\n\nThe scene has no narration.\n\n", i+1, s.ID, onScreen(s))
			continue
		}
		read := strings.Join(strings.Fields(piece.CueRe().ReplaceAllString(s.Narration, " ▸ ")), " ")
		fmt.Fprintf(&b, "## %d. %s → `%s.<ext>`\n\nOn screen: %s\n\n> %s\n\n", i+1, s.ID, st.Next, onScreen(s), read)
		fmt.Fprintf(&b, "Words: %d, stamp %s", len(strings.Fields(st.Spoken)), piece.FoldDigest(st.Spoken))
		if d, ok := pace[s.ID]; ok {
			fmt.Fprintf(&b, ", the synthetic voice takes %.1f s", d.Seconds())
		}
		fmt.Fprintf(&b, "\n\nState: %s", st.State)
		if st.Take != "" {
			fmt.Fprintf(&b, " (`%s`)", st.Take)
		}
		fmt.Fprintf(&b, ", narration %s\n\n", st.Fidelity())
	}
	return b.String()
}

// onScreen gives the form and the first of the visual block's heading, describe, first type step, first of lines, or
// source.
func onScreen(s piece.Scene) string {
	text := ""
	v := s.Visual
	str := func(x any) string {
		if t, ok := x.(string); ok {
			return strings.Join(strings.Fields(t), " ")
		}
		return ""
	}
	for _, k := range []string{"heading", "describe"} {
		if text = str(v[k]); text != "" {
			break
		}
	}
	if text == "" {
		if steps, ok := v["steps"].([]any); ok {
			for _, st := range steps {
				if m, ok := st.(map[string]any); ok {
					if text = str(m["type"]); text != "" {
						break
					}
				}
			}
		}
	}
	if text == "" {
		if lines, ok := v["lines"].([]any); ok && len(lines) > 0 {
			text = str(lines[0])
		}
	}
	if text == "" {
		text = str(v["source"])
	}
	if text == "" {
		return s.Form
	}
	return fmt.Sprintf("%s: %s", s.Form, text)
}
