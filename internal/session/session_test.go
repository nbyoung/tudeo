package session

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// 6ad6 T6: the environment holds exactly the named variables, plus extra, which wins.
func TestNew(t *testing.T) {
	work := t.TempDir()
	t.Setenv("PATH", "/usr/bin:/bin")
	t.Setenv("SECRET", "no")
	t.Setenv("WSL_INTEROP", "")
	s, err := New(work, "/piece", map[string]string{"TZ": "Europe/Paris", "GIT_AUTHOR_NAME": "Ada"})
	if err != nil {
		t.Fatal(err)
	}
	if s.Dir != filepath.Join(work, "session") || s.Home != filepath.Join(work, "session", "home") {
		t.Errorf("Dir %s, Home %s", s.Dir, s.Home)
	}
	if st, err := os.Stat(s.Home); err != nil || !st.IsDir() {
		t.Errorf("home: %v", err)
	}
	want := []string{"GIT_AUTHOR_NAME=Ada", "HOME=" + s.Home, "LANG=C.UTF-8", "PATH=/usr/bin:/bin", "TUDEO_PIECE_DIR=/piece", "TZ=Europe/Paris"}
	if !reflect.DeepEqual(s.Env, want) {
		t.Errorf("env %v\nwant %v", s.Env, want)
	}
	t.Setenv("WSL_INTEROP", "/run/WSL/1_interop")
	s, err = New(work, "/piece", nil)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(strings.Join(s.Env, "\n"), "WSL_INTEROP=/run/WSL/1_interop") {
		t.Errorf("WSL_INTEROP missing: %v", s.Env)
	}
}

func alive(pid int) bool { return syscall.Kill(pid, 0) == nil }

func waitGone(t *testing.T, pid int) {
	t.Helper()
	for i := 0; i < 100; i++ {
		if !alive(pid) {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Errorf("process %d still runs", pid)
}

func readPid(t *testing.T, path string) int {
	t.Helper()
	for i := 0; i < 100; i++ {
		if b, err := os.ReadFile(path); err == nil {
			if n, err := strconv.Atoi(strings.TrimSpace(string(b))); err == nil {
				return n
			}
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatalf("no pid in %s", path)
	return 0
}

// 6ad6 T7: Start and Stop leave no process; SIGKILL follows a shell that ignores SIGTERM; Exited returns the tail.
func TestStartStop(t *testing.T) {
	s, _ := New(t.TempDir(), "/p", nil)
	p, err := s.Start("(sleep 300 & echo $! >a.pid; sleep 300 & echo $! >b.pid; wait)", "out.log")
	if err != nil {
		t.Fatal(err)
	}
	a, b := readPid(t, filepath.Join(s.Dir, "a.pid")), readPid(t, filepath.Join(s.Dir, "b.pid"))
	if ex, _ := p.Exited(); ex {
		t.Error("exited early")
	}
	p.Stop()
	p.Stop()
	waitGone(t, a)
	waitGone(t, b)
	if ex, _ := p.Exited(); !ex {
		t.Error("not exited after Stop")
	}
}

func TestStopKillsAfterFiveSeconds(t *testing.T) {
	s, _ := New(t.TempDir(), "/p", nil)
	p, err := s.Start("trap '' TERM; echo ready; while :; do sleep 1; done", "out.log")
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 100; i++ {
		if b, _ := os.ReadFile(filepath.Join(s.Dir, "out.log")); strings.Contains(string(b), "ready") {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	start := time.Now()
	p.Stop()
	if d := time.Since(start); d < 4*time.Second || d > 8*time.Second {
		t.Errorf("Stop took %v", d)
	}
}

func TestExitedTail(t *testing.T) {
	s, _ := New(t.TempDir(), "/p", nil)
	p, _ := s.Start("echo hello; exit 3", "o.log")
	var tail string
	for i := 0; i < 100; i++ {
		var ex bool
		if ex, tail = p.Exited(); ex {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if tail != "hello" {
		t.Errorf("tail %q", tail)
	}
	p2, _ := s.Start("true", "q.log")
	for i := 0; i < 100; i++ {
		var ex bool
		if ex, tail = p2.Exited(); ex {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if tail != "(no output)" {
		t.Errorf("tail %q", tail)
	}
	p.Stop()
	p2.Stop()
}

func TestRun(t *testing.T) {
	s, _ := New(t.TempDir(), "/p", nil)
	out, err := s.Run(context.Background(), "sh", "-c", "pwd; echo $HOME $TZ")
	if err != nil || string(out) != s.Dir+"\n"+s.Home+" UTC\n" {
		t.Errorf("out %q err %v", out, err)
	}
	long := strings.Repeat("x", 1000)
	_, err = s.Run(context.Background(), "sh", "-c", "echo "+long+"; exit 2")
	if err == nil || len(err.Error()) > 500 || !strings.Contains(err.Error(), "xxxx") {
		t.Errorf("err %v", err)
	}
	// A normal exit kills what the program left behind.
	_, err = s.Run(context.Background(), "sh", "-c", "sleep 300 & echo $! >left.pid")
	if err != nil {
		t.Fatal(err)
	}
	waitGone(t, readPid(t, filepath.Join(s.Dir, "left.pid")))
	// Cancelling kills the group.
	ctx, cancel := context.WithCancel(context.Background())
	errc := make(chan error, 1)
	go func() { _, err := s.Run(ctx, "sh", "-c", "sleep 300 & echo $! >c.pid; wait"); errc <- err }()
	pid := readPid(t, filepath.Join(s.Dir, "c.pid"))
	cancel()
	if err := <-errc; err != context.Canceled {
		t.Errorf("err %v", err)
	}
	waitGone(t, pid)
}

// 082b T12: the shell that a program starts begins in Dir, and cancelling kills it and its child.
func TestRunStartsInDirAndCancelKillsForks(t *testing.T) {
	s, _ := New(t.TempDir(), "/p", nil)
	ctx, cancel := context.WithCancel(context.Background())
	script := "pwd >pwd.txt; sh -c 'echo $$ >child.pid; sleep 300' & echo $$ >shell.pid; wait"
	errc := make(chan error, 1)
	go func() { _, err := s.Run(ctx, "sh", "-c", script); errc <- err }()
	child := readPid(t, filepath.Join(s.Dir, "child.pid"))
	shell := readPid(t, filepath.Join(s.Dir, "shell.pid"))
	if b, _ := os.ReadFile(filepath.Join(s.Dir, "pwd.txt")); strings.TrimSpace(string(b)) != s.Dir {
		t.Errorf("pwd %q", b)
	}
	cancel()
	<-errc
	waitGone(t, child)
	waitGone(t, shell)
}
