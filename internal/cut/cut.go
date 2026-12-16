// Package cut renders a piece's scenes and assembles a scratch cut.
package cut

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/nbyoung/tudeo/internal/config"
	"github.com/nbyoung/tudeo/internal/fonts"
	"github.com/nbyoung/tudeo/internal/media"
	"github.com/nbyoung/tudeo/internal/narrate"
	"github.com/nbyoung/tudeo/internal/piece"
	"github.com/nbyoung/tudeo/internal/scene"
	"github.com/nbyoung/tudeo/internal/workspace"
)

// SourceFunc chooses the narration source of a scene (D9). 043c replaces the default to choose a recorded take
// where one exists.
type SourceFunc func(n narrate.Narration) narrate.Source

// Options control one cut.
type Options struct {
	Out      string // "" means <workspace root>/cuts
	Fresh    bool
	Jobs     int            // 0 means min(4, runtime.NumCPU())
	Captions piece.Captions // CaptionsUnset means no override (D14)
	Config   config.Config
	Log      io.Writer // progress
	// Source chooses each scene's narration source; nil means Synth over Config.
	Source SourceFunc
}

// Result describes a finished cut.
type Result struct {
	Path             string
	Duration         time.Duration
	Rendered, Cached int             // segments
	Synthesised      int             // narrations
	Warnings         []piece.Warning // rendering's warnings, such as a fallback or a truncated body
}

// plan is everything a worker needs to render one scene.
type plan struct {
	idx      int
	sc       piece.Scene
	scene    scene.Scene
	rend     scene.Renderer
	delivers scene.Fidelity
	rendKey  string
	pad      time.Duration
	nar      narrate.Narration
	src      narrate.Source
	nkey     string // "" for a silent scene
	caption  string // "" when no caption shows
	key      string
}

type run struct {
	p      *piece.Piece
	o      Options
	ff     *media.FFmpeg
	fonts  *fonts.Set
	cache  string
	plans  []plan
	nars   sync.Map // narration key -> *narOnce
	synth  atomic.Int64
	mu     sync.Mutex
	warns  []piece.Warning
	logMu  sync.Mutex
	logged int
	lines  []string
	done   []bool
}

type narOnce struct {
	once sync.Once
	dur  time.Duration
	err  error
}

// Run cuts the piece, or stops at the first error after the scenes in progress finish or are cancelled. The
// Result carries the warnings found so far, whatever the outcome.
func Run(ctx context.Context, p *piece.Piece, ws workspace.Workspace, o Options) (res Result, err error) {
	if o.Log == nil {
		o.Log = io.Discard
	}
	out := o.Out
	if out == "" {
		out = filepath.Join(ws.Root, "cuts")
	}
	out, err = filepath.Abs(out)
	if err != nil {
		return res, err
	}
	r := &run{p: p, o: o, cache: filepath.Join(out, ".cache")}
	defer func() { res.Warnings = r.sortedWarnings() }()
	for _, d := range []string{"fonts", "narration", "segments", "pieces"} {
		if err := os.MkdirAll(filepath.Join(r.cache, d), 0o755); err != nil {
			return res, err
		}
	}
	unlock, err := lock(filepath.Join(r.cache, "lock"), out)
	if err != nil {
		return res, err
	}
	defer unlock()
	work := filepath.Join(r.cache, "work")
	os.RemoveAll(work) // a cut that died leaves scratch directories; the lock makes them nobody's
	defer os.RemoveAll(work)
	if err := os.MkdirAll(work, 0o755); err != nil {
		return res, err
	}
	if r.ff, err = media.Probe(ctx); err != nil {
		return res, err
	}
	if r.fonts, err = fonts.Install(filepath.Join(r.cache, "fonts")); err != nil {
		return res, err
	}
	series, ws2 := ws.Series(p)
	r.warns = append(r.warns, ws2...)
	if err := r.plan(ctx, ws, series); err != nil {
		return res, err
	}
	jobs := o.Jobs
	if jobs <= 0 {
		jobs = min(4, runtime.NumCPU())
	}
	rendered, cached, err := r.renderAll(ctx, jobs)
	res.Rendered, res.Cached, res.Synthesised = rendered, cached, int(r.synth.Load())
	if err != nil {
		return res, err
	}
	final, err := r.assemble(ctx, out)
	if err != nil {
		return res, err
	}
	res.Path = final
	if res.Duration, err = r.ff.Duration(ctx, final); err != nil {
		return res, err
	}
	fmt.Fprintf(o.Log, "%s  %.1fs\n", final, res.Duration.Seconds())
	return res, nil
}

func (r *run) warn(pos piece.Pos, format string, args ...any) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.warns = append(r.warns, piece.Warning{File: r.p.File, Pos: pos, Msg: fmt.Sprintf(format, args...)})
}

