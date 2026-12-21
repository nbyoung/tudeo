package main

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func bput(t *testing.T, root, name, text string) {
	t.Helper()
	p := filepath.Join(root, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func bgit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	cmd.Env = append(os.Environ(), "GIT_AUTHOR_NAME=T", "GIT_AUTHOR_EMAIL=t@example.org", "GIT_COMMITTER_NAME=T", "GIT_COMMITTER_EMAIL=t@example.org")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

const briefBrand = "brand: demo\ntitle: Demo\ncolours:\n  bg: \"#101820\"\n  fg: \"#f2f2f2\"\n  accent: \"#3d7fff\"\ntypefaces:\n  heading: DejaVu Sans\n  body: DejaVu Sans\n  mono: DejaVu Sans Mono\n"

// briefWorkspace builds the workspace of T1 in a temporary directory, with one local source, sets the environment that
// a run needs (mirrors, configuration with the fake synthesiser), changes into it and returns the source's commit.
func briefWorkspace(t *testing.T) (root, commit string) {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is absent")
	}
	synth, err := filepath.Abs("../../testdata/fake-synth.sh")
	if err != nil {
		t.Fatal(err)
	}
	src := t.TempDir()
	bgit(t, src, "init", "-q", "-b", "trunk")
	bput(t, src, "README.md", "# Demo\n\nA gate states a risk.\n")
	bput(t, src, "docs/gates.md", "# Gates\n")
	bgit(t, src, "add", ".")
	bgit(t, src, "commit", "-q", "-m", "first")
	commit = bgit(t, src, "rev-parse", "HEAD")
	root = t.TempDir()
	bput(t, root, "programme.yaml", "programme: demo\nlanguage: 1\ntitle: Demo\nbrand: demo\nsources:\n  - { id: app, url: "+src+" }\nseries: [s]\n")
	bput(t, root, "motifs/demo.brand.yaml", briefBrand)
	bput(t, root, "series/s.yaml", "series: s\ntitle: S\naudience: Engineers.\npieces: [p1, p2]\n")
	bput(t, root, "pieces/p1.yaml", "piece: p1\ntitle: One\n")
	bput(t, root, "pieces/p2.yaml", "piece: p2\ntitle: Two\nestimate: 1m\ngoals:\n  aim: Show a gate.\n  takeaways: [A gate states a risk]\n  read: [\"app:docs/gates.md\"]\n")
	cfg := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(cfg, []byte("synth: "+synth+" {out}\nvoices_dir: /nonexistent\ndefault_voice: v\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("TUDEO_CONFIG", cfg)
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	t.Chdir(root)
	return root, commit
}

func TestBriefStopsOnAPieceWithScenes(t *testing.T) {
	root, _ := briefWorkspace(t)
	bput(t, root, "pieces/p2.yaml", "piece: p2\ntitle: P\nscenes:\n  - id: a\n    form: text\n    visual: { heading: H }\n    narration: hi\n")
	var out, errb bytes.Buffer
	if code := run([]string{"brief", "extract", "pieces/p2.yaml"}, &out, &errb); code != exitError {
		t.Fatalf("exit %d, want %d", code, exitError)
	}
	if !strings.Contains(errb.String(), "already holds scenes") || !strings.Contains(errb.String(), "1 scene") || out.Len() != 0 {
		t.Errorf("stderr %q, stdout %q", errb.String(), out.String())
	}
	if _, err := os.Stat("cuts"); err == nil {
		t.Error("the command wrote cuts/")
	}
}

// T1 at the command: standard output equals brief.md byte for byte, and standard error holds the report.
func TestBriefExtractWritesAndPrints(t *testing.T) {
	briefWorkspace(t)
	var out, errb bytes.Buffer
	if code := run([]string{"brief", "extract", "pieces/p2.yaml"}, &out, &errb); code != 0 {
		t.Fatalf("exit %d\n%s", code, errb.String())
	}
	b, err := os.ReadFile("cuts/extract/p2/brief.md")
	if err != nil || !bytes.Equal(b, out.Bytes()) {
		t.Errorf("stdout differs from brief.md: %v", err)
	}
	for _, want := range []string{"tudeo: workspace . (programme demo)", "tudeo: piece p2 (pieces/p2.yaml), 2 of 2 in series s",
		"tudeo: sources: fetched app", "tudeo: brief written to cuts/extract/p2/brief.md: "} {
		if !strings.Contains(errb.String(), want) {
			t.Errorf("the report lacks %q:\n%s", want, errb.String())
		}
	}
	// --out resolves against the current directory; flags may follow the piece.
	var out2, err2 bytes.Buffer
	if code := run([]string{"brief", "extract", "pieces/p2.yaml", "--offline", "--out", "elsewhere/b"}, &out2, &err2); code != 0 {
		t.Fatalf("exit %d\n%s", code, err2.String())
	}
	if _, err := os.Stat("elsewhere/b/brief.md"); err != nil {
		t.Error("--out wrote no brief")
	}
	if !strings.Contains(err2.String(), "--offline; pinned from the mirrors as fetched") {
		t.Errorf("--offline report: %s", err2.String())
	}
}

// T15: each usage error and exit 2; no workspace, a file outside pieces/, a malformed stub and an unknown language
// exit 1; a stub's unknown field warns and the brief proceeds; tudeo help lists the command; tudeo brief alone lists
// the subcommands.
func TestBriefCommandLine(t *testing.T) {
	root, _ := briefWorkspace(t)
	exec := func(args ...string) (int, string, string) {
		var out, errb bytes.Buffer
		code := run(append([]string{"brief"}, args...), &out, &errb)
		return code, out.String(), errb.String()
	}
	for _, c := range [][]string{{}, {"nope"}, {"extract"}, {"extract", "a.yaml", "b.yaml"}, {"extract", "--nope", "pieces/p2.yaml"}, {"extract", "--out"}} {
		code, _, errb := exec(c...)
		if code != exitUsage {
			t.Errorf("%v: exit %d", c, code)
		}
		if len(c) <= 1 && !strings.Contains(errb, "extract") {
			t.Errorf("%v: the usage lists no subcommand: %s", c, errb)
		}
	}
	if code, _, _ := exec("extract", "/nonexistent/pieces/x.yaml"); code != exitError {
		t.Errorf("no workspace: %d", code)
	}
	if code, _, errb := exec("extract", "series/s.yaml"); code != exitError || !strings.Contains(errb, "is not a piece of the workspace") {
		t.Errorf("outside pieces/: %d %s", code, errb)
	}
	if code, _, errb := exec("extract", "programme.yaml"); code != exitError || !strings.Contains(errb, "is not a piece of the workspace") {
		t.Errorf("programme: %d %s", code, errb)
	}
	bput(t, root, "pieces/bad.yaml", "piece: bad\ntitle: [\n")
	if code, _, errb := exec("extract", "pieces/bad.yaml"); code != exitError || !strings.Contains(errb, "bad.yaml") {
		t.Errorf("malformed: %d %s", code, errb)
	}
	bput(t, root, "pieces/p2.yaml", "piece: p2\ntitle: Two\nbogus: 1\n")
	if code, _, errb := exec("extract", "pieces/p2.yaml"); code != 0 || !strings.Contains(errb, "bogus") {
		t.Errorf("unknown field: %d %s", code, errb)
	}
	bput(t, root, "programme.yaml", "programme: demo\nlanguage: 9\n")
	if code, _, errb := exec("extract", "pieces/p2.yaml"); code != exitError || !strings.Contains(errb, "language 9") {
		t.Errorf("unknown language: %d %s", code, errb)
	}
	var out, errb bytes.Buffer
	if code := run([]string{"help"}, &out, &errb); code != 0 || !strings.Contains(out.String(), "tudeo brief extract <piece.yaml> [--offline] [--out DIR]") {
		t.Errorf("help: %d %s", code, out.String())
	}
	// A directory that holds no extraction brief.
	bput(t, root, "programme.yaml", "programme: demo\nlanguage: 1\n")
	bput(t, root, "keep/x.txt", "x")
	if code, _, errb := exec("extract", "pieces/p2.yaml", "--out", "keep"); code != exitError || !strings.Contains(errb, "holds no extraction brief") {
		t.Errorf("--out: %d %s", code, errb)
	}
	// A programme without sources still writes a brief (offline, too).
	if code, out, _ := exec("extract", "pieces/p2.yaml", "--offline"); code != 0 || !strings.Contains(out, "No source of the programme is pinned") {
		t.Errorf("no sources: %d", code)
	}
}

// T16 at the command: an interrupt exits 130.
func TestBriefInterruptExits130(t *testing.T) {
	briefWorkspace(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	var out, errb bytes.Buffer
	if code := briefExit(runBrief(ctx, []string{"extract", "pieces/p2.yaml"}, &out, &errb), &errb); code != exitInterrupt {
		t.Errorf("exit %d\n%s", code, errb.String())
	}
	if out.Len() != 0 {
		t.Error("an interrupt printed a brief")
	}
}

// T17: the round trip. A piece written by the brief's rules from the stub passes tudeo check --offline with no
// finding against the mirrors that the brief pinned, and tudeo cut cuts it with the fake synthesiser, printing no
// warning. It skips without ffmpeg.
func TestBriefRoundTrip(t *testing.T) {
	for _, tool := range []string{"ffmpeg", "ffprobe"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skip(tool + " is absent")
		}
	}
	root, commit := briefWorkspace(t)
	var out, errb bytes.Buffer
	if code := run([]string{"brief", "extract", "pieces/p2.yaml"}, &out, &errb); code != 0 {
		t.Fatalf("brief: %d\n%s", code, errb.String())
	}
	stub, _ := os.ReadFile("pieces/p2.yaml")
	agent := string(stub) + "prompt: extract/2\nsources:\n  - id: app\n    commit: \"" + commit + "\"\n    paths: [README.md, docs/gates.md]\n" +
		"scenes:\n" +
		"  - id: title\n    form: text\n    visual:\n      heading: \"Gates, one at a time\"\n      subheading: \"A task passes gates\"\n    narration: |\n      A task passes through gates.\n" +
		"  - id: risk\n    form: text\n    visual:\n      heading: A gate\n      points:\n        - \"Date: states a risk\"\n    cites: [\"app:docs/gates.md#gates\"]\n    narration: |\n      A gate states a risk.\n" +
		"  - id: list\n    form: terminal-static\n    visual:\n      lines:\n        - \"$ tablo gates\"\n        - \"gate: mockup\"\n    cites: [\"app:README.md\"]\n    narration: |\n      The tool lists the gates.\n" +
		"  - id: draw\n    form: vector\n    visual:\n      describe: |\n        A row of three gates.\n    narration: |\n      Three gates stand in a row.\n" +
		"open:\n  - \"Invented. The gate list.\"\n"
	bput(t, root, "pieces/p2.yaml", agent)
	out.Reset()
	errb.Reset()
	if code := run([]string{"check", "--offline", "pieces/p2.yaml"}, &out, &errb); code != 0 {
		t.Fatalf("check: %d\n%s%s", code, out.String(), errb.String())
	}
	if strings.Contains(out.String(), ": warning: ") || !strings.Contains(out.String(), "0 errors, 0 warnings") {
		t.Errorf("the check reports findings:\n%s", out.String())
	}
	out.Reset()
	errb.Reset()
	if code := run([]string{"cut", "pieces/p2.yaml"}, &out, &errb); code != 0 || errb.Len() != 0 {
		t.Fatalf("cut: %d\n%s\n%s", code, out.String(), errb.String())
	}
}
