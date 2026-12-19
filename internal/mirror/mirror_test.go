package mirror

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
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

func TestMirrorFetchTipPinDiff(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is absent")
	}
	ctx := context.Background()
	origin := t.TempDir()
	git(t, origin, "init", "-q", "-b", "trunk")
	c1 := commit(t, origin, "a.md", "one\n")
	m := Open(t.TempDir(), "file://"+origin)
	if _, ok := m.LastFetched(); ok {
		t.Fatal("a mirror that never fetched reports a fetch")
	}
	if err := m.Fetch(ctx); err != nil {
		t.Fatal(err)
	}
	if tip, _ := m.Tip(ctx); tip != c1 || m.Trunk(ctx) != "trunk" {
		t.Fatalf("tip %q trunk %q", tip, m.Trunk(ctx))
	}
	if err := m.Pin(ctx, c1); err != nil {
		t.Fatal(err)
	}
	c2 := commit(t, origin, "a.md", "one\ntwo\n")
	git(t, origin, "reset", "-q", "--hard", c1) // the source drops c2 from its branch
	if err := m.Fetch(ctx); err != nil {
		t.Fatal(err)
	}
	c3 := commit(t, origin, "a.md", "one\nthree\n")
	if err := m.Fetch(ctx); err != nil {
		t.Fatal(err)
	}
	if tip, _ := m.Tip(ctx); tip != c3 {
		t.Fatalf("tip %q, want %q", tip, c3)
	}
	if _, err := m.Resolve(ctx, c1[:8]); err != nil {
		t.Fatal(err)
	}
	if b, ok := m.Blob(ctx, c1, "a.md"); !ok || string(b) != "one\n" {
		t.Fatalf("blob %q %v", b, ok)
	}
	if m.BlobID(ctx, c1, "a.md") == m.BlobID(ctx, c3, "a.md") || m.BlobID(ctx, c1, "none.md") != "" {
		t.Fatal("blob ids")
	}
	d, err := m.Diff(ctx, c1, c3, "a.md")
	if err != nil || !strings.Contains(d, "+three") {
		t.Fatalf("diff %q %v", d, err)
	}
	if _, ok := m.LastFetched(); !ok {
		t.Fatal("no fetch time")
	}
	_ = c2
}
