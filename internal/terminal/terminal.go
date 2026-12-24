// Package terminal renders the terminal-static and terminal-interactive forms on VHS 2 (task 082b).
//
// Both forms render at rendered fidelity alone (M9). A static scene prints its `lines` through a short hidden tape and
// takes a screenshot (M1, M2). An interactive scene runs its `steps` after a hidden `setup` and records a clip that
// ends at the last event (M3). A session runs in a throwaway directory from a small environment (M4).
package terminal

import (
	"context"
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
	"github.com/nbyoung/tudeo/internal/session"
)

// The two forms.
const (
	Static      = "terminal-static"
	Interactive = "terminal-interactive"
)

// MinVHS is the oldest VHS the renderers accept (M9). tudeo doctor reports an older one as old (6e8c M2).
const MinVHS = "2.0.0"

func init() {
	scene.Register(Static, scene.Rendered, &Renderer{form: Static})
	scene.Register(Interactive, scene.Rendered, &Renderer{form: Interactive})
}

// Renderer draws one of the two forms at rendered fidelity. It implements scene.Renderer and scene.Prober, and not
// scene.Timer: no visual reads its Timing (M6).
type Renderer struct {
	form string
	vhs  string // the executable; "vhs", found on PATH, when empty; tests set a fake

	once sync.Once
	line string
	err  error
}

// Name returns "terminal-static/2" or "terminal-interactive/2"; /2 marks this design's rendering.
func (r *Renderer) Name() string { return r.form + "/2" }

func (r *Renderer) vhsPath() string {
	if r.vhs != "" {
		return r.vhs
	}
	return "vhs"
}

var versionRE = regexp.MustCompile(`v?(\d+)\.(\d+)\.(\d+)`)

// VHSVersion runs `vhs --version` and returns its first line and the version it names, such as
// "vhs version v2.0.0 (dda4e9d)" and 2, 0, 0. tudeo doctor's VHS row reads it (6e8c).
func VHSVersion(ctx context.Context, path string) (line string, major, minor, patch int, err error) {
	p, err := exec.LookPath(path)
	if err != nil {
		return "", 0, 0, 0, fmt.Errorf("vhs is not on PATH")
	}
	out, err := exec.CommandContext(ctx, p, "--version").Output()
	if err != nil {
		return "", 0, 0, 0, fmt.Errorf("vhs --version: %w", err)
	}
	line, _, _ = strings.Cut(strings.TrimSpace(string(out)), "\n")
	m := versionRE.FindStringSubmatch(line)
	if m == nil {
		return line, 0, 0, 0, fmt.Errorf("vhs reports no version: %q", line)
	}
	major, _ = strconv.Atoi(m[1])
	minor, _ = strconv.Atoi(m[2])
	patch, _ = strconv.Atoi(m[3])
	return line, major, minor, patch, nil
}

func (r *Renderer) version(ctx context.Context) (string, error) {
	r.once.Do(func() {
		line, ma, mi, pa, err := VHSVersion(ctx, r.vhsPath())
		if err != nil {
			r.err = err
			return
		}
		var wa, wi, wp int
		fmt.Sscanf(MinVHS, "%d.%d.%d", &wa, &wi, &wp)
		if less([3]int{ma, mi, pa}, [3]int{wa, wi, wp}) {
			r.err = fmt.Errorf("vhs %d.%d.%d is older than %s", ma, mi, pa, MinVHS)
			return
		}
		r.line = line
	})
	return r.line, r.err
}

func less(a, b [3]int) bool {
	for i := range a {
		if a[i] != b[i] {
			return a[i] < b[i]
		}
	}
	return false
}

// Probe requires VHS at MinVHS or later on PATH. VHS 2 draws the terminal itself and needs no browser or ttyd.
func (r *Renderer) Probe(ctx context.Context, env scene.Env) error {
	_, err := r.version(ctx)
	return err
}

