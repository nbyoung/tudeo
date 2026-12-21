package brief

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/nbyoung/tudeo/internal/config"
)

// fixedNow is the injected clock of every test.
var fixedNow = time.Date(2026, 12, 21, 12, 0, 0, 0, time.UTC)

func needGit(t *testing.T) {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is absent")
	}
}

func put(t *testing.T, root, name, text string) {
	t.Helper()
	p := filepath.Join(root, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func git(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	cmd.Env = append(os.Environ(), "GIT_AUTHOR_NAME=T", "GIT_AUTHOR_EMAIL=t@example.org", "GIT_COMMITTER_NAME=T",
		"GIT_COMMITTER_EMAIL=t@example.org", "GIT_AUTHOR_DATE=2026-12-01T00:00:00Z", "GIT_COMMITTER_DATE=2026-12-01T00:00:00Z")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

// repo makes a source repository on branch trunk from a map of files, and returns its directory and commit.
func repo(t *testing.T, files map[string]string) (dir, commit string) {
	t.Helper()
	dir = t.TempDir()
	git(t, dir, "init", "-q", "-b", "trunk")
	for n, s := range files {
		put(t, dir, n, s)
	}
	git(t, dir, "add", ".")
	git(t, dir, "commit", "-q", "-m", "first")
	return dir, git(t, dir, "rev-parse", "HEAD")
}

// fixture builds the workspace of T1: a programme of three local sources, a series of three pieces, a style file, a
// brand and a theme, and the stub of the second piece. It returns the root and the sources' directories.
func fixture(t *testing.T) (root string, srcs map[string]string, commits map[string]string) {
	t.Helper()
	needGit(t)
	root = t.TempDir()
	srcs, commits = map[string]string{}, map[string]string{}
	mk := func(id string, files map[string]string) {
		srcs[id], commits[id] = repo(t, files)
	}
	mk("tableaux", map[string]string{"README.md": "# Tableaux\n\nPlans live in files.\n", "DESCRIPTION.md": "A task has gates.\n",
		"docs/gates.md": "# Gates\n\nA gate states a risk.\n", "docs/deep/more.md": "More.\n", "logo.bin": "PNG\x00data"})
	mk("tablo", map[string]string{"README.md": "# tablo\n\nThe tool.\n", "main.go": "package main\n"})
	mk("tabloio", map[string]string{"README.md": "# tabloio\n"})
	put(t, root, "programme.yaml", "programme: demo\nlanguage: 1\ntitle: Demo\nbrand: demo\nstyle: STYLE.md\nsources:\n"+
		"  - { id: tableaux, url: "+srcs["tableaux"]+" }\n  - { id: tablo, url: "+srcs["tablo"]+", ref: trunk }\n  - { id: tabloio, url: "+srcs["tabloio"]+" }\nseries: [s]\n")
	put(t, root, "STYLE.md", "# House style\n\nSay gate, never ladder.\n")
	put(t, root, "motifs/demo.brand.yaml", brand)
	put(t, root, "motifs/calm.theme.yaml", theme)
	put(t, root, "series/s.yaml", "series: s\ntitle: The Series\naudience: Engineers who know Git.\nthread: One structure a piece.\ntheme: calm\npieces: [p1, p2, p3]\n")
	put(t, root, "pieces/p1.yaml", "piece: p1\ntitle: Plan in Git\ngoals:\n  aim: Show the plan.\n  takeaways: [Plans are files]\nscenes:\n"+
		"  - id: a\n    form: terminal-static\n    visual:\n      lines: [\"$ tablo list\", \"1 task\"]\n    narration: |\n      The first narration [[x]]\n      spans two lines.\n"+
		"  - id: b\n    form: terminal-interactive\n    visual:\n      session:\n        setup: [\"echo hidden\"]\n      steps:\n        - type: tablo status\n    narration: Then it types.\n")
	put(t, root, "pieces/p2.yaml", "# the author's comment\npiece: p2\ntitle: Gates\nestimate: 3m\nseries: s\ngoals:\n  aim: Show how one task passes its gates.\n"+
		"  takeaways: [A gate states a risk, \"A task has {{.Piece}} gates\"]\n  show: [a status file]\n  avoid: [subprojects]\n"+
		"  read: [\"tableaux:docs/gates.md#gates\", \"tablo:README.md\", \"tableaux:docs/deep\"]\n")
	put(t, root, "pieces/p3.yaml", "piece: p3\ntitle: Roles\ngoals: { aim: Show roles. }\n")
	return root, srcs, commits
}

const brand = `brand: demo
title: Demo
colours:
  bg: "#101820"
  fg: "#f2f2f2"
  accent: "#3d7fff"
typefaces:
  heading: DejaVu Sans
  body: DejaVu Sans
  mono: DejaVu Sans Mono
`

const theme = `theme: calm
title: Calm
`

// fakeConfig returns a configuration whose synthesiser is the repository's fake one.
func fakeConfig(t *testing.T) config.Config {
	t.Helper()
	return config.Config{Synth: fakeSynth + " {out}", VoicesDir: t.TempDir(), DefaultVoice: "test-voice"}
}

// fakeSynth is the path of the repository's fake synthesiser, taken before any test changes directory.
var fakeSynth = func() string {
	p, _ := filepath.Abs("../../testdata/fake-synth.sh")
	return p
}()

func opts(t *testing.T, log *bytes.Buffer) Options {
	return Options{Mirrors: t.TempDir(), Config: fakeConfig(t), Tool: "v0.0.0-test", Now: func() time.Time { return fixedNow }, Log: log}
}

func run(t *testing.T, root string, o Options) (Result, error) {
	t.Helper()
	return Run(context.Background(), root, filepath.Join(root, "pieces", "p2.yaml"), o)
}
