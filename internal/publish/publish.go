// Package publish writes the captions and the transcript of a published cut (043c D13, D14). It reads the cut's
// placements and the spoken text, and no take.
package publish

import (
	"fmt"
	"strings"
	"time"
	"unicode/utf8"
)

// Scene is one narrated scene's place in the published cut.
type Scene struct {
	ID        string
	Spoken    string        // piece.Speech of the narration
	Start     time.Duration // the placement's start
	Narration time.Duration // the placement's narration length
	Synthetic bool
	Rebound   bool
}

// Cue is one caption cue.
type Cue struct {
	ID         string // <scene>-<n>, from 1 within the scene
	Start, End time.Duration
	Lines      []string // one or two
}

const lineWidth = 42

// setLines sets the words on one line when they fit in lineWidth runes, else on the two lines, each of at most
// lineWidth runes, that make the longer line shortest. A word longer than lineWidth takes a line of its own, the one
// overflow allowed. It reports false when the words set on no two lines.
func setLines(words []string) ([]string, bool) {
	if len(words) == 0 {
		return nil, true
	}
	ok := func(ws []string) (string, bool) {
		s := strings.Join(ws, " ")
		return s, utf8.RuneCountInString(s) <= lineWidth || len(ws) == 1
	}
	if s, fit := ok(words); fit {
		return []string{s}, true
	}
	var best []string
	bestW := 1 << 30
	for i := 1; i < len(words); i++ {
		a, fa := ok(words[:i])
		b, fb := ok(words[i:])
		if !fa || !fb {
			continue
		}
		if w := max(utf8.RuneCountInString(a), utf8.RuneCountInString(b)); w < bestW {
			best, bestW = []string{a, b}, w
		}
	}
	return best, best != nil
}

func fits(words []string) bool { _, ok := setLines(words); return ok }

// endsSentence reports whether the word's last rune, past any closing quote or bracket, is . ? ! or ….
func endsSentence(w string) bool {
	w = strings.TrimRight(w, "\"'”’)]")
	return strings.HasSuffix(w, ".") || strings.HasSuffix(w, "?") || strings.HasSuffix(w, "!") || strings.HasSuffix(w, "…")
}

func endsClause(w string) bool {
	return strings.HasSuffix(w, ",") || strings.HasSuffix(w, ";") || strings.HasSuffix(w, ":")
}

// span is a run of a scene's words, from word a up to but not including word b.
type span struct{ a, b int }

// split divides the words into cue spans (D13, rules 1 and 3).
func split(words []string) []span {
	var out []span
	from := 0
	sentence := func(a, b int) {
		for a < b {
			n := b - a
			for n > 1 && !fits(words[a:a+n]) {
				n--
			}
			if a+n < b {
				for i := n; i > n/2; i-- {
					if endsClause(words[a+i-1]) {
						n = i
						break
					}
				}
			}
			out = append(out, span{a, a + n})
			a += n
		}
	}
	for i, w := range words {
		if endsSentence(w) {
			sentence(from, i+1)
			from = i + 1
		}
	}
	sentence(from, len(words))
	return out
}

// Cues splits a scene's spoken text into timed cues (D13).
func Cues(s Scene) []Cue {
	words := strings.Fields(s.Spoken)
	total := len(words)
	if total == 0 {
		return nil
	}
	at := func(i int) time.Duration {
		return (s.Start + s.Narration*time.Duration(i)/time.Duration(total)).Truncate(time.Millisecond)
	}
	spans := split(words)
	short := func(c span) bool { return c.b-c.a < 3 || at(c.b)-at(c.a) < time.Second }
	for changed := true; changed; { // rule 5: the joins repeat until none applies
		changed = false
		for i := range spans {
			if !short(spans[i]) {
				continue
			}
			for _, j := range []int{i + 1, i - 1} {
				if j < 0 || j >= len(spans) {
					continue
				}
				lo, hi := min(i, j), max(i, j)
				if fits(words[spans[lo].a:spans[hi].b]) {
					spans[lo] = span{spans[lo].a, spans[hi].b}
					spans = append(spans[:hi], spans[hi+1:]...)
					changed = true
					break
				}
			}
			if changed {
				break
			}
		}
	}
	cues := make([]Cue, len(spans))
	for i, c := range spans {
		lines, _ := setLines(words[c.a:c.b])
		cues[i] = Cue{ID: fmt.Sprintf("%s-%d", s.ID, i+1), Start: at(c.a), End: at(c.b), Lines: lines}
	}
	return cues
}

