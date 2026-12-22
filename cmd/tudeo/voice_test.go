package main

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/nbyoung/tudeo/internal/audit"
	"github.com/nbyoung/tudeo/internal/cut"
	"github.com/nbyoung/tudeo/internal/media"
	"github.com/nbyoung/tudeo/internal/takes"
)

const voicePiece = `piece: demo
title: A demo piece
voice: v1
pad: 0.3s
sources:
  - { id: tab, commit: 1cabc00, paths: [README.md] }
scenes:
  - { id: title, form: text, visual: { heading: One }, narration: "Scene number one says hello there." }
  - { id: task, form: text, visual: { heading: Two }, narration: "Scene number two says hello there." }
  - { id: quiet, form: text, visual: { heading: Three } }
  - { id: close, form: text, visual: { heading: Four }, narration: "The plan lives in Git." }
`

type voiceBench struct {
	t          *testing.T
	root       string
	media      string
	piece      string
	configFile string
}

// stubSuggest replaces the audit suggestion for one test, and records whether each call may fetch.
func stubSuggest(t *testing.T, s audit.Suggestion) *[]bool {
	t.Helper()
	var calls []bool
	old := auditSuggest
	auditSuggest = func(_ context.Context, _ audit.Options, fetch bool) (audit.Suggestion, error) {
		calls = append(calls, fetch)
		return s, nil
	}
	t.Cleanup(func() { auditSuggest = old })
	return &calls
}

func newVoiceBench(t *testing.T) *voiceBench {
	t.Helper()
	if _, err := media.Probe(context.Background()); err != nil {
		t.Skip("no ffmpeg: ", err)
	}
	root := t.TempDir()
	fake, _ := filepath.Abs("../../testdata/fake-synth.sh")
	b := &voiceBench{t: t, root: root, media: filepath.Join(root, "media"), piece: filepath.Join(root, "pieces", "demo.yaml"), configFile: filepath.Join(root, "config.yaml")}
	os.MkdirAll(filepath.Join(root, "pieces"), 0o755)
	os.MkdirAll(b.media, 0o755)
	os.WriteFile(filepath.Join(root, "programme.yaml"), []byte("programme: demo\nlanguage: 1\nsources:\n  - { id: tab, url: https://example.org/tab }\n"), 0o644)
	os.WriteFile(b.piece, []byte(voicePiece), 0o644)
	b.config(fmt.Sprintf("synth: %s {out}\nvoices_dir: /voices\ndefault_voice: v1\nmedia_root: %s\n", fake, b.media))
	// No test fetches the piece's source or reaches the user's mirrors.
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	stubSuggest(t, audit.Suggestion{})
	return b
}

func (b *voiceBench) config(text string) {
	os.WriteFile(b.configFile, []byte(text), 0o644)
	b.t.Setenv("TUDEO_CONFIG", b.configFile)
}

func (b *voiceBench) takesDir() string { return filepath.Join(b.media, "demo", "takes", "demo") }

func (b *voiceBench) take(name string, dur float64) {
	b.t.Helper()
	os.MkdirAll(b.takesDir(), 0o755)
	out, err := exec.Command("ffmpeg", "-hide_banner", "-loglevel", "error", "-y", "-f", "lavfi", "-i", fmt.Sprintf("sine=frequency=300:duration=%g:sample_rate=44100", dur),
		"-af", "tremolo=f=5:d=0.6,volume=-12dB,adelay=500:all=1,apad=pad_dur=0.5", filepath.Join(b.takesDir(), name)).CombinedOutput()
	if err != nil {
		b.t.Fatalf("%v: %s", err, out)
	}
}

func (b *voiceBench) run(args ...string) (int, string, string) {
	b.t.Helper()
	var out, errb bytes.Buffer
	code := run(args, &out, &errb)
	return code, out.String(), errb.String()
}

