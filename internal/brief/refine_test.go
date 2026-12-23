package brief

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/nbyoung/tudeo/internal/config"
	"github.com/nbyoung/tudeo/internal/lang"
	"github.com/nbyoung/tudeo/internal/piece"
	"github.com/nbyoung/tudeo/internal/scene"
	"github.com/nbyoung/tudeo/internal/workspace"

	_ "github.com/nbyoung/tudeo/internal/capture"
	_ "github.com/nbyoung/tudeo/internal/proxy"
	_ "github.com/nbyoung/tudeo/internal/terminal"
	_ "github.com/nbyoung/tudeo/internal/text"
	_ "github.com/nbyoung/tudeo/internal/vector"
)

const refinePiece = `piece: r1
title: Gates
prompt: extract/1
open:
  - "Invented. The task's dates."
scenes:
  - id: card
    form: text
    visual: { heading: A card }
    narration: A card.
  - id: row
    form: vector
    visual: { describe: A row of two gates. }
    narration: A row.
  - id: listing
    form: terminal-static
    visual: { lines: ["$ ls"] }
    narration: A listing.
  - id: run
    form: terminal-interactive
    visual: { steps: [{ type: ls }] }
    narration: A run.
  - id: web
    form: screen-capture
    visual: { describe: One view. }
    narration: A view.
  - id: photo
    form: photograph
    visual: { describe: A board. }
    narration: A board.
  - id: clip
    form: video
    fidelity: proxy
    visual: { describe: A bench. }
    narration: A bench.
`

func refineFixture(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	put(t, root, "programme.yaml", "programme: demo\nlanguage: 1\nbrand: demo\nstyle: STYLE.md\nseries: [s]\n")
	put(t, root, "STYLE.md", "# House style\n\nSay gate, never ladder.\n")
	put(t, root, "motifs/demo.brand.yaml", brand)
	put(t, root, "motifs/calm.theme.yaml", theme)
	put(t, root, "series/s.yaml", "series: s\ntitle: S\ntheme: calm\npieces: [r1]\n")
	put(t, root, "pieces/r1.yaml", refinePiece)
	return root
}

func refine(t *testing.T, root string, o RefineOptions) (RefineResult, error) {
	t.Helper()
	o.Tool = "v0.0.0-test"
	o.Now = func() time.Time { return fixedNow }
	if o.Probe == nil {
		o.Probe = allRun // no test depends on the host's tools
	}
	return RunRefine(context.Background(), root, filepath.Join(root, "pieces", "r1.yaml"), o)
}

func allRun(context.Context, scene.Renderer, scene.Env) error { return nil }

// needTools skips a test whose probes need ffmpeg: without it every scene stays at proxy (D4).
func needTools(t *testing.T) {
	t.Helper()
	for _, tool := range []string{"ffmpeg", "ffprobe"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skip(tool + " is absent")
		}
	}
}

const reachPiece = `piece: t2
title: Every row
scenes:
  - { id: list, form: text, visual: { heading: H, points: [one] }, narration: a }
  - { id: card, form: text, fidelity: rendered, visual: { subheading: S }, narration: b }
  - { id: bare, form: text, visual: {}, narration: c }
  - { id: close, form: text, fidelity: final, visual: { heading: H }, narration: d }
  - { id: lines, form: terminal-static, visual: { lines: ["$ ls"] }, narration: e }
  - { id: blank, form: terminal-static, visual: {}, narration: f }
  - id: staged
    form: terminal-interactive
    visual: { session: { setup: [cd demo] }, steps: [{ type: ls }] }
    narration: g
  - { id: unstaged, form: terminal-interactive, visual: { steps: [{ type: ls }] }, narration: h }
  - { id: idle, form: terminal-interactive, visual: {}, narration: i }
  - { id: drawn, form: vector, visual: { describe: D, source: diagrams/drawn.dot }, narration: j }
  - { id: undrawn, form: vector, visual: { describe: D, source: diagrams/undrawn.dot }, narration: k }
  - { id: sketch, form: vector, visual: { describe: D }, narration: l }
  - { id: served, form: screen-capture, visual: { serve: "srv {port}", url: / }, narration: m }
  - { id: public, form: screen-capture, visual: { url: "https://example.org/" }, narration: n }
  - { id: page, form: screen-capture, visual: { describe: D, url: /x }, narration: o }
  - { id: photo, form: photograph, visual: { describe: D }, narration: p }
  - { id: clip, form: video, visual: { describe: D }, narration: q }
`

