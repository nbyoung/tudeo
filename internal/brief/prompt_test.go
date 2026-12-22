package brief

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nbyoung/tudeo/internal/lang"
	"github.com/nbyoung/tudeo/internal/proxy"
	"github.com/nbyoung/tudeo/internal/scene"
)

func readPrompt(name string) ([]byte, error) { return promptFS.ReadFile("prompt/" + name) }

// T3: the digest of extract-2.md and common.md equals versions.txt's line; the constant, the file's name and the line
// agree; a changed byte in a copy fails with the message of D10. With -update, the test rewrites the line.
func TestPromptVersion(t *testing.T) {
	if *update {
		body, _ := readPrompt(promptFile(Extract))
		common, _ := readPrompt("common.md")
		refine, _ := readPrompt("refine-1.md")
		line := Extract + " " + PromptDigest(body, common) + "\n" + Refine + " " + PromptDigest(refine, common) + "\n"
		if err := os.WriteFile(filepath.Join(pkgDir, "prompt", "versions.txt"), []byte(line), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	if err := checkVersions(readPrompt); err != nil {
		t.Fatal(err)
	}
	if Extract != "extract/2" || promptFile(Extract) != "extract-2.md" {
		t.Errorf("constant %s, file %s", Extract, promptFile(Extract))
	}
	for _, edit := range []string{"extract-2.md", "common.md"} {
		changed := func(name string) ([]byte, error) {
			b, err := readPrompt(name)
			if name == edit {
				b = append(b, ' ')
			}
			return b, err
		}
		err := checkVersions(changed)
		if err == nil || err.Error() != changedMessage {
			t.Errorf("a changed byte in %s gave %v", edit, err)
		}
	}
	// The constant, the file's name and the line disagree.
	missing := func(name string) ([]byte, error) {
		if name == "versions.txt" {
			return []byte("extract/3 abc\n"), nil
		}
		return readPrompt(name)
	}
	if err := checkVersions(missing); err == nil {
		t.Error("a line for a version without a file passes")
	}
	none := func(name string) ([]byte, error) {
		if name == "versions.txt" {
			return []byte(""), nil
		}
		return readPrompt(name)
	}
	if err := checkVersions(none); err == nil {
		t.Error("a versions.txt without the current version passes")
	}
}

// named composes the prompt and returns the fields that it names, in order, with the text.
func composed(t *testing.T) ([]named, string) {
	t.Helper()
	var rec []named
	b, err := compose(&view{Piece: "p", StubFile: "pieces/p.yaml", Prompt: Extract}, &rec)
	if err != nil {
		t.Fatal(err)
	}
	return rec, string(b)
}

// T4: every path the prompt names exists in Describe of its schema; every form of lang.Forms has a row; the table's
// types and descriptions are the schemas'.
func TestPromptNamesDescribedFields(t *testing.T) {
	rec, text := composed(t)
	if len(rec) == 0 {
		t.Fatal("the prompt names no field")
	}
	forms := map[string]bool{}
	for _, n := range rec {
		fs, err := Fields(n.Schema, []string{n.Path})
		if err != nil {
			t.Errorf("%s %s: %v", n.Schema, n.Path, err)
			continue
		}
		forms[n.Schema] = true
		row := fmt.Sprintf("| `%s` | %s |", fs[0].Path, fs[0].Type)
		if !strings.Contains(text, row) {
			t.Errorf("the brief lacks the row %s", row)
		}
		if d := fs[0].Description; d != "" && !strings.Contains(text, cell(d)) {
			t.Errorf("the brief lacks the description of %s: %q", n.Path, d)
		}
	}
	for _, f := range lang.Forms {
		if !forms["visual/"+f] {
			t.Errorf("the prompt has no row for the form %s", f)
		}
	}
	if _, err := Fields("piece", []string{"nowhere"}); err == nil {
		t.Error("a path that no schema describes passes")
	}
	if _, err := Fields("no-such", []string{"x"}); err == nil {
		t.Error("a schema that does not exist passes")
	}
}

// T5: for each form, the proxy renderer's Check on a block of the fields the prompt names reports none of them.
func TestPromptFieldsShowOnTheCard(t *testing.T) {
	rec, _ := composed(t)
	blocks := map[string]map[string]any{}
	for _, n := range rec {
		form, ok := strings.CutPrefix(n.Schema, "visual/")
		if !ok {
			continue
		}
		if blocks[form] == nil {
			blocks[form] = map[string]any{}
		}
		fs, _ := Fields(n.Schema, []string{n.Path})
		switch {
		case strings.HasPrefix(n.Path, "steps[]."):
			steps, _ := blocks[form]["steps"].([]any)
			if len(steps) == 0 {
				steps = []any{map[string]any{}}
			}
			steps[0].(map[string]any)[strings.TrimPrefix(n.Path, "steps[].")] = "x"
			blocks[form]["steps"] = steps
		case fs[0].Type == "texts" || fs[0].Type == "list":
			blocks[form][n.Path] = []any{"x"}
		default:
			blocks[form][n.Path] = "x"
		}
	}
	for _, form := range lang.Forms {
		block := blocks[form]
		if len(block) == 0 {
			t.Errorf("no field of %s", form)
			continue
		}
		if got := (proxy.Renderer{}).Check(scene.Scene{Form: form, Visual: block}); len(got) > 0 {
			t.Errorf("the proxy card for %s reads none of %v", form, got)
		}
		block["zz-unknown"] = "x" // the check can fail
		if got := (proxy.Renderer{}).Check(scene.Scene{Form: form, Visual: block}); len(got) != 1 {
			t.Errorf("the check of %s did not report an unknown field: %v", form, got)
		}
	}
}

// T18: each trap of the YAML rules, decoded and checked, gives a finding, and its quoted form gives none.
func TestYAMLRules(t *testing.T) {
	scene := func(id, form, visual string) string {
		return "piece: p\nscenes:\n  - id: " + id + "\n    form: " + form + "\n    visual: " + visual + "\n    narration: hi\n"
	}
	cases := []struct{ name, bad, good string }{
		{"flow comma", scene("a", "text", "{ heading: Tableaux, part 2 }"), scene("a", "text", `{ heading: "Tableaux, part 2" }`)},
		{"colon in an item", scene("a", "text", "\n      heading: H\n      points:\n        - Date: the commit's date"),
			scene("a", "text", "\n      heading: H\n      points:\n        - \"Date: the commit's date\"")},
		{"colon in a terminal line", scene("a", "terminal-static", "\n      lines:\n        - gate: mockup"),
			scene("a", "terminal-static", "\n      lines:\n        - \"gate: mockup\"")},
		{"commit of digits", "piece: p\nsources:\n  - id: s\n    commit: 1234567\nscenes:\n  - id: a\n    form: text\n    visual: { heading: H }\n    narration: hi\n", "piece: p\nsources:\n  - id: s\n    commit: \"1234567\"\nscenes:\n  - id: a\n    form: text\n    visual: { heading: H }\n    narration: hi\n"},
		{"commit as a float", "piece: p\nsources:\n  - id: s\n    commit: 350e168\nscenes:\n  - id: a\n    form: text\n    visual: { heading: H }\n    narration: hi\n", "piece: p\nsources:\n  - id: s\n    commit: \"350e168\"\nscenes:\n  - id: a\n    form: text\n    visual: { heading: H }\n    narration: hi\n"},
		{"numeric scene id", scene("1", "text", "{ heading: H }"), scene(`"1"`, "text", "{ heading: H }")},
		{"Boolean scene id", scene("true", "text", "{ heading: H }"), scene(`"true"`, "text", "{ heading: H }")},
	}
	for _, c := range cases {
		_, bad := lang.ReadPiece("p.yaml", []byte(c.bad))
		if n := countIssues(bad); n == 0 {
			t.Errorf("%s: the trap gives no finding", c.name)
		}
		_, good := lang.ReadPiece("p.yaml", []byte(c.good))
		if n := countIssues(good); n != 0 {
			t.Errorf("%s: the quoted form gives %v", c.name, good)
		}
	}
	// The prompt states each rule with its example.
	_, text := composed(t)
	for _, want := range []string{"literal block scalar", "`{ heading: Tableaux, part 2 }`", "`- Date: the commit's date`", "`gate: mockup`",
		"`1234567`", "`350e168`", "`id: \"1\"`"} {
		if !strings.Contains(text, want) {
			t.Errorf("the prompt lacks %q", want)
		}
	}
}

func countIssues(fs []lang.Finding) int {
	n := 0
	for _, f := range fs {
		if f.Sev == lang.Error || f.Sev == lang.Warning {
			n++
		}
	}
	return n
}

var _ = context.Background
