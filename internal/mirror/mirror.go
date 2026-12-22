// Package mirror keeps a bare mirror of each source repository in the user's cache (D16). A mirror fetches under the
// user's own Git credentials and never prompts; a commit that a check or an audit reads stays pinned under
// refs/tudeo/pins.
package mirror

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	"time"
)

// Mirror is the bare mirror of one source URL.
type Mirror struct {
	URL string // as programme.yaml writes it
	Dir string // <Dir()>/<name>-<hash8>.git
}

// Commit is a commit's id and committer date.
type Commit struct {
	ID   string
	Date time.Time
}

// lockWait is how long a command waits for another's fetch; tests shorten it.
var lockWait = 60 * time.Second

var (
	nonName = regexp.MustCompile(`[^A-Za-z0-9]`)
	hexRe   = regexp.MustCompile(`^[0-9a-f]+$`)
	userRe  = regexp.MustCompile(`^([A-Za-z][A-Za-z0-9+.-]*://)[^/@?#]*@`)
)

// Dir returns the directory that holds the mirrors: $XDG_CACHE_HOME/tudeo/mirrors, else ~/.cache/tudeo/mirrors.
func Dir() string {
	if x := os.Getenv("XDG_CACHE_HOME"); x != "" {
		return filepath.Join(x, "tudeo", "mirrors")
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".cache", "tudeo", "mirrors")
}

// Open returns the mirror of url under dir without creating or fetching it.
func Open(dir, url string) *Mirror {
	sum := sha256.Sum256([]byte(url))
	name := nonName.ReplaceAllString(url, "-")
	if len(name) > 60 {
		name = name[len(name)-60:]
	}
	return &Mirror{URL: url, Dir: filepath.Join(dir, name+"-"+hex.EncodeToString(sum[:4])+".git")}
}

// Redact returns a URL without its user information, for messages.
func Redact(url string) string { return userRe.ReplaceAllString(url, "$1") }

// Exists reports whether the mirror has been created.
func (m *Mirror) Exists() bool {
	_, err := os.Stat(filepath.Join(m.Dir, "HEAD"))
	return err == nil
}

// env returns the environment of every git run: nothing prompts, and a stalled transfer ends.
func env() []string {
	ssh := os.Getenv("GIT_SSH_COMMAND")
	if ssh == "" {
		ssh = "ssh"
	}
	return append(os.Environ(), "GIT_TERMINAL_PROMPT=0", "GCM_INTERACTIVE=never", "SSH_ASKPASS_REQUIRE=never",
		"GIT_SSH_COMMAND="+ssh+" -o BatchMode=yes -o ConnectTimeout=20",
		"GIT_HTTP_LOW_SPEED_LIMIT=1000", "GIT_HTTP_LOW_SPEED_TIME=60")
}

func (m *Mirror) run(ctx context.Context, git ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, "git", git...)
	cmd.Env = env()
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	// An interrupt ends git and every process it started, such as ssh or git-remote-https, which would hold the pipes.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
	cmd.WaitDelay = 2 * time.Second
	out, err := cmd.Output()
	if err != nil {
		if ctx.Err() != nil {
			return out, ctx.Err()
		}
		msg := lastLine(stderr.String())
		if msg == "" {
			msg = err.Error()
		}
		return out, errors.New(m.redact("git: " + msg))
	}
	return out, nil
}

// redact hides the user information of the mirror's URL, and any other URL's, in a message.
func (m *Mirror) redact(s string) string {
	s = strings.ReplaceAll(s, m.URL, Redact(m.URL))
	return userRe.ReplaceAllString(s, "$1")
}

func lastLine(s string) string {
	ls := strings.Split(strings.TrimSpace(s), "\n")
	l := strings.TrimSpace(ls[len(ls)-1])
	l = strings.TrimPrefix(l, "fatal: ")
	return strings.TrimPrefix(l, "error: ")
}

// git runs git in the mirror.
func (m *Mirror) git(ctx context.Context, args ...string) ([]byte, error) {
	return m.run(ctx, append([]string{"--git-dir", m.Dir}, args...)...)
}

