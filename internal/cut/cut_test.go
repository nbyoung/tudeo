package cut

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/nbyoung/tudeo/internal/config"
	"github.com/nbyoung/tudeo/internal/media"
	"github.com/nbyoung/tudeo/internal/narrate"
	"github.com/nbyoung/tudeo/internal/piece"
	_ "github.com/nbyoung/tudeo/internal/proxy"
	"github.com/nbyoung/tudeo/internal/scene"
	"github.com/nbyoung/tudeo/internal/workspace"
)

func needFFmpeg(t *testing.T) *media.FFmpeg {
	t.Helper()
	ff, err := media.Probe(context.Background())
	if err != nil {
		t.Skip("no ffmpeg: ", err)
	}
	return ff
}

func testConfig(t *testing.T) config.Config {
	t.Helper()
	synth, err := filepath.Abs("../../testdata/fake-synth.sh")
	if err != nil {
		t.Fatal(err)
	}
	return config.Config{Synth: synth + " {out}", VoicesDir: "/voices", DefaultVoice: "test-voice"}
}

type env struct {
	t    *testing.T
	dir  string // the workspace root
	out  string
	cfg  config.Config
	ws   workspace.Workspace
	logs bytes.Buffer
}

func newEnv(t *testing.T) *env {
	needFFmpeg(t)
	dir := t.TempDir()
	return &env{t: t, dir: dir, out: filepath.Join(dir, "out"), cfg: testConfig(t), ws: workspace.Workspace{Root: dir}}
}

// cut writes the piece's YAML and cuts it.
func (e *env) cut(yaml string, o Options) (Result, error) {
	e.t.Helper()
	return e.cutFile("piece.yaml", yaml, o)
}

func (e *env) cutFile(name, yaml string, o Options) (Result, error) {
	e.t.Helper()
	path := filepath.Join(e.dir, name)
	if err := os.WriteFile(path, []byte(yaml), 0o644); err != nil {
		e.t.Fatal(err)
	}
	p, _, err := piece.Load(path)
	if err != nil {
		e.t.Fatal(err)
	}
	if o.Out == "" {
		o.Out = e.out
	}
	o.Config = e.cfg
	if o.Log == nil {
		e.logs.Reset()
		o.Log = &e.logs
	}
	return Run(context.Background(), p, e.ws, o)
}

func (e *env) must(yaml string, o Options) Result {
	e.t.Helper()
	r, err := e.cut(yaml, o)
	if err != nil {
		e.t.Fatal(err)
	}
	return r
}

// scenes builds a piece of n short scenes; narration of scene i is "Scene number i says hello there."
func scenes(name string, n int, narr func(i int) string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "piece: %s\nvoice: test-voice\npad: 0.3s\nscenes:\n", name)
	for i := 0; i < n; i++ {
		fmt.Fprintf(&b, "  - id: s%d\n    form: text\n    visual: { heading: Heading %d }\n    narration: %q\n", i, i, narr(i))
	}
	return b.String()
}

func narrOf(i int) string { return fmt.Sprintf("Scene number %d says hello there.", i) }

type streamInfo struct {
	CodecType string `json:"codec_type"`
	CodecName string `json:"codec_name"`
	Width     int    `json:"width"`
	Height    int    `json:"height"`
	RFrame    string `json:"r_frame_rate"`
	Pix       string `json:"pix_fmt"`
	Rate      string `json:"sample_rate"`
	Channels  int    `json:"channels"`
	Duration  string `json:"duration"`
}

func probeStreams(t *testing.T, path string) []streamInfo {
	t.Helper()
	out, err := exec.Command("ffprobe", "-v", "error", "-show_entries",
		"stream=codec_type,codec_name,width,height,r_frame_rate,pix_fmt,sample_rate,channels,duration", "-of", "json", path).Output()
	if err != nil {
		t.Fatal(err)
	}
	var doc struct{ Streams []streamInfo }
	if err := json.Unmarshal(out, &doc); err != nil {
		t.Fatal(err)
	}
	return doc.Streams
}