func reachFixture(t *testing.T) string {
	t.Helper()
	root := refineFixture(t)
	put(t, root, "pieces/t2.yaml", reachPiece)
	put(t, root, "pieces/diagrams/drawn.dot", "digraph { a }\n")
	return root
}

// T2: the listing: each row of D5's table, each reach of D4's table and D6's columns; nothing is written.
func TestRefineList(t *testing.T) {
	needTools(t)
	root := reachFixture(t)
	t.Chdir(root)
	probe := func(_ context.Context, r scene.Renderer, _ scene.Env) error {
		if strings.HasPrefix(r.Name(), "terminal-static/") {
			return errors.New("no VHS 2 found;\nsee tudeo doctor")
		}
		return nil
	}
	var log bytes.Buffer
	res, err := RunRefine(context.Background(), ".", "pieces/t2.yaml", RefineOptions{Probe: probe, Log: &log})
	if err != nil {
		t.Fatal(err)
	}
	golden(t, "t2.listing.txt", res.Listing)
	if res.Brief != nil || res.Dir != "" || len(res.Scenes) != 17 {
		t.Errorf("result %+v", res)
	}
	if _, err := os.Stat("cuts"); !os.IsNotExist(err) {
		t.Error("a listing wrote under cuts")
	}
}

// T5: every form of language 1 has a row of D5's table; a form with a renderer above proxy has a prompt section and
// no refusal of a full block; every other form refuses.
func TestEveryFormHasARow(t *testing.T) {
	full := map[string]map[string]any{
		"text":                 {"heading": "H"},
		"terminal-static":      {"lines": []any{"x"}},
		"terminal-interactive": {"steps": []any{map[string]any{"type": "ls"}}},
	}
	for _, form := range lang.Forms {
		need, refused, _ := needs(form, full[form], t.TempDir())
		if (need == "") == (refused == "") || strings.Contains(refused, "not one of language 1's") {
			t.Errorf("%s: no row: need %q, refused %q", form, need, refused)
		}
		rs := scene.Renderers(form)
		if rs[0].Name() == "proxy/1" {
			if refused == "" {
				t.Errorf("%s: no renderer above proxy, and no refusal", form)
			}
			continue
		}
		if refused != "" {
			t.Errorf("%s: a renderer above proxy, and a full block refuses: %s", form, refused)
		}
		b, err := composeRefine(&refineView{Forms: []string{form}})
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(b), "### 4.1 "+form+"\n") || !strings.Contains(string(b), "| Field |") {
			t.Errorf("%s: the prompt has no section", form)
		}
	}
	if _, refused, _ := needs("hologram", nil, "."); refused != "the form is not one of language 1's" {
		t.Errorf("an unknown form: %q", refused)
	}
}

// recorder is a renderer of a test form, above proxy, that records the environment its probe sees.
type recorder struct{ env *scene.Env }

func (recorder) Name() string                                                { return "zz-t10/1" }
func (recorder) Check(scene.Scene) []string                                  { return nil }
func (recorder) Key(context.Context, scene.Scene, scene.Env) (string, error) { return "", nil }
func (recorder) Render(context.Context, scene.Scene, scene.Env) (scene.Output, error) {
	return scene.Output{}, errors.New("not rendered")
}
func (r recorder) Probe(_ context.Context, env scene.Env) error { *r.env = env; return nil }

