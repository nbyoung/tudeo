package cut

import (
	"context"
	"errors"
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/nbyoung/tudeo/internal/fonts"
	"github.com/nbyoung/tudeo/internal/narrate"
	"github.com/nbyoung/tudeo/internal/piece"
	"github.com/nbyoung/tudeo/internal/scene"
)

// testRenderer is a configurable renderer for the tests of the seam amendments. It draws a blank card.
type testRenderer struct {
	name     string
	known    []string // the top-level fields it knows
	probeErr error
	timed    bool
	fail     bool
	warn     [2]string     // path and message raised by every Render, when set
	clip     time.Duration // the visual's length, when set

	mu       sync.Mutex
	renders  int
	timing   *scene.Timing // what the last Render saw
	sawEarly bool          // a Check, Key or Timed call saw a Timing
}

func (r *testRenderer) Name() string { return r.name }

func (r *testRenderer) see(s scene.Scene) {
	if s.Timing != nil {
		r.mu.Lock()
		r.sawEarly = true
		r.mu.Unlock()
	}
}

func (r *testRenderer) Check(s scene.Scene) []string {
	r.see(s)
	var out []string
	for k := range s.Visual {
		known := false
		for _, f := range r.known {
			known = known || f == k
		}
		if !known {
			out = append(out, k)
		}
	}
	return out
}

func (r *testRenderer) Key(_ context.Context, s scene.Scene, _ scene.Env) (string, error) {
	r.see(s)
	return "k", nil
}

func (r *testRenderer) Timed(s scene.Scene) bool { r.see(s); return r.timed }

func (r *testRenderer) Probe(context.Context, scene.Env) error { return r.probeErr }

func (r *testRenderer) Render(_ context.Context, s scene.Scene, env scene.Env) (scene.Output, error) {
	r.mu.Lock()
	r.renders++
	r.timing = s.Timing
	r.mu.Unlock()
	if r.warn[1] != "" {
		env.Warn(r.warn[0], r.warn[1])
	}
	if r.fail {
		return scene.Output{}, errors.New("the tool is missing")
	}
	path := filepath.Join(env.Work, "card.png")
	f, err := os.Create(path)
	if err != nil {
		return scene.Output{}, err
	}
	defer f.Close()
	return scene.Output{Path: path, Duration: r.clip}, png.Encode(f, image.NewGray(image.Rect(0, 0, 1920, 1080)))
}

func (r *testRenderer) count() int { r.mu.Lock(); defer r.mu.Unlock(); return r.renders }

func register(t *testing.T, form string, f scene.Fidelity, r scene.Renderer) {
	t.Helper()
	scene.Register(form, f, r)
	t.Cleanup(func() { scene.Unregister(form, f) })
}

func hasWarning(r Result, line int, sub string) bool {
	for _, w := range r.Warnings {
		if (line == 0 || w.Line == line) && strings.Contains(w.Msg, sub) {
			return true
		}
	}
	return false
}

// T25: a renderer whose probe fails gives way to the next lower fidelity, with one warning per cut (S2).
func TestProbeFailureLowersFidelity(t *testing.T) {
	e := newEnv(t)
	final := &testRenderer{name: "pf-final/1", known: []string{"alpha"}, probeErr: errors.New("no tool")}
	sketch := &testRenderer{name: "pf-sketch/1", known: []string{"alpha"}}
	register(t, "zz-pf", scene.Final, final)
	register(t, "zz-pf", scene.Sketch, sketch)
	yaml := "piece: pf\nvoice: v\nscenes:\n"
	for _, id := range []string{"a", "b"} {
		yaml += "  - id: " + id + "\n    form: zz-pf\n    fidelity: final\n    visual: { alpha: " + id + " }\n    narration: Hello there friend.\n"
	}
	r := e.must(yaml, Options{})
	if final.count() != 0 || sketch.count() != 2 {
		t.Errorf("renders: final %d, sketch %d", final.count(), sketch.count())
	}
	n := 0
	for _, w := range r.Warnings {
		if strings.Contains(w.Msg, "pf-final/1 is unavailable") && strings.Contains(w.Msg, `"zz-pf"`) && strings.Contains(w.Msg, "sketch fidelity") {
			n++
		}
	}
	if n != 1 || len(r.Warnings) != 1 {
		t.Errorf("warnings %v", r.Warnings)
	}
	// The next cut warns again.
	if r = e.must(yaml, Options{}); len(r.Warnings) != 1 || r.Cached != 2 {
		t.Errorf("recut %+v", r)
	}
}

