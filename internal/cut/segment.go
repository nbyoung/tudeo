package cut

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/nbyoung/tudeo/internal/fonts"
	"github.com/nbyoung/tudeo/internal/media"
	"github.com/nbyoung/tudeo/internal/scene"
)

// render makes one scene's segment: narration, visual and the encode (D10). It reports whether it rendered the
// visual, not found it in the cache. A fallback to the proxy card changes the scene's keys (S8).
func (r *run) render(ctx context.Context, pl *plan) (renderedVisual bool, err error) {
	work, err := os.MkdirTemp(filepath.Join(r.cache, "work"), "s-")
	if err != nil {
		return false, err
	}
	defer os.RemoveAll(work)

	wav, narDur, err := r.narrationOf(ctx, pl)
	if err != nil {
		return false, err
	}
	tm := timingOf(pl.sc.Narration, narDur, pl.pad)
	if pl.nkey == "" {
		tm = &scene.Timing{Hold: ceil30(pl.pad)}
	}
	vis, renderedVisual, err := r.visual(ctx, pl, tm, work)
	if err != nil {
		return false, err
	}
	hold := ceil30(max(vis.Duration, narDur) + pl.pad)
	seg := r.segPath(pl.key)

	args := []string{"-y"}
	var vf []string
	if strings.HasSuffix(vis.Path, ".png") {
		// The card converts once and its frame repeats, which costs far less than decoding the PNG per frame.
		args = append(args, "-i", vis.Path)
		vf = append(vf, "format=yuv420p", "loop=loop=-1:size=1", "fps="+fmt.Sprint(fps))
	} else {
		args = append(args, "-i", vis.Path)
		vf = append(vf, "tpad=stop_mode=clone:stop_duration="+secs(hold))
	}
	if wav != "" {
		args = append(args, "-i", wav)
	} else {
		args = append(args, "-f", "lavfi", "-i", "anullsrc=r=48000:cl=stereo")
	}
	if pl.caption != "" {
		strip, err := r.strip(work, pl, narDur, hold)
		if err != nil {
			return false, err
		}
		vf = append(vf, strip...)
	}
	if len(vf) > 0 {
		args = append(args, "-vf", strings.Join(vf, ","))
	}
	part := strings.TrimSuffix(seg, ".mp4") + ".part.mp4"
	defer os.Remove(part)
	args = append(args,
		"-af", "apad", "-t", fmt.Sprintf("%dus", hold.Microseconds()), "-r", fmt.Sprint(fps),
		"-c:v", "libx264", "-preset", "veryfast", "-pix_fmt", "yuv420p",
		"-c:a", "aac", "-ar", "48000", "-ac", "2", part)
	if err := r.ff.Run(ctx, args...); err != nil {
		return false, fmt.Errorf("scene %s: %w", pl.sc.ID, err)
	}
	return renderedVisual, os.Rename(part, seg)
}

// storedWarning is a warning of a render: the path within the visual and the message, not the position (S9).
type storedWarning struct {
	Path string `json:"path"`
	Msg  string `json:"msg"`
}

// visualMeta is the record beside a cached visual (S12).
type visualMeta struct {
	File     string          `json:"file"`
	Duration time.Duration   `json:"duration"`
	Warnings []storedWarning `json:"warnings,omitempty"`
}

func (r *run) metaPath(key string) string { return r.visPath(key) + ".json" }

// load returns the cached visual of the key and its stored warnings.
func (r *run) load(key string) (scene.Output, []storedWarning, bool) {
	data, err := os.ReadFile(r.metaPath(key))
	if err != nil {
		return scene.Output{}, nil, false
	}
	var m visualMeta
	if json.Unmarshal(data, &m) != nil || m.File == "" || strings.ContainsRune(m.File, filepath.Separator) {
		return scene.Output{}, nil, false
	}
	path := filepath.Join(r.cache, "visuals", m.File)
	if _, err := os.Stat(path); err != nil {
		return scene.Output{}, nil, false
	}
	return scene.Output{Path: path, Duration: m.Duration}, m.Warnings, true
}

// repeat raises again the warnings stored beside a cached visual, at the scene's current position (S9).
func (r *run) repeat(pl *plan, key string) {
	_, ws, ok := r.load(key)
	if !ok {
		return
	}
	for _, w := range ws {
		r.warn(pl.sc.VisualPos(w.Path), "scene %q: %s", pl.sc.ID, w.Msg)
	}
}