func timestamp(t time.Duration) string {
	ms := t.Milliseconds()
	return fmt.Sprintf("%02d:%02d:%02d.%03d", ms/3600000, ms/60000%60, ms/1000%60, ms%1000)
}

var escaper = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;")

// VTT returns the WebVTT file of the piece's narrated scenes (D13). No cue marker and no visual text appears.
func VTT(piece string, scenes []Scene) string {
	var b strings.Builder
	fmt.Fprintf(&b, "WEBVTT\n\nNOTE %s: captions from the narration text, timed by word position\n\n", piece)
	for _, s := range scenes {
		for _, c := range Cues(s) {
			fmt.Fprintf(&b, "%s\n%s --> %s\n%s\n\n", c.ID, timestamp(c.Start), timestamp(c.End), escaper.Replace(strings.Join(c.Lines, "\n")))
		}
	}
	return b.String()
}

// Source is one cited source as the transcript lists it.
type Source struct {
	ID, URL string
	Commit  string // as the piece cites it
	Audited string // the commit the last audit read, where it differs from Commit; ""
	Paths   []string
}

// clock formats t as m:ss, or h:mm:ss past an hour.
func clock(t time.Duration) string {
	s := int(t / time.Second)
	if s >= 3600 {
		return fmt.Sprintf("%d:%02d:%02d", s/3600, s/60%60, s%60)
	}
	return fmt.Sprintf("%d:%02d", s/60, s%60)
}

// Transcript returns the Markdown transcript (D14).
func Transcript(title, piece string, length time.Duration, scenes []Scene, sources []Source) string {
	if title == "" {
		title = piece
	}
	synth, narrated, rebound := 0, 0, 0
	for _, s := range scenes {
		if s.Spoken == "" {
			continue
		}
		narrated++
		if s.Synthetic {
			synth++
		}
		if s.Rebound {
			rebound++
		}
	}
	var b strings.Builder
	fmt.Fprintf(&b, "# %s\n\n%s · %s · a synthetic voice reads %d of %d narrated scenes\n\n", title, piece, clock(length), synth, narrated)
	for _, s := range scenes {
		if s.Spoken == "" {
			continue
		}
		mark := ""
		if s.Synthetic {
			mark = "†"
		} else if s.Rebound {
			mark = "‡"
		}
		fmt.Fprintf(&b, "**[%s]**%s %s\n\n", clock(s.Start), mark, s.Spoken)
	}
	if synth > 0 {
		b.WriteString("† A synthetic voice reads this scene.\n")
	}
	if rebound > 0 {
		b.WriteString("‡ The author's take predates an edit of these words, so the voice may differ from the text.\n")
	}
	if synth > 0 || rebound > 0 {
		b.WriteString("\n")
	}
	if len(sources) > 0 {
		b.WriteString("## Sources\n\n")
		for _, s := range sources {
			line := "- " + s.URL
			if s.Commit != "" {
				line += " at `" + s.Commit + "`"
				if s.Audited != "" && s.Audited != s.Commit {
					line += " (audited at `" + s.Audited + "`)"
				}
			}
			if len(s.Paths) > 0 {
				line += ": " + strings.Join(s.Paths, ", ")
			}
			b.WriteString(line + "\n")
		}
	}
	return b.String()
}