// T26: Timing reaches Render with cue times by word position, and is nil during Check, Key and Timed (S3).
func TestTimingReachesRender(t *testing.T) {
	e := newEnv(t)
	tr := &testRenderer{name: "tm/1", known: []string{"alpha"}, timed: true}
	register(t, "zz-tm", scene.Sketch, tr)
	narr := "One two [[first]] three four [[second]] five six seven eight."
	yaml := "piece: tm\nvoice: v\npad: 0.3s\nscenes:\n  - id: a\n    form: zz-tm\n    fidelity: sketch\n    visual: { alpha: 1 }\n    narration: " + `"` + narr + `"` + "\n"
	e.must(yaml, Options{})
	tm := tr.timing
	if tm == nil {
		t.Fatal("Render saw no Timing")
	}
	want := time.Duration(float64(len(piece.Speech(narr)))/15*float64(time.Second) + 0.5)
	if d := tm.Narration - want; d > 50*time.Millisecond || d < -50*time.Millisecond {
		t.Errorf("narration %v, want about %v", tm.Narration, want)
	}
	if tm.Hold != ceil30(tm.Narration+300*time.Millisecond) {
		t.Errorf("hold %v", tm.Hold)
	}
	// Eight spoken words: "first" follows two, "second" follows four.
	if got, w := tm.Cues["first"], ceil30(tm.Narration*2/8); got != w {
		t.Errorf("first at %v, want %v", got, w)
	}
	if got, w := tm.Cues["second"], ceil30(tm.Narration*4/8); got != w || len(tm.Cues) != 2 {
		t.Errorf("second at %v, want %v; cues %v", got, w, tm.Cues)
	}
	if tr.sawEarly {
		t.Error("Check, Key or Timed saw a Timing")
	}
	// A scene without narration has no length of its own: its hold is the pad, and it has no cues.
	e.must("piece: tm2\nvoice: v\npad: 0.3s\nscenes:\n  - id: a\n    form: zz-tm\n    fidelity: sketch\n    visual: { alpha: 1 }\n", Options{})
	if tm = tr.timing; tm.Narration != 0 || tm.Hold != 300*time.Millisecond || len(tm.Cues) != 0 {
		t.Errorf("silent timing %+v", tm)
	}
}

// T27: a fallback segment is cached under the proxy's key; the next cut retries and warns again (S8).
func TestFallbackKeysAsProxy(t *testing.T) {
	e := newEnv(t)
	bad := &testRenderer{name: "fb/1", known: []string{"describe"}, fail: true}
	register(t, "zz-fb", scene.Sketch, bad)
	withFid := "piece: fb\nvoice: v\nscenes:\n  - id: a\n    form: zz-fb\n    fidelity: sketch\n    visual: { describe: A diagram }\n    narration: Hello there friend.\n"
	r := e.must(withFid, Options{})
	if !hasWarning(r, 4, "renderer fb/1 failed") || bad.count() != 1 {
		t.Fatalf("first cut: %d renders, warnings %v", bad.count(), r.Warnings)
	}
	r = e.must(withFid, Options{})
	if !hasWarning(r, 4, "renderer fb/1 failed") || bad.count() != 2 || r.Rendered != 1 {
		t.Errorf("second cut: %d renders, %+v", bad.count(), r)
	}
	// The segment sits under the visual key the proxy renderer yields for this scene.
	want := visualKey(visualInput{ID: "a", Fidelity: "sketch", Form: "zz-fb", Visual: map[string]any{"describe": "A diagram"},
		Renderer: "proxy/1", Delivers: "proxy", Fonts: fonts.Digest()})
	keys, err := os.ReadFile(filepath.Join(e.out, ".cache", "pieces", "fb.keys"))
	if err != nil || !strings.Contains(string(keys), "visual "+want+"\n") {
		t.Errorf("keys %q, want visual %s (%v)", keys, want, err)
	}
}