func (r *run) sortedWarnings() []piece.Warning {
	r.mu.Lock()
	defer r.mu.Unlock()
	w := append([]piece.Warning(nil), r.warns...)
	sort.SliceStable(w, func(i, j int) bool {
		if w[i].File != w[j].File {
			return w[i].File < w[j].File
		}
		return w[i].Line < w[j].Line || w[i].Line == w[j].Line && w[i].Col < w[j].Col
	})
	return w
}

// plan resolves every scene's voice, pad, renderer, source, captions and keys.
func (r *run) plan(ctx context.Context, ws workspace.Workspace, series workspace.Series) error {
	pieceDir, _ := filepath.Abs(filepath.Dir(r.p.File))
	source := r.o.Source
	if source == nil {
		synth := narrate.Synth{Template: r.o.Config.Synth, VoicesDir: r.o.Config.VoicesDir, FFmpeg: r.ff}
		source = func(narrate.Narration) narrate.Source { return synth }
	}
	for i, sc := range r.p.Scenes {
		voice := r.p.ResolveVoice(sc, series.Voice, r.o.Config.DefaultVoice)
		if voice == "" {
			return fmt.Errorf("%s:%d:%d: scene %q has no voice; state one in the scene, the piece or the series, or set default_voice in %s",
				r.p.File, sc.Pos.Line, sc.Pos.Col, sc.ID, config.Path())
		}
		fid, _ := scene.ParseFidelity(sc.Fidelity)
		pl := plan{idx: i, sc: sc, pad: r.p.ResolvePad(sc)}
		pl.scene = scene.Scene{ID: sc.ID, Form: sc.Form, Fidelity: fid, Visual: sc.Visual, Dir: pieceDir}
		pl.rend, pl.delivers = scene.Lookup(sc.Form, fid, nil)
		for _, path := range pl.rend.Check(pl.scene) {
			r.warn(sc.VisualPos(path), "scene %q: unknown field %q in its visual ignored", sc.ID, path)
		}
		env := r.env("")
		var err error
		if pl.rendKey, err = pl.rend.Key(ctx, pl.scene, env); err != nil {
			return fmt.Errorf("scene %s: %w", sc.ID, err)
		}
		pl.nar = narrate.Narration{Piece: r.p.Name, Scene: sc.ID, Text: piece.Speech(sc.Narration), Voice: voice}
		pl.src = source(pl.nar)
		if pl.nar.Text != "" {
			pl.nkey = pl.src.Key(pl.nar)
		}
		mode := r.p.ResolveCaptions(sc, series.Captions, r.o.Captions)
		if mode == piece.CaptionsOn || mode == piece.CaptionsAuto && pl.src.Synthetic() {
			pl.caption = piece.Caption(sc.Narration)
		}
		pl.key = segmentKey(keyInput{
			ID: sc.ID, Form: sc.Form, Fidelity: sc.Fidelity, Visual: sc.Visual,
			Renderer: pl.rend.Name(), Delivers: pl.delivers.String(), RendKey: pl.rendKey,
			Narration: pl.nkey, Caption: pl.caption, Pad: pl.pad, FFmpeg: r.ff.Version, Fonts: fonts.Digest(),
		})
		r.plans = append(r.plans, pl)
	}
	r.lines = make([]string, len(r.plans))
	r.done = make([]bool, len(r.plans))
	return nil
}

func (r *run) env(work string) scene.Env {
	return scene.Env{Fonts: r.fonts, FFmpeg: r.ff, Work: work}
}

func (r *run) segPath(key string) string { return filepath.Join(r.cache, "segments", key+".mp4") }
func (r *run) narPath(key string) string { return filepath.Join(r.cache, "narration", key+".wav") }

// renderAll renders the missing segments on jobs workers and logs one line per scene in scene order.
func (r *run) renderAll(ctx context.Context, jobs int) (rendered, cached int, err error) {
	parent := ctx
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	var (
		wg       sync.WaitGroup
		errOnce  sync.Once
		firstErr error
		nr, nc   atomic.Int64
		queue    = make(chan int)
	)
	fail := func(e error) {
		errOnce.Do(func() { firstErr = e; cancel() })
	}
	for w := 0; w < min(jobs, len(r.plans)); w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range queue {
				if ctx.Err() != nil {
					continue
				}
				state, dur, err := r.doScene(ctx, &r.plans[i])
				if err != nil {
					fail(err)
					continue
				}
				if state == "rendered" {
					nr.Add(1)
				} else {
					nc.Add(1)
				}
				r.finish(i, dur, state)
			}
		}()
	}
	for i := range r.plans {
		queue <- i
	}
	close(queue)
	wg.Wait()
	rendered, cached = int(nr.Load()), int(nc.Load())
	if e := parent.Err(); e != nil {
		return rendered, cached, e
	}
	return rendered, cached, firstErr
}

