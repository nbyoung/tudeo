// Package capture renders the screen-capture form: one still of a web page from a headless browser (6ad6, M1 to M5).
//
// `serve` starts the subject in a throwaway directory from a nearly empty environment; the renderer waits for the page
// to answer, runs the browser once with its screenshot flag, and stops the subject. No driver library is involved.
package capture

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"syscall"
	"time"

	"github.com/nbyoung/tudeo/internal/config"
	"github.com/nbyoung/tudeo/internal/scene"
)

func init() { scene.Register("screen-capture", scene.Rendered, Renderer{}) }

// The window is 1280×720 CSS pixels at a fixed scale of 1.5, which makes 1920×1080 device pixels: the whole frame (M9).
const (
	windowW, windowH = 1280, 720
	scale            = "1.5"
	waitFor          = 30 * time.Second
)

var fields = []string{"describe", "serve", "url"}

// Renderer is the screen-capture renderer at rendered fidelity.
type Renderer struct{}

// Name returns "capture/1".
func (Renderer) Name() string { return "capture/1" }

// Check reports each visual field outside describe, serve and url.
func (Renderer) Check(s scene.Scene) []string {
	var out []string
	for k := range s.Visual {
		known := false
		for _, f := range fields {
			known = known || f == k
		}
		if !known {
			out = append(out, k)
		}
	}
	sort.Strings(out)
	return out
}

// browser resolves the browser's path: the `browser` key, else the first Chromium-family name on PATH.
func browser() (string, error) {
	cfg, _, err := config.Load()
	if err != nil {
		return "", err
	}
	if cfg.Browser != "" {
		if _, err := os.Stat(cfg.Browser); err != nil {
			return "", fmt.Errorf("the browser key names %s, which is not there", cfg.Browser)
		}
		return cfg.Browser, nil
	}
	for _, n := range []string{"chromium", "chromium-browser", "google-chrome", "google-chrome-stable", "chrome"} {
		if p, err := exec.LookPath(n); err == nil {
			return p, nil
		}
	}
	return "", fmt.Errorf("no browser: set the browser key or put chromium on PATH")
}

// windows reports whether the browser is a Windows executable reached from WSL2.
func windows(bin string) bool { return strings.HasSuffix(strings.ToLower(bin), ".exe") }

func version(ctx context.Context, bin string) (string, error) {
	env, err := browserEnv(bin)
	if err != nil {
		return "", err
	}
	cmd := exec.CommandContext(ctx, bin, "--version")
	cmd.Env = env
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("%s --version: %v", filepath.Base(bin), err)
	}
	return strings.TrimSpace(string(out)), nil
}

// Probe checks that the browser runs and reports its version.
func (Renderer) Probe(ctx context.Context, _ scene.Env) error {
	bin, err := browser()
	if err != nil {
		return err
	}
	_, err = version(ctx, bin)
	return err
}

// Key is the browser's version with the window and scale (M1).
func (Renderer) Key(ctx context.Context, _ scene.Scene, _ scene.Env) (string, error) {
	bin, err := browser()
	if err != nil {
		return "", err
	}
	v, err := version(ctx, bin)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%s scale %s window %dx%d", v, scale, windowW, windowH), nil
}

// browserEnv is the host environment, with a live Windows interop socket where the browser is a Windows one.
func browserEnv(bin string) ([]string, error) {
	env := os.Environ()
	if !windows(bin) {
		return env, nil
	}
	if sock := os.Getenv("WSL_INTEROP"); sock != "" {
		if _, err := os.Stat(sock); err == nil {
			return env, nil
		}
	}
	entries, _ := filepath.Glob("/run/WSL/*_interop")
	for _, p := range entries {
		probe := exec.Command("/mnt/c/Windows/System32/cmd.exe", "/c", "ver")
		probe.Env = append(os.Environ(), "WSL_INTEROP="+p)
		if probe.Run() == nil {
			return append(env, "WSL_INTEROP="+p), nil
		}
	}
	return nil, fmt.Errorf("the browser is a Windows one and no WSL interop socket is live")
}

func str(v map[string]any, k string) string {
	s, _ := v[k].(string)
	return s
}