// T27 (cards): scenes of one form and visual block, or of none, get a card each, and the requested fidelity
// reaches the card (S12).
func TestProxyCardsKeyOnIDAndFidelity(t *testing.T) {
	e := newEnv(t)
	head := "piece: pc\nvoice: v\nscenes:\n"
	sc := func(id, fid, visual string) string {
		s := "  - id: " + id + "\n    form: vector\n"
		if fid != "" {
			s += "    fidelity: " + fid + "\n"
		}
		return s + visual + "    narration: Hello there friend.\n"
	}
	same := "    visual: { describe: A diagram }\n"
	cards := func() int { return countFiles(t, filepath.Join(e.out, ".cache", "visuals")) / 2 }
	for _, v := range []string{same, ""} {
		r := e.must(head+sc("a", "", v)+sc("b", "", v), Options{})
		if r.Rendered != 2 || cards() != 2 {
			t.Fatalf("two ids: %+v, %d cards", r, cards())
		}
		// A renamed scene gets a new card.
		r = e.must(head+sc("a", "", v)+sc("c", "", v), Options{})
		if r.Rendered != 1 || r.Cached != 1 || cards() != 2 {
			t.Errorf("renamed: %+v, %d cards", r, cards())
		}
		// A changed requested fidelity re-renders the card of that scene alone.
		r = e.must(head+sc("a", "sketch", v)+sc("c", "", v), Options{})
		if r.Rendered != 1 || r.Cached != 1 {
			t.Errorf("fidelity: %+v", r)
		}
		if !strings.Contains(e.logs.String(), "1/2 a") || strings.Contains(e.logs.String(), "re-encoded") {
			t.Errorf("log:\n%s", e.logs.String())
		}
	}
}

// T28: a cut that reuses a cached entry repeats its warnings at the scene's current position (S9).
func TestStoredWarningsRepeat(t *testing.T) {
	e := newEnv(t)
	wr := &testRenderer{name: "wn/1", known: []string{"alpha"}, warn: [2]string{"alpha", "alpha looks odd"}}
	register(t, "zz-wn", scene.Sketch, wr)
	scene1 := "  - id: a\n    form: zz-wn\n    fidelity: sketch\n    visual:\n      alpha: 1\n    narration: Hello there friend.\n"
	head := "piece: wn\nvoice: v\nscenes:\n"
	r := e.must(head+scene1, Options{})
	if !hasWarning(r, 8, "alpha looks odd") || wr.count() != 1 {
		t.Fatalf("first: %d renders, %v", wr.count(), r.Warnings)
	}
	// Unchanged: the segment is cached, and the warning returns.
	r = e.must(head+scene1, Options{})
	if r.Cached != 1 || wr.count() != 1 || !hasWarning(r, 8, "alpha looks odd") {
		t.Errorf("cached: %d renders, %+v", wr.count(), r)
	}
	// Moved down by a new first scene: the same warning at the new line, from the cached visual.
	r = e.must(head+"  - id: z\n    form: text\n    visual: { heading: Z }\n"+scene1, Options{})
	if wr.count() != 1 || !hasWarning(r, 11, "alpha looks odd") || hasWarning(r, 8, "alpha looks odd") {
		t.Errorf("moved: %d renders, %v", wr.count(), r.Warnings)
	}
	// A narration edit re-encodes the segment and still repeats it.
	r = e.must(head+strings.Replace(scene1, "friend", "neighbour", 1), Options{})
	if wr.count() != 1 || r.Rendered != 1 || !hasWarning(r, 8, "alpha looks odd") {
		t.Errorf("edited: %d renders, %+v", wr.count(), r)
	}
	// Pruning removes the warnings with their entry: a different visual leaves one visual and its record behind.
	cache := filepath.Join(e.out, ".cache", "visuals")
	e.must(head+strings.Replace(scene1, "alpha: 1", "alpha: 2", 1), Options{})
	if n := countFiles(t, cache); n != 2 {
		t.Errorf("visuals dir holds %d files, want a card and its record", n)
	}
}

// T29: a selector's warning reaches the result with the scene's position (S10).
func TestSourceWarnings(t *testing.T) {
	e := newEnv(t)
	synth := narrate.Synth{Template: e.cfg.Synth, VoicesDir: e.cfg.VoicesDir, FFmpeg: needFFmpeg(t)}
	src := func(n narrate.Narration, warn func(string)) narrate.Source {
		warn("take of " + n.Scene + " is stale")
		return synth
	}
	yaml := scenes("sw", 2, narrOf)
	for i := 0; i < 2; i++ { // selection happens while the cut plans, so it warns on every cut
		r := e.must(yaml, Options{Source: src})
		if len(r.Warnings) != 2 || !hasWarning(r, 5, "take of s0 is stale") || !hasWarning(r, 9, "take of s1 is stale") {
			t.Errorf("cut %d: %v", i, r.Warnings)
		}
	}
}

