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
	"github.com/nbyoung/tudeo/internal/theme"
	"github.com/nbyoung/tudeo/internal/workspace"
)

// SourceFunc chooses the narration source of a scene (D9). 043c replaces the default to choose a recorded take
// where one exists. It reports a problem, such as a stale take, through warn, and the cut adds the scene's
// position (S10).
type SourceFunc func(n narrate.Narration, warn func(msg string)) narrate.Source

// Options control one cut.
type Options struct {
	Out    string // "" means <workspace root>/cuts
	Fresh  bool
	Jobs   int // 0 means min(4, runtime.NumCPU())
	Config config.Config
	Log    io.Writer // progress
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
	Scenes           []Placement     // in scene order; set only when the cut succeeds (S17)
}

// Placement is one scene's place in the assembled cut (S17).
type Placement struct {
	ID        string
	Start     time.Duration // from the cut's start: the sum of the earlier scenes' holds
	Hold      time.Duration // the segment's length, in whole frames
	Narration time.Duration // the narration's length; 0 for a silent scene
	Synthetic bool          // the narration source's Synthetic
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
	timed    bool   // the renderer reads the scene's Timing (S12)
	vin      visualInput
	kin      keyInput
	vkey     string        // the visual's key; for a timed visual, set once the narration's length is known
	key      string        // the segment's key, likewise; a fallback replaces both with the proxy's (S8)
	hold     time.Duration // the segment's length in whole frames, set when the scene is done
	narDur   time.Duration // the narration's length, set when the scene is done
}

