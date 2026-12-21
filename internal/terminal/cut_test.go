package terminal

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nbyoung/tudeo/internal/config"
	"github.com/nbyoung/tudeo/internal/cut"
	"github.com/nbyoung/tudeo/internal/piece"
	"github.com/nbyoung/tudeo/internal/workspace"
)

// cutEnv is a workspace holding the fixture theme, the builder and a counting wrapper around vhs.
type cutEnv struct {
	t    *testing.T
	dir  string
	runs string // the wrapper's log: one line per recorded tape
}

func newCutEnv(t *testing.T) *cutEnv {
	t.Helper()
	needTools(t)
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not on PATH")
	}
	dir := t.TempDir()
	from := "../../testdata/theme"
	filepath.Walk(from, func(p string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() {
			return err
		}
		rel, _ := filepath.Rel(from, p)
		b, _ := os.ReadFile(p)
		dst := filepath.Join(dir, rel)
		os.MkdirAll(filepath.Dir(dst), 0o755)
		return os.WriteFile(dst, b, 0o644)
	})
	b, err := os.ReadFile("testdata/build.sh")
	if err != nil {
		t.Fatal(err)
	}
	os.WriteFile(filepath.Join(dir, "build.sh"), b, 0o755)
	real, _ := exec.LookPath("vhs")
	bin := t.TempDir()
	e := &cutEnv{t: t, dir: dir, runs: filepath.Join(bin, "runs")}
	os.WriteFile(filepath.Join(bin, "vhs"), []byte("#!/bin/sh\ncase \"$1\" in *.tape) echo run >>"+e.runs+";; esac\nexec "+real+" \"$@\"\n"), 0o755)
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
	return e
}

func (e *cutEnv) recordings() int {
	b, _ := os.ReadFile(e.runs)
	return strings.Count(string(b), "run")
}

func (e *cutEnv) cut(yaml string, fresh bool) cut.Result {
	e.t.Helper()
	path := filepath.Join(e.dir, "piece.yaml")
	if err := os.WriteFile(path, []byte(yaml), 0o644); err != nil {
		e.t.Fatal(err)
	}
	p, _, err := piece.Load(path)
	if err != nil {
		e.t.Fatal(err)
	}
	synth, _ := filepath.Abs("../../testdata/fake-synth.sh")
	var logs bytes.Buffer
	r, err := cut.Run(context.Background(), p, workspace.Workspace{Root: e.dir}, cut.Options{
		Out: filepath.Join(e.dir, "out"), Fresh: fresh, Jobs: 2, Log: &logs,
		Config: config.Config{Synth: synth + " {out}", VoicesDir: "/voices", DefaultVoice: "test-voice"},
	})
	if err != nil {
		e.t.Fatal(err, logs.String())
	}
	return r
}

const cutPiece = `piece: p-calm
series: calm
voice: test-voice
pad: 0.3s
scenes:
  - id: layout
    form: terminal-static
    fidelity: rendered
    visual: { lines: ["$ ls", "a.txt  b.txt"] }
    narration: "The layout scene says hello."
  - id: queue
    form: terminal-interactive
    fidelity: rendered
    visual:
      session:
        setup: [sh "$TUDEO_PIECE_DIR/build.sh" demo, cd demo]
        env: { GIT_AUTHOR_NAME: Ada Sample }
      steps:
        - { wait: 0.3s }
        - { type: git log --oneline }
    narration: "The queue scene says hello."
`

// T18 (cut): a failed setup shows the proxy card with the warning.
func TestT18CutFallsBack(t *testing.T) {
	e := newCutEnv(t)
	y := strings.Replace(cutPiece, "cd demo]", "cd demo, nosuchcommand_tudeo]", 1)
	r := e.cut(y, false)
	found := false
	for _, w := range r.Warnings {
		if strings.Contains(w.Msg, "session setup item 3 exits with status 127") {
			found = true
		}
	}
	if !found {
		t.Errorf("warnings %v", r.Warnings)
	}
	if r.Path == "" {
		t.Error("no cut")
	}
}

// T23: regeneration through a cut.
func TestT23Regeneration(t *testing.T) {
	e := newCutEnv(t)
	if r := e.cut(cutPiece, false); r.Rendered != 2 || e.recordings() != 2 {
		t.Fatalf("cold: %+v, %d recordings", r, e.recordings())
	}
	if r := e.cut(cutPiece, false); r.Rendered != 0 || r.Cached != 2 || e.recordings() != 2 {
		t.Errorf("unchanged: %+v, %d recordings", r, e.recordings())
	}
	edited := strings.Replace(cutPiece, "The queue scene says hello.", "The queue scene says hello again, at greater length.", 1)
	if r := e.cut(edited, false); r.Rendered != 1 || e.recordings() != 2 {
		t.Errorf("narration edit: %+v, %d recordings", r, e.recordings())
	}
	brand := filepath.Join(e.dir, "motifs/acme.brand.yaml")
	b, _ := os.ReadFile(brand)
	if !strings.Contains(string(b), "#E8743B") {
		t.Fatal("the fixture brand lacks the ember colour")
	}
	os.WriteFile(brand, []byte(strings.Replace(string(b), "#E8743B", "#E8743C", 1)), 0o644)
	if r := e.cut(edited, false); r.Rendered != 2 || e.recordings() != 4 {
		t.Errorf("theme edit: %+v, %d recordings", r, e.recordings())
	}
	if r := e.cut(edited, true); r.Rendered != 2 || e.recordings() != 6 {
		t.Errorf("--fresh: %+v, %d recordings", r, e.recordings())
	}
}
