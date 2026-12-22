package main

import (
	"bytes"
	"os"
	"strings"
	"testing"
)

// The command: it lists (M1), composes with a direction (M2) and takes flags anywhere.
func TestBriefRefine(t *testing.T) {
	root := t.TempDir()
	bput(t, root, "programme.yaml", "programme: demo\nlanguage: 1\n")
	bput(t, root, "pieces/p.yaml", "piece: p\nscenes:\n  - { id: a, form: text, visual: { heading: H }, narration: hi }\n")
	t.Chdir(root)
	var out, errb bytes.Buffer
	if code := run([]string{"brief", "refine", "pieces/p.yaml"}, &out, &errb); code != 0 || !strings.Contains(out.String(), "can reach rendered") {
		t.Fatalf("list: %d\n%s%s", code, out.String(), errb.String())
	}
	out.Reset()
	if code := run([]string{"brief", "refine", "--direct", "a=Be brief.", "pieces/p.yaml", "a"}, &out, &errb); code != 0 {
		t.Fatalf("brief: %d\n%s", code, errb.String())
	}
	got, err := os.ReadFile("cuts/refine/p/brief.md")
	if err != nil || string(got) != out.String() || !strings.Contains(out.String(), "> Be brief.") {
		t.Errorf("standard output and brief.md differ, or lack the direction: %v", err)
	}
	if code := run([]string{"brief", "refine", "pieces/p.yaml", "--direct", "nothing", "a"}, &out, &errb); code != exitUsage {
		t.Errorf("a --direct without SCENE=TEXT exits %d", code)
	}
}