// T17: tudeo voice through run.
func TestVoice(t *testing.T) {
	b := newVoiceBench(t)
	// Usage errors exit 2.
	for _, args := range [][]string{
		{"voice"}, {"voice", b.piece, "other.yaml"}, {"voice", b.piece, "--use", "title"}, {"voice", b.piece, "--use", "title.9"},
		{"voice", b.piece, "--rebind", "nope"}, {"voice", b.piece, "--accept", "quiet"}, {"voice", b.piece, "--bogus"},
	} {
		if code, _, errb := b.run(args...); code != 2 {
			t.Errorf("%v: exit %d, stderr %q", args, code, errb)
		}
	}
	// No media_root names the configuration file; a missing media root is an error.
	b.config("default_voice: v1\n")
	if code, _, errb := b.run("voice", b.piece); code != 1 || !strings.Contains(errb, b.configFile) || !strings.Contains(errb, "media_root") {
		t.Errorf("no media_root: %d %q", code, errb)
	}
	b.config("default_voice: v1\nmedia_root: " + filepath.Join(b.root, "unmounted") + "\n")
	if code, _, errb := b.run("voice", b.piece); code != 1 || !strings.Contains(errb, "unmounted") {
		t.Errorf("missing media root: %d %q", code, errb)
	}
	b.config(fmt.Sprintf("default_voice: v1\nmedia_root: %s\n", b.media))
	// The takes directory is created, and a run with no take reports each scene as waiting. The audit suggestion
	// precedes the recording, and voice fetches nothing (043c T17, D10).
	calls := stubSuggest(t, audit.Suggestion{Due: true, Reasons: []string{"no audit has run"}, Command: "tudeo audit x.yaml"})
	code, out, errb := b.run("voice", b.piece)
	if want := b.piece + ":1:1: note: an audit may be due: no audit has run; run tudeo audit x.yaml\n"; strings.Count(out, want) != 1 {
		t.Errorf("no suggestion %q:\n%s", want, out)
	}
	if len(*calls) != 1 || (*calls)[0] {
		t.Errorf("voice's calls of Suggest: %v", *calls)
	}
	if code != 0 {
		t.Fatalf("voice: %d %q %q", code, out, errb)
	}
	if st, err := os.Stat(b.takesDir()); err != nil || !st.IsDir() {
		t.Errorf("the takes directory: %v", err)
	}
	for _, want := range []string{"takes directory " + b.takesDir(), "record title.1", "record close.1", "silent", "placed 0 of 3 narrated scenes; narration final in 0 of 3"} {
		if !strings.Contains(out, want) {
			t.Errorf("the report lacks %q:\n%s", want, out)
		}
	}
	script := filepath.Join(b.root, "cuts", "demo.script.md")
	if data, err := os.ReadFile(script); err != nil || !strings.Contains(string(data), "title.1.<ext>") {
		t.Errorf("script: %v", err)
	}
	// Two takes: the report, the record, the levelled keys.
	b.take("title.1.wav", 2)
	b.take("task.1.flac", 2)
	os.WriteFile(filepath.Join(b.takesDir(), "readme.txt"), []byte("x"), 0o644)
	os.WriteFile(filepath.Join(b.takesDir(), "close.1.wav"), []byte("not audio"), 0o644)
	code, out, errb = b.run("voice", b.piece, "--accept", "title,close")
	if code != 0 {
		t.Fatalf("voice: %d %q %q", code, out, errb)
	}
	for _, want := range []string{"title.1.wav", "task.1.flac", "placed 2 of 3 narrated scenes; narration final in 2 of 3", "v1 accepted", "LUFS"} {
		if !strings.Contains(out, want) {
			t.Errorf("the report lacks %q:\n%s", want, out)
		}
	}
	for _, want := range []string{"readme.txt", "close.1.wav"} {
		if !strings.Contains(errb, want) {
			t.Errorf("no stray warning for %s: %q", want, errb)
		}
	}
	rec, _ := os.ReadFile(filepath.Join(b.root, "pieces", "demo.takes.yaml"))
	for _, want := range []string{"piece: demo", "take: title.1.wav", "final: true", "voice: v1", "take: task.1.flac"} {
		if !strings.Contains(string(rec), want) {
			t.Errorf("the record lacks %q:\n%s", want, rec)
		}
	}
	keys, _ := os.ReadFile(filepath.Join(b.root, "cuts", ".cache", "pieces", "demo.keys"))
	if n := strings.Count(string(keys), "narration "); n != 2 {
		t.Errorf("keys:\n%s", keys)
	}
	// An edit of the words leaves the take stale; the report and the warning say so; --rebind keeps it.
	edited := strings.Replace(voicePiece, "Scene number two says hello there.", "Scene number two says goodbye.", 1)
	os.WriteFile(b.piece, []byte(edited), 0o644)
	// A stale take is bound too: voice levels it where the cache lacks it, and reports its level (D10).
	narration := filepath.Join(b.root, "cuts", ".cache", "narration")
	if err := os.RemoveAll(narration); err != nil {
		t.Fatal(err)
	}
	code, out, errb = b.run("voice", b.piece)
	if !regexp.MustCompile(`task\s+task\.1\.flac\s+stale\s+-?[0-9.]+ LUFS`).MatchString(out) {
		t.Errorf("the stale row states no level:\n%s", out)
	}
	if wavs, _ := filepath.Glob(filepath.Join(narration, "*.wav")); len(wavs) != 2 {
		t.Errorf("levelled takes: %v", wavs)
	}
	if code != 0 || !strings.Contains(out, "stale") || !strings.Contains(out, "--rebind task") || !strings.Contains(errb, "no longer fits") {
		t.Errorf("stale: %d\n%s\n%s", code, out, errb)
	}
	code, out, _ = b.run("voice", b.piece, "--rebind", "task")
	if code != 0 || strings.Contains(out, "stale") || !strings.Contains(out, "rebound") {
		t.Errorf("rebind: %d\n%s", code, out)
	}
	// A held lock is an error naming the directory.
	hold := exec.Command("sh", "-c", "exec 9>>"+filepath.Join(b.root, "cuts", ".cache", "lock")+"; flock -n 9 && sleep 3")
	if _, err := exec.LookPath("flock"); err == nil {
		hold.Start()
		time.Sleep(500 * time.Millisecond)
		if code, _, errb := b.run("voice", b.piece); code != 1 || !strings.Contains(errb, filepath.Join(b.root, "cuts")) {
			t.Errorf("held lock: %d %q", code, errb)
		}
		hold.Process.Kill()
		hold.Wait()
	}
}

