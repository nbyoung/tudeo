package capture

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/nbyoung/tudeo/internal/config"
	"github.com/nbyoung/tudeo/internal/media"
)

// Browser is the browser that renders the form's stills.
type Browser struct {
	Path    string // the executable
	Windows bool   // a Windows executable, run from WSL2 through interop: Path ends in .exe, in any case
	Interop string // for a Windows browser, the live interop socket it runs through (D5)
	Version string // the first line of `--version`, such as "Google Chrome 159.0.8154.108"
}

// names are the programs that Find looks for on PATH when the `browser` key is empty, in order.
var names = []string{"chromium", "chromium-browser", "google-chrome-stable", "google-chrome", "chrome"}

// The places where WSL2 keeps its interop sockets and its command shell; tests point them at fakes.
var (
	interopGlob = "/run/WSL/*_interop"
	cmdExe      = "/mnt/c/Windows/System32/cmd.exe"
)

// found holds what this process has learnt: the version of each path and interop socket, and the discovered socket.
var found struct {
	sync.Mutex
	version map[[2]string]versionResult
	socket  string
}

type versionResult struct {
	line string
	err  error
}

// Find resolves the browser. A `browser` key that holds a slash names a file; one without a slash names a program on
// PATH; with no key, the first of chromium, chromium-browser, google-chrome-stable, google-chrome and chrome on PATH
// serves. Find then runs `<Path> --version` with the caller's environment, plus WSL_INTEROP for a Windows browser,
// and fails when the run fails or prints nothing. It reads the configuration each time and runs --version once per
// process for each path and interop socket, so a cut pays for one run.
func Find(ctx context.Context) (Browser, error) {
	cfg, _, err := config.Load()
	if err != nil {
		return Browser{}, err
	}
	path, err := resolve(cfg.Browser)
	if err != nil {
		return Browser{}, err
	}
	b := Browser{Path: path, Windows: strings.HasSuffix(strings.ToLower(path), ".exe")}
	found.Lock()
	defer found.Unlock()
	if b.Windows {
		if b.Interop = interop(ctx); b.Interop == "" {
			if ctx.Err() != nil {
				return Browser{}, ctx.Err()
			}
			return Browser{}, fmt.Errorf("the browser %s is a Windows program and no WSL interop socket answers; "+
				"run tudeo from a WSL terminal, or set WSL_INTEROP", path)
		}
	}
	k := [2]string{b.Path, b.Interop}
	r, ok := found.version[k]
	if !ok {
		r.line, r.err = version(ctx, b)
		if ctx.Err() != nil {
			return Browser{}, ctx.Err()
		}
		if found.version == nil {
			found.version = map[[2]string]versionResult{}
		}
		found.version[k] = r
	}
	if r.err != nil {
		return Browser{}, r.err
	}
	b.Version = r.line
	return b, nil
}

// resolve returns the absolute path of the browser that the `browser` key, or else the search of PATH, names.
func resolve(key string) (string, error) {
	var path string
	switch {
	case strings.Contains(key, "/"):
		if _, err := os.Stat(key); err != nil {
			return "", fmt.Errorf("the browser key names %s, which is not there", key)
		}
		path = key
	case key != "":
		p, err := exec.LookPath(key)
		if err != nil {
			return "", fmt.Errorf("the browser key names %s, which is not on PATH", key)
		}
		path = p
	default:
		for _, n := range names {
			if p, err := exec.LookPath(n); err == nil {
				path = p
				break
			}
		}
		if path == "" {
			return "", fmt.Errorf("no browser key and none of %s is on PATH; install one (sudo apt install chromium) "+
				"or set the browser key", strings.Join(names, ", "))
		}
	}
	// The browser runs in the session's directory, so a relative path would not reach it.
	return filepath.Abs(path)
}

// interop returns a live WSL interop socket, or "". The caller's WSL_INTEROP serves when it names a socket that
// exists; otherwise the first socket, in name order, through which cmd.exe answers within five seconds. A socket
// found so serves again while it exists. The caller holds found's lock.
func interop(ctx context.Context) string {
	if s := os.Getenv("WSL_INTEROP"); s != "" && exists(s) {
		return s
	}
	if found.socket != "" && exists(found.socket) {
		return found.socket
	}
	socks, _ := filepath.Glob(interopGlob) // Glob sorts by name
	for _, s := range socks {
		cctx, cancel := context.WithTimeout(ctx, 5*time.Second)
		cmd := exec.CommandContext(cctx, cmdExe, "/c", "ver")
		cmd.Env = append(os.Environ(), "WSL_INTEROP="+s)
		cmd.WaitDelay = time.Second
		err := cmd.Run()
		cancel()
		if err == nil {
			found.socket = s
			return s
		}
	}
	return ""
}

func exists(p string) bool { _, err := os.Stat(p); return err == nil }

// version returns the first line that `--version` prints.
func version(ctx context.Context, b Browser) (string, error) {
	cmd := exec.CommandContext(ctx, b.Path, "--version")
	cmd.Env = os.Environ()
	if b.Windows {
		cmd.Env = append(cmd.Env, "WSL_INTEROP="+b.Interop)
	}
	cmd.WaitDelay = 5 * time.Second
	out, err := cmd.Output()
	line, _, _ := strings.Cut(strings.TrimSpace(string(out)), "\n")
	line = strings.TrimSpace(line)
	if err != nil {
		return "", fmt.Errorf("%s --version fails: %v", b.Path, media.Tail(err.Error()))
	}
	if line == "" {
		return "", fmt.Errorf("%s --version prints nothing", b.Path)
	}
	return line, nil
}
