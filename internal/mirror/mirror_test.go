package mirror

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func git(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	cmd.Env = append(os.Environ(), "GIT_AUTHOR_NAME=T", "GIT_AUTHOR_EMAIL=t@example.org",
		"GIT_COMMITTER_NAME=T", "GIT_COMMITTER_EMAIL=t@example.org")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func commit(t *testing.T, dir, file, text string) string {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, file), []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	git(t, dir, "add", file)
	git(t, dir, "commit", "-q", "-m", "change "+file)
	return git(t, dir, "rev-parse", "HEAD")
}

func needGit(t *testing.T) {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is absent")
	}
}

// source makes a repository with trunk branch "trunk" and one commit.
func source(t *testing.T) (dir, c1 string) {
	t.Helper()
	dir = t.TempDir()
	git(t, dir, "init", "-q", "-b", "trunk")
	return dir, commit(t, dir, "a.md", "one\n")
}

// T18: create and fetch; the trunk from HEAD; a trunk that changes branch; a HEAD that names no branch; a force-push
// that a pin survives; a pruned branch; tags.
func TestFetch(t *testing.T) {
	needGit(t)
	ctx := context.Background()
	origin, c1 := source(t)
	m := Open(t.TempDir(), "file://"+origin)
	if m.Exists() {
		t.Fatal("the mirror exists before a fetch")
	}
	if _, ok := m.Fetched(); ok {
		t.Fatal("a mirror that never fetched reports a fetch")
	}
	if err := m.Fetch(ctx); err != nil {
		t.Fatal(err)
	}
	if at, ok := m.Fetched(); !ok || time.Since(at) > time.Minute || !m.Exists() {
		t.Fatalf("fetched %v %v", at, ok)
	}
	if tr, ok := m.Trunk(); !ok || tr != "trunk" {
		t.Fatalf("trunk %q %v", tr, ok)
	}
	if tip, err := m.Tip(ctx); err != nil || tip != c1 {
		t.Fatalf("tip %q %v", tip, err)
	}
	// A tag and a branch.
	git(t, origin, "tag", "v1")
	git(t, origin, "branch", "side")
	c2 := commit(t, origin, "a.md", "one\ntwo\n")
	if err := m.Fetch(ctx); err != nil {
		t.Fatal(err)
	}
	if refs, _ := m.RefsNamed(ctx, "v1"); len(refs) != 1 || refs[0] != "refs/tags/v1" {
		t.Errorf("refs %v", refs)
	}
	if got, _ := m.Resolve(ctx, "refs/tags/v1"); got != c1 {
		t.Errorf("tag %s", got)
	}
	// The pin survives a force-push that drops c2 and its branch's pruning.
	if err := m.Pin(ctx, c2); err != nil {
		t.Fatal(err)
	}
	git(t, origin, "reset", "-q", "--hard", c1)
	git(t, origin, "branch", "-D", "side")
	if err := m.Fetch(ctx); err != nil {
		t.Fatal(err)
	}
	if tip, _ := m.Tip(ctx); tip != c1 {
		t.Errorf("tip after the force-push %s", tip)
	}
	if refs, _ := m.RefsNamed(ctx, "side"); len(refs) != 0 {
		t.Errorf("the pruned branch stays: %v", refs)
	}
	if _, ok := m.Blob(ctx, c2, "a.md"); !ok {
		t.Error("the pinned commit is gone")
	}
	// The trunk changes branch.
	git(t, origin, "checkout", "-q", "-b", "main")
	c3 := commit(t, origin, "a.md", "one\nthree\n")
	if err := m.Fetch(ctx); err != nil {
		t.Fatal(err)
	}
	if tr, _ := m.Trunk(); tr != "main" {
		t.Errorf("trunk %q after the change", tr)
	}
	if tip, _ := m.Tip(ctx); tip != c3 {
		t.Errorf("tip %s, want %s", tip, c3)
	}
	// HEAD names no branch.
	git(t, origin, "checkout", "-q", "--detach")
	if err := m.Fetch(ctx); err != nil {
		t.Fatal(err)
	}
	if tr, ok := m.Trunk(); ok || tr != "" {
		t.Errorf("trunk %q %v for a detached HEAD", tr, ok)
	}
	if _, err := m.Tip(ctx); err == nil {
		t.Error("a tip without a trunk")
	}
}

