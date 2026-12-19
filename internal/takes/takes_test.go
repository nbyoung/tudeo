package takes

import (
	"context"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/nbyoung/tudeo/internal/media"
	"github.com/nbyoung/tudeo/internal/narrate"
	"github.com/nbyoung/tudeo/internal/piece"
)

func testPiece(t *testing.T) *piece.Piece {
	t.Helper()
	p, _, err := piece.Parse([]byte(`piece: demo
scenes:
  - { id: a, form: text, narration: "One two [[x]] three. Four five six." }
  - { id: b, form: text, narration: "Seven eight nine." }
  - { id: c, form: text }
`), filepath.Join(t.TempDir(), "demo.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestList(t *testing.T) {
	dir := t.TempDir()
	for _, n := range []string{"a.1.wav", "a.2.flac", "a.10.wav", "b.1.m4a", "notes.txt", "a.wav"} {
		os.WriteFile(filepath.Join(dir, n), nil, 0o644)
	}
	got, _ := List(dir)
	if len(got["a"]) != 3 || got["a"][2].Name != "a.10.wav" || len(got["b"]) != 1 {
		t.Errorf("List = %+v", got)
	}
	if m, err := List(filepath.Join(dir, "none")); m != nil || err != nil {
		t.Errorf("a missing directory gives %v, %v", m, err)
	}
}

func TestBind(t *testing.T) {
	p := testPiece(t)
	files := map[string][]File{"a": {{"a", 1, "a.1.wav"}, {"a", 2, "a.2.wav"}}}
	rec, sts, err := Bind(p, files, Record{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if b, _ := rec.Find("a"); b.Take != "a.2.wav" || b.Text != "One two three. Four five six." {
		t.Errorf("binding = %+v", b)
	}
	if sts[0].State != "placed" || sts[0].Next != "a.3" || sts[1].Next != "b.1" || sts[2].State != "silent" {
		t.Errorf("statuses = %+v", sts)
	}
	// --use pins the earlier attempt, and the pin survives a later run without it.
	rec, _, _ = Bind(p, files, rec, map[string]int{"a": 1})
	if b, _ := rec.Find("a"); b.Take != "a.1.wav" || !b.Pinned {
		t.Errorf("pinned binding = %+v", b)
	}
	files["a"] = append(files["a"], File{"a", 3, "a.3.wav"})
	rec, _, _ = Bind(p, files, rec, nil)
	if b, _ := rec.Find("a"); b.Take != "a.1.wav" {
		t.Errorf("the pin gave way to %s", b.Take)
	}
	if _, _, err := Bind(p, files, rec, map[string]int{"a": 9}); err == nil {
		t.Error("--use of a missing attempt succeeded")
	}
	// A changed script leaves the take stale; the same file keeps its words.
	p.Scenes[0].Narration = "Quite different words."
	_, sts, _ = Bind(p, files, rec, nil)
	if sts[0].State != "stale" {
		t.Errorf("state = %s, want stale", sts[0].State)
	}
	// Punctuation and case at word edges do not make a take stale.
	p.Scenes[0].Narration = "one TWO three! [[y]] four, five six"
	_, sts, _ = Bind(p, files, rec, nil)
	if sts[0].State != "placed" {
		t.Errorf("state = %s, want placed", sts[0].State)
	}
}

type fakeSource struct{}

func (fakeSource) Key(narrate.Narration) string                           { return "synth" }
func (fakeSource) Audio(context.Context, narrate.Narration, string) error { return nil }
func (fakeSource) Synthetic() bool                                        { return true }

func TestSelector(t *testing.T) {
	ff, err := media.Probe(context.Background())
	if err != nil {
		t.Skip("ffmpeg is absent")
	}
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "a.1.wav"), []byte("x"), 0o644)
	os.WriteFile(filepath.Join(dir, "b.1.wav"), []byte("y"), 0o644)
	rec := Record{Bindings: []Binding{{Scene: "a", Take: "a.1.wav", Text: "Hello, there."}}}
	var warns []string
	sel := Selector(ff, dir, rec, fakeSource{})
	warn := func(m string) { warns = append(warns, m) }
	if src := sel(narrate.Narration{Scene: "a", Text: "hello there"}, warn); src.Synthetic() || len(warns) != 0 {
		t.Errorf("a fitting take gives %T with warnings %v", src, warns)
	}
	if src := sel(narrate.Narration{Scene: "a", Text: "hello again"}, warn); !src.Synthetic() || len(warns) != 1 || !strings.Contains(warns[0], "words changed") {
		t.Errorf("a stale take gives %T with warnings %v", src, warns)
	}
	if src := sel(narrate.Narration{Scene: "b", Text: "x"}, warn); !src.Synthetic() || len(warns) != 2 || !strings.Contains(warns[1], "no binding") {
		t.Errorf("an unplaced take gives %T with warnings %v", src, warns)
	}
	if src := sel(narrate.Narration{Scene: "z", Text: "x"}, warn); !src.Synthetic() || len(warns) != 2 {
		t.Errorf("a scene without a take warned: %v", warns)
	}
}

func TestLevel(t *testing.T) {
	ff, err := media.Probe(context.Background())
	if err != nil {
		t.Skip("ffmpeg is absent")
	}
	ctx := context.Background()
	dir := t.TempDir()
	// A 1 s tone between 1.5 s and 1 s of silence, quiet: 5.5 s of source, 1 s of words.
	take := filepath.Join(dir, "take.wav")
	cmd := exec.Command("ffmpeg", "-hide_banner", "-loglevel", "error", "-y", "-f", "lavfi", "-i", "sine=frequency=300:duration=1:sample_rate=44100",
		"-af", "volume=-12dB,adelay=1500:all=1,apad=pad_dur=1", take)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	before, _ := os.ReadFile(take)
	out := filepath.Join(dir, "out.wav")
	if err := Level(ctx, take, out); err != nil {
		t.Fatal(err)
	}
	after, _ := os.ReadFile(take)
	if string(before) != string(after) {
		t.Error("Level changed the take")
	}
	d, err := ff.AudioDuration(ctx, out)
	if err != nil {
		t.Fatal(err)
	}
	if want := time.Second + 2*time.Duration(Margin*float64(time.Second)); math.Abs((d - want).Seconds()) > 0.15 {
		t.Errorf("trimmed length %v, want about %v", d, want)
	}
	log, err := ffmpegOut(ctx, "-i", out, "-af", "loudnorm=print_format=json", "-f", "null", "-")
	if err != nil {
		t.Fatal(err)
	}
	lufs, _, err := measured(log)
	if err != nil || math.Abs(lufs-TargetLUFS) > 1 {
		t.Errorf("levelled to %.1f LUFS (%v), want %.0f", lufs, err, TargetLUFS)
	}
	if a, b := (Take{Digest: "d1"}).Key(narrate.Narration{}), (Take{Digest: "d2"}).Key(narrate.Narration{}); a == b {
		t.Error("the key ignores the file's digest")
	}
}

func TestCaptions(t *testing.T) {
	scenes := Layout([]Timed{
		{ID: "a", Spoken: "Most project plans live somewhere other than the work they plan: a spreadsheet, a ticket tracker, a slide. Tableaux keeps it.", Narration: 10 * time.Second},
		{ID: "b", Spoken: "", Narration: 0},
		{ID: "c", Spoken: "Short one.", Synthetic: true, Narration: 2 * time.Second},
	}, []time.Duration{600 * time.Millisecond, 600 * time.Millisecond, 600 * time.Millisecond})
	if scenes[2].Start != time.Duration(math.Ceil(10.6*30))*time.Second/30+time.Duration(math.Ceil(0.6*30))*time.Second/30 {
		t.Errorf("scene c starts at %v", scenes[2].Start)
	}
	vtt := VTT("demo", scenes)
	if !strings.HasPrefix(vtt, "WEBVTT") || strings.Contains(vtt, "[[") || !strings.Contains(vtt, "a-1\n00:00:00.000 --> ") {
		t.Errorf("VTT = %q", vtt)
	}
	for _, line := range strings.Split(vtt, "\n") {
		if len(line) > 42 && !strings.HasPrefix(line, "NOTE") {
			t.Errorf("caption line of %d characters: %q", len(line), line)
		}
	}
	if !strings.Contains(vtt, "c-1\n") {
		t.Errorf("the short scene has no cue: %q", vtt)
	}
	p := testPiece(t)
	md := Transcript(p, scenes, 14*time.Second)
	if !strings.Contains(md, "**[0:00]** Most") || !strings.Contains(md, "† Short one.") && !strings.Contains(md, "**[0:11]**† Short one.") {
		t.Errorf("transcript = %q", md)
	}
}
