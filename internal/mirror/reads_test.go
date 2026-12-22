package mirror

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// 3fac T3: Log with its cap and total, IsAncestor, Renamed and ChangedFiles over a scripted history.
func TestAuditReads(t *testing.T) {
	needGit(t)
	ctx := context.Background()
	origin, c1 := source(t)
	os.MkdirAll(filepath.Join(origin, "docs"), 0o755)
	long := strings.Repeat("a line that stays\n", 20)
	commit(t, origin, "docs/x.md", long)
	c3 := commit(t, origin, "docs/y.md", "y\n")
	git(t, origin, "mv", "docs/x.md", "docs/z.md")
	git(t, origin, "commit", "-q", "-m", "rename x")
	c5 := commit(t, origin, "a.md", "one\ntwo\n")
	c6 := commit(t, origin, "a.md", "one\ntwo\nthree\n")
	m := Open(t.TempDir(), "file://"+origin)
	if err := m.Fetch(ctx); err != nil {
		t.Fatal(err)
	}
	entries, total, err := m.Log(ctx, c1, c6, "a.md", 1)
	if err != nil || total != 2 || len(entries) != 1 || entries[0].ID != c6 || entries[0].Subject != "change a.md" || entries[0].Date.IsZero() {
		t.Errorf("Log %v %d %v", entries, total, err)
	}
	if _, total, _ := m.Log(ctx, c6, c1, "a.md", 20); total != 0 {
		t.Errorf("Log backwards: %d", total)
	}
	if !m.IsAncestor(ctx, c1, c6) || !m.IsAncestor(ctx, c6, c6) || m.IsAncestor(ctx, c6, c1) {
		t.Error("IsAncestor")
	}
	if to, ok := m.Renamed(ctx, c3, c6, "docs/x.md"); !ok || to != "docs/z.md" {
		t.Errorf("Renamed %q %v", to, ok)
	}
	if _, ok := m.Renamed(ctx, c3, c6, "a.md"); ok {
		t.Error("a path that stays is renamed")
	}
	if _, ok := m.Renamed(ctx, c3, c6, "nothing.md"); ok {
		t.Error("a path that never was is renamed")
	}
	got, err := m.ChangedFiles(ctx, c3, c6, "docs")
	if want := []string{"docs/x.md", "docs/z.md"}; err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("ChangedFiles %v %v", got, err)
	}
	if got, _ := m.ChangedFiles(ctx, c5, c6, "docs"); len(got) != 0 {
		t.Errorf("unchanged directory: %v", got)
	}
	info, err := m.Info(ctx, c5)
	if err != nil || info.ID != c5 || info.Subject != "change a.md" {
		t.Errorf("Info %v %v", info, err)
	}
	if d, err := m.Diff(ctx, c3, c6, "docs/x.md", "docs/z.md"); err != nil || !strings.Contains(d, "rename from docs/x.md") {
		t.Errorf("a rename's diff %q %v", d, err)
	}
}
