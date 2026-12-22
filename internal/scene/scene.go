// Package scene defines the seam between a cut and the renderers of the visual forms.
package scene

import (
	"context"
	"fmt"
	"image"
	"math"
	"sort"
	"sync"
	"time"

	"github.com/nbyoung/tudeo/internal/fonts"
	"github.com/nbyoung/tudeo/internal/media"
	"github.com/nbyoung/tudeo/internal/theme"
)

// Fidelity is a rung of the fidelity ladder (DESCRIPTION.md § 4.2).
type Fidelity int

const (
	Proxy Fidelity = iota
	Sketch
	Rendered
	Final
)

var names = [...]string{"proxy", "sketch", "rendered", "final"}

// ParseFidelity reads a scene's `fidelity` field; "" means Proxy.
func ParseFidelity(s string) (Fidelity, error) {
	if s == "" {
		return Proxy, nil
	}
	for i, n := range names {
		if s == n {
			return Fidelity(i), nil
		}
	}
	return Proxy, fmt.Errorf("fidelity %q is not proxy, sketch, rendered or final", s)
}

// String returns the field's spelling: proxy, sketch, rendered or final.
func (f Fidelity) String() string {
	if f < 0 || int(f) >= len(names) {
		return fmt.Sprintf("fidelity(%d)", int(f))
	}
	return names[f]
}

// Stage is the part of the frame where a renderer above proxy puts everything the viewer must see: the whole frame (S4, S15).
var Stage = image.Rect(0, 0, 1920, 1080)

// Timing places a scene's events in time, from the start of its segment (S3).
type Timing struct {
	Narration time.Duration            // the narration's length; 0 without narration
	Hold      time.Duration            // ceil30(Narration + pad): the scene's length unless the visual runs longer
	Cues      map[string]time.Duration // each [[cue]] at ceil30(Narration × s / S), the rule of S3
}

// Scene is what a renderer sees of one scene.
type Scene struct {
	ID       string
	Form     string
	Fidelity Fidelity       // the fidelity the piece requests
	Visual   map[string]any // the visual block as YAML decodes it; nil when absent
	Dir      string         // the piece file's directory, against which a relative source resolves
	Bookend  bool           // the scene is the piece's first or last; a one-scene piece's scene is both (S19). Nothing else of its position reaches a renderer
	Timing   *Timing        // set for Render alone; nil during Check, Key and Timed (S3)
}

// Env holds what every renderer may use. Later tasks add fields, such as the theme (a214).
type Env struct {
	Fonts  *fonts.Set
	FFmpeg *media.FFmpeg
	Work   string       // a scratch directory of this render alone, removed after it
	Theme  *theme.Theme // the piece's resolved theme; never nil in a cut (M8)
	Media  string       // the piece's media directory, <media_root>/<media>; "" when none resolves (S11)
	// Warn reports a problem with the visual that does not stop the render, such as a field of the wrong shape.
	// The path names a field within the visual block ("" for the block itself); the cut adds the position.
	// It is nil-safe through Env.Warnf.
	Warn func(path, msg string)
}

// Warnf reports a warning through Warn, if set.
func (e Env) Warnf(path, format string, args ...any) {
	if e.Warn != nil {
		e.Warn(path, fmt.Sprintf(format, args...))
	}
}

// Output is a rendered visual.
type Output struct {
	Path     string        // a 1920×1080 PNG, or an MP4 holding one H.264 stream at 1920×1080 and 30 fps
	Duration time.Duration // 0 for a still; the clip's own length otherwise
}

// A Renderer renders one form at one fidelity.
type Renderer interface {
	// Name identifies the renderer and its version in the cache key, such as "proxy/1".
	Name() string
	// Check returns the path, within the visual block, of each field the renderer does not know,
	// such as "steps[1].pause". The cut turns each into a warning with its position.
	Check(s Scene) []string
	// Key returns what outside the visual block changes the output, such as a source file's digest
	// or a tool's version. The proxy renderer returns "".
	Key(ctx context.Context, s Scene, env Env) (string, error)
	// Render writes the visual into env.Work.
	Render(ctx context.Context, s Scene, env Env) (Output, error)
}