type run struct {
	p      *piece.Piece
	o      Options
	ff     *media.FFmpeg
	fonts  *fonts.Set
	theme  *theme.Theme
	cache  string
	media  string // the media directory, or "" (S11)
	plans  []plan
	nars   sync.Map // narration key -> *narOnce
	vlocks sync.Map // visual key -> *sync.Mutex, so that scenes of one visual render it once
	vdone  sync.Map // visual key -> true, for the visuals this cut has made
	probes map[string]error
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
	for _, d := range []string{"fonts", "narration", "visuals", "segments", "pieces"} {
		if err := os.MkdirAll(filepath.Join(r.cache, d), 0o755); err != nil {
			return res, err
		}
	}
	unlock, err := lockFile(filepath.Join(r.cache, "lock"), out)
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
	// The cut resolves the theme once, before it probes the media tools or any renderer (a214 D12). Its findings belong
	// to the workspace, not to a scene, and the cut prints them once, whether or not any scene reads the theme.
	series, ws2 := ws.Series(p.Name, p.Series, workspace.Place{File: p.File, Pos: p.Pos, SeriesPos: p.SeriesPos})
	r.warns = append(r.warns, ws2...)
	r.media, _ = ws.MediaDir(o.Config.MediaRoot, p, series) // "" when none resolves; the takes' loader warns of it
	var tf []theme.Finding
	r.theme, tf = theme.Load(ws.Root, series.Theme, theme.Ref{File: series.File, Line: series.ThemePos.Line, Col: series.ThemePos.Col})
	for _, f := range tf {
		r.warns = append(r.warns, piece.Warning{File: f.File, Pos: piece.Pos{Line: f.Line, Col: f.Col}, Msg: f.Msg})
	}
	if r.ff, err = media.Probe(ctx); err != nil {
		return res, err
	}
	if r.fonts, err = fonts.Install(filepath.Join(r.cache, "fonts")); err != nil {
		return res, err
	}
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
	var start time.Duration
	for _, pl := range r.plans {
		res.Scenes = append(res.Scenes, Placement{ID: pl.sc.ID, Start: start, Hold: pl.hold, Narration: pl.narDur, Synthetic: pl.src.Synthetic()})
		start += pl.hold
	}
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

// probe asks each renderer that implements Prober, once per cut, whether it runs on this host (S2).
func (r *run) probe(ctx context.Context) {
	r.probes = map[string]error{}
	env := r.env("")
	for _, sc := range r.p.Scenes {
		for _, rd := range scene.Renderers(sc.Form) {
			if _, done := r.probes[rd.Name()]; done {
				continue
			}
			var err error
			if pr, ok := rd.(scene.Prober); ok {
				err = pr.Probe(ctx, env)
			}
			r.probes[rd.Name()] = err
		}
	}
}

func (r *run) usable(rd scene.Renderer) bool { return r.probes[rd.Name()] == nil }

// plan resolves every scene's voice, pad, renderer, source and keys.
func (r *run) plan(ctx context.Context, ws workspace.Workspace, series workspace.Series) error {
	pieceDir, _ := filepath.Abs(filepath.Dir(r.p.File))
	source := r.o.Source
	if source == nil {
		synth := narrate.Synth{Template: r.o.Config.Synth, VoicesDir: r.o.Config.VoicesDir, FFmpeg: r.ff}
		source = func(narrate.Narration, func(string)) narrate.Source { return synth }
	}
	r.probe(ctx)
	unavailable := map[string]bool{}
	for i, sc := range r.p.Scenes {
		voice := r.p.ResolveVoice(sc, series.Voice, r.o.Config.DefaultVoice)
		if voice == "" {
			return fmt.Errorf("%s:%d:%d: scene %q has no voice; state one in the scene, the piece or the series, or set default_voice in %s",
				r.p.File, sc.Pos.Line, sc.Pos.Col, sc.ID, config.Path())
		}
		fid, _ := scene.ParseFidelity(sc.Fidelity)
		pl := plan{idx: i, sc: sc, pad: r.p.ResolvePad(sc)}
		pl.scene = scene.Scene{ID: sc.ID, Form: sc.Form, Fidelity: fid, Visual: sc.Visual, Dir: pieceDir, Bookend: i == 0 || i == len(r.p.Scenes)-1}
		pl.rend, pl.delivers = scene.Lookup(sc.Form, fid, r.usable)
		r.warnUnavailable(sc, fid, pl.delivers, unavailable)
		rendKey, err := pl.rend.Key(ctx, pl.scene, r.env(""))
		if err != nil {
			return fmt.Errorf("scene %s: %w", sc.ID, err)
		}
		pl.vin = visualInput{
			ID: sc.ID, Fidelity: sc.Fidelity, Form: sc.Form, Visual: sc.Visual, Renderer: pl.rend.Name(), Delivers: pl.delivers.String(),
			RendKey: rendKey, Fonts: fonts.Digest(),
		}
		if pl.delivers > scene.Proxy { // a theme change re-renders exactly the themed scenes (S5, S13)
			pl.vin.Theme = r.theme.Digest
		}
		if t, ok := pl.rend.(scene.Timer); ok {
			pl.timed = t.Timed(pl.scene)
		}
		pl.nar = narrate.Narration{Piece: r.p.Name, Scene: sc.ID, Text: piece.Speech(sc.Narration), Voice: voice}
		pl.src = source(pl.nar, func(msg string) { r.warn(sc.Pos, "scene %q: %s", sc.ID, msg) })
		if pl.nar.Text != "" {
			pl.nkey = pl.src.Key(pl.nar)
		}
		pl.kin = keyInput{
			ID:        sc.ID,
			Narration: pl.nkey, Pad: pl.pad, FFmpeg: r.ff.Version,
		}
		if !pl.timed { // a timed visual's key waits for the narration's length
			pl.setKeys(nil)
		}
		r.plans = append(r.plans, pl)
	}
	r.lines = make([]string, len(r.plans))
	r.done = make([]bool, len(r.plans))
	return nil
}

// setKeys sets the visual's key, from the input and the scene's timing if the visual reads it, and the segment's.
func (pl *plan) setKeys(t *scene.Timing) {
	in := pl.vin
	if pl.timed {
		in.Timing = t
	}
	pl.vkey = visualKey(in)
	pl.kin.Visual = pl.vkey
	pl.key = segmentKey(pl.kin)
}

// warnUnavailable warns once per cut of each renderer above the one that serves the scene whose probe failed (S2).
func (r *run) warnUnavailable(sc piece.Scene, want, got scene.Fidelity, seen map[string]bool) {
	skip := map[string]bool{}
	for {
		rd, f := scene.Lookup(sc.Form, want, func(x scene.Renderer) bool { return !skip[x.Name()] })
		if f == scene.Proxy || r.usable(rd) {
			return
		}
		skip[rd.Name()] = true
		if !seen[rd.Name()] {
			seen[rd.Name()] = true
			r.warn(sc.Pos, "renderer %s is unavailable (%v); scenes of form %q use %s fidelity",
				rd.Name(), media.Tail(r.probes[rd.Name()].Error()), sc.Form, got)
		}
	}
}

func (r *run) env(work string) scene.Env {
	return scene.Env{Fonts: r.fonts, FFmpeg: r.ff, Work: work, Theme: r.theme, Media: r.media}
}

func (r *run) segPath(key string) string { return filepath.Join(r.cache, "segments", key+".mp4") }
func (r *run) visPath(key string) string { return filepath.Join(r.cache, "visuals", key) }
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
				if state != "cached" {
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

// doScene makes the scene's segment, unless it is cached. The state is "cached", "re-encoded" when the cache held
// the visual, or "rendered".
func (r *run) doScene(ctx context.Context, pl *plan) (state string, dur time.Duration, err error) {
	if pl.timed {
		// The visual's key holds the timing, so the narration comes first.
		_, n, err := r.narrationOf(ctx, pl)
		if err != nil {
			return "", 0, err
		}
		pl.setKeys(timingOf(pl.sc.Narration, n, pl.pad))
	}
	seg := r.segPath(pl.key)
	if _, statErr := os.Stat(seg); statErr == nil && !r.o.Fresh {
		r.repeat(pl, pl.vkey)
		dur, err = r.ff.Duration(ctx, seg)
		if err != nil {
			return "cached", dur, err
		}
		// A cached segment's hold is its length rounded to the nearest frame, and its narration's length comes from
		// the narration cache, made where it is missing (S17, D11).
		pl.hold = round30(dur)
		if _, pl.narDur, err = r.narrationOf(ctx, pl); err != nil {
			return "", 0, err
		}
		return "cached", dur, nil
	}
	renderedVisual, err := r.render(ctx, pl)
	if err != nil {
		return "", 0, err
	}
	dur, err = r.ff.Duration(ctx, r.segPath(pl.key))
	if renderedVisual {
		return "rendered", dur, err
	}
	return "re-encoded", dur, err
}

// narrationOf returns the narration's WAV and length, or "" and 0 for a silent scene.
func (r *run) narrationOf(ctx context.Context, pl *plan) (string, time.Duration, error) {
	if pl.nkey == "" {
		return "", 0, nil
	}
	return r.narration(ctx, pl)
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
		keys = append(keys, "visual "+pl.vkey, "segment "+pl.key)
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

// prune removes every narration, visual and segment file that no piece's last cut names.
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
	for kind, dir := range map[string]string{"narration": "narration", "visual": "visuals", "segment": "segments"} {
		entries, _ := os.ReadDir(filepath.Join(r.cache, dir))
		for _, e := range entries {
			name := e.Name()
			stem, _, _ := strings.Cut(name, ".")
			if !strings.Contains(name, ".part") && keep[kind+" "+stem] {
				continue
			}
			os.Remove(filepath.Join(r.cache, dir, name))
		}
	}
	return nil
}