// T30: a narration edit re-encodes the segment of an untimed visual without rendering the visual, and re-renders a
// timed one (S12).
func TestNarrationEditAndVisualCache(t *testing.T) {
	e := newEnv(t)
	plain := &testRenderer{name: "ut/1", known: []string{"alpha"}}
	timed := &testRenderer{name: "ti/1", known: []string{"alpha"}, timed: true}
	register(t, "zz-ut", scene.Sketch, plain)
	register(t, "zz-ti", scene.Sketch, timed)
	yaml := "piece: vc\nvoice: v\nscenes:\n" +
		"  - id: a\n    form: zz-ut\n    fidelity: sketch\n    visual: { alpha: 1 }\n    narration: Hello there friend.\n" +
		"  - id: b\n    form: zz-ti\n    fidelity: sketch\n    visual: { alpha: 1 }\n    narration: Hello there friend.\n"
	e.must(yaml, Options{})
	if plain.count() != 1 || timed.count() != 1 {
		t.Fatalf("cold: %d, %d", plain.count(), timed.count())
	}
	r := e.must(yaml, Options{})
	if r.Cached != 2 || plain.count() != 1 || timed.count() != 1 {
		t.Fatalf("warm: %+v", r)
	}
	r = e.must(strings.ReplaceAll(yaml, "friend", "neighbour"), Options{})
	if r.Rendered != 2 || plain.count() != 1 || timed.count() != 2 {
		t.Errorf("edit: %+v; renders %d, %d", r, plain.count(), timed.count())
	}
	if log := e.logs.String(); !strings.Contains(log, "re-encoded") || strings.Count(log, "rendered") != 1 {
		t.Errorf("log:\n%s", log)
	}
}

// T13: the cut's placements: starts equal the sum of earlier holds; a clip longer than its narration moves the next
// scene's start; a re-cut with every segment cached gives the same placements; a second Lock fails at once.
func TestPlacements(t *testing.T) {
	e := newEnv(t)
	long := &testRenderer{name: "pl-long/1", known: []string{"alpha"}, clip: 5 * time.Second}
	short := &testRenderer{name: "pl-short/1", known: []string{"alpha"}}
	register(t, "zz-long", scene.Sketch, long)
	register(t, "zz-short", scene.Sketch, short)
	yaml := "piece: placed\nvoice: v\npad: 0.3s\nscenes:\n"
	for i, form := range []string{"zz-long", "zz-short", "zz-short"} {
		yaml += fmt.Sprintf("  - id: s%d\n    form: %s\n    fidelity: sketch\n    visual: { alpha: 1 }\n    narration: %q\n", i, form, narrOf(i))
	}
	first := e.must(yaml, Options{})
	if len(first.Scenes) != 3 {
		t.Fatalf("placements: %+v", first.Scenes)
	}
	var start time.Duration
	for i, pl := range first.Scenes {
		if pl.Start != start || pl.ID != fmt.Sprintf("s%d", i) || !pl.Synthetic || pl.Narration <= 0 {
			t.Errorf("placement %d = %+v, want start %v", i, pl, start)
		}
		if pl.Hold < pl.Narration || pl.Hold != ceil30(pl.Hold) {
			t.Errorf("placement %d hold %v for narration %v", i, pl.Hold, pl.Narration)
		}
		start += pl.Hold
	}
	if d := first.Duration - start; d > time.Second/10 || d < -time.Second/10 {
		t.Errorf("duration %v, holds sum to %v", first.Duration, start)
	}
	if first.Scenes[0].Hold < 5*time.Second+300*time.Millisecond {
		t.Errorf("the clip's length leaves hold %v, narration %v", first.Scenes[0].Hold, first.Scenes[0].Narration)
	}
	if first.Scenes[1].Start != first.Scenes[0].Hold {
		t.Errorf("the next scene starts at %v, the clip scene held %v", first.Scenes[1].Start, first.Scenes[0].Hold)
	}
	again := e.must(yaml, Options{})
	if again.Cached != 3 || again.Rendered != 0 {
		t.Fatalf("re-cut %+v", again)
	}
	for i := range first.Scenes {
		if first.Scenes[i] != again.Scenes[i] {
			t.Errorf("scene %d: %+v then %+v", i, first.Scenes[i], again.Scenes[i])
		}
	}
	unlock, err := Lock(e.out)
	if err != nil {
		t.Fatal(err)
	}
	defer unlock()
	if _, err := Lock(e.out); err == nil || !strings.Contains(err.Error(), e.out) {
		t.Errorf("second lock: %v", err)
	}
}
