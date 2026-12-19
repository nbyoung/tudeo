package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func runIn(t *testing.T, dir string, args ...string) (int, string) {
	t.Helper()
	t.Chdir(dir)
	var out, errb bytes.Buffer
	code := run(args, &out, &errb)
	return code, out.String() + errb.String()
}

func TestInitCheckSchema(t *testing.T) {
	t.Setenv("TUDEO_CONFIG", filepath.Join(t.TempDir(), "none.yaml"))
	base := t.TempDir()
	if code, out := runIn(t, base, "init", "show", "--series", "main"); code != 0 {
		t.Fatalf("init = %d\n%s", code, out)
	}
	ws := filepath.Join(base, "show")
	if code, out := runIn(t, ws, "check"); code != 0 || !strings.Contains(out, "0 errors, 0 warnings") {
		t.Fatalf("check of a new workspace = %d\n%s", code, out)
	}
	piece := "piece: a\nscenes:\n  - id: x\n    form: text\n    narator: oops\n    narration: Hi.\n"
	if err := os.WriteFile(filepath.Join(ws, "pieces", "a.yaml"), []byte(piece), 0o644); err != nil {
		t.Fatal(err)
	}
	code, out := runIn(t, ws, "check")
	if code != 0 || !strings.Contains(out, `pieces/a.yaml:5:5: warning: scene x: unknown field "narator" ignored`) {
		t.Errorf("check = %d\n%s", code, out)
	}
	if code, _ := runIn(t, ws, "check", "--strict"); code != 1 {
		t.Errorf("--strict with a warning = %d, want 1", code)
	}
	if err := os.WriteFile(filepath.Join(ws, "pieces", "b.yaml"), []byte("piece: b\nscenes:\n  - form: text\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if code, out := runIn(t, ws, "check", "pieces/b.yaml"); code != 1 || !strings.Contains(out, "error: a scene has no `id`") {
		t.Errorf("check of a file with an error = %d\n%s", code, out)
	}
	if code, out := runIn(t, ws, "schema", "piece"); code != 0 || !strings.Contains(out, `"$id"`) {
		t.Errorf("schema piece = %d\n%s", code, out)
	}
}
