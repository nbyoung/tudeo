// Package proxy renders every form's proxy card: a text card of the intended visual (D4).
package proxy

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/nbyoung/tudeo/internal/fonts"
	"github.com/nbyoung/tudeo/internal/media"
	"github.com/nbyoung/tudeo/internal/scene"
)

func init() { scene.Register(scene.Anyform, scene.Proxy, Renderer{}) }

// Card geometry and colours (D4).
const (
	Width, Height = 1920, 1080
	Background    = "0x1e2430"
	headerColour  = "0x8a93a6"
	bodyColour    = "0xf2f2f2"
	bodyX, bodyY  = 60, 110
	bodyW, bodyH  = 1800, 860
	spacing       = 12
)

// Renderer is the proxy card renderer, which serves every form.
type Renderer struct{}

// Name returns "proxy/1".
func (Renderer) Name() string { return "proxy/1" }

// Key returns "": nothing outside the visual block changes a card.
func (Renderer) Key(context.Context, scene.Scene, scene.Env) (string, error) { return "", nil }

// known lists the fields that the proxy card reads, by form. Every other form reads `describe` and, where the form's
// schema names it, `source` (fcb6 D4 as S16 amends it): a screen capture's schema names no `source`.
var known = map[string][]string{
	"text":                 {"heading", "subheading", "points"},
	"terminal-static":      {"lines"},
	"terminal-interactive": {"steps"},
	"screen-capture":       {"describe"},
}

var knownStep = []string{"type", "start", "keys", "wait"}

func fieldsOf(form string) []string {
	if f, ok := known[form]; ok {
		return f
	}
	return []string{"describe", "source"}
}

func in(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

// Check reports every field outside the form's set, at any depth.
func (Renderer) Check(s scene.Scene) []string {
	var out []string
	keys := make([]string, 0, len(s.Visual))
	for k := range s.Visual {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		if !in(fieldsOf(s.Form), k) {
			out = append(out, k)
			continue
		}
		if s.Form == "terminal-interactive" && k == "steps" {
			if steps, ok := s.Visual[k].([]any); ok {
				for i, st := range steps {
					if m, ok := st.(map[string]any); ok {
						out = append(out, unknownKeys(fmt.Sprintf("steps[%d]", i), m, knownStep)...)
					}
				}
			}
		}
	}
	return out
}

func unknownKeys(prefix string, m map[string]any, known []string) []string {
	var keys, out []string
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		if !in(known, k) {
			out = append(out, prefix+"."+k)
		}
	}
	return out
}

// scalar returns a scalar's text: a number or a Boolean reads as its text.
func scalar(v any) (string, bool) {
	switch v.(type) {
	case string, int, int64, uint64, float64, bool:
		return fmt.Sprint(v), true
	}
	return "", false
}

// text reads a text field, warning on the wrong shape.
func text(env scene.Env, v map[string]any, key string) string {
	x, ok := v[key]
	if !ok || x == nil {
		return ""
	}
	t, ok := scalar(x)
	if !ok {
		env.Warnf(key, "`%s` is not text; it is ignored", key)
	}
	return t
}

// list reads a list field of scalars, warning on the wrong shape.
func list(env scene.Env, v map[string]any, key string) []string {
	x, ok := v[key]
	if !ok || x == nil {
		return nil
	}
	items, ok := x.([]any)
	if !ok {
		env.Warnf(key, "`%s` is not a list; it is ignored", key)
		return nil
	}
	var out []string
	for i, it := range items {
		t, ok := scalar(it)
		if !ok {
			env.Warnf(fmt.Sprintf("%s[%d]", key, i), "an item of `%s` is not text; it is ignored", key)
			continue
		}
		out = append(out, t)
	}
	return out
}

// Header returns the card's header text.
func Header(s scene.Scene) string {
	h := fmt.Sprintf("%s · %s · proxy", s.ID, s.Form)
	if s.Fidelity > scene.Proxy {
		h += fmt.Sprintf(" (%s requested)", s.Fidelity)
	}
	return h
}