// finish logs the scene's line, and every earlier scene's that waited for it.
func (r *run) finish(i int, dur time.Duration, state string) {
	r.logMu.Lock()
	defer r.logMu.Unlock()
	r.lines[i] = fmt.Sprintf("%2d/%d %-14s %5.1fs  %s\n", i+1, len(r.plans), r.plans[i].sc.ID, dur.Seconds(), state)
	r.done[i] = true
	for r.logged < len(r.plans) && r.done[r.logged] {
		io.WriteString(r.o.Log, r.lines[r.logged])
		r.logged++
	}
}

// doScene makes the scene's segment, unless it is cached.
func (r *run) doScene(ctx context.Context, pl *plan) (state string, dur time.Duration, err error) {
	seg := r.segPath(pl.key)
	if _, statErr := os.Stat(seg); statErr == nil && !r.o.Fresh {
		dur, err = r.ff.Duration(ctx, seg)
		return "cached", dur, err
	}
	if err = r.render(ctx, pl, seg); err != nil {
		return "", 0, err
	}
	dur, err = r.ff.Duration(ctx, seg)
	return "rendered", dur, err
}

// narration yields the scene's narration WAV and its length, synthesising it once per run.
func (r *run) narration(ctx context.Context, pl *plan) (string, time.Duration, error) {
	v, _ := r.nars.LoadOrStore(pl.nkey, &narOnce{})
	n := v.(*narOnce)
	path := r.narPath(pl.nkey)
	n.once.Do(func() {
		if _, err := os.Stat(path); err != nil || r.o.Fresh {
			part := strings.TrimSuffix(path, ".wav") + ".part.wav"
			defer os.Remove(part)
			if n.err = pl.src.Audio(ctx, pl.nar, part); n.err != nil {
				return
			}
			if n.err = os.Rename(part, path); n.err != nil {
				return
			}
			r.synth.Add(1)
		}
		n.dur, n.err = r.ff.AudioDuration(ctx, path)
	})
	if n.err != nil && ctx.Err() != nil {
		return "", 0, ctx.Err()
	}
	return path, n.dur, n.err
}

// assemble joins the segments, writes the piece's keys, and prunes the cache (D8).
func (r *run) assemble(ctx context.Context, out string) (string, error) {
	var segs []string
	for _, pl := range r.plans {
		segs = append(segs, r.segPath(pl.key))
	}
	list := filepath.Join(r.cache, "pieces", r.p.Name+".concat")
	if err := writeFile(list, []byte(media.ConcatList(segs))); err != nil {
		return "", err
	}
	final := filepath.Join(out, r.p.Name+".mp4")
	part := final + ".part"
	defer os.Remove(part)
	if err := r.ff.Concat(ctx, list, part); err != nil {
		return "", err
	}
	if err := os.Rename(part, final); err != nil {
		return "", err
	}
	var keys []string
	for _, pl := range r.plans {
		if pl.nkey != "" {
			keys = append(keys, "narration "+pl.nkey)
		}
		keys = append(keys, "segment "+pl.key)
	}
	sort.Strings(keys)
	if err := writeFile(filepath.Join(r.cache, "pieces", r.p.Name+".keys"), []byte(strings.Join(keys, "\n")+"\n")); err != nil {
		return "", err
	}
	return final, r.prune()
}

// writeFile writes through a .part name and a rename, so an interrupted cut leaves no partial entry.
func writeFile(path string, data []byte) error {
	part := path + ".part"
	if err := os.WriteFile(part, data, 0o644); err != nil {
		return err
	}
	if err := os.Rename(part, path); err != nil {
		os.Remove(part)
		return err
	}
	return nil
}

// prune removes every narration and segment file that no piece's last cut names.
func (r *run) prune() error {
	keep := map[string]bool{}
	files, _ := filepath.Glob(filepath.Join(r.cache, "pieces", "*.keys"))
	for _, f := range files {
		data, err := os.ReadFile(f)
		if err != nil {
			return err
		}
		for _, line := range strings.Split(string(data), "\n") {
			if kind, key, ok := strings.Cut(line, " "); ok {
				keep[kind+" "+key] = true
			}
		}
	}
	for kind, ext := range map[string]string{"narration": ".wav", "segment": ".mp4"} {
		dir := "narration"
		if kind == "segment" {
			dir = "segments"
		}
		entries, _ := os.ReadDir(filepath.Join(r.cache, dir))
		for _, e := range entries {
			name := e.Name()
			if strings.HasSuffix(name, ext) && !strings.Contains(name, ".part") && keep[kind+" "+strings.TrimSuffix(name, ext)] {
				continue
			}
			os.Remove(filepath.Join(r.cache, dir, name))
		}
	}
	return nil
}
