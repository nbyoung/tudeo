// Package vector renders the vector form: a still diagram from a DOT or plain SVG source, fitted to the stage (0ed2).
package vector

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/nbyoung/tudeo/internal/scene"
)

func init() { scene.Register("vector", scene.Rendered, Renderer{}) }

// typeFloor is the smallest type, in pixels, that a diagram may fall to without a warning (M1).
const typeFloor = 24

// Renderer draws a vector scene at rendered fidelity. A sketch request gets the proxy card (M5).
type Renderer struct{}

// Name returns "vector/1".
func (Renderer) Name() string { return "vector/1" }

// Check reports each field of the visual besides `source` and the proxy's `describe` (M1).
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

func sourceOf(s scene.Scene) (name, path string, err error) {
	v, ok := s.Visual["source"]
	if !ok || v == nil {
		return "", "", fmt.Errorf("the vector scene states no `source`")
	}
	name, ok = v.(string)
	if !ok || name == "" {
		return "", "", fmt.Errorf("`source` is not a file name")
	}
	p := filepath.Join(s.Dir, name)
	if _, inDir := inside(s.Dir, p); !inDir {
		if _, err := os.Stat(p); err != nil {
			return "", "", fmt.Errorf("the source %q does not exist", name)
		}
		return "", "", fmt.Errorf("the source %q lies outside the piece's directory", name)
	}
	return name, p, nil
}

var imageRefRe = regexp.MustCompile(`(?i)(?:src|image)\s*=\s*"([^"]+)"`)

func digest(parts ...[]byte) string {
	h := sha256.New()
	for _, p := range parts {
		fmt.Fprintf(h, "%d:", len(p))
		h.Write(p)
	}
	return hex.EncodeToString(h.Sum(nil))
}

// Key returns the digest of the source file, of each image a DOT source names, of the theme's slots, and
// the versions of dot, which draws the layout.
func (Renderer) Key(ctx context.Context, s scene.Scene, env scene.Env) (string, error) {
	_, p, err := sourceOf(s)
	if err != nil {
		return "", err
	}
	src, err := os.ReadFile(p)
	if err != nil {
		return "", err
	}
	parts := [][]byte{src, []byte(standIn().digest())}
	if kindOf(p) == "dot" {
		dv, err := dotVersion(ctx)
		if err != nil {
			return "", err
		}
		parts = append(parts, []byte(dv))
		for _, m := range imageRefRe.FindAllSubmatch(src, -1) {
			if ip, ok := inside(s.Dir, filepath.Join(s.Dir, string(m[1]))); ok {
				if data, err := os.ReadFile(ip); err == nil {
					parts = append(parts, data)
				}
			}
		}
	}
	return digest(parts...), nil
}

func kindOf(path string) string {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".dot", ".gv":
		return "dot"
	case ".svg":
		return "svg"
	}
	return ""
}

func dotVersion(ctx context.Context) (string, error) {
	var b bytes.Buffer
	cmd := exec.CommandContext(ctx, "dot", "-V")
	cmd.Stderr, cmd.Stdout = &b, &b
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("dot is not available: %v", err)
	}
	return strings.TrimSpace(b.String()), nil
}

const tinySVG = `<svg xmlns="http://www.w3.org/2000/svg" width="8" height="8"><rect width="8" height="8" fill="#fff"/></svg>`

// Probe checks that dot runs and that ffmpeg decodes an SVG (S2).
func (Renderer) Probe(ctx context.Context, env scene.Env) error {
	if _, err := dotVersion(ctx); err != nil {
		return err
	}
	dir, err := os.MkdirTemp("", "tudeo-vector-probe-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	p := filepath.Join(dir, "probe.svg")
	if err := os.WriteFile(p, []byte(tinySVG), 0o644); err != nil {
		return err
	}
	if err := runFFmpeg(ctx, nil, "-i", p, "-frames:v", "1", "-f", "null", "-"); err != nil {
		return fmt.Errorf("ffmpeg cannot decode SVG (it needs librsvg): %w", err)
	}
	return nil
}

func runFFmpeg(ctx context.Context, env []string, args ...string) error {
	var errb bytes.Buffer
	cmd := exec.CommandContext(ctx, "ffmpeg", append([]string{"-hide_banner", "-loglevel", "error", "-y"}, args...)...)
	cmd.Env = append(os.Environ(), env...)
	cmd.Stderr = &errb
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return fmt.Errorf("ffmpeg: %v: %s", err, tail(errb.String()))
	}
	return nil
}

// Render draws the source as one 1920×1080 still: fitted inside the theme's margin, drawn at the final size, on
// the theme's ground.
func (Renderer) Render(ctx context.Context, s scene.Scene, env scene.Env) (scene.Output, error) {
	name, p, err := sourceOf(s)
	if err != nil {
		return scene.Output{}, err
	}
	kind := kindOf(p)
	if kind == "" {
		return scene.Output{}, fmt.Errorf("the source %q is neither a .dot nor a .svg file", name)
	}
	src, err := os.ReadFile(p)
	if err != nil {
		return scene.Output{}, err
	}
	t := standIn()
	conf, err := fontConfig(env.Work, filepath.Dir(env.Fonts.Path(0)))
	if err != nil {
		return scene.Output{}, err
	}
	svg := string(src)
	if kind == "dot" {
		out, err := layout(ctx, t, svg, s.Dir, conf, func(l string) { env.Warnf("source", "dot: %s", l) })
		if err != nil {
			return scene.Output{}, fmt.Errorf("%s: %w", name, err)
		}
		svg = string(out)
	}
	g, err := measure(svg)
	if err != nil {
		return scene.Output{}, fmt.Errorf("%s: %w", name, err)
	}
	stage := scene.Stage
	mx, my := int(t.Margin*float64(stage.Dx())+0.5), int(t.Margin*float64(stage.Dy())+0.5)
	boxW, boxH := stage.Dx()-2*mx, stage.Dy()-2*my
	scale, w, h := fit(g, boxW, boxH)
	if small := smallestType(svg) * scale; small > 0 && small < typeFloor {
		env.Warnf("source", "the diagram's smallest type lands at %.1f px, under %d px", small, typeFloor)
	}
	svg = resize(svg, g, w, h, t.Background, kind == "dot")
	if svg, err = inlineImages(svg, s.Dir); err != nil {
		return scene.Output{}, fmt.Errorf("%s: %w", name, err)
	}
	svgPath := filepath.Join(env.Work, "diagram.svg")
	if err := os.WriteFile(svgPath, []byte(svg), 0o644); err != nil {
		return scene.Output{}, err
	}
	out := filepath.Join(env.Work, "vector.png")
	x, y := mx+(boxW-w)/2, my+(boxH-h)/2
	bg := "0x" + strings.TrimPrefix(t.Background, "#")
	err = runFFmpeg(ctx, []string{"FONTCONFIG_FILE=" + conf},
		"-i", svgPath, "-f", "lavfi", "-i", fmt.Sprintf("color=c=%s:s=%dx%d:d=1,format=rgb24", bg, stage.Dx(), stage.Dy()),
		"-filter_complex", fmt.Sprintf("[1:v][0:v]overlay=%d:%d:format=rgb,format=rgb24", x, y),
		"-frames:v", "1", out)
	if err != nil {
		return scene.Output{}, err
	}
	return scene.Output{Path: out}, nil
}