// T10: the probes see what a cut's probes see; the vector renderer's probe runs; a failed probe warns and keeps the
// scene; without ffmpeg nothing is probed and one warning says so.
func TestReach(t *testing.T) {
	needTools(t)
	var seen scene.Env
	scene.Register("zz-t10", scene.Rendered, recorder{&seen})
	t.Cleanup(func() { scene.Unregister("zz-t10", scene.Rendered) })
	root := refineFixture(t)
	media := t.TempDir()
	p := &piece.Piece{File: filepath.Join(root, "pieces", "r1.yaml"), Name: "r1", Media: "m", Scenes: []piece.Scene{
		{ID: "a", Form: "zz-t10"}, {ID: "b", Form: "vector", Visual: map[string]any{"describe": "D"}}}}
	ws, err := workspace.Find(p.File, root)
	if err != nil {
		t.Fatal(err)
	}
	ser, _ := ws.Series(p.Name, "", workspace.Place{})
	env, done, err := probeEnv(context.Background(), ws, config.Config{MediaRoot: media}, p, ser)
	if err != nil {
		t.Fatal(err)
	}
	got := reaches(context.Background(), p, env, callProber) // the vector probe panicked on an empty environment
	if seen.Fonts == nil || seen.FFmpeg == nil || seen.Theme == nil || seen.Theme.Name != "calm" || seen.Media != filepath.Join(media, "m") {
		t.Errorf("the probe saw %+v", seen)
	}
	if got[0].Can != scene.Rendered || got[1].Can == scene.Rendered && got[1].Why != "" || got[1].Can == scene.Proxy && got[1].Why == "" {
		t.Errorf("reaches %+v", got)
	}
	work := env.Work
	done()
	if _, err := os.Stat(work); !os.IsNotExist(err) {
		t.Errorf("done left %s", work)
	}

	fail := func(_ context.Context, r scene.Renderer, _ scene.Env) error {
		if strings.HasPrefix(r.Name(), "vector/") {
			return errors.New("dot is not on PATH")
		}
		return nil
	}
	var log bytes.Buffer
	res, err := refine(t, root, RefineOptions{Scenes: []string{"row"}, Probe: fail, Log: &log})
	if err != nil {
		t.Fatal(err)
	}
	want := `tudeo: warning: scene "row" stays at proxy on this host: dot is not on PATH; tudeo doctor names the tool`
	if !strings.Contains(log.String(), want) || !strings.Contains(string(res.Brief), "`row`") {
		t.Errorf("log:\n%s", log.String())
	}

	t.Setenv("PATH", t.TempDir())
	probes := 0
	log.Reset()
	res, err = refine(t, root, RefineOptions{Log: &log, Probe: func(context.Context, scene.Renderer, scene.Env) error {
		probes++
		return nil
	}})
	if err != nil {
		t.Fatal(err)
	}
	if probes != 0 || strings.Count(log.String(), "warning") != 1 || !strings.Contains(log.String(), "tudeo doctor") {
		t.Errorf("%d probes; log:\n%s", probes, log.String())
	}
	for _, r := range res.Scenes {
		if r.Can != scene.Proxy || r.Why != noFFmpeg {
			t.Errorf("without ffmpeg: %+v", r)
		}
	}
}

