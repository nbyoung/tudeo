package takes

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nbyoung/tudeo/internal/config"
	"github.com/nbyoung/tudeo/internal/cut"
	"github.com/nbyoung/tudeo/internal/narrate"
	"github.com/nbyoung/tudeo/internal/piece"
	_ "github.com/nbyoung/tudeo/internal/proxy"
	"github.com/nbyoung/tudeo/internal/workspace"
)

// bench is a workspace with a piece, a media root and a synthesiser that a marker file makes fail.
type bench struct {
	t     *testing.T
	root  string // the workspace
	media string // the media root
	out   string
	cfg   config.Config
	p     *piece.Piece
	ws    workspace.Workspace
}

const benchPiece = `piece: demo
voice: v1
pad: 0.3s
scenes:
  - { id: title, form: text, visual: { heading: One }, narration: "Scene number one says hello there." }
  - { id: task, form: text, visual: { heading: Two }, narration: "Scene number two says hello there." }
  - { id: quiet, form: text, visual: { heading: Three } }
`

func newBench(t *testing.T) *bench {
	t.Helper()
	needFFmpeg(t)
	root := t.TempDir()
	fake, _ := filepath.Abs("../../testdata/fake-synth.sh")
	synth := filepath.Join(root, "synth.sh")
	script := "#!/bin/sh\n[ -e " + filepath.Join(root, "fail") + " ] && { echo 'the synthesiser is down' >&2; exit 1; }\nexec " + fake + " \"$@\"\n"
	if err := os.WriteFile(synth, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	b := &bench{t: t, root: root, media: filepath.Join(root, "mediaroot"), out: filepath.Join(root, "cuts")}
	b.cfg = config.Config{Synth: synth + " {out}", VoicesDir: "/voices", DefaultVoice: "v1", MediaRoot: b.media}
	os.MkdirAll(filepath.Join(root, "pieces"), 0o755)
	os.WriteFile(filepath.Join(root, "programme.yaml"), []byte("programme: demo\nlanguage: 1\n"), 0o644)
	b.write(benchPiece)
	return b
}

func (b *bench) write(yaml string) {
	b.t.Helper()
	path := filepath.Join(b.root, "pieces", "demo.yaml")
	os.WriteFile(path, []byte(yaml), 0o644)
	p, _, err := piece.Load(path)
	if err != nil {
		b.t.Fatal(err)
	}
	b.p = p
	b.ws, _ = workspace.Find(path, b.root)
}

func (b *bench) takesDir() string { return filepath.Join(b.media, "demo", "takes", "demo") }

func (b *bench) load() (*Set, []piece.Warning) {
	b.t.Helper()
	series, _ := b.ws.Series(b.p.Name, b.p.Series, workspace.Place{File: b.p.File, Pos: b.p.Pos, SeriesPos: b.p.SeriesPos})
	set, w, err := Load(b.cfg, b.ws, b.p, series, filepath.Join(b.out, ".cache", "narration"))
	if err != nil {
		b.t.Fatal(err)
	}
	return set, w
}

func (b *bench) record(entries ...Entry) {
	b.t.Helper()
	if err := (&Record{Entries: entries}).Save(b.p); err != nil {
		b.t.Fatal(err)
	}
}

func (b *bench) cut(o cut.Options) (cut.Result, error) {
	b.t.Helper()
	set, _ := b.load()
	o.Out, o.Config = b.out, b.cfg
	ff := needFFmpeg(b.t)
	o.Source = set.Selector(ff, narrate.Synth{Template: b.cfg.Synth, VoicesDir: b.cfg.VoicesDir, FFmpeg: ff})
	return cut.Run(context.Background(), b.p, b.ws, o)
}

func (b *bench) take(name string) string {
	b.t.Helper()
	os.MkdirAll(b.takesDir(), 0o755)
	path := filepath.Join(b.takesDir(), name)
	audio(b.t, path, 2, -12, 0.6, 0.6)
	return path
}

func msgs(ws []piece.Warning) string {
	var out []string
	for _, w := range ws {
		out = append(out, w.Msg)
	}
	return strings.Join(out, "\n")
}

// T7: Load and Selector.
func TestSelector(t *testing.T) {
	b := newBench(t)
	ff := needFFmpeg(t)
	synth := narrate.Synth{Template: b.cfg.Synth, FFmpeg: ff}
	b.take("title.1.wav")
	b.take("task.1.wav")
	b.take("task.2.wav")
	b.record(
		Entry{Scene: "title", Take: "title.1.wav", Text: "Scene number one says hello there."},
		Entry{Scene: "task", Take: "task.1.wav", Text: "Scene number two says goodbye there."},
	)
	set, warns := b.load()
	if len(warns) != 0 {
		t.Errorf("load warnings: %v", warns)
	}
	var got []string
	warn := func(m string) { got = append(got, m) }
	sel := set.Selector(ff, synth)
	n := func(scene, text string) narrate.Narration {
		return narrate.Narration{Piece: "demo", Scene: scene, Text: text, Voice: "v1"}
	}
	// A fitting take.
	if src := sel(n("title", "scene number one says hello there"), warn); src.Synthetic() || len(got) != 0 {
		t.Errorf("fitting take: %T, warnings %v", src, got)
	}
	// A rebound take fits the words it was rebound to.
	set.Record.Entries[0].Rebound = true
	if src := sel(n("title", "Scene number one says hello there."), warn); src.Synthetic() {
		t.Error("a rebound take serves the synthetic voice")
	}
	// A stale take falls back with a warning and both remedies for the failing synthesiser.
	src := sel(n("task", "Scene number two says hello there."), warn)
	fb, ok := src.(Fallback)
	if !ok || !src.Synthetic() || len(got) != 1 || !strings.Contains(got[0], "words changed") || !strings.Contains(got[0], "task.1.wav") {
		t.Errorf("stale take: %T, warnings %v", src, got)
	}
	if ok && fb.Remedy != "record task.3, or keep the take with `tudeo voice --rebind task`" {
		t.Errorf("remedy %q", fb.Remedy)
	}
	// A scene with no take and no record entry draws nothing; an unplaced file warns.
	got = nil
	b.take("quiet.1.wav") // a stray: the scene has no narration
	if src := sel(n("quiet", ""), warn); !src.Synthetic() || len(got) != 0 {
		t.Errorf("silent scene: %v", got)
	}
	set.Record.Entries = set.Record.Entries[:1]
	if src := sel(n("task", "Scene number two says hello there."), warn); !src.Synthetic() || len(got) != 1 || !strings.Contains(got[0], "tudeo voice") {
		t.Errorf("unplaced file: %v", got)
	}
	// A vanished file and a file without audio fall back with a warning.
	got = nil
	os.Remove(filepath.Join(b.takesDir(), "title.1.wav"))
	if src := sel(n("title", "Scene number one says hello there."), warn); !src.Synthetic() || len(got) != 1 || !strings.Contains(got[0], "title.1.wav") {
		t.Errorf("vanished file: %T %v", src, got)
	}
	got = nil
	os.WriteFile(filepath.Join(b.takesDir(), "title.1.wav"), []byte("not audio"), 0o644)
	if src := sel(n("title", "Scene number one says hello there."), warn); !src.Synthetic() || len(got) != 1 || !strings.Contains(got[0], "no audio") {
		t.Errorf("no audio: %T %v", src, got)
	}
	// Missing takes directory, missing media root and no media name: one warning with bindings, none without.
	os.RemoveAll(b.takesDir())
	if _, w := b.load(); len(w) != 1 || w[0].File != RecordPath(b.p) {
		t.Errorf("missing takes directory: %v", w)
	}
	b.cfg.MediaRoot = ""
	if _, w := b.load(); len(w) != 1 || !strings.Contains(w[0].Msg, "media_root") {
		t.Errorf("no media root: %v", w)
	}
	b.cfg.MediaRoot = filepath.Join(b.root, "nowhere")
	if _, w := b.load(); len(w) != 1 || !strings.Contains(w[0].Msg, "does not exist") {
		t.Errorf("missing media root: %v", w)
	}
	b.cfg.MediaRoot = b.media
	os.Remove(filepath.Join(b.root, "programme.yaml"))
	b.write(benchPiece)
	if _, w := b.load(); len(w) != 1 || !strings.Contains(w[0].Msg, "media name") {
		t.Errorf("no media name: %v", w)
	}
	os.WriteFile(filepath.Join(b.root, "programme.yaml"), []byte("programme: demo\nlanguage: 1\n"), 0o644)
	b.write(benchPiece)
	os.Remove(RecordPath(b.p))
	b.cfg.MediaRoot = ""
	if _, w := b.load(); len(w) != 0 {
		t.Errorf("no record, no media root: %v", w)
	}
	b.cfg.MediaRoot = b.media
	if _, w := b.load(); len(w) != 0 {
		t.Errorf("no record, no takes directory: %v", w)
	}
	// A malformed record warns and the synthetic voice reads everywhere.
	os.WriteFile(RecordPath(b.p), []byte("piece: ["), 0o644)
	if set, w := b.load(); len(w) != 1 || len(set.Record.Entries) != 0 {
		t.Errorf("malformed record: %v", w)
	}
}

// T8: a stale take with a failing synthesiser is an error naming the take and both remedies; with the synthetic
// narration cached, the cut succeeds.
func TestStaleWithoutSynthesiser(t *testing.T) {
	b := newBench(t)
	b.take("title.1.wav")
	b.record(Entry{Scene: "title", Take: "title.1.wav", Text: "Other words entirely."})
	os.WriteFile(filepath.Join(b.root, "fail"), nil, 0o644)
	_, err := b.cut(cut.Options{Jobs: 1}) // one worker, so that the stale scene fails first
	if err == nil {
		t.Fatal("the cut succeeded with a stale take and no synthesiser")
	}
	for _, want := range []string{"title", "title.1.wav", "no longer fits", "synthesiser failed", "record title.2", "tudeo voice --rebind title"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("the error lacks %q: %v", want, err)
		}
	}
	os.Remove(filepath.Join(b.root, "fail"))
	if _, err := b.cut(cut.Options{}); err != nil {
		t.Fatal(err) // the synthesiser makes the narration
	}
	os.WriteFile(filepath.Join(b.root, "fail"), nil, 0o644)
	res, err := b.cut(cut.Options{})
	if err != nil {
		t.Fatalf("with the synthetic narration cached: %v", err)
	}
	if !strings.Contains(msgs(res.Warnings), "words changed") {
		t.Errorf("warnings: %v", res.Warnings)
	}
}

