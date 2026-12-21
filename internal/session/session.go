// Package session runs a scene's commands in a throwaway directory from an empty environment (082b M4, 6ad6 M5).
// It is no sandbox: the commands run as the user, with the user's PATH.
package session

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"sync"
	"syscall"
	"time"

	"github.com/nbyoung/tudeo/internal/media"
)

// Session is one render's throwaway directory and the environment its commands see.
type Session struct {
	Dir  string   // <work>/session: every command's working directory
	Home string   // <Dir>/home: the commands' HOME
	Env  []string // KEY=value, sorted by key
}

// New makes the directory under work and the environment. The environment holds PATH as the caller's, HOME,
// TZ=UTC, LANG=C.UTF-8, TUDEO_PIECE_DIR set to pieceDir, WSL_INTEROP when the caller's environment holds it, and
// then extra, whose entries win; nothing else of the caller's environment.
func New(work, pieceDir string, extra map[string]string) (*Session, error) {
	s := &Session{Dir: filepath.Join(work, "session")}
	s.Home = filepath.Join(s.Dir, "home")
	if err := os.MkdirAll(s.Home, 0o755); err != nil {
		return nil, err
	}
	m := map[string]string{
		"PATH": os.Getenv("PATH"), "HOME": s.Home, "TZ": "UTC", "LANG": "C.UTF-8", "TUDEO_PIECE_DIR": pieceDir,
	}
	if sock := os.Getenv("WSL_INTEROP"); sock != "" {
		m["WSL_INTEROP"] = sock
	}
	for k, v := range extra {
		m[k] = v
	}
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		s.Env = append(s.Env, k+"="+m[k])
	}
	return s, nil
}

// Run runs the program in the session's directory and environment, in a process group of its own, until it exits.
// Cancelling ctx kills the group; a normal exit kills whatever the group left behind. On failure it returns an error
// that holds the tail, 400 bytes at most, of the program's combined output.
func (s *Session) Run(ctx context.Context, name string, args ...string) (output []byte, err error) {
	// The output goes to a file, so a helper that outlives the program and holds the descriptor cannot delay the exit.
	f, err := os.CreateTemp("", "tudeo-session-*.log")
	if err != nil {
		return nil, err
	}
	defer os.Remove(f.Name())
	defer f.Close()
	read := func() string { b, _ := os.ReadFile(f.Name()); return string(b) }
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Dir, cmd.Env = s.Dir, s.Env
	cmd.Stdout, cmd.Stderr = f, f
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
	cmd.WaitDelay = 5 * time.Second
	if err := cmd.Run(); err != nil {
		if cmd.Process != nil {
			syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		}
		if ctx.Err() != nil {
			return []byte(read()), ctx.Err()
		}
		return []byte(read()), fmt.Errorf("%s: %v: %s", filepath.Base(name), err, media.Tail(read()))
	}
	// A normal exit leaves no helper behind; end the group in case the program left one.
	syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
	return []byte(read()), nil
}

// Process is a command started in the background.
type Process struct {
	pid     int
	log     string
	done    chan struct{}
	logf    *os.File
	stopped sync.Once
}

// Start runs `sh -c line` in the session, in a process group of its own, with its combined output in the file log
// inside Dir. It returns once the shell has started.
func (s *Session) Start(line, log string) (*Process, error) {
	cmd := exec.Command("sh", "-c", line)
	cmd.Dir, cmd.Env = s.Dir, s.Env
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	logPath := filepath.Join(s.Dir, log)
	logf, err := os.Create(logPath)
	if err != nil {
		return nil, err
	}
	cmd.Stdout, cmd.Stderr = logf, logf
	if err := cmd.Start(); err != nil {
		logf.Close()
		return nil, err
	}
	p := &Process{pid: cmd.Process.Pid, log: logPath, done: make(chan struct{}), logf: logf}
	go func() { _ = cmd.Wait(); close(p.done) }()
	return p, nil
}

// Exited reports whether the command has exited, with the tail of its log, 400 bytes at most, or "(no output)".
func (p *Process) Exited() (exited bool, tail string) {
	select {
	case <-p.done:
		b, _ := os.ReadFile(p.log)
		if len(b) == 0 {
			return true, "(no output)"
		}
		return true, media.Tail(string(b))
	default:
		return false, ""
	}
}

// Stop sends SIGTERM to the process group, then SIGKILL after five seconds if the shell has not exited, and waits.
// Calling it twice is harmless.
func (p *Process) Stop() {
	p.stopped.Do(func() {
		_ = syscall.Kill(-p.pid, syscall.SIGTERM)
		select {
		case <-p.done:
		case <-time.After(5 * time.Second):
			_ = syscall.Kill(-p.pid, syscall.SIGKILL)
			<-p.done
		}
		// The shell has gone; end any child that outlived it and ignored SIGTERM.
		_ = syscall.Kill(-p.pid, syscall.SIGKILL)
		p.logf.Close()
	})
}