// Key returns "vhs=<VHSVersion's line> emoji=<file name>:<size>", or "emoji=none" without the font (D11).
func (r *Renderer) Key(ctx context.Context, s scene.Scene, env scene.Env) (string, error) {
	v, err := r.version(ctx)
	if err != nil {
		return "", err
	}
	emoji := "none"
	if p := EmojiFont(); p != "" {
		if st, err := os.Stat(p); err == nil {
			emoji = fmt.Sprintf("%s:%d", filepath.Base(p), st.Size())
		}
	}
	return fmt.Sprintf("vhs=%s emoji=%s", v, emoji), nil
}

// visual is a decoded visual block; parse skips what the schema reports.
type visual struct {
	lines []string          // terminal-static
	setup []string          // a text setup becomes one item
	env   map[string]string // session.env
	steps []step
}

// text reads a scalar as its text (6d63 D2).
func text(v any) (string, bool) {
	switch x := v.(type) {
	case string:
		return x, true
	case bool, int, int64, uint64, float64, float32:
		return fmt.Sprint(x), true
	}
	return "", false
}

// texts reads a text or a list of text, skipping an item that is not text.
func texts(v any) []string {
	if l, ok := v.([]any); ok {
		var out []string
		for _, x := range l {
			if s, ok := text(x); ok {
				out = append(out, s)
			}
		}
		return out
	}
	if s, ok := text(v); ok {
		return []string{s}
	}
	return nil
}

// parse decodes s.Visual for the renderer's form.
func parse(form string, v map[string]any) visual {
	var out visual
	if form == Static {
		if l, ok := v["lines"].([]any); ok {
			out.lines = texts(l)
		}
		return out
	}
	if sess, ok := v["session"].(map[string]any); ok {
		out.setup = texts(sess["setup"])
		if e, ok := sess["env"].(map[string]any); ok {
			out.env = map[string]string{}
			for k, x := range e {
				if s, ok := text(x); ok {
					out.env[k] = s
				}
			}
		}
	}
	steps, _ := v["steps"].([]any)
	for i, x := range steps {
		m, ok := x.(map[string]any)
		if !ok {
			continue
		}
		n := 0
		for _, k := range stepKinds {
			if _, ok := m[k]; ok {
				n++
			}
		}
		if n != 1 {
			continue
		}
		if t, ok := m["type"]; ok {
			if s, ok := text(t); ok {
				out.steps = append(out.steps, step{text: s, isType: true, at: i})
			}
			continue
		}
		if t, ok := m["start"]; ok {
			if s, ok := text(t); ok {
				out.steps = append(out.steps, step{text: s, start: true, at: i})
			}
			continue
		}
		if k, ok := m["keys"]; ok {
			if l, ok := k.([]any); ok {
				if ks := texts(l); len(ks) > 0 {
					out.steps = append(out.steps, step{keys: ks, at: i})
				}
			}
			continue
		}
		ws, ok := m["wait"].(string)
		if !ok {
			continue
		}
		if d, err := time.ParseDuration(ws); err == nil && d >= 0 {
			out.steps = append(out.steps, step{wait: d, at: i})
		}
	}
	return out
}

// stepKinds names a step's fields, exactly one of which a step holds (D2 as amended at integrate, 2026-12-24).
var stepKinds = []string{"type", "start", "keys", "wait"}

func isStepKind(k string) bool {
	for _, x := range stepKinds {
		if x == k {
			return true
		}
	}
	return false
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
					if !isStepKind(k) {
						out = append(out, fmt.Sprintf("steps[%d].%s", i, k))
					}
				}
			}
		}
	}
	sort.Strings(out)
	return out
}

// reserved names the variables a scene's env may not replace (D10).
var reserved = []string{"PATH", "HOME", "TUDEO_PIECE_DIR", "WSL_INTEROP", "FONTCONFIG_FILE"}

// sessionExtra returns the extra variables for session.New: the scene's env less the reserved names, each of which
// warns, then FONTCONFIG_FILE.
func sessionExtra(env scene.Env, scenes map[string]string, fontconfig string) map[string]string {
	extra := map[string]string{}
	var names []string
	for k := range scenes {
		names = append(names, k)
	}
	sort.Strings(names)
	for _, k := range names {
		if isReserved(k) {
			env.Warnf("session.env."+k, "%s is the session's own; ignored", k)
			continue
		}
		extra[k] = scenes[k]
	}
	extra["FONTCONFIG_FILE"] = fontconfig
	return extra
}

