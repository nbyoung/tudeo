package brief

import (
	"bytes"
	"context"
	"errors"
	"fmt"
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
	motif "github.com/nbyoung/tudeo/internal/theme"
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
	put(t, root, "motifs/calm.theme.yaml", "theme: calm\ntitle: Calm\nbrand: demo\n")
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
		b, err := composeRefine(&refineView{Forms: []string{form}}, nil)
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

const t1Piece = `piece: t1
title: Gates
prompt: extract/2
open:
  - "Invented. The task's dates."
  - "Unclear. A second   item,
    over two lines."
scenes:
  - { id: title, form: text, visual: { heading: Gates, subheading: One task }, narration: A title. }
  - { id: listing, form: terminal-static, visual: { lines: ["$ tablo list", "1 task"] }, narration: A listing. }
  - { id: record, form: terminal-interactive, fidelity: sketch, visual: { steps: [{ type: tablo status }] }, narration: A run. }
  - { id: gate-row, form: vector, visual: { describe: A row of two gates. }, narration: A row. }
  - { id: front-ends, form: screen-capture, fidelity: rendered, visual: { describe: The page., serve: "srv {port}", url: / }, narration: A view. }
  - { id: bench, form: photograph, visual: { describe: A board. }, narration: A bench. }
`

// t1Fixture is a workspace with a series, a theme, a brand, a style file and a piece of the five covered forms and a
// photograph, with the series' builder beside the piece.
func t1Fixture(t *testing.T) string {
	t.Helper()
	root := refineFixture(t)
	put(t, root, "series/s.yaml", "series: s\ntitle: S\ntheme: calm\npieces: [r1, t1]\n")
	put(t, root, "pieces/t1.yaml", t1Piece)
	put(t, root, "pieces/build-demo.sh", "#!/bin/sh\n")
	return root
}

var t1Scenes = []string{"gate-row", "title", "listing", "record", "front-ends"}

func runT(t *testing.T, o RefineOptions) (RefineResult, string, error) {
	t.Helper()
	var log bytes.Buffer
	o.Tool, o.Log = "v0.0.0-test", &log
	o.Now = func() time.Time { return fixedNow }
	if o.Probe == nil {
		o.Probe = allRun
	}
	res, err := RunRefine(context.Background(), ".", "pieces/t1.yaml", o)
	return res, log.String(), err
}

// T1: the golden brief and report over every covered form, one scene with a direction.
func TestRefineGolden(t *testing.T) {
	needTools(t)
	t.Chdir(t1Fixture(t))
	res, log, err := runT(t, RefineOptions{Scenes: t1Scenes,
		Directs: []Direct{{"gate-row", "Draw the arrow in the accent."}}})
	if err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile("cuts/refine/t1/brief.md")
	if err != nil || !bytes.Equal(b, res.Brief) {
		t.Fatalf("brief.md differs from the result: %v", err)
	}
	golden(t, "t1.refine.md", string(b))
	golden(t, "t1.refine.report.txt", log)
	if res.Dir != "cuts/refine/t1" || res.Lines != strings.Count(string(b), "\n") || len(res.Scenes) != 6 {
		t.Errorf("result %+v", res)
	}
	if p, _ := os.ReadFile("pieces/t1.yaml"); string(p) != t1Piece {
		t.Error("the command changed the piece")
	}
}

// T7: a check error stops the run and writes nothing; a warning prints and the brief proceeds; a stub and a file
// outside pieces/ stop it; the title and the open items reach the brief.
func TestRefineInputs(t *testing.T) {
	needTools(t)
	t.Chdir(t1Fixture(t))
	none := func(what string) {
		t.Helper()
		if _, err := os.Stat("cuts"); !os.IsNotExist(err) {
			t.Errorf("%s wrote under cuts", what)
		}
	}
	put(t, ".", "pieces/bad.yaml", "piece: bad\nscenes:\n  - { id: a, form: text, visual: { heading: H }, narration: x }\n  - { id: a, form: text, visual: { heading: H }, narration: y }\n")
	res, err := RunRefine(context.Background(), ".", "pieces/bad.yaml", RefineOptions{Scenes: []string{"a"}, Probe: allRun})
	if err == nil || !strings.Contains(err.Error(), "error") {
		t.Errorf("a repeated id gave %v", err)
	}
	if len(res.Findings) == 0 {
		t.Error("the error reaches no finding")
	}
	none("a check error")
	put(t, ".", "pieces/stub.yaml", "piece: stub\ntitle: A stub\n")
	_, err = RunRefine(context.Background(), ".", "pieces/stub.yaml", RefineOptions{Probe: allRun})
	if err == nil || err.Error() != "pieces/stub.yaml holds no scenes; tudeo brief extract writes them" {
		t.Errorf("a stub gave %v", err)
	}
	for _, f := range []string{"programme.yaml", "series/s.yaml", "pieces/build-demo.sh"} {
		if _, err := RunRefine(context.Background(), ".", f, RefineOptions{}); err == nil || err.Error() != f+" is not a piece of the workspace" {
			t.Errorf("%s gave %v", f, err)
		}
	}
	none("a stub or another file")
	put(t, ".", "pieces/t1.yaml", strings.Replace(t1Piece, "visual: { heading: Gates,", "visual: { kicker: K, heading: Gates,", 1))
	res2, log, err := runT(t, RefineOptions{Scenes: []string{"title"}})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(log, "pieces/t1.yaml:") || !strings.Contains(log, "warning") || !strings.Contains(log, "kicker") || len(res2.Findings) == 0 {
		t.Errorf("the warning does not print:\n%s", log)
	}
	for _, want := range []string{`# Refinement brief: t1, "Gates"`, "- Invented. The task's dates.\n", "- Unclear. A second item, over two lines.\n"} {
		if !strings.Contains(string(res2.Brief), want) {
			t.Errorf("the brief lacks %q", want)
		}
	}
}

// T8: an unknown id and each refused case stop the run and write nothing; an id twice counts once; the chosen order
// is the piece's; a final scene returns to rendered with a warning.
func TestRefineChoice(t *testing.T) {
	needTools(t)
	t.Chdir(reachFixture(t))
	choose := func(ids ...string) (RefineResult, string, error) {
		var log bytes.Buffer
		res, err := RunRefine(context.Background(), ".", "pieces/t2.yaml", RefineOptions{Scenes: ids, Probe: allRun, Log: &log})
		return res, log.String(), err
	}
	_, _, err := choose("list", "nothing")
	if !errors.Is(err, ErrScene) || err.Error() != `pieces/t2.yaml holds no scene "nothing"` {
		t.Errorf("an unknown scene gave %v", err)
	}
	for _, id := range []string{"photo", "clip", "bare", "blank", "idle"} {
		if _, _, err := choose("list", id); !errors.Is(err, ErrCannotRise) || !strings.Contains(err.Error(), `scene "`+id+`" cannot rise: `) {
			t.Errorf("%s gave %v", id, err)
		}
	}
	if _, _, err := choose("photo", "idle"); err == nil || strings.Count(err.Error(), "cannot rise") != 2 {
		t.Errorf("two refused scenes gave %v", err)
	}
	if _, err := os.Stat("cuts"); !os.IsNotExist(err) {
		t.Error("a refused choice wrote under cuts")
	}
	res, log, err := choose("close", "list", "card", "close")
	if err != nil {
		t.Fatal(err)
	}
	b := string(res.Brief)
	i, j, k := strings.Index(b, "| 1 | `list`"), strings.Index(b, "| 2 | `card`"), strings.Index(b, "| 4 | `close`")
	if i < 0 || j < i || k < j || strings.Count(b, "| 4 | `close`") != 1 {
		t.Errorf("rows at %d %d %d", i, j, k)
	}
	if !strings.Contains(b, "| final | returns to rendered |") || !strings.Contains(b, "| rendered | stays rendered |") {
		t.Error("the targets are wrong")
	}
	if !strings.Contains(log, `tudeo: warning: scene "close" is final; the revision returns it to rendered for review`) ||
		!strings.Contains(log, "raising 3 of 17 scenes to rendered: list, card, close") {
		t.Errorf("log:\n%s", log)
	}
}

// T9: one direction and several, quoted line by line in their order; template syntax stays as written.
func TestRefineDirections(t *testing.T) {
	needTools(t)
	t.Chdir(t1Fixture(t))
	res, _, err := runT(t, RefineOptions{Scenes: []string{"gate-row", "title"}, Directs: []Direct{
		{"gate-row", "  First line.\nSecond {{.Piece}} line.  "}, {"title", "Shorter."}, {"gate-row", "Third."}}})
	if err != nil {
		t.Fatal(err)
	}
	b := string(res.Brief)
	for _, want := range []string{"- **gate-row.**\n\n> First line.\n> Second {{.Piece}} line.\n\n> Third.\n", "- **title.**\n\n> Shorter.\n"} {
		if !strings.Contains(b, want) {
			t.Errorf("the brief lacks %q:\n%s", want, b)
		}
	}
	for _, o := range []RefineOptions{
		{Scenes: []string{"title"}, Directs: []Direct{{"gate-row", "x"}}},
		{Scenes: []string{"title"}, Directs: []Direct{{"title", "  "}}},
		{Directs: []Direct{{"title", "x"}}},
	} {
		if _, _, err := runT(t, o); err == nil {
			t.Errorf("%+v passes", o)
		}
	}
	// A direction lasts one round (M2).
	res, _, err = runT(t, RefineOptions{Scenes: []string{"gate-row"}})
	if err != nil || strings.Contains(string(res.Brief), "First line") || strings.Contains(string(res.Brief), "directions bind") {
		t.Errorf("a direction survived its round: %v", err)
	}
}

// T11: the series' style over the programme's; a missing file warns; a longer fence; the brand table's ratios and
// marks; no brand file warns; the slots' meanings are the theme schema's descriptions.
func TestRefineHouseStyle(t *testing.T) {
	needTools(t)
	root := t1Fixture(t)
	t.Chdir(root)
	brief := func() (string, string) {
		t.Helper()
		res, log, err := runT(t, RefineOptions{Scenes: []string{"gate-row"}})
		if err != nil {
			t.Fatal(err)
		}
		return string(res.Brief), log
	}
	b, _ := brief()
	if !strings.Contains(b, "the programme's house style") || !strings.Contains(b, "Say gate, never ladder.") {
		t.Error("the programme's style is absent")
	}
	th, _ := motif.Load(".", "calm", motif.Ref{})
	for name, hex := range map[string]string{"bg": "#101820", "fg": "#f2f2f2", "accent": "#3d7fff"} {
		c, _ := motif.ParseColour(hex)
		cellOf := func(g motif.Colour) string {
			r := motif.Ratio(c, g)
			s := fmt.Sprintf("%.1f:1", r)
			if r >= th.Floor-1e-9 {
				s += " ✓"
			}
			return s
		}
		row := fmt.Sprintf("| `%s` | `%s` | %s | %s | %s |", name, hex, cellOf(th.Background), cellOf(th.Panel), cellOf(th.Text))
		if !strings.Contains(b, row) {
			t.Errorf("the brief lacks %s", row)
		}
	}
	if !strings.Contains(b, "✓") || !strings.Contains(b, "contrast floor of 4.5:1") || !strings.Contains(b, "margin of 6%") {
		t.Error("no mark, floor or margin")
	}
	described := map[string]string{}
	for _, f := range lang.Describe("theme") {
		described[f.Path] = f.Description
	}
	for _, n := range slotNames {
		c, _ := th.Slot(n)
		row := fmt.Sprintf("| `%s` | %s | `%s` |", n, cell(described[n]), c.Hex())
		if described[n] == "" || !strings.Contains(b, row) {
			t.Errorf("the brief lacks %s", row)
		}
	}

	put(t, ".", "SERIES.md", "~~~\nThe series' own style.\n~~~~\n")
	put(t, ".", "series/s.yaml", "series: s\ntitle: S\ntheme: calm\nstyle: SERIES.md\npieces: [r1, t1]\n")
	b, _ = brief()
	if !strings.Contains(b, "the series' house style") || strings.Contains(b, "never ladder") || !strings.Contains(b, "~~~~~markdown\n~~~\n") {
		t.Errorf("the series' style:\n%s", b)
	}
	os.Remove("SERIES.md")
	b, log := brief()
	if strings.Contains(b, "### House style") || !strings.Contains(log, "SERIES.md does not exist") {
		t.Errorf("a missing style file:\n%s", log)
	}
	os.Remove("motifs/demo.brand.yaml")
	b, log = brief()
	if !strings.Contains(b, "State no colour of your own") || !strings.Contains(log, "no brand file motifs/demo.brand.yaml") ||
		!strings.Contains(log, "brand demo (0 colours)") {
		t.Errorf("no brand file:\n%s", log)
	}
	put(t, ".", "series/s.yaml", "series: s\ntitle: S\npieces: [r1, t1]\n")
	b, log = brief()
	if !strings.Contains(b, "The theme `default`") || !strings.Contains(log, "the theme names no brand") || !strings.Contains(log, "theme default, no brand") {
		t.Errorf("no theme:\n%s", log)
	}
}

// T12: the default directory and --out; the commands name the brief's directory in both; a new brief removes the last
// round's log and still; a directory of other files is kept; an interrupt leaves the previous brief whole.
func TestRefineDirectory(t *testing.T) {
	needTools(t)
	t.Chdir(t1Fixture(t))
	commands := func(b []byte, dir string) {
		t.Helper()
		for _, want := range []string{"| tee " + dir + "/cut.log", "s / 2", dir + "/cut.log |\n", `"` + dir + `/$id.png"`,
			"-i cuts/t1.mp4"} {
			if !strings.Contains(string(b), want) {
				t.Errorf("the brief in %s lacks %q", dir, want)
			}
		}
	}
	for _, out := range []string{"", "elsewhere/round"} {
		dir := out
		if dir == "" {
			dir = "cuts/refine/t1"
		}
		o := RefineOptions{Scenes: []string{"title"}, Out: out}
		res, _, err := runT(t, o)
		if err != nil {
			t.Fatal(err)
		}
		commands(res.Brief, dir)
		put(t, ".", dir+"/cut.log", "log")
		put(t, ".", dir+"/title.png", "png")
		if _, _, err := runT(t, o); err != nil {
			t.Fatal(err)
		}
		if got := tree(t, dir); len(got) != 1 || got[0] != "brief.md" {
			t.Errorf("%s holds %v", dir, got)
		}
	}
	// A directory outside the root is named in full, and quoted where the shell needs it.
	far := filepath.Join(t.TempDir(), "a b")
	res, _, err := runT(t, RefineOptions{Scenes: []string{"title"}, Out: far})
	if err != nil || !strings.Contains(string(res.Brief), "| tee '"+far+"/cut.log'") {
		t.Errorf("an outside directory: %v", err)
	}
	put(t, ".", "mine/keep.txt", "keep")
	if _, _, err := runT(t, RefineOptions{Scenes: []string{"title"}, Out: "mine"}); err == nil ||
		err.Error() != "mine holds no refinement brief; name a new or empty directory" && !strings.HasSuffix(err.Error(), "mine holds no refinement brief; name a new or empty directory") {
		t.Errorf("--out at other files gave %v", err)
	}
	if got := tree(t, "mine"); len(got) != 1 || got[0] != "keep.txt" {
		t.Errorf("mine holds %v", got)
	}

	before, _ := os.ReadFile("cuts/refine/t1/brief.md")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	_, err = RunRefine(ctx, ".", "pieces/t1.yaml", RefineOptions{Scenes: []string{"gate-row"}, Probe: func(context.Context, scene.Renderer, scene.Env) error {
		cancel()
		return nil
	}})
	if !errors.Is(err, context.Canceled) {
		t.Errorf("an interrupt gave %v", err)
	}
	after, _ := os.ReadFile("cuts/refine/t1/brief.md")
	entries, _ := os.ReadDir("cuts/refine")
	if !bytes.Equal(before, after) || len(entries) != 1 {
		t.Errorf("the interrupt left %d entries", len(entries))
	}
}
