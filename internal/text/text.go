// Package text renders the text form at rendered fidelity (38b5): a card of a heading and a subheading, or a list of
// a heading and points, on the theme's ground inside its margin, drawn in Go with the embedded DejaVu faces.
package text

import (
	"context"
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/nbyoung/tudeo/internal/fonts"
	"github.com/nbyoung/tudeo/internal/scene"
	"github.com/nbyoung/tudeo/internal/theme"
)

func init() { scene.Register("text", scene.Rendered, Renderer{}) }

var known = map[string]bool{"heading": true, "subheading": true, "points": true}

// Renderer is the text form's renderer. It implements neither scene.Prober nor scene.Timer.
type Renderer struct{}

// Name returns "text/2".
func (Renderer) Name() string { return "text/2" }

// Check returns, sorted, each key of the visual block other than heading, subheading and points.
func (Renderer) Check(s scene.Scene) []string {
	var out []string
	for k := range s.Visual {
		if !known[k] {
			out = append(out, k)
		}
	}
	sort.Strings(out)
	return out
}

// Key returns "bookend" when the scene is a card that bookends the piece (D10, D12), and "" otherwise.
func (Renderer) Key(_ context.Context, s scene.Scene, _ scene.Env) (string, error) {
	if s.Bookend && !Read(s.Visual, nil).List() {
		return "bookend", nil
	}
	return "", nil
}

// Render reads the fields (D3), lays them out (D4 to D8), loads the lockup for a bookend card (D10), draws the frame
// and writes it to <env.Work>/text.png (D14). It fails only when the scene holds no text at all.
func (Renderer) Render(ctx context.Context, s scene.Scene, env scene.Env) (scene.Output, error) {
	th := env.Theme
	if th == nil {
		th = theme.Default()
	}
	c := Read(s.Visual, func(path, msg string) { env.Warnf(path, "%s", msg) })
	if c.Empty() {
		return scene.Output{}, fmt.Errorf("the scene has no heading, subheading or points")
	}
	warnMissing(c, env)
	box := th.Inset(scene.Stage)

	var lk *lockup
	var mark image.Image
	if s.Bookend && !c.List() && th.Logo == "lockup" && th.Lockup != "" {
		var err error
		if lk, err = readLockup(th.Lockup); err != nil {
			env.Warnf("", "the lockup %s does not load: %v; the card draws without it", th.Lockup, err)
			lk = nil
		}
	}
	var l Layout
	if lk != nil {
		l = Lay(c, box, lk.mark)
		img, err := drawLockup(ctx, lk, l.Lockup, th, env)
		if ctx.Err() != nil {
			return scene.Output{}, ctx.Err()
		}
		if err != nil {
			env.Warnf("", "the lockup %s does not load: %v; the card draws without it", th.Lockup, err)
			l = Lay(c, box, 0)
		} else {
			mark = img
		}
	} else {
		l = Lay(c, box, 0)
	}
	if l.Cut {
		if c.List() {
			env.Warnf("points", "the points do not fit inside the margin at %d px; %d of %d points show, the last cut short",
				pointFloor, l.Shown, len(c.Points))
		} else {
			env.Warnf("", "the card's text does not fit inside the margin; it is cut short")
		}
	}
	img := Draw(l, th, mark)
	if err := os.MkdirAll(env.Work, 0o755); err != nil {
		return scene.Output{}, err
	}
	path := filepath.Join(env.Work, "text.png")
	f, err := os.Create(path)
	if err != nil {
		return scene.Output{}, err
	}
	if err := png.Encode(f, img); err != nil {
		f.Close()
		return scene.Output{}, err
	}
	if err := f.Close(); err != nil {
		return scene.Output{}, err
	}
	return scene.Output{Path: path}, nil
}

// warnMissing warns once per field that holds characters the field's face lacks (D9).
func warnMissing(c Content, env scene.Env) {
	check := func(field string, f fonts.Face, ls ...[]string) {
		var all []string
		for _, l := range ls {
			all = append(all, l...)
		}
		miss := fonts.Missing(f, strings.Join(all, "\n"))
		if len(miss) == 0 {
			return
		}
		var names []string
		for i, r := range miss {
			if i == 3 {
				break
			}
			names = append(names, fmt.Sprintf("U+%04X", r))
		}
		env.Warnf(field, "%s holds characters that DejaVu lacks (%s); each draws as a box", field, strings.Join(names, ", "))
	}
	check("heading", fonts.Bold, c.Heading)
	check("subheading", fonts.Sans, c.Subheading)
	check("points", fonts.Sans, c.Points...)
}