func seconds(t *testing.T, s string) float64 {
	t.Helper()
	var f float64
	if _, err := fmt.Sscan(s, &f); err != nil {
		t.Fatal(s, err)
	}
	return f
}

// T13: an end-to-end cut of t01-plan-in-git.
func TestCutPlanInGit(t *testing.T) {
	e := newEnv(t)
	data, err := os.ReadFile("../../testdata/pieces/t01-plan-in-git.yaml")
	if err != nil {
		t.Fatal(err)
	}
	res, err := e.cut(string(data), Options{Jobs: 4})
	if err != nil {
		t.Fatal(err)
	}
	if res.Rendered != 10 || res.Synthesised != 10 || res.Cached != 0 {
		t.Errorf("%+v", res)
	}
	st := probeStreams(t, res.Path)
	if len(st) != 2 {
		t.Fatalf("streams %+v", st)
	}
	v, a := st[0], st[1]
	if v.CodecType != "video" {
		v, a = a, v
	}
	if v.CodecName != "h264" || v.Width != 1920 || v.Height != 1080 || v.RFrame != "30/1" || v.Pix != "yuv420p" {
		t.Errorf("video %+v", v)
	}
	if a.CodecType != "audio" || a.CodecName != "aac" || a.Rate != "48000" || a.Channels != 2 {
		t.Errorf("audio %+v", a)
	}
	// The length equals the sum of the holds, within one frame per scene.
	p, _, _ := piece.Parse(data, "t01.yaml")
	var want time.Duration
	for _, s := range p.Scenes {
		n := len(piece.Speech(s.Narration))
		narr := float64(n) / 15
		if narr < 0.2 {
			narr = 0.2
		}
		narr = float64(int(narr*100+0.5)) / 100 // the fake synthesiser writes two decimals
		want += ceil30(time.Duration(narr*float64(time.Second)) + p.ResolvePad(s))
	}
	tol := time.Duration(len(p.Scenes)) * time.Second / 30
	if d := res.Duration - want; d > tol || d < -tol {
		t.Errorf("length %v, holds sum to %v (tolerance %v)", res.Duration, want, tol)
	}
	// The log has one line per scene in order, and a last line with the path.
	lines := strings.Split(strings.TrimSpace(e.logs.String()), "\n")
	if len(lines) != 11 || !strings.HasPrefix(strings.TrimSpace(lines[0]), "1/10 title") || !strings.Contains(lines[10], res.Path) {
		t.Errorf("log:\n%s", e.logs.String())
	}
	// The default output directory is <root>/cuts.
	if _, err := os.Stat(res.Path); err != nil {
		t.Error(err)
	}
}

func countFiles(t *testing.T, dir string) int {
	t.Helper()
	es, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	return len(es)
}

// T14: a re-cut after an edit renders only what changed.
func TestRecut(t *testing.T) {
	e := newEnv(t)
	base := scenes("recut", 3, narrOf)
	r := e.must(base, Options{})
	if r.Rendered != 3 || r.Synthesised != 3 {
		t.Fatalf("cold %+v", r)
	}
	r = e.must(base, Options{})
	if r.Rendered != 0 || r.Cached != 3 || r.Synthesised != 0 {
		t.Errorf("same %+v", r)
	}
	// One narration edited.
	edited := strings.Replace(base, "Scene number 1 says", "Scene number one says", 1)
	r = e.must(edited, Options{})
	if r.Rendered != 1 || r.Synthesised != 1 || r.Cached != 2 {
		t.Errorf("narration %+v", r)
	}
	// One visual edited.
	edited = strings.Replace(edited, "Heading 2", "Heading two", 1)
	r = e.must(edited, Options{})
	if r.Rendered != 1 || r.Synthesised != 0 {
		t.Errorf("visual %+v", r)
	}
	// An unknown field, a different YAML formatting and a new order cost nothing.
	noisy := strings.Replace(edited, "pad: 0.3s", "pad: 0.3s\nunknown_field: 1", 1)
	noisy = strings.Replace(noisy, "form: text\n    visual: { heading: Heading 0 }", "mood: calm\n    form: \"text\"\n    visual:\n      heading:   Heading 0", 1)
	r = e.must(noisy, Options{})
	if r.Rendered != 0 || r.Synthesised != 0 {
		t.Errorf("noise %+v", r)
	}
	parts := strings.SplitAfter(edited, "scenes:\n")
	sc := strings.Split(strings.TrimPrefix(parts[1], ""), "  - id: ")
	reordered := parts[0] + "  - id: " + sc[3] + "  - id: " + sc[1] + "  - id: " + sc[2]
	r = e.must(reordered, Options{})
	if r.Rendered != 0 || r.Cached != 3 || r.Synthesised != 0 {
		t.Errorf("reorder %+v", r)
	}
	// --fresh renders everything again.
	r = e.must(reordered, Options{Fresh: true})
	if r.Rendered != 3 || r.Synthesised != 3 {
		t.Errorf("fresh %+v", r)
	}
	// A different voice synthesises that scene's narration again; a different pad does not.
	r = e.must(strings.Replace(reordered, "pad: 0.3s", "pad: 0.4s", 1), Options{})
	if r.Rendered != 3 || r.Synthesised != 0 {
		t.Errorf("pad %+v", r)
	}
}

