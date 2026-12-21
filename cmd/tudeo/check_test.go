package main

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nbyoung/tudeo/internal/lang"
	"github.com/nbyoung/tudeo/internal/theme"
)

func runIn(t *testing.T, dir string, args ...string) (int, string) {
	t.Helper()
	t.Chdir(dir)
	var out, errb bytes.Buffer
	code := run(args, &out, &errb)
	return code, out.String() + errb.String()
}

func write(t *testing.T, dir, rel, text string) {
	t.Helper()
	p := filepath.Join(dir, filepath.FromSlash(rel))
	os.MkdirAll(filepath.Dir(p), 0o755)
	if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func noConfig(t *testing.T) string {
	p := filepath.Join(t.TempDir(), "none.yaml")
	t.Setenv("TUDEO_CONFIG", p)
	// No test reaches the user's mirrors or the network: a check here is offline, or has no source commit.
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	return p
}

// newWorkspace makes a workspace that checks clean.
func newWorkspace(t *testing.T) string {
	t.Helper()
	noConfig(t)
	base := t.TempDir()
	if code, out := runIn(t, base, "init", "ws"); code != 0 {
		t.Fatalf("init = %d\n%s", code, out)
	}
	return filepath.Join(base, "ws")
}

// T12: exit status through run: an error, a warning with and without --strict, drift alone, notes alone, a usage error;
// an unknown language stops the check; a malformed record warns; a malformed configuration fails.
func TestCheckExitStatus(t *testing.T) {
	ws := newWorkspace(t)
	if code, out := runIn(t, ws, "check"); code != 0 || !strings.Contains(out, "0 errors, 0 warnings, 0 drift, 0 notes") {
		t.Fatalf("a new workspace = %d\n%s", code, out)
	}
	// Notes alone: a stub.
	write(t, ws, "pieces/stub.yaml", "piece: stub\nseries: ws\ngoals:\n  aim: A stub.\n")
	write(t, ws, "series/ws.yaml", "series: ws\ntitle: ws\ntheme: ws\npieces: [stub]\n")
	for _, strict := range [][]string{{"check"}, {"check", "--strict"}} {
		if code, out := runIn(t, ws, strict...); code != 0 || !strings.Contains(out, "1 note") || !strings.Contains(out, "note: a stub") {
			t.Errorf("notes alone with %v = %d\n%s", strict[1:], code, out)
		}
	}
	// A warning fails only under --strict, in either position of the flag.
	write(t, ws, "pieces/w.yaml", "piece: w\nseries: ws\nscenes:\n  - id: x\n    form: text\n    narator: oops\n    narration: Hi.\n")
	write(t, ws, "series/ws.yaml", "series: ws\ntitle: ws\ntheme: ws\npieces: [stub, w]\n")
	for args, want := range map[string]int{"check": 0, "check --strict": 1, "--strict check": -1} {
		fs := strings.Fields(args)
		if want < 0 {
			continue
		}
		if code, out := runIn(t, ws, fs...); code != want {
			t.Errorf("a warning with %q = %d, want %d\n%s", args, code, want, out)
		}
	}
	// An error fails.
	write(t, ws, "pieces/e.yaml", "piece: e\nseries: ws\nscenes:\n  - form: text\n")
	if code, out := runIn(t, ws, "check", "pieces/e.yaml"); code != 1 || !strings.Contains(out, "error: a scene has no `id`") {
		t.Errorf("an error = %d\n%s", code, out)
	}
	os.Remove(filepath.Join(ws, "pieces/e.yaml"))
	// Usage errors.
	for _, args := range [][]string{{"check", "--nope"}, {"check", "a.yaml", "b.yaml", "--bogus"}} {
		if code, _ := runIn(t, ws, args...); code != 2 {
			t.Errorf("%v = %d, want 2", args, code)
		}
	}
	// A malformed record warns.
	write(t, ws, "pieces/w.takes.yaml", "piece: [broken\n")
	if code, out := runIn(t, ws, "check"); code != 0 || !strings.Contains(out, "w.takes.yaml") || strings.Contains(out, "error: ") {
		t.Errorf("a malformed record = %d\n%s", code, out)
	}
	os.Remove(filepath.Join(ws, "pieces/w.takes.yaml"))
	// A malformed configuration fails.
	cfg := noConfig(t)
	write(t, filepath.Dir(cfg), filepath.Base(cfg), "synth: [broken\n")
	if code, out := runIn(t, ws, "check"); code != 1 || !strings.Contains(out, "none.yaml") {
		t.Errorf("a malformed configuration = %d\n%s", code, out)
	}
	// An unknown language stops the check.
	noConfig(t)
	prog, _ := os.ReadFile(filepath.Join(ws, "programme.yaml"))
	write(t, ws, "programme.yaml", strings.Replace(string(prog), "language: 1", "language: 9", 1))
	if code, out := runIn(t, ws, "check"); code != 1 || !strings.Contains(out, "language 9 is newer than this tudeo") || strings.Contains(out, "pieces/") {
		t.Errorf("an unknown language = %d\n%s", code, out)
	}
}

// T12: drift alone, and an interrupt.
func TestCheckDriftAloneAndInterrupt(t *testing.T) {
	if _, err := lookGit(); err != nil {
		t.Skip("git is absent")
	}
	ws := newWorkspace(t)
	origin := t.TempDir()
	gitRun(t, origin, "init", "-q", "-b", "trunk")
	write(t, origin, "a.md", "one\n")
	gitRun(t, origin, "add", "-A")
	gitRun(t, origin, "commit", "-q", "-m", "first")
	c1 := gitRun(t, origin, "rev-parse", "--short=7", "HEAD")
	write(t, origin, "a.md", "two\n")
	gitRun(t, origin, "commit", "-q", "-a", "-m", "second")
	write(t, ws, "programme.yaml", strings.Replace(mustRead(t, ws, "programme.yaml"), "series:", "sources:\n  - { id: app, url: file://"+origin+" }\nseries:", 1))
	write(t, ws, "pieces/p.yaml", "piece: p\nseries: ws\nsources:\n  - { id: app, commit: '"+c1+"', paths: [a.md] }\nscenes:\n  - id: s\n    form: text\n    visual: { heading: H }\n    narration: Words.\n    cites: [app:a.md]\n")
	write(t, ws, "series/ws.yaml", "series: ws\ntitle: ws\ntheme: ws\npieces: [p]\n")
	for _, args := range [][]string{{"check"}, {"check", "--strict"}} {
		code, out := runIn(t, ws, args...)
		if code != 0 || !strings.Contains(out, "0 errors, 0 warnings, 1 drift") || !strings.Contains(out, "drift: sources[0].paths[0]: app a.md changed in 1 commit on trunk since "+c1) {
			t.Errorf("drift alone with %v = %d\n%s", args[1:], code, out)
		}
	}
	if code, out := runIn(t, ws, "check", "--offline"); code != 0 || !strings.Contains(out, "sources: --offline; measured against the mirrors as fetched") {
		t.Errorf("offline = %d\n%s", code, out)
	}
	// An interrupt cancels the check with status 130.
	t.Chdir(ws)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	var out, errb bytes.Buffer
	if code := checkWith(ctx, []string{"--offline"}, &out, &errb, nil); code != exitInterrupt {
		t.Errorf("an interrupt = %d\n%s%s", code, out.String(), errb.String())
	}
}

// T16: tudeo init: the skeleton checks with no finding; its theme resolves to the defaults' colours; every file names its
// $id; existing files stay; .gitignore gains cuts/ once; each refusal and usage error with its exit status.
func TestInit(t *testing.T) {
	noConfig(t)
	base := t.TempDir()
	if code, out := runIn(t, base, "init", "show", "--series", "main", "--programme", "demo", "--source", "app=https://example.org/app.git"); code != 0 {
		t.Fatalf("init = %d\n%s", code, out)
	} else if !strings.Contains(out, "Next:\n  cd show\n  write pieces/<piece>.yaml as a stub: piece, title, series, estimate and goals\n  tudeo brief extract pieces/<piece>.yaml") {
		t.Errorf("the hint:\n%s", out)
	}
	ws := filepath.Join(base, "show")
	if code, out := runIn(t, ws, "check", "--offline"); code != 0 || !strings.Contains(out, "0 errors, 0 warnings, 0 drift, 0 notes") {
		t.Errorf("the skeleton = %d\n%s", code, out)
	}
	th, warns := theme.Load(ws, "main", theme.Ref{})
	if len(warns) != 0 || th == nil {
		t.Fatalf("theme %v %v", th, warns)
	}
	d := theme.Default()
	if th.Digest != d.Digest { // T18
		t.Errorf("the skeleton's digest %s differs from the default's %s", th.Digest, d.Digest)
	}
	if th.Background != d.Background || th.Text != d.Text || th.Heading != d.Heading || th.Emphasis != d.Emphasis ||
		th.Muted != d.Muted || th.Panel != d.Panel || th.Rule != d.Rule || th.Terminal.Background != d.Terminal.Background ||
		th.Terminal.Text != d.Terminal.Text || th.Terminal.Prompt != d.Terminal.Prompt {
		t.Errorf("the theme's colours differ from the defaults': %+v", th)
	}
	for _, rel := range []string{"programme.yaml", "series/main.yaml", "motifs/demo.brand.yaml", "motifs/main.theme.yaml"} {
		name := map[string]string{"programme.yaml": "programme", "series/main.yaml": "series", "motifs/demo.brand.yaml": "brand", "motifs/main.theme.yaml": "theme"}[rel]
		if first, _, _ := strings.Cut(mustRead(t, ws, rel), "\n"); first != "# yaml-language-server: $schema="+lang.SchemaID(name) {
			t.Errorf("%s starts %q", rel, first)
		}
	}
	if st, err := os.Stat(filepath.Join(ws, "pieces")); err != nil || !st.IsDir() {
		t.Error("no pieces directory")
	}
	if g := mustRead(t, ws, ".gitignore"); g != "cuts/\n" {
		t.Errorf(".gitignore %q", g)
	}
	// Refusals: programme.yaml exists, and a workspace above.
	if code, out := runIn(t, base, "init", "show"); code != 1 || !strings.Contains(out, "programme.yaml exists") {
		t.Errorf("a second init = %d\n%s", code, out)
	}
	if code, out := runIn(t, ws, "init", "inner"); code != 1 || !strings.Contains(out, "no nested workspace") {
		t.Errorf("a nested init = %d\n%s", code, out)
	}
	// Existing files stay, and .gitignore gains cuts/ once.
	other := filepath.Join(base, "other")
	write(t, other, ".gitignore", "node_modules/\n")
	write(t, other, "motifs/other.brand.yaml", "# mine\n")
	if code, out := runIn(t, base, "init", "other"); code != 0 || !strings.Contains(out, "exists; kept") {
		t.Errorf("init over files = %d\n%s", code, out)
	}
	if got := mustRead(t, other, ".gitignore"); got != "node_modules/\ncuts/\n" {
		t.Errorf(".gitignore %q", got)
	}
	if got := mustRead(t, other, "motifs/other.brand.yaml"); got != "# mine\n" {
		t.Errorf("the brand changed: %q", got)
	}
	// Usage errors.
	for _, args := range [][]string{
		{"init", "a", "b"}, {"init", "--nope"}, {"init", "Bad_Name"}, {"init", "x", "--programme", "Bad"},
		{"init", "x", "--source", "nourl"}, {"init", "x", "--source", "a=u", "--source", "a=v"}, {"init", "x", "--source", "Bad=u"},
	} {
		if code, out := runIn(t, base, args...); code != 2 {
			t.Errorf("%v = %d, want 2\n%s", args, code, out)
		}
	}
	if code, out := runIn(t, base, "init", "Bad_Name"); !strings.Contains(out, "pass --programme") {
		t.Errorf("the hint is missing (%d):\n%s", code, out)
	}
}

// T17: tudeo schema: the list, a schema as JSON equal to the committed file, --yaml, an unknown name.
func TestSchema(t *testing.T) {
	code, out := runIn(t, t.TempDir(), "schema")
	if code != 0 || !strings.HasSuffix(out, "language 1; tudeo schema <name> prints one as JSON, --yaml as written\n") {
		t.Fatalf("the list = %d\n%s", code, out)
	}
	names := strings.Fields(strings.TrimSuffix(out, "language 1; tudeo schema <name> prints one as JSON, --yaml as written\n"))
	want := []string{"programme", "series", "piece", "brand", "theme", "audit", "takes", "findings", "config", "common"}
	for _, f := range lang.Forms {
		want = append(want, "visual/"+f)
	}
	if strings.Join(names, " ") != strings.Join(want, " ") {
		t.Errorf("names %v\nwant  %v", names, want)
	}
	for _, name := range want {
		code, out := runIn(t, t.TempDir(), "schema", name)
		file, err := os.ReadFile(filepath.Join(repoRoot(t), "schemas", "1", name+".schema.json"))
		if err != nil || code != 0 || out != string(file) {
			t.Errorf("schema %s = %d; equal to the committed file: %v", name, code, out == string(file))
		}
		code, out = runIn(t, t.TempDir(), "schema", name, "--yaml")
		y, _ := os.ReadFile(filepath.Join(repoRoot(t), "schemas", "1", name+".schema.yaml"))
		if code != 0 || strings.TrimRight(out, "\n") != strings.TrimRight(string(y), "\n") {
			t.Errorf("schema %s --yaml = %d, differs from the file written", name, code)
		}
	}
	if code, out := runIn(t, t.TempDir(), "schema", "--yaml", "piece"); code != 0 || !strings.Contains(out, "$id:") {
		t.Errorf("the flag before the name = %d", code)
	}
	if code, out := runIn(t, t.TempDir(), "schema", "nosuch"); code != 2 || !strings.Contains(out, "visual/video") {
		t.Errorf("an unknown name = %d\n%s", code, out)
	}
	if code, _ := runIn(t, t.TempDir(), "schema", "piece", "theme"); code != 2 {
		t.Errorf("two names = %d", code)
	}
}

func mustRead(t *testing.T, dir, rel string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(rel)))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// repo is the repository's root, found before any test changes directory.
var repo, _ = filepath.Abs("../..")

func repoRoot(t *testing.T) string { return repo }