// visual returns the scene's visual from the cache, or renders it, or, when the renderer fails, renders the proxy
// card, which then gives the scene its keys (D1, D12, S8). It reports whether it rendered.
func (r *run) visual(ctx context.Context, pl *plan, tm *scene.Timing, work string) (scene.Output, bool, error) {
	sc := pl.scene
	sc.Timing = tm
	out, made, err := r.cached(ctx, pl, pl.rend, sc, pl.vkey, filepath.Join(work, "visual"))
	if err == nil {
		return out, made, nil
	}
	if ctx.Err() != nil {
		return scene.Output{}, false, ctx.Err()
	}
	prox, _ := scene.Lookup(pl.scene.Form, scene.Proxy, nil)
	if prox == nil || prox.Name() == pl.rend.Name() {
		return scene.Output{}, false, fmt.Errorf("scene %s: %w", pl.sc.ID, err)
	}
	r.warn(pl.sc.Pos, "scene %q: renderer %s failed (%v); the proxy card shows instead", pl.sc.ID, pl.rend.Name(), media.Tail(err.Error()))
	key, err := prox.Key(ctx, pl.scene, r.env(""))
	if err != nil {
		return scene.Output{}, false, fmt.Errorf("scene %s: %w", pl.sc.ID, err)
	}
	pl.rend, pl.delivers = prox, scene.Proxy
	pl.vin.Renderer, pl.vin.Delivers, pl.vin.RendKey = prox.Name(), scene.Proxy.String(), key
	pl.timed = false
	if t, ok := prox.(scene.Timer); ok {
		pl.timed = t.Timed(pl.scene)
	}
	pl.setKeys(tm)
	out, made, err = r.cached(ctx, pl, prox, sc, pl.vkey, filepath.Join(work, "fallback"))
	if err != nil {
		return scene.Output{}, false, fmt.Errorf("scene %s: %w", pl.sc.ID, err)
	}
	return out, made, nil
}

// cached returns the visual stored under the key, repeating its warnings, or renders it with rd and stores it. The
// scenes that share a key render it once.
func (r *run) cached(ctx context.Context, pl *plan, rd scene.Renderer, sc scene.Scene, key, dir string) (scene.Output, bool, error) {
	lk, _ := r.vlocks.LoadOrStore(key, &sync.Mutex{})
	lk.(*sync.Mutex).Lock()
	defer lk.(*sync.Mutex).Unlock()
	if _, done := r.vdone.Load(key); done || !r.o.Fresh {
		if out, ws, ok := r.load(key); ok {
			for _, w := range ws {
				r.warn(pl.sc.VisualPos(w.Path), "scene %q: %s", pl.sc.ID, w.Msg)
			}
			return out, false, nil
		}
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return scene.Output{}, false, err
	}
	env := r.env(dir)
	var (
		wmu sync.Mutex
		ws  []storedWarning
	)
	env.Warn = func(path, msg string) {
		wmu.Lock()
		ws = append(ws, storedWarning{path, msg})
		wmu.Unlock()
		r.warn(pl.sc.VisualPos(path), "scene %q: %s", pl.sc.ID, msg)
	}
	out, err := rd.Render(ctx, sc, env)
	if err != nil {
		return scene.Output{}, false, err
	}
	file := key + filepath.Ext(out.Path)
	if err := os.Rename(out.Path, filepath.Join(r.cache, "visuals", file)); err != nil {
		return scene.Output{}, false, err
	}
	wmu.Lock()
	meta, err := json.Marshal(visualMeta{File: file, Duration: out.Duration, Warnings: ws})
	wmu.Unlock()
	if err != nil {
		return scene.Output{}, false, err
	}
	if err := writeFile(r.metaPath(key), meta); err != nil {
		return scene.Output{}, false, err
	}
	r.vdone.Store(key, true)
	return scene.Output{Path: filepath.Join(r.cache, "visuals", file), Duration: out.Duration}, true, nil
}

// strip returns the filters that draw the caption strip and its pages (D6).
func (r *run) strip(work string, pl *plan, narDur, hold time.Duration) ([]string, error) {
	vf := []string{fmt.Sprintf("drawbox=x=0:y=%d:w=iw:h=%d:color=%s:t=fill", stripY, stripH, stripColour)}
	pages := Pages(pl.caption, narDur, hold)
	for i, pg := range pages {
		file := filepath.Join(work, fmt.Sprintf("cap%d.txt", i))
		if err := os.WriteFile(file, []byte(strings.Join(pg.Lines, "\n")), 0o644); err != nil {
			return nil, err
		}
		enable := "gte(t," + secs(pg.At) + ")"
		if i+1 < len(pages) {
			enable += "*lt(t," + secs(pages[i+1].At) + ")"
		}
		vf = append(vf, media.DrawText(media.Text{
			Font: r.fonts.Path(fonts.Sans), File: file, Colour: capColour, Size: capSize, Spacing: capSpacing,
			X: fmt.Sprint(capX), Y: fmt.Sprint(capY), Enable: enable,
		}))
	}
	return vf, nil
}