// Render serves the subject, takes the still and stops the server.
func (Renderer) Render(ctx context.Context, s scene.Scene, env scene.Env) (scene.Output, error) {
	serve, url := str(s.Visual, "serve"), str(s.Visual, "url")
	if url == "" {
		return scene.Output{}, fmt.Errorf("scene %s: the visual needs a url", s.ID)
	}
	bin, err := browser()
	if err != nil {
		return scene.Output{}, err
	}
	benv, err := browserEnv(bin)
	if err != nil {
		return scene.Output{}, err
	}
	exited := func() string { return "" }
	if serve != "" {
		port, err := freePort()
		if err != nil {
			return scene.Output{}, err
		}
		url = "http://127.0.0.1:" + port + url
		var stop func()
		stop, exited, err = start(strings.ReplaceAll(serve, "{port}", port), filepath.Join(env.Work, "session"))
		if err != nil {
			return scene.Output{}, err
		}
		defer stop()
	} else if !strings.Contains(url, "://") {
		return scene.Output{}, fmt.Errorf("scene %s: without serve, the url is absolute", s.ID)
	}
	if err := waitUp(ctx, url, exited); err != nil {
		return scene.Output{}, err
	}
	raw := filepath.Join(env.Work, "raw.png")
	profile := filepath.Join(env.Work, "profile")
	if err = os.MkdirAll(profile, 0o755); err != nil {
		return scene.Output{}, err
	}
	rawArg, profArg := raw, profile
	if windows(bin) {
		if rawArg, err = winPath(raw); err != nil {
			return scene.Output{}, err
		}
		if profArg, err = winPath(profile); err != nil {
			return scene.Output{}, err
		}
	}
	cctx, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()
	cmd := exec.CommandContext(cctx, bin, "--headless=new", "--disable-gpu", "--no-first-run",
		fmt.Sprintf("--window-size=%d,%d", windowW, windowH), "--force-device-scale-factor="+scale,
		"--hide-scrollbars", "--force-dark-mode", "--user-data-dir="+profArg, "--screenshot="+rawArg, url)
	cmd.Env = benv
	var errb bytes.Buffer
	cmd.Stderr = &errb
	_ = cmd.Run()
	if _, err := os.Stat(raw); err != nil {
		if ctx.Err() != nil {
			return scene.Output{}, ctx.Err()
		}
		return scene.Output{}, fmt.Errorf("the browser wrote no still: %s", tail(errb.String()))
	}
	out := filepath.Join(env.Work, "stage.png")
	if err := fitToFrame(raw, out); err != nil {
		return scene.Output{}, err
	}
	return scene.Output{Path: out}, nil
}

func tail(s string) string {
	s = strings.TrimSpace(s)
	if len(s) > 400 {
		s = s[len(s)-400:]
	}
	return s
}

func winPath(p string) (string, error) {
	out, err := exec.Command("wslpath", "-w", p).Output()
	if err != nil {
		return "", fmt.Errorf("wslpath -w %s: %v", p, err)
	}
	return strings.TrimSpace(string(out)), nil
}

func freePort() (string, error) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return "", err
	}
	defer l.Close()
	_, port, _ := net.SplitHostPort(l.Addr().String())
	return port, nil
}

// start runs the serve command under sh in a throwaway directory with a nearly empty environment, in its own
// process group. stop ends the group; exited returns the log once the command has exited, "" while it runs.
func start(line, dir string) (stop func(), exited func() string, err error) {
	home := filepath.Join(dir, "home")
	if err = os.MkdirAll(home, 0o755); err != nil {
		return
	}
	cmd := exec.Command("sh", "-c", "exec "+line)
	cmd.Dir = dir
	cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "HOME=" + home, "TZ=UTC", "LANG=C.UTF-8"}
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	logPath := filepath.Join(dir, "serve.log")
	logf, err := os.Create(logPath)
	if err != nil {
		return
	}
	cmd.Stdout, cmd.Stderr = logf, logf
	if err = cmd.Start(); err != nil {
		logf.Close()
		return
	}
	done := make(chan struct{})
	go func() { _ = cmd.Wait(); close(done) }()
	exited = func() string {
		select {
		case <-done:
			b, _ := os.ReadFile(logPath)
			if len(b) == 0 {
				return "(no output)"
			}
			return tail(string(b))
		default:
			return ""
		}
	}
	stop = func() {
		_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGTERM)
		select {
		case <-done:
		case <-time.After(5 * time.Second):
			_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
			<-done
		}
		logf.Close()
	}
	return
}

func waitUp(ctx context.Context, url string, exited func() string) error {
	deadline := time.Now().Add(waitFor)
	client := &http.Client{Timeout: 2 * time.Second}
	for time.Now().Before(deadline) {
		if resp, err := client.Get(url); err == nil {
			resp.Body.Close()
			if resp.StatusCode == 200 {
				return nil
			}
		}
		if log := exited(); log != "" {
			return fmt.Errorf("serve exited before the page answered: %s", log)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(200 * time.Millisecond):
		}
	}
	return fmt.Errorf("%s did not answer 200 within %s", url, waitFor)
}

// fitToFrame writes the still as exactly 1920×1080: a taller page stays cut, a smaller one pads on the right and
// below with the colour of its last pixel.
func fitToFrame(in, out string) error {
	f, err := os.Open(in)
	if err != nil {
		return err
	}
	defer f.Close()
	src, err := png.Decode(f)
	if err != nil {
		return err
	}
	b := scene.Stage
	dst := image.NewRGBA(b)
	sb := src.Bounds()
	pad := color.NRGBAModel.Convert(src.At(sb.Max.X-1, sb.Max.Y-1))
	draw.Draw(dst, b, image.NewUniform(pad), image.Point{}, draw.Src)
	draw.Draw(dst, b, src, sb.Min, draw.Src)
	o, err := os.Create(out)
	if err != nil {
		return err
	}
	if err := png.Encode(o, dst); err != nil {
		o.Close()
		return err
	}
	return o.Close()
}