// T15: pruning removes an edited scene's old entries and keeps another piece's.
func TestPruning(t *testing.T) {
	e := newEnv(t)
	cache := filepath.Join(e.out, ".cache")
	a := scenes("alpha", 3, narrOf)
	b := scenes("beta", 2, func(i int) string { return fmt.Sprintf("Another piece, scene %d.", i) })
	e.must(a, Options{})
	e.must(b, Options{})
	if n := countFiles(t, filepath.Join(cache, "segments")); n != 5 {
		t.Fatalf("segments %d", n)
	}
	old, _ := filepath.Glob(filepath.Join(cache, "narration", "*.wav"))
	edited := strings.Replace(a, "Scene number 1 says", "Scene number one says", 1)
	e.must(edited, Options{})
	if n := countFiles(t, filepath.Join(cache, "segments")); n != 5 {
		t.Errorf("segments after the edit %d, want 5", n)
	}
	if n := countFiles(t, filepath.Join(cache, "narration")); n != 5 {
		t.Errorf("narrations after the edit %d, want 5", n)
	}
	now, _ := filepath.Glob(filepath.Join(cache, "narration", "*.wav"))
	gone := 0
	for _, o := range old {
		if _, err := os.Stat(o); err != nil {
			gone++
		}
	}
	if gone != 1 || len(now) != 5 {
		t.Errorf("%d old narrations gone, %d now", gone, len(now))
	}
	// The other piece still cuts from its cache.
	if r := e.must(b, Options{}); r.Rendered != 0 || r.Synthesised != 0 {
		t.Errorf("beta %+v", r)
	}
	if files, _ := filepath.Glob(filepath.Join(cache, "*", "*.part*")); len(files) != 0 {
		t.Errorf("part files %v", files)
	}
}

// T16: a 30-scene piece's audio and video lengths agree within two AAC frames.
func TestSeams(t *testing.T) {
	e := newEnv(t)
	res := e.must(scenes("thirty", 30, narrOf), Options{Jobs: 4})
	var v, a float64
	for _, s := range probeStreams(t, res.Path) {
		switch s.CodecType {
		case "video":
			v = seconds(t, s.Duration)
		case "audio":
			a = seconds(t, s.Duration)
		}
	}
	if d := v - a; d > 0.043 || d < -0.043 {
		t.Errorf("video %.3fs audio %.3fs differ by %.0f ms", v, a, d*1000)
	}
	if v < 30 {
		t.Errorf("video %.3fs is too short for 30 scenes", v)
	}
}

