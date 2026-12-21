// Package swatch draws a theme's slots and checked pairs as one 1920×1080 still. It demonstrates that a renderer
// reads only the theme (a214); it serves the form "theme-swatch" at rendered fidelity and the `tudeo theme` command.
// The drawing helpers stay private to this package until a form task shares them.
package swatch

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/nbyoung/tudeo/internal/fonts"
	"github.com/nbyoung/tudeo/internal/media"
	"github.com/nbyoung/tudeo/internal/scene"
	"github.com/nbyoung/tudeo/internal/theme"
)

// Form is the form the demonstration renderer serves.
const Form = "theme-swatch"

func init() { scene.Register(Form, scene.Rendered, Renderer{}) }

// Renderer draws the swatch of the scene's theme.
type Renderer struct{}

// Name returns "theme-swatch/1".
func (Renderer) Name() string { return "theme-swatch/1" }

// Check names each field but `title`.
func (Renderer) Check(s scene.Scene) []string {
	var out []string
	for k := range s.Visual {
		if k != "title" {
			out = append(out, k)
		}
	}
	return out
}

// Key returns "": the theme's digest, which the cut adds, is all that lies outside the visual block.
func (Renderer) Key(context.Context, scene.Scene, scene.Env) (string, error) { return "", nil }

// Render draws the swatch under env.Theme.
func (Renderer) Render(ctx context.Context, s scene.Scene, env scene.Env) (scene.Output, error) {
	title, _ := s.Visual["title"].(string)
	if title == "" {
		title = s.ID
	}
	out := filepath.Join(env.Work, "swatch.png")
	if err := Draw(ctx, env.FFmpeg, env.Fonts, env.Theme, title, env.Work, out); err != nil {
		return scene.Output{}, err
	}
	return scene.Output{Path: out}, nil
}

type drawing struct {
	filters []string
	work    string
	f       *fonts.Set
	n       int
	err     error
}

func (d *drawing) box(x, y, w, h int, c theme.Colour, fill bool) {
	t := "fill"
	if !fill {
		t = "3"
	}
	d.filters = append(d.filters, fmt.Sprintf("drawbox=x=%d:y=%d:w=%d:h=%d:color=%s:t=%s", x, y, w, h, c.FFmpeg(), t))
}

func (d *drawing) text(x, y, size int, face fonts.Face, c theme.Colour, s string) {
	d.n++
	p := filepath.Join(d.work, fmt.Sprintf("t%03d.txt", d.n))
	if err := os.WriteFile(p, []byte(s), 0o644); err != nil && d.err == nil {
		d.err = err
	}
	d.filters = append(d.filters, media.DrawText(media.Text{Font: d.f.Path(face), File: p, Colour: c.FFmpeg(), Size: size,
		X: fmt.Sprint(x), Y: fmt.Sprint(y)}))
}

// Draw writes the swatch of t into out, using work for scratch files.
func Draw(ctx context.Context, ff *media.FFmpeg, f *fonts.Set, t *theme.Theme, title, work, out string) error {
	d := &drawing{work: work, f: f}
	in := t.Inset(scene.Stage)
	x0, y0 := in.Min.X, in.Min.Y
	d.text(x0, y0, 44, fonts.Sans, t.Heading, title)
	d.text(x0, in.Max.Y-30, 24, fonts.Sans, t.Muted, "theme "+t.Name+" · brand "+t.Brand+" · digest "+t.Digest)
	// the slots, left column
	slots := []struct {
		n string
		c theme.Colour
	}{{"background", t.Background}, {"panel", t.Panel}, {"text", t.Text}, {"heading", t.Heading}, {"emphasis", t.Emphasis},
		{"muted", t.Muted}, {"rule", t.Rule}, {"terminal.background", t.Terminal.Background}, {"terminal.text", t.Terminal.Text},
		{"terminal.prompt", t.Terminal.Prompt}}
	y := y0 + 90
	for _, s := range slots {
		d.box(x0, y, 56, 56, s.c, true)
		d.box(x0, y, 56, 56, t.Rule, false)
		d.text(x0+76, y+14, 28, fonts.Mono, t.Text, fmt.Sprintf("%-20s %s", s.n, s.c.Hex()))
		y += 66
	}
	// the terminal's sixteen colours on its ground
	d.box(x0, y+10, 16*40+16, 72, t.Terminal.Background, true)
	for i, c := range t.Terminal.ANSI {
		d.box(x0+8+i*40, y+26, 32, 40, c, true)
	}
	kind := "stock"
	if !t.Terminal.Stock {
		kind = "the theme's own"
	}
	d.text(x0, y+92, 24, fonts.Sans, t.Muted, "terminal palette: "+kind+" (sixteen colours)")
	// the checked pairs, right column
	px := x0 + 640
	py := y0 + 90
	d.text(px, py-4, 26, fonts.Sans, t.Muted, fmt.Sprintf("checked pairs, floor %s = %g:1", t.Contrast, t.Floor))
	py += 44
	grounds := map[string]theme.Colour{"background": t.Background, "panel": t.Panel, "terminal.background": t.Terminal.Background}
	texts := map[string]theme.Colour{"text": t.Text, "heading": t.Heading, "emphasis": t.Emphasis, "muted": t.Muted,
		"terminal.text": t.Terminal.Text, "terminal.prompt": t.Terminal.Prompt}
	worst, below, n := 99.0, 0, 0
	for _, p := range t.Pairs() {
		g, ok := grounds[p.Ground]
		tc, ok2 := texts[p.Text]
		if !ok || !ok2 {
			n++
			if p.Ratio < worst {
				worst = p.Ratio
			}
			if p.Ratio+1e-9 < t.Floor {
				below++
			}
			continue
		}
		d.box(px, py, 270, 44, g, true)
		d.box(px, py, 270, 44, t.Rule, false)
		d.text(px+14, py+7, 28, fonts.Sans, tc, "Aa sample text")
		verdict := "pass"
		if p.Ratio+1e-9 < t.Floor {
			verdict = "BELOW"
		}
		d.text(px+290, py+9, 22, fonts.Mono, t.Text, fmt.Sprintf("%-15s on %-19s %5.2f:1 %s", p.Text, p.Ground, p.Ratio, verdict))
		py += 52
	}
	if n > 0 {
		d.text(px, py+6, 24, fonts.Sans, t.Text, fmt.Sprintf("the theme's own ANSI colours: %d checked, lowest %.2f:1, %d below", n, worst, below))
	}
	if d.err != nil {
		return d.err
	}
	vf := strings.Join(d.filters, ",")
	script := filepath.Join(work, "filters.txt")
	if err := os.WriteFile(script, []byte(vf), 0o644); err != nil {
		return err
	}
	return ff.Run(ctx, "-y", "-f", "lavfi", "-i", fmt.Sprintf("color=c=%s:s=1920x1080:r=30", t.Background.FFmpeg()),
		"-/filter:v", script, "-frames:v", "1", out)
}
