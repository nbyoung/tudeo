package piece

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

var update = flag.Bool("update", false, "rewrite the golden .warnings files")

// T1: every row of D12 that the parser owns, with positions and document order.
func TestCases(t *testing.T) {
	files, _ := filepath.Glob("../../testdata/pieces/cases/*.yaml")
	if len(files) < 15 {
		t.Fatalf("found %d cases", len(files))
	}
	for _, f := range files {
		name := filepath.Base(f)
		t.Run(name, func(t *testing.T) {
			data, _ := os.ReadFile(f)
			_, warns, err := Parse(data, name)
			var b strings.Builder
			if err != nil {
				fmt.Fprintf(&b, "error: %v\n", err)
			}
			for _, w := range warns {
				b.WriteString(w.String() + "\n")
			}
			golden := strings.TrimSuffix(f, ".yaml") + ".warnings"
			if *update {
				os.WriteFile(golden, []byte(b.String()), 0o644)
			}
			want, err := os.ReadFile(golden)
			if err != nil {
				t.Fatal(err)
			}
			if b.String() != string(want) {
				t.Errorf("got:\n%s\nwant:\n%s", b.String(), want)
			}
			if strings.HasPrefix(name, "error-") != strings.HasPrefix(b.String(), "error:") {
				t.Errorf("error prefix mismatch: %s", b.String())
			}
		})
	}
}

const src = `
piece: x
voice: pv
pad: 1s
captions: on
series: s
scenes:
  - id: a
    form: text
    visual: { heading: H, steps: [ { type: x }, { type: y, pause: 1 } ] }
    narration: "Ask, and [[queue]] it answers.\n  Then more."
    voice: sv
    pad: 2s
  - id: b
    form: text
    narration: hi
    captions: off
`

func parse(t *testing.T) *Piece {
	t.Helper()
	p, _, err := Parse([]byte(src), "x.yaml")
	if err != nil {
		t.Fatal(err)
	}
	return p
}

// T3: pad resolution, a bad pad at each level included.
func TestPad(t *testing.T) {
	p := parse(t)
	if d := p.ResolvePad(p.Scenes[0]); d != 2*time.Second {
		t.Errorf("scene pad %v", d)
	}
	if d := p.ResolvePad(p.Scenes[1]); d != time.Second {
		t.Errorf("piece pad %v", d)
	}
	q, _, _ := Parse([]byte("scenes:\n  - {id: a, narration: hi}\n"), "q.yaml")
	if d := q.ResolvePad(q.Scenes[0]); d != DefaultPad {
		t.Errorf("default pad %v", d)
	}
	// A bad scene pad yields to the piece's, and a bad piece pad to the default.
	b, w, _ := Parse([]byte("pad: 3s\nscenes:\n  - {id: a, pad: soon, narration: hi}\n"), "b.yaml")
	if d := b.ResolvePad(b.Scenes[0]); d != 3*time.Second || !hasMsg(w, "pad") {
		t.Errorf("bad scene pad: %v %v", d, w)
	}
	c, w, _ := Parse([]byte("pad: -1s\nscenes:\n  - {id: a, narration: hi}\n"), "c.yaml")
	if d := c.ResolvePad(c.Scenes[0]); d != DefaultPad || !hasMsg(w, "pad") {
		t.Errorf("bad piece pad: %v %v", d, w)
	}
	z, _, _ := Parse([]byte("pad: 0s\nscenes:\n  - {id: a, narration: hi}\n"), "z.yaml")
	if d := z.ResolvePad(z.Scenes[0]); d != 0 {
		t.Errorf("zero pad %v", d)
	}
}

func hasMsg(ws []Warning, sub string) bool {
	for _, w := range ws {
		if strings.Contains(w.Msg, sub) {
			return true
		}
	}
	return false
}

// T4: Speech and Caption on cues, whitespace and markers at the edges.
func TestSpeechAndCaption(t *testing.T) {
	cases := []struct{ in, speech, caption string }{
		{"Ask, and [[queue]] it answers.", "Ask, and it answers.", "Ask, and [[queue]] it answers."},
		{"[[start]] Hello  \n world [[end]]", "Hello world", "[[start]] Hello world [[end]]"},
		{"[[a]][[b]]", "", "[[a]][[b]]"},
		{"  ", "", ""},
		{"no cue", "no cue", "no cue"},
		{"one[[x]]two", "onetwo", "one[[x]]two"},
	}
	for _, c := range cases {
		if got := Speech(c.in); got != c.speech {
			t.Errorf("Speech(%q) = %q, want %q", c.in, got, c.speech)
		}
		if got := Caption(c.in); got != c.caption {
			t.Errorf("Caption(%q) = %q, want %q", c.in, got, c.caption)
		}
	}
}

