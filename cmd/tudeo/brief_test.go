package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestBriefStopsOnAPieceWithScenes(t *testing.T) {
	root := t.TempDir()
	must := func(name, text string) {
		p := filepath.Join(root, name)
		_ = os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	must("programme.yaml", "programme: demo\n")
	must("pieces/p.yaml", "piece: p\ntitle: P\nscenes:\n  - id: a\n    form: text\n    narration: hi\n")
	var out, errb bytes.Buffer
	if code := run([]string{"brief", "extract", filepath.Join(root, "pieces", "p.yaml")}, &out, &errb); code != exitError {
		t.Fatalf("exit %d, want %d", code, exitError)
	}
	if !strings.Contains(errb.String(), "already holds scenes") || out.Len() != 0 {
		t.Errorf("stderr %q, stdout %q", errb.String(), out.String())
	}
}

func TestBriefNeedsASubcommand(t *testing.T) {
	var out, errb bytes.Buffer
	if code := run([]string{"brief"}, &out, &errb); code != exitUsage {
		t.Fatalf("exit %d, want %d", code, exitUsage)
	}
}
