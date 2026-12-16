package cut

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/nbyoung/tudeo/internal/fonts"
	"github.com/nbyoung/tudeo/internal/media"
	"github.com/nbyoung/tudeo/internal/scene"
)

// render makes one scene's segment at seg: narration, visual and the encode (D10).
func (r *run) render(ctx context.Context, pl *plan, seg string) error {
	work, err := os.MkdirTemp(filepath.Join(r.cache, "work"), "s-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(work)

	var wav string
	var narDur time.Duration
	if pl.nkey != "" {
		if wav, narDur, err = r.narration(ctx, pl); err != nil {
			return err
		}
	}
	vis, err := r.visual(ctx, pl, work)
	if err != nil {
		return err
	}
	hold := ceil30(max(vis.Duration, narDur) + pl.pad)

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
			return err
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
		return fmt.Errorf("scene %s: %w", pl.sc.ID, err)
	}
	return os.Rename(part, seg)
}

// visual renders the scene's visual, or its proxy card when the renderer fails (D1, D12).
func (r *run) visual(ctx context.Context, pl *plan, work string) (scene.Output, error) {
	dir := filepath.Join(work, "visual")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return scene.Output{}, err
	}
	env := r.env(dir)
	env.Warn = func(path, msg string) { r.warn(pl.sc.VisualPos(path), "scene %q: %s", pl.sc.ID, msg) }
	out, err := pl.rend.Render(ctx, pl.scene, env)
	if err == nil {
		return out, nil
	}
	if ctx.Err() != nil {
		return scene.Output{}, ctx.Err()
	}
	prox, _ := scene.Lookup(pl.scene.Form, scene.Proxy, nil)
	if prox == nil || prox.Name() == pl.rend.Name() {
		return scene.Output{}, fmt.Errorf("scene %s: %w", pl.sc.ID, err)
	}
	r.warn(pl.sc.Pos, "scene %q: renderer %s failed (%v); the proxy card shows instead", pl.sc.ID, pl.rend.Name(), media.Tail(err.Error()))
	dir = filepath.Join(work, "fallback")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return scene.Output{}, err
	}
	env.Work = dir
	out, err = prox.Render(ctx, pl.scene, env)
	if err != nil {
		return scene.Output{}, fmt.Errorf("scene %s: %w", pl.sc.ID, err)
	}
	return out, nil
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
