package brief

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/nbyoung/tudeo/internal/lang"
	"github.com/nbyoung/tudeo/internal/scene"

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
	if o.Usable == nil {
		o.Usable = func(scene.Renderer) bool { return true } // no test depends on the host's tools
	}
	return RunRefine(context.Background(), root, filepath.Join(root, "pieces", "r1.yaml"), o)
}

// M1: without scene ids, each scene's reach and need, and no brief.
func TestRefineList(t *testing.T) {
	root := refineFixture(t)
	res, err := refine(t, root, RefineOptions{})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"holds 7 scenes", "card", "can reach rendered: the card draws its own fields",
		"can reach rendered: needs a diagram source", "can reach rendered: the terminal draws its lines",
		"can reach rendered: needs a session; runs commands", "can reach rendered: needs a serve command and a url",
		"stays at proxy:", "usage: tudeo brief refine"} {
		if !strings.Contains(res.Listing, want) {
			t.Errorf("the listing lacks %q:\n%s", want, res.Listing)
		}
	}
	if res.Brief != nil {
		t.Error("a listing wrote a brief")
	}
	if _, err := os.Stat(filepath.Join(root, "cuts")); !os.IsNotExist(err) {
		t.Error("a listing wrote under cuts")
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