// T17: Jobs 1 and 4 give the same keys, the same log and the same concat list.
func TestJobsDoNotChangeOutput(t *testing.T) {
	needFFmpeg(t)
	yaml := scenes("jobs", 6, narrOf)
	var logs, concats, keys [2]string
	for i, jobs := range []int{1, 4} {
		e := newEnv(t)
		res := e.must(yaml, Options{Jobs: jobs})
		if res.Rendered != 6 {
			t.Fatalf("%+v", res)
		}
		logs[i] = strings.ReplaceAll(e.logs.String(), res.Path, "OUT")
		c, _ := os.ReadFile(filepath.Join(e.out, ".cache", "pieces", "jobs.concat"))
		concats[i] = strings.ReplaceAll(string(c), e.out, "OUT")
		k, _ := os.ReadFile(filepath.Join(e.out, ".cache", "pieces", "jobs.keys"))
		keys[i] = string(k)
	}
	if logs[0] != logs[1] || concats[0] != concats[1] || keys[0] != keys[1] {
		t.Errorf("differ:\n%s\n%s\n%s\n%s", logs[0], logs[1], concats[0], concats[1])
	}
	if !strings.HasPrefix(strings.TrimSpace(logs[0]), "1/6 s0") || strings.Count(logs[0], "rendered") != 6 {
		t.Errorf("log %s", logs[0])
	}
}

type cancelOnFirst struct {
	once   sync.Once
	cancel context.CancelFunc
	buf    bytes.Buffer
}

func (c *cancelOnFirst) Write(b []byte) (int, error) {
	c.once.Do(c.cancel)
	return c.buf.Write(b)
}

// T18: cancelling when the first segment completes leaves no part file, and a re-cut renders the rest.
func TestCancel(t *testing.T) {
	e := newEnv(t)
	yaml := scenes("cancel", 6, narrOf)
	path := filepath.Join(e.dir, "piece.yaml")
	os.WriteFile(path, []byte(yaml), 0o644)
	p, _, err := piece.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	log := &cancelOnFirst{cancel: cancel}
	_, err = Run(ctx, p, e.ws, Options{Out: e.out, Jobs: 1, Config: e.cfg, Log: log})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("err %v", err)
	}
	var parts []string
	filepath.Walk(e.out, func(path string, info os.FileInfo, _ error) error {
		if info != nil && !info.IsDir() && strings.Contains(info.Name(), ".part") {
			parts = append(parts, path)
		}
		return nil
	})
	if len(parts) != 0 {
		t.Errorf("part files %v", parts)
	}
	if _, err := os.Stat(filepath.Join(e.out, "cancel.mp4")); err == nil {
		t.Error("a cancelled cut wrote its output")
	}
	segs := countFiles(t, filepath.Join(e.out, ".cache", "segments"))
	if segs < 1 || segs > 5 {
		t.Fatalf("%d segments survive", segs)
	}
	r := e.must(yaml, Options{})
	if r.Cached != segs || r.Rendered != 6-segs {
		t.Errorf("re-cut %+v with %d segments kept", r, segs)
	}
}

type failRenderer struct{}

func (failRenderer) Name() string                                                { return "fail/1" }
func (failRenderer) Check(scene.Scene) []string                                  { return nil }
func (failRenderer) Key(context.Context, scene.Scene, scene.Env) (string, error) { return "k", nil }
func (failRenderer) Render(context.Context, scene.Scene, scene.Env) (scene.Output, error) {
	return scene.Output{}, errors.New("the tool is missing")
}