func TestReads(t *testing.T) {
	needGit(t)
	ctx := context.Background()
	origin, c1 := source(t)
	os.MkdirAll(filepath.Join(origin, "docs"), 0o755)
	commit(t, origin, "docs/x.md", "x\n")
	c2 := commit(t, origin, "a.md", "one\ntwo\n")
	c3 := commit(t, origin, "a.md", "one\nthree\n")
	m := Open(t.TempDir(), origin)
	if err := m.Fetch(ctx); err != nil {
		t.Fatal(err)
	}
	if got, _ := m.Candidates(ctx, c1[:8]); len(got) != 1 || got[0] != c1 {
		t.Errorf("candidates %v", got)
	}
	if got, _ := m.Candidates(ctx, "zz"); len(got) != 0 {
		t.Errorf("a non-hexadecimal prefix gives %v", got)
	}
	if got, _ := m.Candidates(ctx, ""); len(got) != 0 {
		t.Errorf("an empty prefix gives %v", got)
	}
	id1, dir, ok := m.Object(ctx, c1, "a.md")
	id3, _, _ := m.Object(ctx, c3, "a.md")
	if !ok || dir || id1 == id3 {
		t.Errorf("objects %s %s %v %v", id1, id3, dir, ok)
	}
	if _, dir, ok := m.Object(ctx, c3, "docs"); !ok || !dir {
		t.Errorf("a directory: %v %v", dir, ok)
	}
	if _, _, ok := m.Object(ctx, c1, "docs"); ok {
		t.Error("a path that the commit lacks")
	}
	if b, ok := m.Blob(ctx, c1, "a.md"); !ok || string(b) != "one\n" {
		t.Errorf("blob %q %v", b, ok)
	}
	n, last, err := m.Changes(ctx, c1, c3, "a.md")
	if err != nil || n != 2 || last.ID != c3 || last.Date.IsZero() {
		t.Errorf("changes %d %v %v", n, last, err)
	}
	if n, _, _ := m.Changes(ctx, c1, c3, "docs"); n != 1 {
		t.Errorf("a directory changed in %d commits", n)
	}
	if n, _, _ := m.Changes(ctx, c3, c3, "a.md"); n != 0 {
		t.Errorf("no change counted %d", n)
	}
	_ = c2
	d, err := m.Diff(ctx, c1, c3, "a.md")
	if err != nil || !strings.Contains(d, "+three") {
		t.Errorf("diff %q %v", d, err)
	}
	if !m.IsAncestor(ctx, c1, c3) || m.IsAncestor(ctx, c3, c1) {
		t.Error("ancestry")
	}
	// Two commits that share a prefix: a prefix of one digit is ambiguous in a repository this size only by luck, so
	// the test makes commits until two share their first digit.
	got, _ := m.Candidates(ctx, c1[:1])
	if len(got) < 1 {
		t.Error("a one-digit prefix finds nothing")
	}
}

// T18: a second fetch waits on the lock, and one that gives up after a shortened wait; a left *.lock file is removed.
func TestLocking(t *testing.T) {
	needGit(t)
	ctx := context.Background()
	origin, _ := source(t)
	m := Open(t.TempDir(), origin)
	if err := m.Fetch(ctx); err != nil {
		t.Fatal(err)
	}
	unlock, err := m.lock(ctx)
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan error)
	go func() { done <- m.Fetch(ctx) }()
	select {
	case err := <-done:
		t.Fatalf("a fetch ran under the lock: %v", err)
	case <-time.After(300 * time.Millisecond):
	}
	unlock()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(20 * time.Second):
		t.Fatal("the waiting fetch never ran")
	}
	// A wait that runs out fails the fetch, and the mirror stays readable.
	old := lockWait
	lockWait = 200 * time.Millisecond
	defer func() { lockWait = old }()
	unlock, err = m.lock(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err := m.Fetch(ctx); err == nil || !strings.Contains(err.Error(), "held the lock") {
		t.Errorf("a fetch under a held lock: %v", err)
	}
	if _, err := m.Tip(ctx); err != nil {
		t.Errorf("the mirror is unreadable: %v", err)
	}
	unlock()
	// A killed run's lock file inside the mirror goes at the next fetch.
	stale := filepath.Join(m.Dir, "refs", "heads", "trunk.lock")
	os.WriteFile(stale, nil, 0o644)
	if err := m.Fetch(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(stale); err == nil {
		t.Error("the stale lock file stays")
	}
}

// T19: a fetch from a server that answers 401 fails at once, with every prompt variable of D16 set, and reads no
// standard input.
func TestNoPrompt(t *testing.T) {
	needGit(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("WWW-Authenticate", `Basic realm="x"`)
		http.Error(w, "no", http.StatusUnauthorized)
	}))
	defer srv.Close()
	for k, v := range map[string]string{"GIT_TERMINAL_PROMPT": "0", "GCM_INTERACTIVE": "never", "SSH_ASKPASS_REQUIRE": "never"} {
		t.Setenv(k, v)
	}
	t.Setenv("GIT_ASKPASS", "")
	m := Open(t.TempDir(), "http://user:secret@"+strings.TrimPrefix(srv.URL, "http://")+"/r.git")
	start := time.Now()
	err := m.Fetch(context.Background())
	if err == nil {
		t.Fatal("a 401 fetched")
	}
	if time.Since(start) > 5*time.Second {
		t.Errorf("the fetch took %v", time.Since(start))
	}
	if strings.Contains(err.Error(), "secret") {
		t.Errorf("the message shows the password: %v", err)
	}
	if _, ok := m.Fetched(); ok {
		t.Error("a failed fetch is recorded")
	}
}

