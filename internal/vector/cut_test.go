package vector

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nbyoung/tudeo/internal/config"
	"github.com/nbyoung/tudeo/internal/cut"
	"github.com/nbyoung/tudeo/internal/piece"
	"github.com/nbyoung/tudeo/internal/workspace"
)

type cutEnv struct {
	t    *testing.T
	dir  string // the workspace root
	cfg  config.Config
	logs bytes.Buffer
}

// newCutEnv copies the calm theme's workspace and takes the fake synthesiser.
func newCutEnv(t *testing.T) *cutEnv {
	needDot(t)
	needSVG(t)
	dir := t.TempDir()
	for _, f := range []string{"programme.yaml", "motifs/acme.brand.yaml", "motifs/calm.theme.yaml", "series/calm.yaml"} {
		write(t, dir, f, string(read(t, filepath.Join("../../testdata/theme", f))))
	}
	synth, err := filepath.Abs("../../testdata/fake-synth.sh")
	if err != nil {
		t.Fatal(err)
	}
	return &cutEnv{t: t, dir: dir, cfg: config.Config{Synth: synth + " {out}", VoicesDir: "/voices", DefaultVoice: "test-voice"}}
}

// cut cuts a piece of one narrated vector scene per source, with ids s0, s1 and so on.
func (e *cutEnv) cut(sources ...string) cut.Result {
	e.t.Helper()
	b := "piece: v\nseries: calm\nvoice: test-voice\npad: 0.3s\nscenes:\n"
	for i, s := range sources {
		id := "s" + string(rune('0'+i))
		b += "  - id: " + id + "\n    form: vector\n    fidelity: rendered\n    visual: { source: " + s + ", describe: " + id + " }\n    narration: \"Words of " + id + ".\"\n"
	}
	path := filepath.Join(e.dir, "piece.yaml")
	write(e.t, e.dir, "piece.yaml", b)
	p, _, err := piece.Load(path)
	if err != nil {
		e.t.Fatal(err)
	}
	e.logs.Reset()
	r, err := cut.Run(context.Background(), p, workspace.Workspace{Root: e.dir},
		cut.Options{Out: filepath.Join(e.dir, "out"), Config: e.cfg, Log: &e.logs, Jobs: 2})
	if err != nil {
		e.t.Fatalf("%v\n%s", err, e.logs.String())
	}
	if _, err := os.Stat(r.Path); err != nil {
		e.t.Fatal(err)
	}
	return r
}

// states returns each scene's state from the cut's log.
func (e *cutEnv) states() []string {
	var out []string
	for _, l := range strings.Split(strings.TrimSpace(e.logs.String()), "\n") {
		if f := strings.Fields(l); len(f) >= 4 {
			out = append(out, f[len(f)-1])
		}
	}
	return out
}

// T20: content failures give one warning each at the scene's position and the proxy card, and the next cut retries.
func TestCutFailures(t *testing.T) {
	e := newCutEnv(t)
	write(t, e.dir, "bad.dot", "digraph { a -> }")
	write(t, e.dir, "image.dot", `digraph { a [image="none.svg"] }`)
	sources := []string{"none.dot", "bad.dot", "image.dot"}
	wants := []string{"no file none.dot", "bad.dot: dot: exit status 1", "image.dot: the image none.svg does not exist"}
	for n := range 2 {
		r := e.cut(sources...)
		if len(r.Warnings) != len(wants) {
			t.Fatalf("cut %d: %v", n, r.Warnings)
		}
		for i, w := range r.Warnings {
			// Scene i's id line is the sixth of the file and every fifth after it.
			if w.Line != 6+5*i || !strings.Contains(w.Msg, `renderer vector/2 failed (`) || !strings.Contains(w.Msg, wants[i]) ||
				!strings.HasSuffix(w.Msg, "the proxy card shows instead") {
				t.Errorf("cut %d: %d: %s", n, w.Line, w.Msg)
			}
		}
	}
}

// T21: a cached still repeats its warning; an image edit re-renders that scene alone; a theme edit re-renders all.
func TestCutCache(t *testing.T) {
	e := newCutEnv(t)
	image := `<?xml version="1.0"?>
<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 4 4"><rect width="4" height="4" fill="#ff0000"/></svg>`
	write(t, e.dir, "i.svg", image)
	write(t, e.dir, "image.dot", `digraph { a [image="i.svg"] }`)
	write(t, e.dir, "small.svg", `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 4000 500"><text x="0" y="40" font-size="8">tiny</text></svg>`)
	check := func(step string, want ...string) {
		t.Helper()
		r := e.cut("image.dot", "small.svg")
		if got := strings.Join(e.states(), " "); got != strings.Join(want, " ") {
			t.Errorf("%s: %s, want %s\n%s", step, got, want, e.logs.String())
		}
		if len(r.Warnings) != 1 || !strings.Contains(r.Warnings[0].Msg, "under 24 px") || r.Warnings[0].Line != 14 { // at the source of the second scene
			t.Errorf("%s: warnings %v", step, r.Warnings)
		}
	}
	check("cold", "rendered", "rendered")
	check("cached", "cached", "cached")
	write(t, e.dir, "i.svg", strings.Replace(image, "ff0000", "00ff00", 1))
	check("an image edit", "rendered", "cached")
	theme := filepath.Join(e.dir, "motifs/calm.theme.yaml")
	edited := strings.Replace(string(read(t, theme)), "panel: sand", "panel: chalk", 1)
	write(t, e.dir, "motifs/calm.theme.yaml", edited)
	check("a theme edit", "rendered", "rendered")
}
