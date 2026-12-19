package lang

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/nbyoung/tudeo/internal/piece"
	_ "github.com/nbyoung/tudeo/internal/proxy" // the cut's renderers, whose Check names the unknown fields of a visual
	"github.com/nbyoung/tudeo/internal/scene"
)

func TestSchemasCompileAndPublish(t *testing.T) {
	for _, n := range Names() {
		if _, err := schemaFor(n); err != nil {
			t.Errorf("%s: %v", n, err)
			continue
		}
		b, err := SchemaJSON(n)
		if err != nil {
			t.Errorf("%s: %v", n, err)
			continue
		}
		var doc map[string]any
		if err := json.Unmarshal(b, &doc); err != nil {
			t.Errorf("%s: published schema is not JSON: %v", n, err)
			continue
		}
		id, _ := doc["$id"].(string)
		if !strings.Contains(id, "/schemas/1/") || !strings.HasSuffix(id, "/"+n+".schema.json") {
			t.Errorf("%s: $id %q does not name language 1 and the schema", n, id)
		}
	}
	if _, err := SchemaJSON("nothing"); err == nil {
		t.Error("an unknown schema name did not fail")
	}
}

// Every annotation `x-tudeo-refers` names a reference that Go enforces.
func TestReferencesAnnotatedAreEnforced(t *testing.T) {
	got, err := refersValues()
	if err != nil || len(got) == 0 {
		t.Fatalf("annotations: %v, %v", got, err)
	}
	have := map[string]bool{}
	for _, r := range Refers {
		have[r] = true
	}
	for _, g := range got {
		if !have[g] {
			t.Errorf("schemas annotate x-tudeo-refers %q, which no Go check enforces", g)
		}
	}
}

// verdicts renders findings as a sorted `severity line:col` list, the notes excluded.
func verdicts(fs []Finding) []string {
	var out []string
	for _, f := range fs {
		if f.Sev == Note {
			continue
		}
		out = append(out, fmt.Sprintf("%s %d:%d", f.Sev, f.Line, f.Col))
	}
	sort.Strings(out)
	return out
}

// decoderVerdicts is what the cut's own reader says of a piece file: its error, its warnings and the unknown fields
// of each visual, as `severity line:col`.
func decoderVerdicts(t *testing.T, path string) []string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	p, warns, err := piece.Parse(data, path)
	var out []string
	if err != nil {
		var line, col int
		rest := strings.TrimPrefix(err.Error(), path+":")
		fmt.Sscanf(rest, "%d:%d:", &line, &col)
		out = append(out, fmt.Sprintf("error %d:%d", line, col))
	}
	for _, w := range warns {
		out = append(out, fmt.Sprintf("warning %d:%d", w.Line, w.Col))
	}
	if p != nil {
		for _, sc := range p.Scenes {
			for _, f := range scene.Unknown(scene.Scene{ID: sc.ID, Form: sc.Form, Visual: sc.Visual}) {
				pos := sc.VisualPos(f)
				out = append(out, fmt.Sprintf("warning %d:%d", pos.Line, pos.Col))
			}
		}
	}
	sort.Strings(out)
	return out
}

// M1: the schemas and the Go decoder accept the same files. Each fixture draws the same verdict, at the same
// positions, from the schemas (with the Go checks of check.go) and from the cut's own decoder.
func TestSchemasAndDecoderAgree(t *testing.T) {
	files, _ := filepath.Glob("testdata/agree/*.yaml")
	if len(files) < 6 {
		t.Fatalf("only %d fixtures", len(files))
	}
	for _, path := range files {
		t.Run(filepath.Base(path), func(t *testing.T) {
			data, _ := os.ReadFile(path)
			got := verdicts(finish(checkPiece(&file{path: path, rel: "pieces/" + filepath.Base(path), kind: Piece}, data), nil, ""))
			want := decoderVerdicts(t, path)
			if strings.Join(got, "\n") != strings.Join(want, "\n") {
				t.Errorf("schemas say\n  %s\nthe decoder says\n  %s", strings.Join(got, "\n  "), strings.Join(want, "\n  "))
			}
			clean := len(want) == 0
			if clean != strings.HasPrefix(filepath.Base(path), "ok-") {
				t.Errorf("fixture %s: clean is %v, its name says otherwise", path, clean)
			}
		})
	}
}