func isReserved(k string) bool {
	for _, r := range reserved {
		if k == r {
			return true
		}
	}
	return false
}

// readTail returns the tail of a file, or "(no output)".
func readTail(path string) string {
	b, err := os.ReadFile(path)
	if err != nil || len(strings.TrimSpace(string(b))) == 0 {
		return "(no output)"
	}
	s := strings.TrimSpace(string(b))
	if len(s) > 400 {
		s = s[len(s)-400:]
	}
	return s
}

func timeoutOf(s string) time.Duration {
	d, _ := time.ParseDuration(s)
	return d
}

// pad returns the ffmpeg filter that places the box in the frame (D12).
func pad(env scene.Env) string {
	in := env.Theme.Inset(scene.Stage)
	return fmt.Sprintf("pad=%d:%d:%d:%d:color=%s", scene.Stage.Dx(), scene.Stage.Dy(), in.Min.X, in.Min.Y,
		env.Theme.Terminal.Background.FFmpeg())
}

// shellStartError is what VHS prints when it cannot start the recorded shell. Under load, its start of bash fails at
// times with "operation not permitted", before the tape runs anything.
const shellStartError = "could not start shell"

// record runs vhs on the tape, and once more when VHS could not start its shell. A setup.done marker beside the tape
// shows that the shell ran, so the tape's commands never run twice.
func record(ctx context.Context, sess *session.Session, vhs, tape string) ([]byte, error) {
	out, err := sess.Run(ctx, vhs, tape)
	if err == nil || ctx.Err() != nil || !strings.Contains(string(out), shellStartError) {
		return out, err
	}
	if _, serr := os.Stat(filepath.Join(filepath.Dir(tape), "setup.done")); serr == nil {
		return out, err
	}
	return sess.Run(ctx, vhs, tape)
}

// Render runs VHS and writes the stage into env.Work.
func (r *Renderer) Render(ctx context.Context, s scene.Scene, env scene.Env) (scene.Output, error) {
	v := parse(r.form, s.Visual)
	if r.form == Static && len(v.lines) == 0 {
		return scene.Output{}, fmt.Errorf("a terminal-static visual needs lines")
	}
	if r.form == Interactive && len(v.steps) == 0 {
		return scene.Output{}, fmt.Errorf("a terminal-interactive visual needs at least one step")
	}
	th := env.Theme
	in := th.Inset(scene.Stage)
	w, h := in.Dx(), in.Dy()
	tape := filepath.Join(env.Work, "tape")
	if err := os.MkdirAll(tape, 0o755); err != nil {
		return scene.Output{}, err
	}
	faceDir, err := installFace(env.Fonts)
	if err != nil {
		return scene.Output{}, err
	}
	fc, err := writeFontsConf(tape, faceDir)
	if err != nil {
		return scene.Output{}, err
	}
	sess, err := session.New(env.Work, s.Dir, sessionExtra(env, v.env, fc))
	if err != nil {
		return scene.Output{}, err
	}
	vhs, err := exec.LookPath(r.vhsPath())
	if err != nil {
		return scene.Output{}, fmt.Errorf("vhs is not on PATH")
	}
	write := func(name, content string) error {
		return os.WriteFile(filepath.Join(tape, name), []byte(content), 0o644)
	}
	if r.form == Static {
		return r.renderStatic(ctx, env, sess, vhs, v, w, h, tape, write)
	}
	return r.renderSession(ctx, env, sess, vhs, v, w, h, tape, write)
}

