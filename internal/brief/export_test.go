package brief

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nbyoung/tudeo/internal/mirror"
)

// T9: export: root files only, not subdirectories; a read file and a read directory's subtree; a missing path, an
// absolute path and a `..` path warn and stay out; a binary, a link and a submodule stay out and appear in the skips;
// the export reads the pin, not a later commit of the source.
func TestExport(t *testing.T) {
	needGit(t)
	ctx := context.Background()
	origin, c1 := repo(t, map[string]string{"a.md": "one\n", "b.bin": "x\x00y", "docs/b.md": "bee\n", "docs/deep/c.md": "see\n",
		"other/d.md": "dee\n"})
	if err := os.Symlink("a.md", filepath.Join(origin, "ln")); err != nil {
		t.Fatal(err)
	}
	git(t, origin, "add", ".")
	git(t, origin, "update-index", "--add", "--cacheinfo", "160000,"+strings.Repeat("a", 40)+",mod")
	git(t, origin, "commit", "-q", "-m", "more")
	pin := git(t, origin, "rev-parse", "HEAD")
	_ = c1
	m := mirror.Open(t.TempDir(), origin)
	if err := m.Fetch(ctx); err != nil {
		t.Fatal(err)
	}
	// A later commit of the source changes a file and adds one.
	put(t, origin, "a.md", "changed later\n")
	put(t, origin, "late.md", "late\n")
	git(t, origin, "add", ".")
	git(t, origin, "commit", "-q", "-m", "later")
	if err := m.Fetch(ctx); err != nil {
		t.Fatal(err)
	}

	dir := filepath.Join(t.TempDir(), "src")
	ex, fs, err := ExportSource(ctx, m, pin, dir, []string{"docs/b.md", "docs/deep", "nothing.md", "/etc/passwd", "../x", "docs/../docs/deep/c.md", "docs/b.md"})
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(ex.Files, " "); got != "a.md docs/b.md docs/deep/c.md" {
		t.Errorf("files %q", got)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "a.md")); string(b) != "one\n" {
		t.Errorf("a.md reads %q: the export read a later commit", b)
	}
	if _, err := os.Stat(filepath.Join(dir, "late.md")); err == nil {
		t.Error("a later file is exported")
	}
	if _, err := os.Stat(filepath.Join(dir, "other")); err == nil {
		t.Error("a subdirectory outside the read paths is exported")
	}
	skips := map[string]string{}
	for _, s := range ex.Skipped {
		skips[s.Path] = s.Why
	}
	if len(skips) != 3 || skips["b.bin"] != "binary file" || skips["ln"] != "symbolic link" || skips["mod"] != "submodule" {
		t.Errorf("skips %v", ex.Skipped)
	}
	if ex.Bytes != int64(len("one\n")+len("bee\n")+len("see\n")) {
		t.Errorf("bytes %d", ex.Bytes)
	}
	if len(fs) != 4 {
		t.Fatalf("findings %v", fs)
	}
	for i, want := range []string{"nothing.md at " + pin[:12], `"/etc/passwd" leaves the source`, `"../x" leaves the source`, `"docs/../docs/deep/c.md" leaves the source`} {
		if !strings.Contains(fs[i].Msg, want) || !strings.Contains(fs[i].Msg, "src") || len(fs[i].Loc) != 1 {
			t.Errorf("finding %d: %+v", i, fs[i])
		}
	}
	// A read path that names a file inside a directory already exported adds nothing twice.
	if len(ex.Files) != 3 {
		t.Errorf("duplicates: %v", ex.Files)
	}
	// A cancelled context stops the export.
	cctx, cancel := context.WithCancel(ctx)
	cancel()
	if _, _, err := ExportSource(cctx, m, pin, filepath.Join(t.TempDir(), "x"), nil); err == nil {
		t.Error("a cancelled export succeeds")
	}
}