func TestStubDrawsANote(t *testing.T) {
	fl := &file{path: "pieces/stub.yaml", rel: "pieces/stub.yaml", kind: Piece}
	fs := checkPiece(fl, []byte("piece: stub\ngoals:\n  aim: A stub that an agent completes.\n"))
	if len(fs) != 1 || fs[0].Sev != Note {
		t.Fatalf("a stub's findings = %v, want one note", fs)
	}
}

func TestKindOf(t *testing.T) {
	cases := map[string]Kind{
		"programme.yaml":          Programme,
		"motifs/a.brand.yaml":     Brand,
		"motifs/a.theme.yaml":     Theme,
		"series/a.yaml":           Series,
		"pieces/a.yaml":           Piece,
		"pieces/sub/a.yaml":       Piece,
		"pieces/a.audit.yaml":     Audit,
		"pieces/sub/a.takes.yaml": Takes,
	}
	for rel, want := range cases {
		if got, ok := KindOf(rel); !ok || got != want {
			t.Errorf("KindOf(%s) = %q, %v; want %q", rel, got, ok, want)
		}
	}
	for _, rel := range []string{"motifs/a.yaml", "notes.yaml", "pieces/a.txt", "series/sub/a.yaml"} {
		if k, ok := KindOf(rel); ok {
			t.Errorf("KindOf(%s) = %q; want none", rel, k)
		}
	}
}

func TestInitChecksClean(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "my-show")
	prog, entries, err := Init(InitOptions{Dir: dir, Title: "My show", Sources: []Source{{"app", "https://example.org/app"}}})
	if err != nil || prog != "my-show" || len(entries) != 6 {
		t.Fatalf("Init = %q, %v, %v", prog, entries, err)
	}
	rep := Check(dir, ".", nil)
	if len(rep.Findings) != 0 || rep.Files != 4 || rep.Programme != "my-show" {
		t.Errorf("a new workspace checks %+v, want clean over 4 files", rep)
	}
	if _, _, err := Init(InitOptions{Dir: dir}); err == nil || !strings.Contains(err.Error(), "exists") {
		t.Errorf("a second init = %v, want a refusal", err)
	}
	if _, _, err := Init(InitOptions{Dir: filepath.Join(dir, "series")}); err == nil || !strings.Contains(err.Error(), "nested") {
		t.Errorf("init inside a workspace = %v, want a refusal", err)
	}
}

func TestWorkspaceFindings(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "ws")
	if _, _, err := Init(InitOptions{Dir: dir, Programme: "show", Series: "main"}); err != nil {
		t.Fatal(err)
	}
	write := func(rel, body string) {
		if err := os.WriteFile(filepath.Join(dir, rel), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("motifs/main.theme.yaml", "theme: main\nbrand: show\nemphasis: teal\n")
	write("series/main.yaml", "series: main\ntheme: main\npieces: [a, missing]\n")
	write("pieces/a.yaml", "piece: a\nscenes:\n  - id: x\n    form: text\n    narration: Hi.\n    cites: [nobody:README.md]\n")
	rep := Check(dir, ".", nil)
	text := ""
	for _, f := range rep.Findings {
		text += f.String() + "\n"
	}
	for _, want := range []string{
		`motifs/main.theme.yaml:3:11: warning: emphasis: brand show has no colour "teal"`,
		`series/main.yaml:3:13: warning: pieces: no file in pieces/ holds piece missing`,
		`pieces/a.yaml:6:13: warning: scene x: cites nobody:README.md, but the piece's sources do not list nobody`,
	} {
		if !strings.Contains(text, want) {
			t.Errorf("findings lack %q:\n%s", want, text)
		}
	}
	// An unknown language is an error that stops the check.
	write("programme.yaml", "programme: show\nlanguage: 2\n")
	rep = Check(dir, ".", nil)
	if len(rep.Findings) != 1 || rep.Findings[0].Sev != Error || !strings.Contains(rep.Findings[0].Msg, "language 2") {
		t.Errorf("language 2 findings = %v", rep.Findings)
	}
}