// M2 to M9: the brief's content, and the piece stays as it is.
func TestRefineBrief(t *testing.T) {
	root := refineFixture(t)
	var log bytes.Buffer
	res, err := refine(t, root, RefineOptions{Scenes: []string{"run", "card", "row"},
		Directs: []Direct{{"row", "Draw the arrow in the accent."}}, Log: &log})
	if err != nil {
		t.Fatal(err)
	}
	b := string(res.Brief)
	for _, want := range []string{
		"# Refinement brief: r1, \"Gates\"", "with prompt `refine/1`", "`prompt: refine/1`", // M9
		"- **row.**\n\n  > Draw the arrow in the accent.", // M2
		"`listing`, `web`, `photo`, `clip`",
		"Say gate, never ladder.", "| `accent` | `#3d7fff` |", "`motifs/demo.brand.yaml`", // M6
		"### 4.1 text", "### 4.2 terminal-interactive", "### 4.3 vector",
		"| `session.setup` |", "| `source` |", "| `points` |",
		"ask for it in `open`",         // M3
		"**Stage the start.**",         // M4
		"Add a cue only where a field", // M5
		"cuts/refine/r1/<scene>.png",   // M7
		"the fidelity it delivered", "margin of 6%",
		"Invented. The task's dates.", "Refinement (refine/1).",
	} {
		if !strings.Contains(b, want) {
			t.Errorf("the brief lacks %q", want)
		}
	}
	for _, not := range []string{"### 4.4", "screen-capture\n", "<no value>", "audit"} {
		if strings.Contains(b, not) {
			t.Errorf("the brief holds %q", not)
		}
	}
	got, err := os.ReadFile(filepath.Join(root, "cuts/refine/r1/brief.md"))
	if err != nil || string(got) != b {
		t.Errorf("brief.md differs: %v", err)
	}
	if p, _ := os.ReadFile(filepath.Join(root, "pieces/r1.yaml")); string(p) != refinePiece {
		t.Error("the command changed the piece")
	}
	if !strings.Contains(log.String(), "3 of 7 form sections") {
		t.Errorf("log:\n%s", log.String())
	}
	// A second round replaces the brief; a direction lasts one round (M2).
	again, err := refine(t, root, RefineOptions{Scenes: []string{"card"}})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(again.Brief), "Draw the arrow") {
		t.Error("a direction survived its round")
	}
}

// Every field path that a form section names stands in its schema.
func TestRefineEveryForm(t *testing.T) {
	root := refineFixture(t)
	res, err := refine(t, root, RefineOptions{Scenes: []string{"card", "row", "listing", "run", "web", "photo", "clip"}})
	if err != nil {
		t.Fatal(err)
	}
	for i, f := range formOrder {
		if want := "### 4." + string(rune('1'+i)) + " " + f + "\n"; !strings.Contains(string(res.Brief), want) {
			t.Errorf("no section %q", want)
		}
	}
}

func TestRefineRefuses(t *testing.T) {
	root := refineFixture(t)
	if _, err := refine(t, root, RefineOptions{Scenes: []string{"nothing"}}); !errors.Is(err, ErrScene) {
		t.Errorf("an unknown scene gave %v", err)
	}
	if _, err := refine(t, root, RefineOptions{Scenes: []string{"card"}, Directs: []Direct{{"row", "x"}}}); !errors.Is(err, ErrScene) {
		t.Errorf("a direction for an unchosen scene gave %v", err)
	}
	if _, err := refine(t, root, RefineOptions{Directs: []Direct{{"row", "x"}}}); err == nil {
		t.Error("a direction without scenes passes")
	}
}

// M9: refine-1.md has its own line in versions.txt, and the scene field `prompt` is known.
func TestRefineVersionAndField(t *testing.T) {
	body, err := readPrompt("refine-1.md")
	if err != nil {
		t.Fatal(err)
	}
	common, _ := readPrompt("common.md")
	list, _ := readPrompt("versions.txt")
	if !strings.Contains(string(list), Refine+" "+PromptDigest(body, common)+"\n") {
		t.Error("the refinement prompt changed: raise Refine and its file's name, then run go test ./internal/brief -run TestPromptVersion -update")
	}
	if err := checkVersions(readPrompt); err != nil {
		t.Fatal(err)
	}
	root := refineFixture(t)
	put(t, root, "pieces/r1.yaml", "piece: r1\nscenes:\n  - { id: a, form: text, fidelity: rendered, prompt: refine/1, visual: { heading: H }, narration: hi }\n")
	rep, err := lang.Check(context.Background(), root, lang.Options{Files: []string{filepath.Join(root, "pieces/r1.yaml")}, Offline: true, Mirrors: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range rep.Findings {
		if strings.Contains(f.Msg, "prompt") {
			t.Errorf("tudeo check: %s", f)
		}
	}
}