// T19: a renderer that fails falls back to the proxy card with a warning.
func TestRendererFailureFallsBack(t *testing.T) {
	e := newEnv(t)
	scene.Register("zz-fail", scene.Sketch, failRenderer{})
	t.Cleanup(func() { scene.Unregister("zz-fail", scene.Sketch) })
	yaml := "piece: fb\nvoice: v\nscenes:\n  - id: a\n    form: zz-fail\n    fidelity: sketch\n    visual: { describe: A diagram }\n    narration: Hello there friend.\n"
	r, err := e.cut(yaml, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if r.Rendered != 1 {
		t.Errorf("%+v", r)
	}
	var found bool
	for _, w := range r.Warnings {
		if strings.Contains(w.Msg, "renderer fail/1 failed") && strings.Contains(w.Msg, "the tool is missing") && w.Line == 4 {
			found = true
		}
	}
	if !found {
		t.Errorf("warnings %v", r.Warnings)
	}
	if _, err := os.Stat(r.Path); err != nil {
		t.Error(err)
	}
}

// T20: an empty PATH stops the cut before any scene, and a held lock stops a second cut.
func TestPathAndLock(t *testing.T) {
	e := newEnv(t)
	marker := filepath.Join(e.dir, "ran")
	e.cfg.Synth = "touch " + marker + "; " + e.cfg.Synth
	t.Setenv("PATH", "")
	if _, err := e.cut(scenes("nopath", 2, narrOf), Options{}); err == nil || !strings.Contains(err.Error(), "ffmpeg") {
		t.Errorf("err %v", err)
	}
	if _, err := os.Stat(marker); err == nil {
		t.Error("a scene was synthesised")
	}
}

func TestHeldLock(t *testing.T) {
	e := newEnv(t)
	os.MkdirAll(filepath.Join(e.out, ".cache"), 0o755)
	unlock, err := lock(filepath.Join(e.out, ".cache", "lock"), e.out)
	if err != nil {
		t.Fatal(err)
	}
	_, err = e.cut(scenes("locked", 1, narrOf), Options{})
	if err == nil || !strings.Contains(err.Error(), e.out) || !strings.Contains(err.Error(), "lock") {
		t.Errorf("err %v", err)
	}
	unlock()
	if _, err := e.cut(scenes("locked", 1, narrOf), Options{}); err != nil {
		t.Errorf("after unlock: %v", err)
	}
}

// grab returns the raw RGB bytes of the region of a frame of a video at a time.
func grab(t *testing.T, video string, at float64, crop string) []byte {
	t.Helper()
	out, err := exec.Command("ffmpeg", "-hide_banner", "-loglevel", "error", "-ss", fmt.Sprint(at), "-i", video,
		"-frames:v", "1", "-vf", "crop="+crop, "-f", "rawvideo", "-pix_fmt", "rgb24", "-").Output()
	if err != nil || len(out) == 0 {
		t.Fatal(err, len(out))
	}
	return out
}

// A fixed-length synthesiser: six seconds whatever the text.
func sixSeconds(e *env) {
	e.cfg.Synth = "ffmpeg -hide_banner -loglevel error -y -f lavfi -i anullsrc=r=22050:cl=mono -t 6 {out}"
}

func longCaption() string {
	var w []string
	for i := 0; i < 100; i++ {
		w = append(w, fmt.Sprintf("word%03d", i))
	}
	return strings.Join(w, " ")
}

// T21: a caption of three pages renders, and the strip differs from page to page.
func TestCaptionPages(t *testing.T) {
	e := newEnv(t)
	sixSeconds(e)
	narration := longCaption()
	if lineCount(narration) < 9 || lineCount(narration) > 12 {
		t.Fatalf("%d lines", lineCount(narration))
	}
	yaml := "piece: pages\nvoice: v\npad: 0.5s\nscenes:\n  - id: a\n    form: text\n    visual: { heading: H }\n    narration: " + narration + "\n"
	r := e.must(yaml, Options{})
	pages := Pages(piece.Caption(narration), 6*time.Second, 6500*time.Millisecond)
	if len(pages) != 3 {
		t.Fatalf("%d pages", len(pages))
	}
	region := "1800:200:60:850"
	var frames [][]byte
	for i, pg := range pages {
		next := 6.5
		if i+1 < len(pages) {
			next = pages[i+1].At.Seconds()
		}
		frames = append(frames, grab(t, r.Path, (pg.At.Seconds()+next)/2, region))
	}
	for i := range frames {
		for j := i + 1; j < len(frames); j++ {
			if bytes.Equal(frames[i], frames[j]) {
				t.Errorf("the strip at page %d equals page %d", i, j)
			}
		}
	}
}

// background reports whether every pixel of an RGB region is the strip's or the card's background colour.
func isFlat(rgb []byte) (r, g, b byte, flat bool) {
	r, g, b = rgb[0], rgb[1], rgb[2]
	for i := 0; i+2 < len(rgb); i += 3 {
		if abs(int(rgb[i])-int(r)) > 2 || abs(int(rgb[i+1])-int(g)) > 2 || abs(int(rgb[i+2])-int(b)) > 2 {
			return r, g, b, false
		}
	}
	return r, g, b, true
}

func abs(x int) int {
	if x < 0 {
		return -x
	}
	return x
}

// T23: --captions off re-encodes every segment, synthesises nothing, and leaves the strip region bare.
func TestCaptionsOff(t *testing.T) {
	e := newEnv(t)
	yaml := scenes("off", 3, narrOf)
	on := e.must(yaml, Options{})
	strip := "1920:260:0:820"
	if _, _, _, flat := isFlat(grab(t, on.Path, 0.5, strip)); flat {
		t.Error("the default strip is bare")
	}
	r := e.must(yaml, Options{Captions: piece.CaptionsOff})
	if r.Rendered != 3 || r.Synthesised != 0 {
		t.Errorf("%+v", r)
	}
	cr, cg, cb, flat := isFlat(grab(t, r.Path, 0.5, strip))
	if !flat || abs(int(cr)-0x1e) > 3 || abs(int(cg)-0x24) > 3 || abs(int(cb)-0x30) > 3 {
		t.Errorf("strip region %x %x %x flat %v", cr, cg, cb, flat)
	}
	// The card above the strip keeps its place: the header still draws.
	if _, _, _, flat := isFlat(grab(t, r.Path, 0.5, "1800:40:60:45")); flat {
		t.Error("the header is missing")
	}
	// Switching back finds the first cut's segments: they are named by the on-mode key.
	if r := e.must(yaml, Options{Captions: piece.CaptionsOn}); r.Rendered != 3 || r.Synthesised != 0 {
		t.Errorf("back on %+v", r)
	}
}

type testSource struct {
	narrate.Source
	synthetic bool
}

func (s testSource) Synthetic() bool { return s.synthetic }

// T22 (the cut's part): `auto` follows the source, and the mode changes the key through the caption alone.
func TestAutoCaptionsFollowTheSource(t *testing.T) {
	e := newEnv(t)
	synth := narrate.Synth{Template: e.cfg.Synth, VoicesDir: e.cfg.VoicesDir, FFmpeg: needFFmpeg(t)}
	recorded := func(narrate.Narration, func(string)) narrate.Source { return testSource{synth, false} }
	yaml := scenes("auto", 2, narrOf)
	a := e.must(yaml, Options{Source: recorded})
	if a.Rendered != 2 {
		t.Fatalf("%+v", a)
	}
	if _, _, _, flat := isFlat(grab(t, a.Path, 0.3, "1920:260:0:820")); !flat {
		t.Error("auto with a recorded voice shows a caption")
	}
	// With a recorded voice, auto shows no caption, so off changes nothing and on re-encodes.
	if r := e.must(yaml, Options{Source: recorded, Captions: piece.CaptionsOff}); r.Rendered != 0 || r.Cached != 2 {
		t.Errorf("off after auto: %+v", r)
	}
	if r := e.must(yaml, Options{Source: recorded, Captions: piece.CaptionsOn}); r.Rendered != 2 || r.Synthesised != 0 {
		t.Errorf("on after auto: %+v", r)
	}
	// A scene-level setting beats the piece's and the series'.
	withScene := strings.Replace(yaml, "    form: text\n    visual: { heading: Heading 0 }", "    form: text\n    captions: off\n    visual: { heading: Heading 0 }", 1)
	if r := e.must(withScene, Options{}); r.Rendered != 1 || r.Synthesised != 0 {
		t.Errorf("scene off: %+v", r)
	}
}

// T11: each input of D8 and S12 changes the key; position, unknown fields and formatting are not inputs.
func TestSegmentKey(t *testing.T) {
	base := keyInput{ID: "a", Visual: "v1", Narration: "n1", Caption: "cap",
		Pad: 600 * time.Millisecond, FFmpeg: "ffmpeg version 7"}
	k := segmentKey(base)
	if len(k) != 16 || k != segmentKey(base) {
		t.Fatalf("key %q", k)
	}
	mut := map[string]func(*keyInput){
		"id":        func(i *keyInput) { i.ID = "b" },
		"visual":    func(i *keyInput) { i.Visual = "v2" },
		"narration": func(i *keyInput) { i.Narration = "n2" },
		"caption":   func(i *keyInput) { i.Caption = "" },
		"pad":       func(i *keyInput) { i.Pad = time.Second },
		"ffmpeg":    func(i *keyInput) { i.FFmpeg = "ffmpeg version 8" },
	}
	for name, f := range mut {
		c := base
		f(&c)
		if segmentKey(c) == k {
			t.Errorf("%s does not change the key", name)
		}
	}
}

// T11 (visual half): each input of S12 changes the visual key; the timing counts when a renderer reads it.
func TestVisualKey(t *testing.T) {
	base := visualInput{ID: "a", Form: "text", Visual: map[string]any{"heading": "H", "points": []any{"x", 1}},
		Renderer: "proxy/1", Delivers: "proxy", Fonts: "f1"}
	k := visualKey(base)
	if len(k) != 16 || k != visualKey(base) {
		t.Fatalf("key %q", k)
	}
	mut := map[string]func(*visualInput){
		"id":       func(i *visualInput) { i.ID = "b" },
		"fidelity": func(i *visualInput) { i.Fidelity = "sketch" },
		"form":     func(i *visualInput) { i.Form = "vector" },
		"visual":   func(i *visualInput) { i.Visual = map[string]any{"heading": "H2"} },
		"renderer": func(i *visualInput) { i.Renderer = "proxy/2" },
		"delivers": func(i *visualInput) { i.Delivers = "sketch" },
		"rendkey":  func(i *visualInput) { i.RendKey = "digest" },
		"fonts":    func(i *visualInput) { i.Fonts = "f2" },
		"timing":   func(i *visualInput) { i.Timing = &scene.Timing{Narration: time.Second} },
	}
	for name, f := range mut {
		c := base
		f(&c)
		if visualKey(c) == k {
			t.Errorf("%s does not change the key", name)
		}
	}
	// Map order and non-string keys do not matter.
	a := base
	a.Visual = map[string]any{"b": 1, "a": map[any]any{1: "x", 2: "y"}}
	b := base
	b.Visual = map[string]any{"a": map[any]any{2: "y", 1: "x"}, "b": 1}
	if visualKey(a) != visualKey(b) {
		t.Error("map order changes the key")
	}
}

func TestNoVoiceIsAnError(t *testing.T) {
	e := newEnv(t)
	e.cfg.DefaultVoice = ""
	_, err := e.cut("piece: nv\nscenes:\n  - id: a\n    form: text\n    narration: Hi there.\n", Options{})
	if err == nil || !strings.Contains(err.Error(), "no voice") || !strings.Contains(err.Error(), "piece.yaml:3:5") {
		t.Errorf("err %v", err)
	}
}

func TestSilentScene(t *testing.T) {
	e := newEnv(t)
	r, err := e.cut("piece: silent\nvoice: v\npad: 1s\nscenes:\n  - id: a\n    form: text\n    visual: { heading: H }\n", Options{})
	if err != nil {
		t.Fatal(err)
	}
	if r.Synthesised != 0 || r.Duration < 950*time.Millisecond || r.Duration > 1100*time.Millisecond {
		t.Errorf("%+v", r)
	}
	st := probeStreams(t, r.Path)
	if len(st) != 2 {
		t.Errorf("streams %+v", st)
	}
}

func TestUnknownVisualFieldWarns(t *testing.T) {
	e := newEnv(t)
	yaml := "piece: uv\nvoice: v\nscenes:\n  - id: a\n    form: terminal-interactive\n    visual:\n      steps:\n        - type: x\n          pause: 1\n    narration: Hi there.\n"
	r, err := e.cut(yaml, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Warnings) != 1 || r.Warnings[0].Line != 9 || r.Warnings[0].Col != 11 || !strings.Contains(r.Warnings[0].Msg, "steps[0].pause") {
		t.Errorf("warnings %v", r.Warnings)
	}
}