// lock takes the exclusive lock beside the mirror, waiting up to lockWait.
func (m *Mirror) lock(ctx context.Context) (unlock func(), err error) {
	if err := os.MkdirAll(filepath.Dir(m.Dir), 0o755); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(strings.TrimSuffix(m.Dir, ".git")+".lock", os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		return nil, err
	}
	deadline := time.Now().Add(lockWait)
	for {
		err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
		if err == nil {
			return func() { syscall.Flock(int(f.Fd()), syscall.LOCK_UN); f.Close() }, nil
		}
		if err != syscall.EWOULDBLOCK {
			f.Close()
			return nil, err
		}
		if time.Now().After(deadline) {
			f.Close()
			return nil, fmt.Errorf("another tudeo has held the lock of %s for %s", Redact(m.URL), lockWait)
		}
		select {
		case <-ctx.Done():
			f.Close()
			return nil, ctx.Err()
		case <-time.After(20 * time.Millisecond):
		}
	}
}

// Fetch creates the mirror if it is missing and fetches the source under the lock.
func (m *Mirror) Fetch(ctx context.Context) error {
	unlock, err := m.lock(ctx)
	if err != nil {
		return err
	}
	defer unlock()
	if !m.Exists() {
		if err := os.MkdirAll(m.Dir, 0o755); err != nil {
			return err
		}
		if _, err := m.git(ctx, "init", "--bare", "--quiet"); err != nil {
			return err
		}
		if _, err := m.git(ctx, "remote", "add", "origin", m.URL); err != nil {
			return err
		}
	}
	// Only a killed run of tudeo leaves a *.lock file in the mirror, and the lock above says none runs.
	filepath.WalkDir(m.Dir, func(p string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() && strings.HasSuffix(p, ".lock") {
			os.Remove(p)
		}
		return nil
	})
	out, err := m.git(ctx, "ls-remote", "--symref", "origin", "HEAD")
	if err != nil {
		return err
	}
	trunk := ""
	for _, l := range strings.Split(string(out), "\n") {
		if r, ok := strings.CutPrefix(l, "ref: refs/heads/"); ok {
			trunk, _, _ = strings.Cut(r, "\t")
		}
	}
	if _, err := m.git(ctx, "fetch", "--quiet", "--prune", "--no-tags", "origin",
		"+refs/heads/*:refs/heads/*", "+refs/tags/*:refs/tags/*"); err != nil {
		return err
	}
	if trunk != "" {
		if _, err := m.git(ctx, "update-ref", "refs/tudeo/trunk", "refs/heads/"+trunk); err != nil {
			return err
		}
		if _, err := m.git(ctx, "config", "tudeo.trunk", trunk); err != nil {
			return err
		}
	} else {
		m.git(ctx, "update-ref", "-d", "refs/tudeo/trunk")
		m.git(ctx, "config", "--unset", "tudeo.trunk")
	}
	tmp := filepath.Join(m.Dir, "tudeo-fetched.tmp")
	if err := os.WriteFile(tmp, []byte(time.Now().UTC().Format(time.RFC3339)+"\n"), 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, filepath.Join(m.Dir, "tudeo-fetched"))
}

// Fetched returns when the last successful fetch ended, and false if none has.
func (m *Mirror) Fetched() (time.Time, bool) {
	data, err := os.ReadFile(filepath.Join(m.Dir, "tudeo-fetched"))
	if err != nil {
		return time.Time{}, false
	}
	t, err := time.Parse(time.RFC3339, strings.TrimSpace(string(data)))
	return t, err == nil
}

// Trunk returns the trunk's name as the last fetch saw it, and false when the source's HEAD named no branch.
func (m *Mirror) Trunk() (string, bool) {
	out, err := m.git(context.Background(), "config", "--get", "tudeo.trunk")
	name := strings.TrimSpace(string(out))
	return name, err == nil && name != ""
}

// Tip returns the trunk's tip commit.
func (m *Mirror) Tip(ctx context.Context) (string, error) { return m.Resolve(ctx, "refs/tudeo/trunk") }

// Candidates returns every commit whose name starts with the hexadecimal prefix.
func (m *Mirror) Candidates(ctx context.Context, prefix string) ([]string, error) {
	prefix = strings.ToLower(prefix)
	if prefix == "" || !hexRe.MatchString(prefix) {
		return nil, nil
	}
	out, err := m.git(ctx, "rev-list", "--all")
	if err != nil {
		return nil, err
	}
	var ids []string
	for _, l := range strings.Fields(string(out)) {
		if strings.HasPrefix(l, prefix) {
			ids = append(ids, l)
		}
	}
	return ids, nil
}