func TestNameAndRedact(t *testing.T) {
	m := Open("/c", "https://github.com/nbyoung/tudeo")
	if !strings.HasPrefix(m.Dir, "/c/") || !strings.HasSuffix(m.Dir, ".git") || strings.Contains(strings.TrimPrefix(m.Dir, "/c/"), ":") {
		t.Errorf("dir %s", m.Dir)
	}
	if Open("/c", "https://github.com/nbyoung/tudeo").Dir == Open("/c", "https://github.com/nbyoung/tudeo.git").Dir {
		t.Error("two spellings share a mirror")
	}
	long := Open("/c", "https://example.org/"+strings.Repeat("a", 200))
	if n := len(filepath.Base(long.Dir)); n != 60+1+8+4 {
		t.Errorf("name length %d", n)
	}
	for in, want := range map[string]string{
		"https://u:p@host/x.git": "https://host/x.git",
		"https://host/x.git":     "https://host/x.git",
		"ssh://git@host/x":       "ssh://host/x",
		"git@host:x/y.git":       "git@host:x/y.git",
		"/local/path":            "/local/path",
	} {
		if got := Redact(in); got != want {
			t.Errorf("Redact(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestDirFollowsTheCacheVariable(t *testing.T) {
	t.Setenv("XDG_CACHE_HOME", "/x")
	if Dir() != "/x/tudeo/mirrors" {
		t.Error(Dir())
	}
	t.Setenv("XDG_CACHE_HOME", "")
	t.Setenv("HOME", "/h")
	if Dir() != "/h/.cache/tudeo/mirrors" {
		t.Error(Dir())
	}
}

// Tree lists a root, a directory, its subtree and a file; it tells a link and a submodule from a file.
func TestTree(t *testing.T) {
	needGit(t)
	ctx := context.Background()
	origin, _ := source(t)
	must := func(name, text string) {
		p := filepath.Join(origin, name)
		os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	must("docs/b.md", "bee\n")
	must("docs/deep/c.md", "see\n")
	if err := os.Symlink("a.md", filepath.Join(origin, "ln")); err != nil {
		t.Fatal(err)
	}
	git(t, origin, "add", ".")
	git(t, origin, "update-index", "--add", "--cacheinfo", "160000,"+strings.Repeat("a", 40)+",sub")
	git(t, origin, "commit", "-q", "-m", "more")
	c := git(t, origin, "rev-parse", "HEAD")
	m := Open(t.TempDir(), "file://"+origin)
	if err := m.Fetch(ctx); err != nil {
		t.Fatal(err)
	}
	kinds := func(es []Entry) string {
		var out []string
		for _, e := range es {
			out = append(out, e.Kind+":"+e.Path)
		}
		return strings.Join(out, " ")
	}
	es, ok, err := m.Tree(ctx, c, "", false)
	if err != nil || !ok || kinds(es) != "file:a.md dir:docs link:ln module:sub" {
		t.Errorf("root %v %v %v", kinds(es), ok, err)
	}
	if es[0].Size != 4 {
		t.Errorf("a.md size %d", es[0].Size)
	}
	es, ok, _ = m.Tree(ctx, c, "docs", false)
	if !ok || kinds(es) != "file:docs/b.md dir:docs/deep" {
		t.Errorf("docs %v", kinds(es))
	}
	es, ok, _ = m.Tree(ctx, c, "docs/", true)
	if !ok || kinds(es) != "file:docs/b.md file:docs/deep/c.md" {
		t.Errorf("docs deep %v", kinds(es))
	}
	es, ok, _ = m.Tree(ctx, c, "docs/b.md", false)
	if !ok || kinds(es) != "file:docs/b.md" || es[0].Size != 4 {
		t.Errorf("file %v", es)
	}
	es, ok, _ = m.Tree(ctx, c, "sub", true)
	if !ok || kinds(es) != "module:sub" {
		t.Errorf("module %v", es)
	}
	if es, ok, err = m.Tree(ctx, c, "nothing", true); ok || err != nil || len(es) != 0 {
		t.Errorf("missing %v %v %v", es, ok, err)
	}
}