// T22: captions resolution, an invalid value at each level, and the parser's side of it.
func TestCaptions(t *testing.T) {
	p := parse(t) // piece on; scene a unset; scene b off
	cases := []struct {
		name             string
		scene            int
		series, override Captions
		want             Captions
	}{
		{"override wins", 1, CaptionsAuto, CaptionsOn, CaptionsOn},
		{"scene beats piece", 1, CaptionsAuto, CaptionsUnset, CaptionsOff},
		{"piece beats series", 0, CaptionsOff, CaptionsUnset, CaptionsOn},
	}
	for _, c := range cases {
		if got := p.ResolveCaptions(p.Scenes[c.scene], c.series, c.override); got != c.want {
			t.Errorf("%s: %v want %v", c.name, got, c.want)
		}
	}
	q, _, _ := Parse([]byte("scenes:\n  - {id: a, narration: hi}\n"), "q.yaml")
	if got := q.ResolveCaptions(q.Scenes[0], CaptionsOff, CaptionsUnset); got != CaptionsOff {
		t.Errorf("series: %v", got)
	}
	if got := q.ResolveCaptions(q.Scenes[0], CaptionsUnset, CaptionsUnset); got != CaptionsAuto {
		t.Errorf("default: %v", got)
	}
	// An invalid value warns and the next level applies.
	r, w, _ := Parse([]byte("captions: off\nscenes:\n  - {id: a, captions: loud, narration: hi}\n"), "r.yaml")
	if got := r.ResolveCaptions(r.Scenes[0], CaptionsOn, CaptionsUnset); got != CaptionsOff || !hasMsg(w, "captions") {
		t.Errorf("invalid scene captions: %v %v", got, w)
	}
	s, w, _ := Parse([]byte("captions: loud\nscenes:\n  - {id: a, narration: hi}\n"), "s.yaml")
	if got := s.ResolveCaptions(s.Scenes[0], CaptionsOn, CaptionsUnset); got != CaptionsOn || !hasMsg(w, "captions") {
		t.Errorf("invalid piece captions: %v %v", got, w)
	}
	if _, err := ParseCaptions("loud"); err == nil {
		t.Error("the flag's invalid value must fail")
	}
	for _, s := range []string{"", "auto", "on", "off"} {
		c, err := ParseCaptions(s)
		if err != nil || c.String() != s {
			t.Errorf("ParseCaptions(%q) = %v, %v", s, c, err)
		}
	}
}

func TestVoice(t *testing.T) {
	p := parse(t)
	if v := p.ResolveVoice(p.Scenes[0], "sv2", "d"); v != "sv" {
		t.Error(v)
	}
	if v := p.ResolveVoice(p.Scenes[1], "sv2", "d"); v != "pv" {
		t.Error(v)
	}
	q, _, _ := Parse([]byte("scenes:\n  - {id: a, narration: hi}\n"), "q.yaml")
	if v := q.ResolveVoice(q.Scenes[0], "sv2", "d"); v != "sv2" {
		t.Error(v)
	}
	if v := q.ResolveVoice(q.Scenes[0], "", "d"); v != "d" {
		t.Error(v)
	}
	if v := q.ResolveVoice(q.Scenes[0], "", ""); v != "" {
		t.Error(v)
	}
}

func TestVisualPos(t *testing.T) {
	p := parse(t)
	s := p.Scenes[0]
	if got := s.VisualPos("steps[1].pause"); got != (Pos{10, 60}) {
		t.Errorf("steps[1].pause at %v", got)
	}
	if got := s.VisualPos("heading"); got != (Pos{10, 15}) {
		t.Errorf("heading at %v", got)
	}
	if got := s.VisualPos("missing"); got.Line != 10 {
		t.Errorf("missing at %v", got)
	}
	if got := p.Scenes[1].VisualPos("x"); got != p.Scenes[1].Pos {
		t.Errorf("no visual at %v", got)
	}
}
