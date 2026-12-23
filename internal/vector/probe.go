package vector

import (
	"bytes"
	"context"
	"errors"
	"image"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/nbyoung/tudeo/internal/media"
	"github.com/nbyoung/tudeo/internal/scene"
)

// The probe's messages (D12), which tudeo doctor maps to its rows.
var (
	ErrNoDot   = errors.New("dot is not on PATH")
	ErrNoPango = errors.New("dot cannot measure DejaVu Sans; its text layout plugin is missing")
	ErrNoSVG   = errors.New("ffmpeg cannot decode SVG; it needs the librsvg decoder")
)

const tinySVG = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 8 8"><rect width="8" height="8" fill="#ffffff"/></svg>`

// Probe checks that dot runs, measures DejaVu Sans through the private fontconfig, and that ffmpeg decodes SVG.
func (Renderer) Probe(ctx context.Context, env scene.Env) error {
	if _, err := exec.LookPath("dot"); err != nil {
		return ErrNoDot
	}
	dir, err := os.MkdirTemp("", "tudeo-vector-probe-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	conf, err := env.Fonts.WriteConfig(dir)
	if err != nil {
		return err
	}
	// Without Graphviz's Pango plugin, dot sizes boxes from built-in metrics and resolves no face.
	var errb bytes.Buffer
	cmd := command(ctx, conf, "-v", "-Tsvg")
	cmd.Stdin = strings.NewReader(`digraph{a[fontname="` + face + `"]}`)
	cmd.Stderr = &errb
	err = cmd.Run()
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if err != nil || !resolved(errb.String(), dir) {
		return ErrNoPango
	}
	setDotVersion(firstLine(errb.String()))
	err = env.FFmpeg.DrawSVG(ctx, media.SVG{Doc: []byte(tinySVG), Canvas: image.Pt(8, 8), At: image.Rect(0, 0, 8, 8),
		Fontconfig: conf}, filepath.Join(dir, "probe.png"))
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if err != nil {
		return ErrNoSVG
	}
	return nil
}

// resolved reports whether dot's verbose output resolves the default face to a file inside dir.
func resolved(out, dir string) bool {
	dirs := []string{dir}
	if real, err := filepath.EvalSymlinks(dir); err == nil {
		dirs = append(dirs, real)
	}
	for _, l := range strings.Split(out, "\n") {
		if !strings.Contains(l, `fontname: "`+face+`" resolved to:`) {
			continue
		}
		for _, d := range dirs {
			if strings.Contains(l, d+string(os.PathSeparator)) {
				return true
			}
		}
	}
	return false
}