// A Prober reports whether a renderer can run on this host, such as whether its tools are present (S2).
type Prober interface {
	Probe(ctx context.Context, env Env) error
}

// A Timer reports whether a scene's visual depends on its Timing (S12). A renderer without the method reads none.
type Timer interface {
	Timed(s Scene) bool
}

type slot struct {
	form string
	f    Fidelity
}

var (
	mu       sync.RWMutex
	registry = map[slot]Renderer{}
	// fallback is the proxy renderer of every form, set by the first registration of "" (any form) at Proxy.
	fallback Renderer
)

// Anyform is the form under which a renderer serves every form at that fidelity.
const Anyform = ""

// Register adds the renderer of a form at a fidelity. Registering a pair twice panics. The form Anyform
// registers the renderer for every form that has none of its own at that fidelity; the proxy renderer
// registers there.
func Register(form string, f Fidelity, r Renderer) {
	mu.Lock()
	defer mu.Unlock()
	k := slot{form, f}
	if _, dup := registry[k]; dup {
		panic(fmt.Sprintf("scene: renderer for %q at %v registered twice", form, f))
	}
	registry[k] = r
	if form == Anyform && f == Proxy {
		fallback = r
	}
}

// Lookup returns the renderer registered for the form at the highest fidelity not above f for which usable
// returns true, and the fidelity it delivers. A nil usable accepts every renderer. It falls back to the proxy
// renderer, which it returns whether or not usable accepts it, for every form, a form never registered included (S2).
func Lookup(form string, f Fidelity, usable func(Renderer) bool) (Renderer, Fidelity) {
	mu.RLock()
	defer mu.RUnlock()
	for g := f; g > Proxy; g-- {
		if r, ok := registry[slot{form, g}]; ok && (usable == nil || usable(r)) {
			return r, g
		}
	}
	if r, ok := registry[slot{form, Proxy}]; ok {
		return r, Proxy
	}
	return fallback, Proxy
}

// Renderers returns every renderer that serves the form, from the highest fidelity to the proxy renderer, which
// comes last and is always present once the proxy package is linked in (S1).
func Renderers(form string) []Renderer {
	mu.RLock()
	defer mu.RUnlock()
	var out []Renderer
	for g := Final; g > Proxy; g-- {
		if r, ok := registry[slot{form, g}]; ok {
			out = append(out, r)
		}
	}
	if r, ok := registry[slot{form, Proxy}]; ok {
		out = append(out, r)
	} else if fallback != nil {
		out = append(out, fallback)
	}
	return out
}

// Forms returns the forms for which a renderer is registered, sorted; the proxy renderer's Anyform is not among them.
func Forms() []string {
	mu.RLock()
	defer mu.RUnlock()
	seen := map[string]bool{}
	var out []string
	for k := range registry {
		if k.form != Anyform && !seen[k.form] {
			seen[k.form] = true
			out = append(out, k.form)
		}
	}
	sort.Strings(out)
	return out
}

// Unregister removes a registration; tests use it to restore the registry.
func Unregister(form string, f Fidelity) {
	mu.Lock()
	defer mu.Unlock()
	delete(registry, slot{form, f})
}

// Fit returns where a picture of w×h units, w and h positive, lands when scaled to the largest size that fits box
// whole, keeping its shape: the placed rectangle in whole pixels, centred in box, and the scale in pixels per unit.
// It enlarges as readily as it shrinks; a caller that must not enlarge caps the scale and re-centres (0ed2 D8).
func Fit(w, h float64, box image.Rectangle) (placed image.Rectangle, scale float64) {
	scale = min(float64(box.Dx())/w, float64(box.Dy())/h)
	pw := min(int(math.Round(w*scale)), box.Dx())
	ph := min(int(math.Round(h*scale)), box.Dy())
	pw, ph = max(pw, 1), max(ph, 1)  // an extreme shape keeps a pixel
	x := box.Min.X + (box.Dx()-pw)/2 // an odd spare pixel falls to the right or bottom margin
	y := box.Min.Y + (box.Dy()-ph)/2
	return image.Rect(x, y, x+pw, y+ph), scale
}