// placements cuts the bench's piece as publish does, from the cache, and returns each scene's place.
func (b *voiceBench) placements() []cut.Placement {
	b.t.Helper()
	ctx := context.Background()
	c, err := loadTakesContext(ctx, b.piece, "", io.Discard)
	if err != nil {
		b.t.Fatal(err)
	}
	set, _, err := takes.Load(c.cfg, c.ws, c.p, c.series, c.narrationCache())
	if err != nil {
		b.t.Fatal(err)
	}
	res, err := cut.Run(ctx, c.p, c.ws, cut.Options{Out: c.out, Config: c.cfg, Log: io.Discard, Source: set.Selector(c.ff, c.synth)})
	if err != nil || len(res.Scenes) == 0 || res.Rendered != 0 {
		b.t.Fatalf("the re-cut: %+v, %v", res, err)
	}
	return res.Scenes
}

// T18: tudeo publish end to end with the fake synthesiser and two generated takes.
func TestPublish(t *testing.T) {
	b := newVoiceBench(t)
	b.take("title.1.wav", 2)
	b.take("task.1.wav", 2)
	if code, _, errb := b.run("voice", b.piece, "--accept", "title"); code != 0 {
		t.Fatal(errb)
	}
	calls := stubSuggest(t, audit.Suggestion{Reasons: []string{"tab has no mirror"}, Notes: []string{"source tab: cannot fetch (no route)"}})
	code, out, errb := b.run("publish", b.piece, "--jobs", "2")
	// A fetch that fails is a note, and publish fetches and goes on (043c T18, D12; 3fac D14).
	for _, want := range []string{"note: source tab: cannot fetch (no route)", "note: cannot tell whether an audit is due: tab has no mirror"} {
		if !strings.Contains(out, want) {
			t.Errorf("publish lacks %q:\n%s", want, out)
		}
	}
	if len(*calls) != 1 || !(*calls)[0] {
		t.Errorf("publish's calls of Suggest: %v", *calls)
	}
	if code != 0 {
		t.Fatalf("publish: %d\n%s\n%s", code, out, errb)
	}
	dir := filepath.Join(b.root, "cuts", "publish", "demo")
	for _, n := range []string{"demo.mp4", "demo.vtt", "demo.transcript.md"} {
		if st, err := os.Stat(filepath.Join(dir, n)); err != nil || st.Size() == 0 {
			t.Errorf("%s: %v", n, err)
		}
	}
	if !strings.Contains(out, "narration final in 1 of 3; a synthetic voice reads 1") {
		t.Errorf("report:\n%s", out)
	}
	if strings.Count(out, "rendered") != 4 {
		t.Errorf("every segment renders afresh:\n%s", out)
	}
	ff, _ := media.Probe(context.Background())
	length, err := ff.Duration(context.Background(), filepath.Join(dir, "demo.mp4"))
	if err != nil {
		t.Fatal(err)
	}
	vtt, _ := os.ReadFile(filepath.Join(dir, "demo.vtt"))
	last := regexp.MustCompile(`--> (\d\d):(\d\d):(\d\d)\.(\d\d\d)`).FindAllStringSubmatch(string(vtt), -1)
	if len(last) == 0 {
		t.Fatalf("no cues:\n%s", vtt)
	}
	l := last[len(last)-1]
	var h, m, s, ms int
	fmt.Sscan(l[1], &h)
	fmt.Sscan(l[2], &m)
	fmt.Sscan(l[3], &s)
	fmt.Sscan(strings.TrimLeft(l[4], "0")+"0", &ms)
	end := time.Duration(h)*time.Hour + time.Duration(m)*time.Minute + time.Duration(s)*time.Second
	if end > length {
		t.Errorf("the last cue ends at %v, past the video's %v", end, length)
	}
	md, _ := os.ReadFile(filepath.Join(dir, "demo.transcript.md"))
	for _, want := range []string{"# A demo piece", "**[0:00]** Scene number one", "† A synthetic voice reads this scene.", "https://example.org/tab at `1cabc00`: README.md"} {
		if !strings.Contains(string(md), want) {
			t.Errorf("the transcript lacks %q:\n%s", want, md)
		}
	}
	// The published video runs to the last placement's start plus its hold, within one frame per scene. A re-cut with
	// every segment cached gives the placements of publish's cut.
	places := b.placements()
	lastPlace := places[len(places)-1]
	if d, slack := length-(lastPlace.Start+lastPlace.Hold), time.Duration(len(places))*time.Second/30; d > slack || d < -slack {
		t.Errorf("the video lasts %v, the placements end at %v", length, lastPlace.Start+lastPlace.Hold)
	}
	// A scratch cut leaves the published cut alone.
	if code, _, errb := b.run("cut", b.piece); code != 0 {
		t.Fatal(errb)
	}
	if _, err := os.Stat(filepath.Join(dir, "demo.mp4")); err != nil {
		t.Error(err)
	}
}
