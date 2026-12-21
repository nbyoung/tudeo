package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// T22: the cut leaves the mirrors alone. With XDG_CACHE_HOME set and a `git` on PATH that records any call, a cut of a
// piece with sources creates no mirror and runs no git. It skips without ffmpeg.
func TestCutLeavesMirrorsAlone(t *testing.T) {
	var links = map[string]string{}
	for _, tool := range []string{"ffmpeg", "ffprobe"} {
		p, err := exec.LookPath(tool)
		if err != nil {
			t.Skip(tool + " is absent")
		}
		links[tool] = p
	}
	bin, cache, ws := t.TempDir(), t.TempDir(), t.TempDir()
	for tool, p := range links {
		if err := os.Symlink(p, filepath.Join(bin, tool)); err != nil {
			t.Fatal(err)
		}
	}
	log := filepath.Join(t.TempDir(), "git.log")
	script := "#!/bin/sh\necho \"$@\" >> " + log + "\nexit 1\n"
	if err := os.WriteFile(filepath.Join(bin, "git"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
	t.Setenv("XDG_CACHE_HOME", cache)
	t.Setenv("TUDEO_CONFIG", filepath.Join(t.TempDir(), "none.yaml"))
	files := map[string]string{
		"programme.yaml":   "programme: demo\nlanguage: 1\ntitle: Demo\nbrand: demo\nsources:\n  - { id: app, url: 'https://example.org/app.git' }\nseries: [main]\n",
		"series/main.yaml": "series: main\ntitle: Main\npieces: [p]\n",
		"pieces/p.yaml": "piece: p\nseries: main\nsources:\n  - { id: app, commit: 1cabc00, paths: [README.md] }\nscenes:\n" +
			"  - id: one\n    form: text\n    visual: { heading: One }\n    cites: [app:README.md]\n",
	}
	for rel, text := range files {
		p := filepath.Join(ws, filepath.FromSlash(rel))
		os.MkdirAll(filepath.Dir(p), 0o755)
		os.WriteFile(p, []byte(text), 0o644)
	}
	t.Chdir(ws)
	var out, errb bytes.Buffer
	if status := run([]string{"cut", "pieces/p.yaml"}, &out, &errb); status != 0 {
		t.Fatalf("the cut exits %d\n%s", status, errb.String())
	}
	if _, err := os.Stat(log); err == nil {
		b, _ := os.ReadFile(log)
		t.Errorf("the cut ran git: %s", b)
	}
	if entries, _ := os.ReadDir(cache); len(entries) != 0 {
		t.Errorf("the cut wrote to the cache: %v", entries)
	}
}

func lookGit() (string, error) { return exec.LookPath("git") }

func gitRun(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	cmd.Env = append(os.Environ(), "GIT_AUTHOR_NAME=T", "GIT_AUTHOR_EMAIL=t@example.org", "GIT_COMMITTER_NAME=T",
		"GIT_COMMITTER_EMAIL=t@example.org")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}
