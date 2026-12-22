// Package capture renders the screen-capture form: one still of a web page from a headless browser (6ad6).
//
// `serve` starts the subject on a free port in a session: a throwaway directory and an empty environment. The renderer
// waits until the view answers, runs the browser once with its screenshot flag, in the same session, and stops the
// subject. No driver library is involved.
package capture

import (
	"context"
	"errors"
	"fmt"
	"image/png"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/nbyoung/tudeo/internal/scene"
	"github.com/nbyoung/tudeo/internal/session"
)

func init() { scene.Register("screen-capture", scene.Rendered, Renderer{}) }

// The window is 1280×720 CSS pixels at a fixed scale of 1.5, which makes 1920×1080 device pixels: the whole frame (D6).
const (
	windowW, windowH = 1280, 720
	scale            = "1.5"
)

// The limits of the wait for the view and of the browser's run (D4, D5); tests shorten them.
var (
	readyLimit   = 60 * time.Second
	browserLimit = 60 * time.Second
)

var fields = []string{"describe", "serve", "url"}

// Renderer renders the screen-capture form at rendered fidelity.
type Renderer struct{}

// Name returns "capture/2": the still no longer pads, and the browser keeps no profile.
func (Renderer) Name() string { return "capture/2" }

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

// Probe resolves the browser with Find.
func (Renderer) Probe(ctx context.Context, _ scene.Env) error {
	_, err := Find(ctx)
	return err
}

// Key is the browser's version with the window, the scale and the colour scheme (D8).
func (Renderer) Key(ctx context.Context, _ scene.Scene, _ scene.Env) (string, error) {
	b, err := Find(ctx)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%s window %dx%d scale %s dark", b.Version, windowW, windowH, scale), nil
}

func str(v map[string]any, k string) string {
	s, _ := v[k].(string)
	return s
}

// rules checks the two rules that join serve and url (D1, D10).
func rules(serve, view string) error {
	switch {
	case view == "":
		return errors.New("the visual needs a url")
	case serve != "" && !strings.Contains(serve, "{port}"):
		return errors.New("serve names no {port}, so the server cannot listen where tudeo looks")
	case serve != "" && !strings.HasPrefix(view, "/"):
		return errors.New("with serve, url is a path such as /tableau")
	case serve == "":
		u, err := url.Parse(view)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			return errors.New("without serve, url is an absolute http or https URL")
		}
	}
	return nil
}

// compose puts the port into serve and the view.
func compose(serve, view, port string) (line, address string) {
	return strings.ReplaceAll(serve, "{port}", port), "http://127.0.0.1:" + port + view
}

// Render serves the subject, takes the still and stops the subject (D4 to D6).
func (Renderer) Render(ctx context.Context, s scene.Scene, env scene.Env) (scene.Output, error) {
	var none scene.Output
	serve, view := str(s.Visual, "serve"), str(s.Visual, "url")
	if err := rules(serve, view); err != nil {
		return none, err
	}
	b, err := Find(ctx)
	if err != nil {
		return none, err
	}
	extra := map[string]string{}
	if b.Windows {
		extra["WSL_INTEROP"] = b.Interop
	}
	sess, err := session.New(env.Work, s.Dir, extra)
	if err != nil {
		return none, err
	}
	var server *session.Process
	var port string
	if serve != "" {
		if port, err = freePort(); err != nil {
			return none, err
		}
		var line string
		line, view = compose(serve, view, port)
		if server, err = sess.Start(line, "serve.log"); err != nil {
			return none, err
		}
		defer server.Stop()
		if err := waitReady(ctx, view, server.Exited); err != nil {
			return none, err
		}
	} else if err := check(ctx, view); err != nil {
		return none, err
	}
	still := filepath.Join(env.Work, "still.png")
	if err := shoot(ctx, sess, b, still, view); err != nil {
		return none, err
	}
	if err := sized(still); err != nil {
		return none, err
	}
	if server != nil {
		server.Stop()
		if answers(view) {
			env.Warnf("serve", "the server still answers on port %s after serve stopped; run it in the foreground", port)
		}
	}
	return scene.Output{Path: still}, nil
}

func freePort() (string, error) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return "", err
	}
	defer l.Close()
	_, port, err := net.SplitHostPort(l.Addr().String())
	return port, err
}

