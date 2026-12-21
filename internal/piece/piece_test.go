package piece

import (
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"
)

const src = `
piece: x
voice: pv
pad: 1s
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
	b, _, _ := Parse([]byte("pad: 3s\nscenes:\n  - {id: a, pad: soon, narration: hi}\n"), "b.yaml")
	if d := b.ResolvePad(b.Scenes[0]); d != 3*time.Second || !reflect.DeepEqual(b.Ignored, []string{"/scenes/0/pad"}) {
		t.Errorf("bad scene pad: %v %v", d, b.Ignored)
	}
	c, _, _ := Parse([]byte("pad: -1s\nscenes:\n  - {id: a, narration: hi}\n"), "c.yaml")
	if d := c.ResolvePad(c.Scenes[0]); d != DefaultPad || !reflect.DeepEqual(c.Ignored, []string{"/pad"}) {
		t.Errorf("bad piece pad: %v %v", d, c.Ignored)
	}
	z, _, _ := Parse([]byte("pad: 0s\nscenes:\n  - {id: a, narration: hi}\n"), "z.yaml")
	if d := z.ResolvePad(z.Scenes[0]); d != 0 {
		t.Errorf("zero pad %v", d)
	}
}

// T4: Speech on cues, whitespace and markers at the edges.
func TestSpeech(t *testing.T) {
	cases := []struct{ in, speech string }{
		{"Ask, and [[queue]] it answers.", "Ask, and it answers."},
		{"[[start]] Hello  \n world [[end]]", "Hello world"},
		{"[[a]][[b]]", ""},
		{"  ", ""},
		{"no cue", "no cue"},
		{"one[[x]]two", "onetwo"},
	}
	for _, c := range cases {
		if got := Speech(c.in); got != c.speech {
			t.Errorf("Speech(%q) = %q, want %q", c.in, got, c.speech)
		}
	}
}

// S15: a `captions` field is an unknown field, at the piece and the scene level, and the cut ignores it. The schemas
// report it; the decoder only lists its location.
func TestCaptionsIsUnknown(t *testing.T) {
	p, w, err := Parse([]byte("captions: on\nscenes:\n  - {id: a, captions: off, narration: hi}\n"), "r.yaml")
	if err != nil || len(w) != 0 {
		t.Fatal(err, w)
	}
	if want := []string{"/captions", "/scenes/0/captions"}; !reflect.DeepEqual(p.Ignored, want) {
		t.Errorf("Ignored %v, want %v", p.Ignored, want)
	}
}

// T15 (decoder): every error of a piece, not the first, in document order, and no piece.
func TestEveryError(t *testing.T) {
	src := "piece: a/b\nscenes:\n  - form: text\n  - nothing\n  - {id: x, form: text}\n  - {id: x, form: text}\n"
	p, _, err := Parse([]byte(src), "e.yaml")
	var es *Errors
	if p != nil || !errors.As(err, &es) || len(es.List) != 4 {
		t.Fatalf("piece %v, errors %v", p, err)
	}
	want := []string{
		`e.yaml:1:8: the piece name "a/b" holds a path separator or starts with a dot`,
		"e.yaml:3:5: a scene has no `id`",
		"e.yaml:4:5: a scene is not a mapping",
		`e.yaml:6:10: scene id "x" repeats the scene at e.yaml:5:5`,
	}
	if got := strings.Split(err.Error(), "\n"); !reflect.DeepEqual(got, want) {
		t.Errorf("errors\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

// A piece name outside the name pattern falls back to the file's base name, and its location is listed.
func TestNameFallback(t *testing.T) {
	p, _, err := Parse([]byte("piece: Upper\nscenes:\n  - {id: a, narration: hi}\n"), "dir/the-file.yaml")
	if err != nil || p.Name != "the-file" || !reflect.DeepEqual(p.Ignored, []string{"/piece"}) {
		t.Errorf("name %q ignored %v err %v", p.Name, p.Ignored, err)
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
	if got := s.VisualPos("steps[1].pause"); got != (Pos{9, 60}) {
		t.Errorf("steps[1].pause at %v", got)
	}
	if got := s.VisualPos("heading"); got != (Pos{9, 15}) {
		t.Errorf("heading at %v", got)
	}
	if got := s.VisualPos("missing"); got.Line != 9 {
		t.Errorf("missing at %v", got)
	}
	if got := p.Scenes[1].VisualPos("x"); got != p.Scenes[1].Pos {
		t.Errorf("no visual at %v", got)
	}
}

// T1: Fold and FoldDigest over a table.
func TestFold(t *testing.T) {
	same := []struct{ a, b string }{
		{"Hello, world.", "hello world"},
		{"The plan [[one]] lives\nin Git!", "the plan lives in git"},
		{"“Quoted” words —", "quoted words"},
		{"the project’s plan", "the project's plan"},
		{"the project‘s plan", "the project's plan"},
		{"the projectʼs plan", "the project's plan"},
		{"one - two", "one two"},
		{"Wait... what?!", "wait what"},
		{"  spaced \t out  ", "spaced out"},
		{"Version 3.", "version 3"},
	}
	for _, c := range same {
		if Fold(c.a) != Fold(c.b) {
			t.Errorf("Fold(%q) = %q, Fold(%q) = %q", c.a, Fold(c.a), c.b, Fold(c.b))
		}
		if FoldDigest(c.a) != FoldDigest(c.b) {
			t.Errorf("FoldDigest differs for %q and %q", c.a, c.b)
		}
	}
	for _, c := range []struct{ a, want string }{
		{"don't", "don't"},
		{"v0.5.0.", "v0.5.0"},
		{"The dot-tableaux file", "the dot-tableaux file"},
		{"— … —", ""},
		{"one — two", "one two"},
		{"[[x]] Three", "three"},
	} {
		if got := Fold(c.a); got != c.want {
			t.Errorf("Fold(%q) = %q, want %q", c.a, got, c.want)
		}
	}
	for _, c := range []struct{ a, b string }{
		{"don't", "dont"},
		{"one two", "one three"},
		{"3 apples", "three apples"},
	} {
		if Fold(c.a) == Fold(c.b) {
			t.Errorf("Fold treats %q and %q as one", c.a, c.b)
		}
	}
	if d := FoldDigest("Hello"); len(d) != 8 || d != FoldDigest("hello!") {
		t.Errorf("FoldDigest = %q", d)
	}
}
