package brief

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func write(t *testing.T, root, name, text string) {
	t.Helper()
	p := filepath.Join(root, name)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func workspace(t *testing.T, stubScenes string) string {
	root := t.TempDir()
	write(t, root, "programme.yaml", "programme: demo\nsources:\n  - { id: subj, url: https://example.org/subj }\n  - { id: other, url: https://example.org/other }\nseries: [s]\n")
	write(t, root, "series/s.yaml", "series: s\ntitle: The Series\naudience: Readers who know Git.\nthread: One structure a piece.\nstyle: STYLE.md\npieces: [p1, p2, p3]\n")
	write(t, root, "STYLE.md", "# Style\n\nNever say ladder.\n")
	write(t, root, "pieces/p1.yaml", "piece: p1\ntitle: First\nscenes:\n  - id: a\n    form: terminal-static\n    visual: { lines: [\"$ demo run\"] }\n    narration: |\n      The first narration\n      spans two lines.\n")
	write(t, root, "pieces/p2.yaml", "piece: p2\ntitle: Second\nseries: s\nestimate: 3m\ngoals:\n  aim: Show the second thing.\n  takeaways: [One, Two]\n  show: [a status file]\n  avoid: [subprojects]\n  read: [\"subj:README.md#gates\"]\n"+stubScenes)
	write(t, root, "pieces/p3.yaml", "piece: p3\ntitle: Third\ngoals: { aim: Show roles. }\n")
	return root
}

func compose(t *testing.T, root string) string {
	t.Helper()
	d, err := Load(Input{Workspace: root, PieceFile: "pieces/p2.yaml", SourcesDir: "cuts/extract/p2/sources",
		Pins: map[string]string{"subj": strings.Repeat("ab", 20)}, Version: "test"})
	if err != nil {
		t.Fatal(err)
	}
	b, err := Compose(d)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestComposeIncludesEachInput(t *testing.T) {
	out := compose(t, workspace(t, ""))
	for _, want := range []string{
		"prompt `extract/1`",           // the version
		"Show the second thing.",       // aim
		"  2. Two",                     // takeaways
		"a status file", "subprojects", // show, avoid
		"Readers who know Git.",                // series audience
		"One structure a piece.",               // thread
		"Show roles.",                          // the next piece's aim
		"The first narration spans two lines.", // the previous narration
		"$ demo run",                           // the previous terminal text
		"Never say ladder.",                    // house style
		strings.Repeat("ab", 20),               // the pin
		"(not pinned)",                         // the other source
		"`subj:README.md#gates`",               // the read list
		"Aim for **9 to 12 scenes** and about **420 spoken words**",
		"Write no `[[cue]]` markers", // M7
		"`open`",                     // M6
		"number 2 of 3",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("the brief lacks %q", want)
		}
	}
	if strings.Contains(out, "<no value>") || strings.Contains(out, "{{") {
		t.Error("the brief holds an unfilled placeholder")
	}
}

func TestStopsOnScenes(t *testing.T) {
	root := workspace(t, "scenes:\n  - id: x\n    form: text\n    narration: hi\n")
	_, err := Load(Input{Workspace: root, PieceFile: "pieces/p2.yaml"})
	if !errors.Is(err, ErrHasScenes) {
		t.Fatalf("got %v, want ErrHasScenes", err)
	}
}

func TestBudget(t *testing.T) {
	if b := BudgetFor("5m"); b.MinScenes != 15 || b.MaxScenes != 20 || b.Words != 700 {
		t.Errorf("5m gives %+v", b)
	}
}

func TestPinAndExport(t *testing.T) {
	repo := t.TempDir()
	run := func(args ...string) {
		t.Helper()
		c := exec.Command("git", append([]string{"-C", repo}, args...)...)
		c.Env = append(os.Environ(), "GIT_AUTHOR_NAME=T", "GIT_AUTHOR_EMAIL=t@example.org", "GIT_COMMITTER_NAME=T", "GIT_COMMITTER_EMAIL=t@example.org")
		if out, err := c.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	run("init", "-q")
	write(t, repo, "README.md", "one")
	write(t, repo, "docs/deep.md", "two")
	run("add", ".")
	run("commit", "-q", "-m", "x")
	write(t, repo, "README.md", "changed after the pin")
	commit, err := Pin(repo)
	if err != nil || len(commit) != 40 {
		t.Fatalf("pin %q, %v", commit, err)
	}
	dir := t.TempDir()
	files, err := Export(repo, commit, dir, []string{"docs/deep.md"})
	if err != nil || len(files) != 2 {
		t.Fatalf("export %v, %v", files, err)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "README.md")); string(b) != "one" {
		t.Errorf("README at the pin reads %q", b)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "docs", "deep.md")); string(b) != "two" {
		t.Errorf("deep.md reads %q", b)
	}
	if _, err := Export(repo, commit, dir, []string{"missing.md"}); err == nil {
		t.Error("a missing path exports without error")
	}
}