// get sends one GET, following redirects, and returns the status of the answer.
func get(ctx context.Context, address string, limit time.Duration) (int, error) {
	ctx, cancel := context.WithTimeout(ctx, limit)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return 0, err
	}
	req.Close = true // no connection outlives the check, so a stopped server cannot seem to answer
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<20))
	return resp.StatusCode, nil
}

// waitReady polls the view until it answers 200. A refused connection, a timeout and a 5xx mean wait; any other
// status, the exit of serve and the limit fail.
func waitReady(ctx context.Context, address string, exited func() (bool, string)) error {
	deadline := time.Now().Add(readyLimit)
	for {
		status, err := get(ctx, address, min(2*time.Second, max(time.Until(deadline), time.Millisecond)))
		switch {
		case ctx.Err() != nil:
			return ctx.Err()
		case err == nil && status == http.StatusOK:
			return nil
		case err == nil && status < 500:
			return fmt.Errorf("%s answers %d, not 200", address, status)
		}
		if done, tail := exited(); done {
			return fmt.Errorf("serve exits before the view answers: %s", tail)
		}
		if !time.Now().Before(deadline) {
			return fmt.Errorf("%s does not answer 200 within %s", address, readyLimit)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(200 * time.Millisecond):
		}
	}
}

// check sends the one GET of an absolute URL, so the still never shows an error page.
func check(ctx context.Context, address string) error {
	status, err := get(ctx, address, readyLimit)
	switch {
	case ctx.Err() != nil:
		return ctx.Err()
	case err != nil:
		return fmt.Errorf("%s does not answer: %v", address, err)
	case status != http.StatusOK:
		return fmt.Errorf("%s answers %d, not 200", address, status)
	}
	return nil
}

// answers reports whether anything answers the view within a second.
func answers(address string) bool {
	_, err := get(context.Background(), address, time.Second)
	return err == nil
}

// shoot runs the browser once in the session and leaves the still at the path (D5).
func shoot(ctx context.Context, sess *session.Session, b Browser, still, address string) error {
	arg := still
	if b.Windows {
		var err error
		if arg, err = winPath(ctx, still); err != nil {
			return err
		}
	}
	bctx, cancel := context.WithTimeout(ctx, browserLimit)
	defer cancel()
	out, runErr := sess.Run(bctx, b.Path, "--headless=new", "--disable-gpu", "--no-first-run", "--hide-scrollbars",
		"--force-dark-mode", fmt.Sprintf("--window-size=%d,%d", windowW, windowH),
		"--force-device-scale-factor="+scale, "--screenshot="+arg, address)
	switch {
	case ctx.Err() != nil:
		return ctx.Err()
	case bctx.Err() != nil:
		return fmt.Errorf("the browser runs past %s", browserLimit)
	}
	if _, err := os.Stat(still); err == nil {
		return nil
	}
	said := strings.TrimSpace(string(out))
	if said == "" && runErr != nil {
		said = runErr.Error()
	}
	if said == "" {
		said = "(no output)"
	}
	if len(said) > 400 {
		said = said[len(said)-400:]
	}
	if b.Windows && strings.Contains(string(out), "ERR_CONNECTION_REFUSED") {
		said += "; a Windows browser reaches WSL2's 127.0.0.1 only under mirrored networking or localhost forwarding"
	}
	return fmt.Errorf("the browser wrote no still: %s", said)
}

// winPath returns the Windows spelling of a path, through wslpath.
func winPath(ctx context.Context, p string) (string, error) {
	out, err := exec.CommandContext(ctx, "wslpath", "-w", p).Output()
	if err != nil {
		return "", fmt.Errorf("wslpath -w: %v", err)
	}
	return strings.TrimSpace(string(out)), nil
}

// sized fails for a still that is not the whole frame: a browser that ignored its flags (D6).
func sized(still string) error {
	f, err := os.Open(still)
	if err != nil {
		return err
	}
	defer f.Close()
	c, err := png.DecodeConfig(f)
	if err != nil {
		return fmt.Errorf("the browser wrote a still that is no PNG: %v", err)
	}
	if c.Width != scene.Stage.Dx() || c.Height != scene.Stage.Dy() {
		return fmt.Errorf("the browser wrote a %d×%d still, not %d×%d; it ignored --window-size or "+
			"--force-device-scale-factor", c.Width, c.Height, scene.Stage.Dx(), scene.Stage.Dy())
	}
	return nil
}
