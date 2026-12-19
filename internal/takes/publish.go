package takes

import (
	"fmt"
	"math"
	"os"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/nbyoung/tudeo/internal/piece"
	"gopkg.in/yaml.v3"
)

// Timed is one scene's place in the cut.
type Timed struct {
	ID        string
	Spoken    string
	Synthetic bool
	Start     time.Duration
	Narration time.Duration // the audio's length; 0 for a silent scene
}

// Layout places scenes one after another, each holding its narration plus its pad, rounded up to a frame (D6).
func Layout(scenes []Timed, pads []time.Duration) []Timed {
	var t time.Duration
	out := make([]Timed, len(scenes))
	for i, s := range scenes {
		s.Start = t
		out[i] = s
		t += time.Duration(math.Ceil(float64(s.Narration+pads[i])/float64(time.Second)*30-1e-9)) * time.Second / 30
	}
	return out
}

const (
	lineWidth = 42
	maxLines  = 2
)

func greedy(words []string) []string {
	var lines []string
	cur := ""
	for _, w := range words {
		if cur != "" && utf8.RuneCountInString(cur)+1+utf8.RuneCountInString(w) > lineWidth {
			lines = append(lines, cur)
			cur = w
		} else if cur == "" {
			cur = w
		} else {
			cur += " " + w
		}
	}
	if cur != "" {
		lines = append(lines, cur)
	}
	return lines
}

// wrap sets the words on one line where they fit, else on two lines as nearly equal as the width allows.
func wrap(words []string) []string {
	text := strings.Join(words, " ")
	if utf8.RuneCountInString(text) <= lineWidth {
		return []string{text}
	}
	best, bestW := []string(nil), 1<<30
	for i := 1; i < len(words); i++ {
		a, b := strings.Join(words[:i], " "), strings.Join(words[i:], " ")
		la, lb := utf8.RuneCountInString(a), utf8.RuneCountInString(b)
		if la <= lineWidth && lb <= lineWidth && max(la, lb) < bestW {
			best, bestW = []string{a, b}, max(la, lb)
		}
	}
	if best == nil {
		return greedy(words)
	}
	return best
}

func fits(words []string) bool { return len(wrap(words)) <= maxLines }

// splitCues splits spoken text into cues sentence by sentence, each at most two lines of 42 characters; a sentence
// that does not fit breaks after a comma, colon or semicolon past its half way, else at the last word that fits (M8).
func splitCues(text string) [][]string {
	var sentences [][]string
	var cur []string
	for _, w := range strings.Fields(text) {
		cur = append(cur, w)
		if strings.HasSuffix(w, ".") || strings.HasSuffix(w, "?") || strings.HasSuffix(w, "!") {
			sentences, cur = append(sentences, cur), nil
		}
	}
	if len(cur) > 0 {
		sentences = append(sentences, cur)
	}
	var out [][]string
	for _, s := range sentences {
		for len(s) > 0 {
			n := len(s)
			for n > 1 && !fits(s[:n]) {
				n--
			}
			if n < len(s) {
				for i := n; i > n/2; i-- {
					if strings.HasSuffix(s[i-1], ",") || strings.HasSuffix(s[i-1], ":") || strings.HasSuffix(s[i-1], ";") {
						n = i
						break
					}
				}
			}
			out = append(out, s[:n])
			s = s[n:]
		}
	}
	return out
}

type cue struct {
	words      []string
	start, end time.Duration
}

// sceneCues times a scene's cues by word position within its narration, then joins a cue shorter than a second or
// three words to a neighbour where the two still fit on two lines (M8).
func sceneCues(s Timed) []cue {
	parts := splitCues(s.Spoken)
	total := 0
	for _, c := range parts {
		total += len(c)
	}
	var cs []cue
	seen := 0
	for _, c := range parts {
		cs = append(cs, cue{c, s.Start + s.Narration*time.Duration(seen)/time.Duration(total), s.Start + s.Narration*time.Duration(seen+len(c))/time.Duration(total)})
		seen += len(c)
	}
	short := func(c cue) bool { return len(c.words) < 3 || c.end-c.start < time.Second }
	for changed := true; changed; {
		changed = false
		for i := range cs {
			if !short(cs[i]) {
				continue
			}
			for _, j := range []int{i + 1, i - 1} {
				if j < 0 || j >= len(cs) {
					continue
				}
				lo, hi := min(i, j), max(i, j)
				words := append(append([]string(nil), cs[lo].words...), cs[hi].words...)
				if fits(words) {
					cs[lo] = cue{words, cs[lo].start, cs[hi].end}
					cs = append(cs[:hi], cs[hi+1:]...)
					changed = true
					break
				}
			}
			if changed {
				break
			}
		}
	}
	return cs
}

func stamp(t time.Duration) string {
	ms := t.Milliseconds()
	return fmt.Sprintf("%02d:%02d:%02d.%03d", ms/3600000, ms/60000%60, ms/1000%60, ms%1000)
}

// VTT returns the WebVTT captions of the cut: no cue markers, no scene text but the spoken words (M8).
func VTT(name string, scenes []Timed) string {
	var b strings.Builder
	fmt.Fprintf(&b, "WEBVTT\n\nNOTE %s: captions from the narration text, timed by word position\n\n", name)
	for _, s := range scenes {
		if s.Spoken == "" {
			continue
		}
		for i, c := range sceneCues(s) {
			fmt.Fprintf(&b, "%s-%d\n%s --> %s\n%s\n\n", s.ID, i+1, stamp(c.start), stamp(c.end), strings.Join(wrap(c.words), "\n"))
		}
	}
	return b.String()
}

func clock(t time.Duration) string {
	return fmt.Sprintf("%d:%02d", int(t.Minutes()), int(t.Seconds())%60)
}

// Transcript returns the Markdown transcript: a paragraph for each scene with its start time, a mark on each
// synthetic scene, and the sources the piece cites (M9).
func Transcript(p *piece.Piece, scenes []Timed, total time.Duration) string {
	var meta struct {
		Title   string
		Sources []struct {
			URL    string `yaml:"url"`
			Commit string
			Paths  []string
		}
	}
	if data, err := os.ReadFile(p.File); err == nil {
		yaml.Unmarshal(data, &meta)
	}
	title := meta.Title
	if title == "" {
		title = p.Name
	}
	synth, spoken := 0, 0
	for _, s := range scenes {
		if s.Spoken != "" {
			spoken++
			if s.Synthetic {
				synth++
			}
		}
	}
	var b strings.Builder
	fmt.Fprintf(&b, "# %s\n\n%s · %s · a synthetic voice reads %d of %d narrated scenes\n\n", title, p.Name, clock(total), synth, spoken)
	for _, s := range scenes {
		if s.Spoken == "" {
			continue
		}
		mark := ""
		if s.Synthetic {
			mark = "†"
		}
		fmt.Fprintf(&b, "**[%s]**%s %s\n\n", clock(s.Start), mark, s.Spoken)
	}
	if synth > 0 {
		b.WriteString("† A synthetic voice reads this scene.\n\n")
	}
	if len(meta.Sources) > 0 {
		b.WriteString("## Sources\n\n")
		for _, s := range meta.Sources {
			fmt.Fprintf(&b, "- %s at `%s`: %s\n", s.URL, s.Commit, strings.Join(s.Paths, ", "))
		}
	}
	return b.String()
}