// RefsNamed returns the branches and tags whose name is exactly name, as full ref names.
func (m *Mirror) RefsNamed(ctx context.Context, name string) ([]string, error) {
	out, err := m.git(ctx, "for-each-ref", "--format=%(refname)", "refs/heads/"+name, "refs/tags/"+name)
	if err != nil {
		return nil, err
	}
	var refs []string
	for _, l := range strings.Fields(string(out)) {
		if l == "refs/heads/"+name || l == "refs/tags/"+name {
			refs = append(refs, l)
		}
	}
	return refs, nil
}

// Resolve returns the full commit that a branch, tag or commit name gives.
func (m *Mirror) Resolve(ctx context.Context, ref string) (string, error) {
	out, err := m.git(ctx, "rev-parse", "--verify", "--quiet", ref+"^{commit}")
	if err != nil {
		return "", fmt.Errorf("%s: no commit %q in the mirror", Redact(m.URL), ref)
	}
	return strings.TrimSpace(string(out)), nil
}

// Pin keeps a commit in the mirror whatever the source later does, under the lock.
func (m *Mirror) Pin(ctx context.Context, commit string) error {
	unlock, err := m.lock(ctx)
	if err != nil {
		return err
	}
	defer unlock()
	_, err = m.git(ctx, "update-ref", "refs/tudeo/pins/"+commit, commit)
	return err
}

// Object returns the object id of path at commit and whether it is a directory; ok is false when the commit holds no
// such path.
func (m *Mirror) Object(ctx context.Context, commit, path string) (id string, dir, ok bool) {
	out, err := m.git(ctx, "ls-tree", commit, "--", strings.TrimSuffix(path, "/"))
	if err != nil {
		return "", false, false
	}
	line, _, _ := strings.Cut(string(out), "\n")
	meta, _, found := strings.Cut(line, "\t")
	f := strings.Fields(meta)
	if !found || len(f) != 3 {
		return "", false, false
	}
	return f[2], f[1] == "tree", true
}

// Blob returns a file's content at a commit.
func (m *Mirror) Blob(ctx context.Context, commit, path string) ([]byte, bool) {
	out, err := m.git(ctx, "cat-file", "blob", commit+":"+path)
	if err != nil {
		return nil, false
	}
	return out, true
}

// Changes returns how many commits reachable from to and not from from touch path, and the latest of them.
func (m *Mirror) Changes(ctx context.Context, from, to, path string) (n int, last Commit, err error) {
	out, err := m.git(ctx, "rev-list", from+".."+to, "--", path)
	if err != nil {
		return 0, Commit{}, err
	}
	ids := strings.Fields(string(out))
	if len(ids) == 0 {
		return 0, Commit{}, nil
	}
	d, err := m.git(ctx, "log", "-1", "--format=%cI", ids[0])
	if err != nil {
		return 0, Commit{}, err
	}
	t, _ := time.Parse(time.RFC3339, strings.TrimSpace(string(d)))
	return len(ids), Commit{ID: ids[0], Date: t.UTC()}, nil
}

// Diff returns the unified diff, with three lines of context, of path between two commits. Further paths join it,
// as the two names of a rename do.
func (m *Mirror) Diff(ctx context.Context, a, b, path string, more ...string) (string, error) {
	args := append([]string{"diff", "--no-color", "--no-ext-diff", "--no-textconv", "-M", "-U3", a, b, "--", path}, more...)
	out, err := m.git(ctx, args...)
	return string(out), err
}

// LogEntry is a commit with its subject, for the brief.
type LogEntry struct {
	Commit
	Subject string
}

// Log returns, newest first, at most max of the commits reachable from to and not from from that touch path, and
// how many there are in all.
func (m *Mirror) Log(ctx context.Context, from, to, path string, max int) (entries []LogEntry, total int, err error) {
	out, err := m.git(ctx, "log", "--format=%H%x00%cI%x00%s", from+".."+to, "--", path)
	if err != nil {
		return nil, 0, err
	}
	for _, l := range strings.Split(strings.TrimRight(string(out), "\n"), "\n") {
		f := strings.SplitN(l, "\x00", 3)
		if len(f) != 3 {
			continue
		}
		total++
		if len(entries) < max {
			t, _ := time.Parse(time.RFC3339, f[1])
			entries = append(entries, LogEntry{Commit: Commit{ID: f[0], Date: t.UTC()}, Subject: f[2]})
		}
	}
	return entries, total, nil
}

