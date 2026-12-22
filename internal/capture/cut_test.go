package capture

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/nbyoung/tudeo/internal/config"
	"github.com/nbyoung/tudeo/internal/cut"
	"github.com/nbyoung/tudeo/internal/piece"
	"github.com/nbyoung/tudeo/internal/workspace"
)

// cutEnv is a workspace in a directory, with a PATH of its own that holds ffmpeg and the fake synthesiser's tools.
type cutEnv struct {
	t     *testing.T
	dir   string
	synth string
}

func newCutEnv(t *testing.T) cutEnv {
	t.Helper()
	synth, err := filepath.Abs("../../testdata/fake-synth.sh")
	if err != nil {
		t.Fatal(err)
	}
	privatePath(t, "ffmpeg", "ffprobe", "awk", "wc", "tr")
	return cutEnv{t: t, dir: t.TempDir(), synth: synth}
}

func (e cutEnv) cut(ctx context.Context, yaml string, fresh bool) (cut.Result, error) {
	e.t.Helper()
	path := filepath.Join(e.dir, "piece.yaml")
	if err := os.WriteFile(path, []byte(yaml), 0o644); err != nil {
		e.t.Fatal(err)
	}
	p, _, err := piece.Load(path)
	if err != nil {
		e.t.Fatal(err)
	}
	var logs bytes.Buffer
	return cut.Run(ctx, p, workspace.Workspace{Root: e.dir}, cut.Options{
		Out: filepath.Join(e.dir, "out"), Fresh: fresh, Jobs: 4, Log: &logs,
		Config: config.Config{Synth: e.synth + " {out}", VoicesDir: "/voices", DefaultVoice: "test-voice"},
	})
}

func capturePiece(visuals ...string) string {
	y := "piece: cap\nvoice: test-voice\npad: 0.3s\nscenes:\n"
	for i, v := range visuals {
		y += fmt.Sprintf("  - id: s%d\n    form: screen-capture\n    fidelity: rendered\n    visual: %s\n    narration: Scene says hello.\n", i, v)
	}
	return y
}

// T19: the cut renders the still, caches it, renders it again with --fresh and after an edit of url.
func TestCutCachesStill(t *testing.T) {
	e := newCutEnv(t)
	f := newFake(t, "browser", 1920, 1080)
	use(t, f.path)
	served := filepath.Join(e.dir, "served")
	line := `echo $$ >>"$TUDEO_PIECE_DIR/served"; exec ` + helper(t)
	visual := func(url string) string {
		return fmt.Sprintf("{ describe: A page, serve: %q, url: %s }", line, url)
	}
	for i, c := range []struct {
		url              string
		fresh            bool
		rendered, cached int
		runs             int
	}{
		{"/", false, 1, 0, 1},
		{"/", false, 0, 1, 1},
		{"/", true, 1, 0, 2},
		{"/other", false, 1, 0, 3},
	} {
		r, err := e.cut(context.Background(), capturePiece(visual(c.url)), c.fresh)
		if err != nil {
			t.Fatal(err)
		}
		if r.Rendered != c.rendered || r.Cached != c.cached || f.count("runs") != c.runs || len(r.Warnings) != 0 {
			t.Errorf("cut %d: rendered %d cached %d, %d browser runs, warnings %v", i, r.Rendered, r.Cached, f.count("runs"), r.Warnings)
		}
	}
	p := pids(served)
	if len(p) != 3 {
		t.Errorf("serve started %d times", len(p))
	}
	for _, n := range p {
		gone(t, n)
	}
	f.gone()
}

// T20: without a browser the cut warns once, shows the proxy cards and succeeds.
func TestCutWithoutBrowser(t *testing.T) {
	e := newCutEnv(t)
	use(t, "")
	r, err := e.cut(context.Background(), capturePiece("{ describe: A page, url: \"http://127.0.0.1:1/\" }", "{ describe: Another page }"), false)
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Warnings) != 1 || !strings.Contains(r.Warnings[0].Msg, "renderer capture/2 is unavailable (no browser key") ||
		!strings.Contains(r.Warnings[0].Msg, "sudo apt install chromium") || r.Path == "" || r.Rendered != 2 {
		t.Errorf("%+v", r)
	}
}

// T21: two scenes get two ports and two sessions; a cancelled cut leaves no process.
func TestCutInParallelAndCancel(t *testing.T) {
	e := newCutEnv(t)
	use(t, newFake(t, "browser", 1920, 1080).path)
	served := filepath.Join(e.dir, "served")
	line := `echo "$$ {port} $PWD" >>"$TUDEO_PIECE_DIR/served"; exec ` + helper(t)
	v := func(url string) string { return fmt.Sprintf("{ serve: %q, url: %s }", line, url) }
	r, err := e.cut(context.Background(), capturePiece(v("/a"), v("/b")), false)
	if err != nil || r.Rendered != 2 || len(r.Warnings) != 0 {
		t.Fatal(err, r)
	}
	b, _ := os.ReadFile(served)
	rows := strings.Split(strings.TrimSpace(string(b)), "\n")
	if len(rows) != 2 {
		t.Fatalf("served %q", b)
	}
	x, y := strings.Fields(rows[0]), strings.Fields(rows[1])
	if x[1] == y[1] || x[2] == y[2] {
		t.Errorf("ports and sessions are shared: %q", rows)
	}
	for _, p := range pids(served) {
		gone(t, p)
	}

	os.Remove(served)
	never := `echo $$ >>"$TUDEO_PIECE_DIR/served"; : {port}; sleep 30`
	w := func(url string) string { return fmt.Sprintf("{ serve: %q, url: %s }", never, url) }
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() {
		for end := time.Now().Add(20 * time.Second); len(pids(served)) < 2 && time.Now().Before(end); {
			time.Sleep(20 * time.Millisecond)
		}
		cancel()
	}()
	if _, err := e.cut(ctx, capturePiece(w("/c"), w("/d")), false); !errors.Is(err, context.Canceled) {
		t.Errorf("cancelled cut: %v", err)
	}
	p := pids(served)
	if len(p) != 2 {
		t.Fatalf("started %v", p)
	}
	for _, n := range p {
		gone(t, n)
	}
}