func (r *Renderer) renderStatic(ctx context.Context, env scene.Env, sess *session.Session, vhs string, v visual, w, h int,
	tape string, write func(string, string) error) (scene.Output, error) {
	px, fits := staticPx(v.lines, w, h)
	if !fits {
		need := 0
		for _, l := range v.lines {
			need = max(need, cells(l))
		}
		cols, rows := grid(px, w, h)
		k := max(0, len(v.lines)+1-rows)
		env.Warnf("lines", "the listing needs %d columns and %d rows, and %d px holds %d×%d inside the theme's margin; "+
			"long lines wrap and the first %d lines scroll off", need, len(v.lines)+1, px, cols, rows, k)
	}
	tp, err := staticTape(env.Theme, w, h, tape, px)
	if err != nil {
		return scene.Output{}, err
	}
	for name, c := range map[string]string{
		"lines.ans": listing(env.Theme, v.lines), "show.sh": showScript(env.Theme, tape), "scene.tape": tp,
	} {
		if err := write(name, c); err != nil {
			return scene.Output{}, err
		}
	}
	rctx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	if out, err := record(rctx, sess, vhs, filepath.Join(tape, "scene.tape")); err != nil {
		if ctx.Err() != nil {
			return scene.Output{}, ctx.Err()
		}
		if strings.Contains(strings.ToLower(string(out)), "timeout") || strings.Contains(strings.ToLower(string(out)), "timed out") {
			return scene.Output{}, fmt.Errorf("vhs does not draw the lines within %s", sentinelWait)
		}
		return scene.Output{}, err
	}
	stage := filepath.Join(env.Work, "stage.png")
	if err := env.FFmpeg.Run(ctx, "-y", "-i", filepath.Join(tape, "still.png"), "-vf", pad(env), "-frames:v", "1", stage); err != nil {
		return scene.Output{}, err
	}
	return scene.Output{Path: stage}, nil
}

func (r *Renderer) renderSession(ctx context.Context, env scene.Env, sess *session.Session, vhs string, v visual, w, h int,
	tape string, write func(string, string) error) (scene.Output, error) {
	tp, err := sessionTape(env.Theme, w, h, tape, v.steps)
	if err != nil {
		return scene.Output{}, err
	}
	for name, c := range map[string]string{"setup.sh": setupScript(env.Theme, tape, v.setup), "scene.tape": tp} {
		if err := write(name, c); err != nil {
			return scene.Output{}, err
		}
	}
	// 120 s for the setup, 60 s per typed command, every pause, key and the typing, and 60 s more.
	budget := timeoutOf(setupTimeout) + 60*time.Second
	for _, st := range v.steps {
		switch {
		case st.isType:
			budget += timeoutOf(stepTimeout) + time.Duration(len(st.text))*45*time.Millisecond
		case st.start:
			budget += time.Duration(len(st.text)) * 45 * time.Millisecond
		case st.keys != nil:
			budget += time.Duration(len(st.keys)) * keyPause
		default:
			budget += st.wait
		}
	}
	rctx, cancel := context.WithTimeout(ctx, budget)
	defer cancel()
	_, runErr := record(rctx, sess, vhs, filepath.Join(tape, "scene.tape"))
	if ctx.Err() != nil {
		return scene.Output{}, ctx.Err()
	}
	logPath := filepath.Join(tape, "setup.log")
	if b, err := os.ReadFile(filepath.Join(tape, "setup.failed")); err == nil {
		item, status, _ := strings.Cut(strings.TrimSpace(string(b)), " ")
		return scene.Output{}, fmt.Errorf("session setup item %s exits with status %s: %s", item, status, readTail(logPath))
	}
	if _, err := os.Stat(filepath.Join(tape, "setup.done")); err != nil {
		return scene.Output{}, fmt.Errorf("the session's setup does not finish within %s: %s", setupTimeout, readTail(logPath))
	}
	if runErr != nil {
		if rctx.Err() == nil && (strings.Contains(runErr.Error(), "timeout") || strings.Contains(runErr.Error(), "timed out")) {
			return scene.Output{}, fmt.Errorf("a typed command does not return to the prompt within %s; vhs: %s", stepTimeout, runErr)
		}
		return scene.Output{}, runErr
	}
	stage := filepath.Join(env.Work, "stage.mp4")
	if err := env.FFmpeg.Run(ctx, "-y", "-i", filepath.Join(tape, "session.mp4"), "-vf", pad(env)+",fps=30,format=yuv420p",
		"-c:v", "libx264", "-preset", "veryfast", "-crf", "16", "-an", stage); err != nil {
		return scene.Output{}, err
	}
	d, err := env.FFmpeg.Duration(ctx, stage)
	if err != nil {
		return scene.Output{}, err
	}
	return scene.Output{Path: stage, Duration: d}, nil
}