// T19: a cut with takes.
func TestCutWithTakes(t *testing.T) {
	b := newBench(t)
	ff := needFFmpeg(t)
	first, err := b.cut(cut.Options{})
	if err != nil {
		t.Fatal(err)
	}
	if first.Synthesised != 2 || !first.Scenes[0].Synthetic {
		t.Fatalf("the synthetic cut: %+v", first)
	}
	// Place one take.
	path := b.take("title.1.wav")
	b.record(Entry{Scene: "title", Take: "title.1.wav", Text: "Scene number one says hello there."})
	res, err := b.cut(cut.Options{})
	if err != nil {
		t.Fatal(err)
	}
	if res.Synthesised != 1 || res.Rendered != 1 || res.Cached != 2 {
		t.Errorf("placing one take re-cut %d narrations and %d segments, kept %d", res.Synthesised, res.Rendered, res.Cached)
	}
	pl := res.Scenes[0]
	if pl.Synthetic || !res.Scenes[1].Synthetic {
		t.Errorf("placements %+v", res.Scenes)
	}
	digest, _ := Digest(path)
	key := Take{Digest: digest}.Key(narrate.Narration{})
	levelled := filepath.Join(b.out, ".cache", "narration", key+".wav")
	want, err := ff.AudioDuration(context.Background(), levelled)
	if err != nil {
		t.Fatalf("the narration cache lacks the levelled take %s: %v", key, err)
	}
	if d := pl.Narration - want; d > 5e6 || d < -5e6 {
		t.Errorf("narration %v, levelled take %v", pl.Narration, want)
	}
	if _, ok := LoadMeasurement(filepath.Join(b.out, ".cache", "narration"), key); !ok {
		t.Error("no measurement beside the levelled take")
	}
	if seg := probeDuration(t, res.Path); seg < pl.Hold {
		t.Errorf("the cut lasts %v, the first hold %v", seg, pl.Hold)
	}
	// A take file without a binding warns that tudeo voice has not placed it.
	b.take("task.1.wav")
	res, err = b.cut(cut.Options{})
	if err != nil || !strings.Contains(msgs(res.Warnings), "task.1.wav is not placed") {
		t.Errorf("unplaced: %v, %v", err, msgs(res.Warnings))
	}
}
