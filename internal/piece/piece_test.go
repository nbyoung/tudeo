package piece

import (
	"strings"
	"testing"
	"time"
)

const src = `
piece: x
voice: pv
pad: 1s
title: T
series: s
estimate: 1m
sources: [{id: a}]
bogus: 1
scenes:
  - id: a
    form: text
    visual: { heading: H, nope: 1 }
    narration: "Ask, and [[queue]] it answers.\n  Then more."
    voice: sv
    pad: 2s
    fidelity: proxy
    odd: 1
  - id: b
    form: text
    visual: { heading: H }
    narration: hi
  - id: c
    form: text
    pad: 0.25s
    narration: hi
`

func load(t *testing.T) (*Piece, []string) {
	t.Helper()
	p, w, err := Parse([]byte(src))
	if err != nil {
		t.Fatal(err)
	}
	return p, w
}

func TestVoiceResolution(t *testing.T) {
	p, _ := load(t)
	if v := p.ResolveVoice(p.Scenes[0], "cfg"); v != "sv" {
		t.Errorf("scene voice: got %s", v)
	}
	if v := p.ResolveVoice(p.Scenes[1], "cfg"); v != "pv" {
		t.Errorf("piece voice: got %s", v)
	}
	p.Voice = ""
	if v := p.ResolveVoice(p.Scenes[1], "cfg"); v != "cfg" {
		t.Errorf("configured default: got %s", v)
	}
}

func TestPadResolution(t *testing.T) {
	p, _ := load(t)
	want := []time.Duration{2 * time.Second, time.Second, 250 * time.Millisecond}
	for i, w := range want {
		if d, err := p.ResolvePad(p.Scenes[i]); err != nil || d != w {
			t.Errorf("scene %d: got %v, %v; want %v", i, d, err, w)
		}
	}
	p.Pad = ""
	if d, _ := p.ResolvePad(p.Scenes[1]); d != 600*time.Millisecond {
		t.Errorf("default pad: got %v", d)
	}
}

func TestCuesStrippedFromSpeechKeptInCaption(t *testing.T) {
	p, _ := load(t)
	n := p.Scenes[0].Narration
	if s := Speech(n); strings.Contains(s, "[[") || s != "Ask, and it answers. Then more." {
		t.Errorf("speech: %q", s)
	}
	if c := Caption(n); !strings.Contains(c, "[[queue]]") {
		t.Errorf("caption lost the cue: %q", c)
	}
}

func TestUnknownFieldWarnings(t *testing.T) {
	p, w := load(t)
	if len(p.Scenes) != 3 {
		t.Fatalf("known fields were not read: %d scenes", len(p.Scenes))
	}
	got := strings.Join(w, "\n")
	for _, want := range []string{`piece: unknown field "bogus"`, `scene a: unknown field "odd"`, `scene a visual: unknown field "nope"`} {
		if !strings.Contains(got, want) {
			t.Errorf("missing warning %q in\n%s", want, got)
		}
	}
	if len(w) != 3 {
		t.Errorf("known fields must not warn; got %d warnings:\n%s", len(w), got)
	}
}
