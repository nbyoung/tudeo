package lang

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

var pkgDir, _ = os.Getwd()

func lines(fs []Finding) string {
	var b strings.Builder
	for _, f := range fs {
		b.WriteString(f.String() + "\n")
	}
	return b.String()
}

func checkDir(t *testing.T, dir string, o Options) Report {
	t.Helper()
	o.Offline = true // no test reaches the network or the user's mirrors
	if o.Mirrors == "" {
		o.Mirrors = t.TempDir()
	}
	t.Chdir(dir)
	rep, err := Check(context.Background(), ".", o)
	if err != nil {
		t.Fatal(err)
	}
	return rep
}

func golden(t *testing.T, name, got string) {
	t.Helper()
	path := filepath.Join(pkgDir, "testdata", name)
	if *update {
		if err := os.WriteFile(path, []byte(got), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if got != string(want) {
		t.Errorf("%s\ngot:\n%s\nwant:\n%s", name, got, want)
	}
}

// T10: a workspace with one of each reference finding of D14, golden, positions included.
func TestReferencesGolden(t *testing.T) {
	dir := filepath.Join(pkgDir, "testdata", "refs")
	rep := checkDir(t, dir, Options{})
	golden(t, "refs.golden", lines(rep.Findings))
}