// Info returns a commit with its date and subject.
func (m *Mirror) Info(ctx context.Context, commit string) (LogEntry, error) {
	out, err := m.git(ctx, "log", "-1", "--format=%H%x00%cI%x00%s", commit, "--")
	if err != nil {
		return LogEntry{}, err
	}
	f := strings.SplitN(strings.TrimRight(string(out), "\n"), "\x00", 3)
	if len(f) != 3 {
		return LogEntry{}, fmt.Errorf("%s: no commit %q in the mirror", Redact(m.URL), commit)
	}
	t, _ := time.Parse(time.RFC3339, f[1])
	return LogEntry{Commit: Commit{ID: f[0], Date: t.UTC()}, Subject: f[2]}, nil
}

// Renamed returns the path that path became from commit a to commit b, by Git's rename detection at its default
// similarity, when b lacks path.
func (m *Mirror) Renamed(ctx context.Context, a, b, path string) (string, bool) {
	if _, _, ok := m.Object(ctx, b, path); ok {
		return "", false
	}
	out, err := m.git(ctx, "diff", "--no-ext-diff", "-M", "--name-status", "-z", a, b)
	if err != nil {
		return "", false
	}
	f := strings.Split(strings.TrimRight(string(out), "\x00"), "\x00")
	for i := 0; i < len(f); {
		status := f[i]
		if status == "" {
			break
		}
		if status[0] == 'R' || status[0] == 'C' {
			if i+2 >= len(f) {
				break
			}
			if status[0] == 'R' && f[i+1] == path {
				return f[i+2], true
			}
			i += 3
			continue
		}
		i += 2
	}
	return "", false
}

// ChangedFiles returns the files beneath path whose blobs differ between commits a and b, or that only one holds.
func (m *Mirror) ChangedFiles(ctx context.Context, a, b, path string) ([]string, error) {
	out, err := m.git(ctx, "diff", "--no-ext-diff", "--no-renames", "--name-only", "-z", a, b, "--", path)
	if err != nil {
		return nil, err
	}
	var files []string
	for _, f := range strings.Split(string(out), "\x00") {
		if f != "" {
			files = append(files, f)
		}
	}
	return files, nil
}

// IsAncestor reports whether a is an ancestor of b, or the same commit.
func (m *Mirror) IsAncestor(ctx context.Context, a, b string) bool {
	_, err := m.git(ctx, "merge-base", "--is-ancestor", a, b)
	return err == nil
}

// Entry is one entry of a commit's tree.
type Entry struct {
	Path string // slash path from the source's root
	Kind string // "file", "dir", "link" or "module"
	Size int64  // a file's size in bytes; 0 for any other kind
}

// Tree lists the entries at path in commit: those directly in a directory, or its whole subtree when deep is true,
// or the one entry of a file. Path "" names the root. ok is false when the commit holds no such path. A deep listing
// holds files, links and submodules, never directories.
func (m *Mirror) Tree(ctx context.Context, commit, path string, deep bool) (entries []Entry, ok bool, err error) {
	path = strings.Trim(path, "/")
	args := []string{"ls-tree", "-z", "-l"}
	if path != "" {
		_, isDir, found := m.Object(ctx, commit, path)
		if !found {
			if ctx.Err() != nil {
				return nil, false, ctx.Err()
			}
			return nil, false, nil
		}
		if !isDir { // a file, a link or a submodule: its own entry
			out, err := m.git(ctx, append(args, commit, "--", path)...)
			if err != nil {
				return nil, false, err
			}
			es := parseTree(string(out))
			return es, len(es) == 1, nil
		}
	}
	if deep {
		args = append(args, "-r")
	}
	args = append(args, commit)
	if path != "" {
		args = append(args, "--", path+"/")
	}
	out, err := m.git(ctx, args...)
	if err != nil {
		return nil, false, err
	}
	return parseTree(string(out)), true, nil
}

// parseTree reads `git ls-tree -z -l` output.
func parseTree(out string) []Entry {
	var es []Entry
	for _, rec := range strings.Split(out, "\x00") {
		meta, name, found := strings.Cut(rec, "\t")
		f := strings.Fields(meta)
		if !found || len(f) < 4 {
			continue
		}
		e := Entry{Path: name}
		switch {
		case f[1] == "tree":
			e.Kind = "dir"
		case f[1] == "commit":
			e.Kind = "module"
		case f[0] == "120000":
			e.Kind = "link"
		default:
			e.Kind = "file"
			fmt.Sscan(f[3], &e.Size)
		}
		es = append(es, e)
	}
	return es
}
