package publish

import (
	"regexp"
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

const long = "Most project plans live somewhere other than the work they plan: a spreadsheet, a ticket tracker, a slide. Tableaux keeps it beside the code."

// T14: Cues.
func TestCues(t *testing.T) {
	cues := Cues(Scene{ID: "a", Spoken: long, Start: 2 * time.Second, Narration: 12 * time.Second})
	if len(cues) < 2 || cues[0].ID != "a-1" || cues[1].ID != "a-2" {
		t.Fatalf("cues = %+v", cues)
	}
	for _, c := range cues {
		if len(c.Lines) < 1 || len(c.Lines) > 2 {
			t.Errorf("%s has %d lines", c.ID, len(c.Lines))
		}
		for _, l := range c.Lines {
			if utf8.RuneCountInString(l) > lineWidth {
				t.Errorf("%s: line of %d runes: %q", c.ID, utf8.RuneCountInString(l), l)
			}
		}
	}
	if cues[0].Start != 2*time.Second || cues[len(cues)-1].End != 14*time.Second {
		t.Errorf("first starts %v, last ends %v", cues[0].Start, cues[len(cues)-1].End)
	}
	for i := 1; i < len(cues); i++ {
		if cues[i].Start != cues[i-1].End {
			t.Errorf("cue %d starts %v after %v", i, cues[i].Start, cues[i-1].End)
		}
	}
	// Rule 4: time by word position.
	words := len(strings.Fields(long))
	first := len(strings.Fields(strings.Join(cues[0].Lines, " ")))
	if want := (2*time.Second + 12*time.Second*time.Duration(first)/time.Duration(words)).Truncate(time.Millisecond); cues[0].End != want {
		t.Errorf("first cue ends %v, want %v", cues[0].End, want)
	}
	if got := strings.Join(strings.Fields(strings.Join(cues[0].Lines, " ")), " "); !strings.HasPrefix(long, got) {
		t.Errorf("the first cue is %q", got)
	}
}

func TestCueRules(t *testing.T) {
	spoken := func(text string) []string {
		var out []string
		for _, c := range Cues(Scene{ID: "s", Spoken: text, Narration: 60 * time.Second}) {
			out = append(out, strings.Join(c.Lines, "/"))
		}
		return out
	}
	// Sentence ends past closing quotes.
	got := spoken(`He said "stop the cut now." Then the plan lives in Git, and the history is its record, for good. Done?`)
	if len(got) < 2 || !strings.HasPrefix(got[1], "Then") {
		t.Errorf("sentence ends: %q", got)
	}
	// A comma break past the middle: the cue ends after the comma rather than at the width.
	got = spoken("Alpha beta gamma delta epsilon zeta eta theta iota, kappa lambda mu nu xi omicron pi rho sigma tau upsilon phi chi psi omega.")
	if len(got) != 2 || !strings.HasSuffix(got[0], "iota,") {
		t.Errorf("comma break: %q", got)
	}
	// Two lines make the longer line shortest.
	lines, ok := setLines(strings.Fields("aaaa bbbb cccc dddd eeee ffff gggg hhhh iiii jjjj kkkk llll"))
	if !ok || len(lines) != 2 || lines[0] != "aaaa bbbb cccc dddd eeee ffff" || lines[1] != "gggg hhhh iiii jjjj kkkk llll" {
		t.Errorf("balanced lines: %q", lines)
	}
	// An overlong word takes a line of its own.
	over := strings.Repeat("x", 50)
	lines, ok = setLines([]string{"one", over, "two"})
	if ok && len(lines) > 2 {
		t.Errorf("overlong: %q", lines)
	}
	lines, ok = setLines([]string{"one", over})
	if !ok || len(lines) != 2 || lines[1] != over {
		t.Errorf("overlong alone: %q %v", lines, ok)
	}
	// Joins: a one-word sentence joins its neighbour forward; a last short cue joins backward.
	got = spoken("Yes. The plan lives in Git and the history is its record, which is the whole point of it.")
	if len(got) == 0 || !strings.HasPrefix(got[0], "Yes.") || len(got) > 2 {
		t.Errorf("join forward: %q", got)
	}
	got = spoken("The plan lives in Git and the history is its record, which is the whole point of it all. Yes.")
	if !strings.HasSuffix(got[len(got)-1], "Yes.") || len(strings.Fields(got[len(got)-1])) < 2 {
		t.Errorf("join back: %q", got)
	}
	// A short cue that can join neither stays.
	sc := Cues(Scene{ID: "k", Spoken: "Hi. " + strings.Repeat("w", 41) + " " + strings.Repeat("v", 41) + " tail end here.", Narration: 30 * time.Second})
	if len(sc) < 2 || sc[0].Lines[0] != "Hi." {
		t.Errorf("cue that cannot join: %+v", sc)
	}
	if Cues(Scene{ID: "q"}) != nil {
		t.Error("a silent scene has cues")
	}
}

func TestEscaping(t *testing.T) {
	vtt := VTT("p", []Scene{{ID: "e", Spoken: "Use a <b> & c > d today please.", Narration: 5 * time.Second}})
	if !strings.Contains(vtt, "&lt;b&gt; &amp; c &gt; d") || strings.Contains(vtt, "<b>") {
		t.Errorf("escaping:\n%s", vtt)
	}
}

// A small WebVTT checker: header, blank line, NOTE, then cues of id, timing line and one to two lines of text.
var timing = regexp.MustCompile(`^(\d\d):(\d\d):(\d\d)\.(\d\d\d) --> (\d\d):(\d\d):(\d\d)\.(\d\d\d)$`)

func atoi(s string) int {
	n := 0
	for _, r := range s {
		n = n*10 + int(r-'0')
	}
	return n
}

func parse(t *testing.T, vtt string) (cues []Cue) {
	t.Helper()
	blocks := strings.Split(strings.TrimRight(vtt, "\n"), "\n\n")
	if blocks[0] != "WEBVTT" || !strings.HasPrefix(blocks[1], "NOTE ") {
		t.Fatalf("header: %q", blocks[:2])
	}
	for _, b := range blocks[2:] {
		l := strings.Split(b, "\n")
		if len(l) < 3 || len(l) > 4 {
			t.Fatalf("bad cue %q", b)
		}
		m := timing.FindStringSubmatch(l[1])
		if m == nil {
			t.Fatalf("bad timing line %q", l[1])
		}
		at := func(i int) time.Duration {
			return time.Duration(atoi(m[i]))*time.Hour + time.Duration(atoi(m[i+1]))*time.Minute +
				time.Duration(atoi(m[i+2]))*time.Second + time.Duration(atoi(m[i+3]))*time.Millisecond
		}
		cues = append(cues, Cue{ID: l[0], Start: at(1), End: at(5), Lines: l[2:]})
	}
	return cues
}

// T15: VTT over placements with gaps between scenes.
func TestVTT(t *testing.T) {
	scenes := []Scene{
		{ID: "a", Spoken: long, Start: 0, Narration: 12 * time.Second},
		{ID: "gap", Spoken: "", Start: 13 * time.Second},
		{ID: "b", Spoken: "A second scene follows after a pause. It has two sentences.", Start: 20*time.Second + 123*time.Millisecond, Narration: 5 * time.Second},
	}
	vtt := VTT("demo", scenes)
	if !strings.HasPrefix(vtt, "WEBVTT\n\nNOTE demo: captions from the narration text, timed by word position\n\n") {
		t.Errorf("header: %q", vtt)
	}
	if strings.Contains(vtt, "[[") || strings.Contains(vtt, "gap-") {
		t.Error("a cue marker or a silent scene's cue appears")
	}
	cues := parse(t, vtt)
	var prev time.Duration
	for _, c := range cues {
		if c.Start < prev || c.End < c.Start {
			t.Errorf("%s: %v --> %v after %v", c.ID, c.Start, c.End, prev)
		}
		prev = c.End
		end := 12 * time.Second
		if strings.HasPrefix(c.ID, "b-") {
			end = 25*time.Second + 123*time.Millisecond
		}
		if c.End > end {
			t.Errorf("%s ends %v past its narration at %v", c.ID, c.End, end)
		}
	}
	last := cues[len(cues)-1]
	if last.ID[0] != 'b' || last.End != 25*time.Second+123*time.Millisecond {
		t.Errorf("last cue %+v", last)
	}
	if got := VTT("none", nil); got != "WEBVTT\n\nNOTE none: captions from the narration text, timed by word position\n\n" {
		t.Errorf("empty file: %q", got)
	}
}

// T16: Transcript.
func TestTranscript(t *testing.T) {
	scenes := []Scene{
		{ID: "a", Spoken: "Most plans live elsewhere.", Start: 0, Narration: 3 * time.Second},
		{ID: "b", Spoken: "A task records a title.", Start: 51 * time.Second, Rebound: true},
		{ID: "s", Spoken: "", Start: 60 * time.Second},
		{ID: "c", Spoken: "Agents take part as people do.", Start: 3725 * time.Second, Synthetic: true},
	}
	sources := []Source{
		{ID: "tableaux", URL: "https://github.com/nbyoung/tableaux", Commit: "1cabc00", Audited: "2f3e4a1", Paths: []string{"README.md", "SYNTAX.md"}},
		{ID: "other", URL: "https://example.org/other", Commit: "abc1234", Audited: "abc1234"},
	}
	got := Transcript("A plan that lives in Git", "t01", 3730*time.Second, scenes, sources)
	want := `# A plan that lives in Git

t01 · 1:02:10 · a synthetic voice reads 1 of 3 narrated scenes

**[0:00]** Most plans live elsewhere.

**[0:51]**‡ A task records a title.

**[1:02:05]**† Agents take part as people do.

† A synthetic voice reads this scene.
‡ The author's take predates an edit of these words, so the voice may differ from the text.

## Sources

- https://github.com/nbyoung/tableaux at ` + "`1cabc00` (audited at `2f3e4a1`)" + `: README.md, SYNTAX.md
- https://example.org/other at ` + "`abc1234`" + `
`
	if got != want {
		t.Errorf("transcript:\n%s\nwant:\n%s", got, want)
	}
	plain := Transcript("", "t02", 90*time.Second, scenes[:1], nil)
	if plain != "# t02\n\nt02 · 1:30 · a synthetic voice reads 0 of 1 narrated scenes\n\n**[0:00]** Most plans live elsewhere.\n\n" {
		t.Errorf("fallback and no sources:\n%q", plain)
	}
}
