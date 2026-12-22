// Package vector renders the vector form: one still diagram from a DOT or plain SVG source, fitted to the stage
// inside the theme's margin (0ed2).
package vector

import (
	"context"
	"errors"
	"fmt"
	"image"
	"math"
	"os"
	"path/filepath"
	"sort"

	"github.com/nbyoung/tudeo/internal/media"
	"github.com/nbyoung/tudeo/internal/scene"
)

func init() { scene.Register("vector", scene.Rendered, Renderer{}) }

// Renderer draws a vector scene at rendered fidelity. It implements scene.Renderer and scene.Prober, and not
// scene.Timer: a still reads no Timing (S3, S12).
type Renderer struct{}

// Name returns "vector/2"; the prototype was "vector/1".
func (Renderer) Name() string { return "vector/2" }

// TypeFloor is the smallest type, in pixels of the final frame, that draws without a warning (M1, D10).
const TypeFloor = 24

// Check returns, sorted, each field of the visual block other than `source` and `describe` (D2).
func (Renderer) Check(s scene.Scene) []string {
	var out []string
	for k := range s.Visual {
		if k != "source" && k != "describe" {
			out = append(out, k)
		}
	}
	sort.Strings(out)
	return out
}

// kindOf returns "dot" or "svg" by the source's suffix, in lower case as the schema's pattern has it, else "".
func kindOf(name string) string {
	switch filepath.Ext(name) {
	case ".dot":
		return "dot"
	case ".svg":
		return "svg"
	}
	return ""
}

// sourceName returns the visual's `source`.
func sourceName(s scene.Scene) (string, error) {
	v, ok := s.Visual["source"]
	if !ok || v == nil || v == "" {
		return "", errors.New("the vector scene states no source")
	}
	name, ok := v.(string)
	if !ok || kindOf(name) == "" {
		return "", errors.New("`source` must be a relative path ending .dot or .svg")
	}
	return name, nil
}

// Render writes env.Work/vector.png, 1920×1080, and returns it with Duration 0 (D6 to D10).
func (Renderer) Render(ctx context.Context, s scene.Scene, env scene.Env) (scene.Output, error) {
	var none scene.Output
	name, err := sourceName(s)
	if err != nil {
		return none, err
	}
	within := bound(s.Dir)
	path, err := resolve(within, s.Dir, name)
	switch {
	case errors.Is(err, errOutside):
		return none, fmt.Errorf("the source %s lies outside the workspace", name)
	case err != nil:
		return none, fmt.Errorf("no file %s", name)
	}
	src, err := os.ReadFile(path)
	if err != nil {
		return none, err
	}
	conf, err := env.Fonts.WriteConfig(env.Work)
	if err != nil {
		return none, err
	}
	warn := func(msg string) { env.Warnf("source", "%s", msg) }
	dot := kindOf(name) == "dot"
	keyed := references(src, dot)
	doc := src
	if dot {
		if bodyStart(string(src)) < 0 {
			return none, fmt.Errorf("%s: the DOT source holds no graph body", name)
		}
		if err := checkImages(within, s.Dir, src, keyed); err != nil {
			return none, fmt.Errorf("%s: %w", name, err)
		}
		if doc, err = layout(ctx, env.Theme, src, s.Dir, conf, warn); err != nil {
			if ctx.Err() != nil {
				return none, ctx.Err()
			}
			return none, fmt.Errorf("%s: %w", name, err)
		}
	}
	_, _, w, h, err := media.SVGExtent(doc)
	if err != nil {
		return none, fmt.Errorf("%s: %w", name, err)
	}
	if doc, err = inline(doc, s.Dir, within, keyed, warn); err != nil {
		return none, fmt.Errorf("%s: %w", name, err)
	}
	at, scale := scene.Fit(w, h, env.Theme.Inset(scene.Stage))
	if px := smallest(doc) * scale; px > 0 && px < TypeFloor-1e-9 {
		env.Warnf("source", "the diagram's smallest type lands at %.1f px, under %d px; draw it for the frame's shape or split it across scenes",
			math.Floor(px*10+1e-9)/10, TypeFloor)
	}
	out := filepath.Join(env.Work, "vector.png")
	err = env.FFmpeg.DrawSVG(ctx, media.SVG{Doc: doc, Canvas: image.Pt(scene.Stage.Dx(), scene.Stage.Dy()), At: at,
		Ground: env.Theme.Background.Hex(), Fontconfig: conf}, out)
	if err != nil {
		if ctx.Err() != nil {
			return none, ctx.Err()
		}
		return none, fmt.Errorf("%s: %w", name, err)
	}
	return scene.Output{Path: out}, nil
}
