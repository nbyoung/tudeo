package main

import (
	"bytes"
	"os"
	"os/exec"
	"strings"
	"testing"
)

// T15 (1caa): the command lists and composes, takes flags anywhere, prints the brief byte for byte and exits 2 on each usage
// error; tudeo help lists it and tudeo brief alone names the subcommands.
func TestBriefRefine(t *testing.T) {
	root := t.TempDir()
	bput(t, root, "programme.yaml", "programme: demo\nlanguage: 1\n")
	bput(t, root, "pieces/p.yaml", "piece: p\nscenes:\n  - { id: a, form: text, visual: { heading: H }, narration: hi }\n  - { id: b, form: photograph, visual: { describe: D }, narration: hi }\n")
	t.Chdir(root)
	t.Setenv("TUDEO_CONFIG", "")
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	var out, errb bytes.Buffer
	refine := func(args ...string) int {
		out.Reset()
		errb.Reset()
		return run(append([]string{"brief", "refine"}, args...), &out, &errb)
	}
	_, ffmpeg := exec.LookPath("ffmpeg")
	if code := refine("pieces/p.yaml"); code != 0 || !strings.HasPrefix(out.String(), "p (pieces/p.yaml): 2 scenes\n") {
		t.Fatalf("list: %d\n%s%s", code, out.String(), errb.String())
	}
	if ffmpeg == nil && !strings.Contains(out.String(), "can reach rendered") {
		t.Errorf("list:\n%s", out.String())
	}
	if code := refine("--direct", "a=Be brief.", "pieces/p.yaml", "a"); code != 0 {
		t.Fatalf("brief: %d\n%s", code, errb.String())
	}
	got, err := os.ReadFile("cuts/refine/p/brief.md")
	if err != nil || string(got) != out.String() || !strings.Contains(out.String(), "> Be brief.") {
		t.Errorf("standard output and brief.md differ, or lack the direction: %v", err)
	}
	if code := refine("pieces/p.yaml", "a", "--out", "o"); code != 0 {
		t.Errorf("--out: %d\n%s", code, errb.String())
	}
	if _, err := os.Stat("o/brief.md"); err != nil {
		t.Error(err)
	}
	for _, args := range [][]string{
		{}, {"--nope", "pieces/p.yaml"}, {"pieces/p.yaml", "a", "--direct", "nothing"},
		{"pieces/p.yaml", "a", "--direct", "a="}, {"pieces/p.yaml", "a", "--direct", "=x"},
		{"pieces/p.yaml", "--direct", "a=x"}, {"pieces/p.yaml", "--out", "o"},
		{"pieces/p.yaml", "a", "--direct", "b=x"},
	} {
		if code := refine(args...); code != exitUsage {
			t.Errorf("%q exits %d: %s", args, code, errb.String())
		}
	}
	for _, args := range [][]string{{"pieces/p.yaml", "zz"}, {"pieces/p.yaml", "b"}, {"pieces/none.yaml"}, {"programme.yaml"}} {
		if code := refine(args...); code != exitError || !strings.Contains(errb.String(), "tudeo: ") {
			t.Errorf("%q exits %d: %s", args, code, errb.String())
		}
	}
	outside := t.TempDir()
	bput(t, outside, "pieces/p.yaml", "piece: p\n")
	if code := refine(outside + "/pieces/p.yaml"); code != exitError || !strings.Contains(errb.String(), "no programme.yaml above") {
		t.Errorf("outside a workspace: %d %s", code, errb.String())
	}

	out.Reset()
	if code := run([]string{"help"}, &out, &errb); code != 0 || !strings.Contains(out.String(), "tudeo brief refine <piece.yaml> [SCENE ...] [--direct SCENE=TEXT]... [--out DIR]") {
		t.Errorf("help: %s", out.String())
	}
	errb.Reset()
	if code := run([]string{"brief"}, &out, &errb); code != exitUsage || !strings.Contains(errb.String(), "extract, refine or audit") {
		t.Errorf("brief: %d %s", code, errb.String())
	}
}