// Body returns the body's paragraphs, face and start size.
func Body(env scene.Env, s scene.Scene) (paras []string, face fonts.Face, size int) {
	v := s.Visual
	noVisual := func() {
		env.Warnf("", "scene %q has no visual to show; its id stands in", s.ID)
	}
	switch s.Form {
	case "text":
		heading, sub, points := text(env, v, "heading"), text(env, v, "subheading"), list(env, v, "points")
		if heading == "" && sub == "" && len(points) == 0 {
			noVisual()
			return []string{s.ID}, fonts.Sans, 64
		}
		paras = []string{heading}
		if sub != "" {
			paras = append(paras, "", sub)
		}
		for _, p := range points {
			paras = append(paras, "", "•  "+p)
		}
		return paras, fonts.Sans, 64
	case "terminal-static":
		lines := list(env, v, "lines")
		if len(lines) == 0 {
			noVisual()
			return []string{s.ID}, fonts.Mono, 44
		}
		return lines, fonts.Mono, 44
	case "terminal-interactive":
		if x, ok := v["steps"]; ok && x != nil {
			steps, isList := x.([]any)
			if !isList {
				env.Warnf("steps", "`steps` is not a list; it is ignored")
			}
			for i, st := range steps {
				m, ok := st.(map[string]any)
				if !ok {
					env.Warnf(fmt.Sprintf("steps[%d]", i), "a step is not a mapping; it is ignored")
					continue
				}
				if t, has := m["type"]; has {
					tt, ok := scalar(t)
					if !ok {
						env.Warnf(fmt.Sprintf("steps[%d].type", i), "`type` is not text; it is ignored")
						continue
					}
					paras = append(paras, "$ "+tt)
				}
			}
		}
		return append(paras, "", "[a scripted terminal session]"), fonts.Mono, 48
	}
	if d := text(env, v, "describe"); d != "" {
		return []string{d}, fonts.Sans, 52
	}
	if s.Form != "screen-capture" { // its schema names no source (S16)
		if src := text(env, v, "source"); src != "" {
			return []string{"source: " + src}, fonts.Sans, 52
		}
	}
	noVisual()
	return []string{s.ID}, fonts.Sans, 52
}

// Render draws the card into env.Work in one ffmpeg run.
func (Renderer) Render(ctx context.Context, s scene.Scene, env scene.Env) (scene.Output, error) {
	paras, face, size := Body(env, s)
	lines, used, truncated := fonts.Fit(face, paras, size, 24, bodyW, bodyH, spacing)
	if truncated {
		env.Warnf("", "the card's text of scene %q is too long to show whole; it ends in an ellipsis", s.ID)
	}
	headF, bodyF := filepath.Join(env.Work, "head.txt"), filepath.Join(env.Work, "body.txt")
	if err := os.WriteFile(headF, []byte(Header(s)), 0o644); err != nil {
		return scene.Output{}, err
	}
	if err := os.WriteFile(bodyF, []byte(strings.Join(lines, "\n")), 0o644); err != nil {
		return scene.Output{}, err
	}
	vf := strings.Join([]string{
		media.DrawText(media.Text{Font: env.Fonts.Path(fonts.Sans), File: headF, Colour: headerColour, Size: 30,
			X: "60", Y: "50"}),
		media.DrawText(media.Text{Font: env.Fonts.Path(face), File: bodyF, Colour: bodyColour, Size: used, Spacing: spacing,
			X: fmt.Sprintf("%d+(%d-text_w)/2", bodyX, bodyW), Y: fmt.Sprintf("%d+(%d-text_h)/2", bodyY, bodyH)}),
	}, ",")
	out := filepath.Join(env.Work, "card.png")
	err := env.FFmpeg.Run(ctx, "-y", "-f", "lavfi", "-i", fmt.Sprintf("color=c=%s:s=%dx%d:r=30", Background, Width, Height),
		"-vf", vf, "-frames:v", "1", out)
	if err != nil {
		return scene.Output{}, err
	}
	return scene.Output{Path: out}, nil
}
