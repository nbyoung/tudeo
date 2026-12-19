// Package terminal renders the terminal-static and terminal-interactive forms on VHS 2 (task 082b).
//
// Both forms render at rendered fidelity alone (M9). A static scene prints its `lines` through a short hidden tape and
// takes a screenshot (M1, M2). An interactive scene runs its `steps` after a hidden `setup` and records a clip that
// ends at the last event (M3). A session runs in a throwaway directory from a small environment (M4).
package terminal

import (
	"context"
	"crypto/sha256"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/nbyoung/tudeo/internal/scene"
)

// The two forms.
const (
	Static      = "terminal-static"
	Interactive = "terminal-interactive"
)

func init() {
	scene.Register(Static, scene.Rendered, &Renderer{form: Static})
	scene.Register(Interactive, scene.Rendered, &Renderer{form: Interactive})
}

// Renderer draws one of the two terminal forms.
type Renderer struct {
	form string
	vhs  string // the vhs executable; "vhs" on the PATH when empty
	// theme is the stand-in for a214's Env.Theme; the zero value means standIn().
	theme Theme

	once    sync.Once
	version string
	verErr  error
}

// Name identifies the renderer and its version in the cache key.
func (r *Renderer) Name() string { return r.form + "/1" }

func (r *Renderer) vhsPath() string {
	if r.vhs != "" {
		return r.vhs
	}
	return "vhs"
}

func (r *Renderer) th() Theme {
	if r.theme.Background == "" {
		return standIn()
	}
	return r.theme
}

var versionRE = regexp.MustCompile(`v?(\d+)\.(\d+)\.(\d+)`)

// vhsVersion returns the first line of `vhs --version`, which carries the version and the commit.
func (r *Renderer) vhsVersion(ctx context.Context) (string, error) {
	r.once.Do(func() {
		path, err := exec.LookPath(r.vhsPath())
		if err != nil {
			r.verErr = fmt.Errorf("vhs is not on PATH")
			return
		}
		out, err := exec.CommandContext(ctx, path, "--version").Output()
		if err != nil {
			r.verErr = fmt.Errorf("vhs --version: %w", err)
			return
		}
		line, _, _ := strings.Cut(strings.TrimSpace(string(out)), "\n")
		m := versionRE.FindStringSubmatch(line)
		if m == nil {
			r.verErr = fmt.Errorf("vhs reports no version: %q", line)
			return
		}
		if major, _ := strconv.Atoi(m[1]); major < 2 {
			r.verErr = fmt.Errorf("vhs %s.%s.%s is older than 2.0", m[1], m[2], m[3])
			return
		}
		r.version = line
	})
	return r.version, r.verErr
}

// Probe requires VHS 2.0 or later on the PATH (S2, M9). VHS 2 draws the terminal itself and needs no browser or ttyd,
// only ffmpeg, which the cut probes. A missing emoji font is not fatal.
func (r *Renderer) Probe(ctx context.Context, env scene.Env) error {
	_, err := r.vhsVersion(ctx)
	return err
}

// Key returns VHS's version, the emoji font and the theme: what outside the visual block changes the output (M5).
func (r *Renderer) Key(ctx context.Context, s scene.Scene, env scene.Env) (string, error) {
	v, err := r.vhsVersion(ctx)
	if err != nil {
		return "", err
	}
	emoji := "none"
	if p := emojiFont(); p != "" {
		if st, err := os.Stat(p); err == nil {
			emoji = fmt.Sprintf("%s:%d", filepath.Base(p), st.Size())
		}
	}
	th := r.th()
	keys := make([]string, 0, len(th.Palette))
	for k := range th.Palette {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	h := sha256.New()
	fmt.Fprint(h, th.Background, th.Text, th.Prompt, th.Selection)
	for _, k := range keys {
		fmt.Fprint(h, k, th.Palette[k])
	}
	return fmt.Sprintf("vhs=%s emoji=%s theme=%x", v, emoji, h.Sum(nil)[:8]), nil
}

// visual is a decoded visual block.
type visual struct {
	lines []string
	setup []string
	env   map[string]string
	steps []step
}

func asStrings(v any) ([]string, error) {
	l, ok := v.([]any)
	if !ok {
		return nil, fmt.Errorf("is not a list")
	}
	out := make([]string, len(l))
	for i, x := range l {
		s, ok := x.(string)
		if !ok {
			return nil, fmt.Errorf("[%d] is not text", i)
		}
		out[i] = s
	}
	return out, nil
}

func parse(s scene.Scene) (visual, error) {
	var v visual
	if s.Form == Static {
		raw, ok := s.Visual["lines"]
		if !ok {
			return v, fmt.Errorf("scene %q: a terminal-static visual needs lines", s.ID)
		}
		var err error
		if v.lines, err = asStrings(raw); err != nil {
			return v, fmt.Errorf("scene %q: lines %w", s.ID, err)
		}
		return v, nil
	}
	if sess, ok := s.Visual["session"].(map[string]any); ok {
		if raw, ok := sess["setup"]; ok {
			var err error
			if v.setup, err = asStrings(raw); err != nil {
				return v, fmt.Errorf("scene %q: session.setup %w", s.ID, err)
			}
		}
		if e, ok := sess["env"].(map[string]any); ok {
			v.env = map[string]string{}
			for k, x := range e {
				v.env[k] = fmt.Sprint(x)
			}
		}
	}
	raw, ok := s.Visual["steps"].([]any)
	if !ok {
		return v, fmt.Errorf("scene %q: a terminal-interactive visual needs steps", s.ID)
	}
	for i, x := range raw {
		m, ok := x.(map[string]any)
		if !ok {
			return v, fmt.Errorf("scene %q: steps[%d] is not a mapping", s.ID, i)
		}
		t, hasT := m["type"]
		w, hasW := m["wait"]
		if hasT == hasW {
			return v, fmt.Errorf("scene %q: steps[%d] holds exactly one of type and wait", s.ID, i)
		}
		if hasT {
			str, ok := t.(string)
			if !ok {
				return v, fmt.Errorf("scene %q: steps[%d].type is not text", s.ID, i)
			}
			v.steps = append(v.steps, step{typ: str, isT: true})
			continue
		}
		d, err := time.ParseDuration(fmt.Sprint(w))
		if err != nil || d < 0 {
			return v, fmt.Errorf("scene %q: steps[%d].wait %v is not a duration such as 0.6s", s.ID, i, w)
		}
		v.steps = append(v.steps, step{wait: d})
	}
	return v, nil
}

// Check returns each field the form does not know.
func (r *Renderer) Check(s scene.Scene) []string {
	var out []string
	known := map[string]bool{"lines": s.Form == Static, "session": s.Form == Interactive, "steps": s.Form == Interactive}
	for k := range s.Visual {
		if !known[k] {
			out = append(out, k)
		}
	}
	if sess, ok := s.Visual["session"].(map[string]any); ok && s.Form == Interactive {
		for k := range sess {
			if k != "setup" && k != "env" {
				out = append(out, "session."+k)
			}
		}
	}
	if steps, ok := s.Visual["steps"].([]any); ok && s.Form == Interactive {
		for i, x := range steps {
			if m, ok := x.(map[string]any); ok {
				for k := range m {
					if k != "type" && k != "wait" {
						out = append(out, fmt.Sprintf("steps[%d].%s", i, k))
					}
				}
			}
		}
	}
	sort.Strings(out)
	return out
}

// Render runs VHS and writes the stage into env.Work.
func (r *Renderer) Render(ctx context.Context, s scene.Scene, env scene.Env) (scene.Output, error) {
	v, err := parse(s)
	if err != nil {
		return scene.Output{}, err
	}
	th := r.th()
	sess, err := newSession(env, s.Dir, v.env)
	if err != nil {
		return scene.Output{}, err
	}
	bg := "0x" + strings.TrimPrefix(th.Background, "#")
	pad := fmt.Sprintf("pad=%d:%d:%d:%d:color=%s", frameW, frameH, marginX, marginY, bg)
	if s.Form == Static {
		px, fits := staticPx(v.lines)
		if !fits {
			env.Warnf("lines", "the lines of scene %q need type under %d px; they run past the margin", s.ID, staticMin)
		}
		if err := sess.write("lines.ans", listing(th, v.lines)); err != nil {
			return scene.Output{}, err
		}
		if err := sess.write("show.sh", showScript()); err != nil {
			return scene.Output{}, err
		}
		if err := sess.run(ctx, r.vhsPath(), staticTape(th, px)); err != nil {
			return scene.Output{}, err
		}
		out := filepath.Join(env.Work, "stage.png")
		if err := env.FFmpeg.Run(ctx, "-y", "-i", filepath.Join(sess.dir, "still.png"), "-vf", pad,
			"-frames:v", "1", out); err != nil {
			return scene.Output{}, err
		}
		return scene.Output{Path: out}, nil
	}
	if err := sess.write("setup.sh", setupScript(th, v.setup)); err != nil {
		return scene.Output{}, err
	}
	tape, err := sessionTape(th, v.steps)
	if err != nil {
		return scene.Output{}, fmt.Errorf("scene %q: %w", s.ID, err)
	}
	if err := sess.run(ctx, r.vhsPath(), tape); err != nil {
		return scene.Output{}, err
	}
	out := filepath.Join(env.Work, "stage.mp4")
	if err := env.FFmpeg.Run(ctx, "-y", "-i", filepath.Join(sess.dir, "session.mp4"), "-vf",
		pad+",fps=30,format=yuv420p", "-c:v", "libx264", "-preset", "veryfast", "-crf", "16", "-an", out); err != nil {
		return scene.Output{}, err
	}
	d, err := env.FFmpeg.Duration(ctx, out)
	if err != nil {
		return scene.Output{}, err
	}
	return scene.Output{Path: out, Duration: d}, nil
}
