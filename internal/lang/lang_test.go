package lang

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"sort"
	"strings"
	"testing"

	"github.com/nbyoung/tudeo/internal/yamlx"
)

// validate decodes src and returns the schema's findings as lines.
func validate(t *testing.T, schema, src string) string {
	t.Helper()
	d, is := yamlx.Decode("f.yaml", []byte(src))
	if d == nil {
		t.Fatalf("decode: %v", is)
	}
	return lines(Validate("f.yaml", schema, d))
}

// T3: golden lines for an unknown field with and without a suggestion, a missing field, a type, a pattern with
// x-tudeo-expect, an enumeration, a constant, a size, the quoting hint, and an effect inherited from an enclosing
// schema.
func TestMessages(t *testing.T) {
	cases := []struct{ name, schema, src, want string }{
		{"unknown with suggestion", "piece", "piece: a\ntitel: x\n", "f.yaml:2:1: warning: unknown field \"titel\" ignored (did you mean \"title\"?)\n"},
		{"unknown without suggestion", "piece", "piece: a\nzzz: x\n", "f.yaml:2:1: warning: unknown field \"zzz\" ignored\n"},
		{"missing field", "series", "series: a\n", "f.yaml:1:1: warning: missing field \"theme\"; every scene takes the default theme\n"},
		{"missing without effect", "programme", "language: 1\n", "f.yaml:1:1: warning: missing field \"programme\"; it is ignored\n"},
		{"type", "piece", "piece: a\ngoals: [x]\n", "f.yaml:2:8: warning: goals: a list is not a mapping; it is ignored\n"},
		{"pattern with expect", "piece", "piece: a\nestimate: soon\n", "f.yaml:2:11: warning: estimate: \"soon\" is not a duration such as 0.6s; it is ignored\n"},
		{"enumeration", "piece", "piece: a\nscenes:\n  - id: x\n    form: vecter\n", "f.yaml:4:11: warning: scene x: form: \"vecter\" is not one of text, terminal-static, terminal-interactive, vector, screen-capture, photograph, video (did you mean \"vector\"?); the generic proxy card shows the scene\n"},
		{"constant", "programme", "programme: a\nlanguage: 2\n", "f.yaml:2:11: warning: language: \"2\" is not the language 1; it is ignored\n"},
		{"size", "brand", "brand: a\ncolours: {}\n", "f.yaml:2:10: warning: colours: a mapping of at least one colour; every theme slot takes its default\n"},
		{"quoting hint", "piece", "piece: a\nsources:\n  - id: s\n    commit: 1234567\n", "f.yaml:4:13: warning: sources[0].commit: \"1234567\" is not a commit of 7 to 40 hexadecimal digits; tudeo check measures no drift for it; quote it: '1234567'\n"},
		{"inherited effect", "piece", "piece: a\nscenes:\n  - id: x\n    form: text\n    fidelity: glossy\n", "f.yaml:5:15: warning: scene x: fidelity: \"glossy\" is not one of proxy, sketch, rendered, final; proxy applies\n"},
		{"effect from the reference's site", "theme", "theme: t\nbrand: b\ncontrast: 7\n", "f.yaml:3:11: warning: contrast: \"7\" is not one of low, normal, high; normal stands\n"},
		{"step", "visual/terminal-interactive", "steps:\n  - {type: x, wait: 1s}\n", "f.yaml:2:5: warning: steps[0]: a mapping is not a step of exactly one of type, start, keys and wait; it is ignored\n"},
		{"a text field takes a number", "piece", "piece: a\ntitle: 12\nscenes:\n  - id: x\n    form: text\n    narration: true\n", ""},
	}
	for _, c := range cases {
		if got := validate(t, c.schema, c.src); got != c.want {
			t.Errorf("%s:\ngot  %q\nwant %q", c.name, got, c.want)
		}
	}
}

// T2: each violation kind reports at its key, mapping or value, through an alias and a merge key.
func TestPositions(t *testing.T) {
	src := "x-base: &b {narration: [oops], zed: 1}\n" +
		"piece: a\n" +
		"scenes:\n" +
		"  - id: one\n" +
		"    form: text\n" +
		"    <<: *b\n" +
		"  - &second {id: two, form: text, voice: ''}\n" +
		"  - *second\n"
	got := validate(t, "piece", src)
	want := "f.yaml:1:24: warning: scene one: narration: a list is not text; it is ignored\n" +
		"f.yaml:1:32: warning: scene one: unknown field \"zed\" ignored\n" +
		"f.yaml:7:42: warning: scene two: voice: \"\" is not a voice name; it is ignored\n" +
		"f.yaml:7:42: warning: scene two: voice: \"\" is not a voice name; it is ignored\n"
	if got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
	// A missing field reports at the mapping that lacks it, an unknown field at its key, a type at the value.
	got = validate(t, "series", "title: [x]\nbogus: 1\n")
	want = "f.yaml:1:1: warning: missing field \"series\"; it is ignored\n" +
		"f.yaml:1:1: warning: missing field \"theme\"; every scene takes the default theme\n" +
		"f.yaml:1:8: warning: title: a list is not text; it is ignored\n" +
		"f.yaml:2:1: warning: unknown field \"bogus\" ignored\n"
	if got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
}

// T8: one list of forms.
func TestOneListOfForms(t *testing.T) {
	enum, _ := schemaAt(idPrefix + "piece.schema.json#/properties/scenes/items/properties/form").(map[string]any)
	var got []string
	for _, v := range enum["enum"].([]any) {
		got = append(got, v.(string))
	}
	if !reflect.DeepEqual(got, Forms) {
		t.Errorf("the form enumeration %v differs from Forms %v", got, Forms)
	}
	var visuals []string
	for _, n := range Names() {
		if f, ok := strings.CutPrefix(n, "visual/"); ok {
			visuals = append(visuals, f)
		}
	}
	if !reflect.DeepEqual(visuals, Forms) {
		t.Errorf("the visual schemas %v differ from Forms %v", visuals, Forms)
	}
	// Every form has its if-then clause in the piece schema.
	b, _ := SchemaJSON("piece")
	for _, f := range Forms {
		if !strings.Contains(string(b), `"$ref": "visual/`+f+`.schema.json"`) {
			t.Errorf("the piece schema does not reach the visual schema of %s", f)
		}
	}
}

// T9: every x-tudeo-refers target and x-tudeo-file base of the schemas has a resolver, and every resolver an annotation.
func TestResolversMatchAnnotations(t *testing.T) {
	refs, err := annotationValues("x-tudeo-refers")
	if err != nil || len(refs) == 0 {
		t.Fatalf("refers %v %v", refs, err)
	}
	var have []string
	for k := range referResolvers {
		have = append(have, k)
	}
	sort.Strings(have)
	if !reflect.DeepEqual(refs, have) {
		t.Errorf("x-tudeo-refers in the schemas %v, resolvers %v", refs, have)
	}
	files, err := annotationValues("x-tudeo-file")
	if err != nil || len(files) == 0 {
		t.Fatalf("file %v %v", files, err)
	}
	have = nil
	for k := range fileBases {
		have = append(have, k)
	}
	sort.Strings(have)
	if !reflect.DeepEqual(files, have) {
		t.Errorf("x-tudeo-file in the schemas %v, bases %v", files, have)
	}
}

// T11: KindOf over every place, and the warnings for a .yml file and an unclaimed motif.
func TestKindOf(t *testing.T) {
	cases := map[string]Kind{
		"programme.yaml":          Programme,
		"motifs/a.brand.yaml":     Brand,
		"motifs/a.theme.yaml":     Theme,
		"series/a.yaml":           Series,
		"pieces/a.yaml":           Piece,
		"pieces/sub/a.yaml":       Piece,
		"pieces/sub/deep/a.yaml":  Piece,
		"pieces/a.audit.yaml":     Audit,
		"pieces/sub/a.takes.yaml": Takes,
	}
	for rel, want := range cases {
		if got, ok := KindOf(rel); !ok || got != want {
			t.Errorf("KindOf(%s) = %q, %v; want %q", rel, got, ok, want)
		}
	}
	for _, rel := range []string{"motifs/a.yaml", "notes.yaml", "pieces/a.txt", "series/sub/a.yaml", "motifs/sub/a.brand.yaml", "cuts/a.yaml"} {
		if k, ok := KindOf(rel); ok {
			t.Errorf("KindOf(%s) = %q; want none", rel, k)
		}
	}
	rep := checkDir(t, filepath.Join(pkgDir, "testdata", "refs"), Options{})
	got := lines(rep.Findings)
	for _, want := range []string{
		"motifs/old.yml:1:1: warning: a .yml file is ignored; rename it to .yaml\n",
		"motifs/stray.yaml:1:1: warning: not a brand or a theme file (.brand.yaml, .theme.yaml); ignored\n",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("findings lack %q", want)
		}
	}
}

func writeFiles(t *testing.T, dir string, files map[string]string) {
	t.Helper()
	for rel, body := range files {
		p := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

const baseWS = "programme: ws\nlanguage: 1\nbrand: ws\nseries: [s]\n"

func workspaceOf(t *testing.T, extra map[string]string) string {
	dir := t.TempDir()
	files := map[string]string{
		"programme.yaml":       baseWS,
		"motifs/ws.brand.yaml": "brand: ws\ncolours: {ink: '#112233'}\n",
		"motifs/s.theme.yaml":  "theme: s\nbrand: ws\n",
		"series/s.yaml":        "series: s\ntheme: s\npieces: [p]\n",
		"pieces/p.yaml":        "piece: p\nscenes:\n  - {id: a, form: text, narration: Hi.}\n",
	}
	for k, v := range extra {
		files[k] = v
	}
	writeFiles(t, dir, files)
	return dir
}

var posRe = regexp.MustCompile(`(?m)^(\S+?):\d+:\d+: `)

// noPos strips the line and column from each line of findings.
func noPos(s string) string { return posRe.ReplaceAllString(s, "$1: ") }

// T24: each x-tudeo-file base, a missing file, a path that climbs out, a directory, and media paths with and without
// media_root.
func TestFiles(t *testing.T) {
	root := t.TempDir()
	media := t.TempDir()
	writeFiles(t, media, map[string]string{"ws/photos/a.jpg": "x", "ws/photos/dir/keep": "x"})
	writeFiles(t, root, nil)
	dir := workspaceOf(t, map[string]string{
		"STYLE.md":             "style",
		"fonts/f.ttf":          "font",
		"programme.yaml":       baseWS + "style: STYLE.md\n",
		"motifs/ws.brand.yaml": "brand: ws\ncolours: {ink: '#112233'}\ntypefaces:\n  f: {file: fonts/f.ttf, licence: fonts/LICENCE}\nlogo: {lockup: ../up.svg}\n",
		"diagrams/ok.svg":      "<svg/>",
		"pieces/p.yaml": "piece: p\nscenes:\n" +
			"  - {id: a, form: vector, visual: {source: ../diagrams/ok.svg}}\n" +
			"  - {id: b, form: vector, visual: {source: ../diagrams/missing.dot}}\n" +
			"  - {id: c, form: vector, visual: {source: ../../escape.svg}}\n" +
			"  - {id: d, form: vector, visual: {source: /abs/x.svg}}\n" +
			"  - {id: e, form: photograph, visual: {source: photos/a.jpg}}\n" +
			"  - {id: f, form: photograph, visual: {source: photos/none.jpg}}\n" +
			"  - {id: g, form: video, visual: {source: photos/dir}}\n",
	})
	cfg := filepath.Join(t.TempDir(), "config.yaml")
	os.WriteFile(cfg, []byte("media_root: "+media+"\n"), 0o644)
	rep := checkDir(t, dir, Options{Config: cfg})
	got := noPos(lines(rep.Findings))
	for _, want := range []string{
		"motifs/ws.brand.yaml: warning: typefaces.f.licence: no file fonts/LICENCE; DejaVu stands in\n",
		"motifs/ws.brand.yaml: warning: logo.lockup: \"../up.svg\" lies outside the workspace; the card draws without it\n",
		"pieces/p.yaml: warning: scene b: visual.source: no file ../diagrams/missing.dot\n",
		"pieces/p.yaml: warning: scene c: visual.source: \"../../escape.svg\" lies outside the workspace\n",
		"pieces/p.yaml: warning: scene d: visual.source: \"/abs/x.svg\" lies outside the workspace\n",
		"pieces/p.yaml: warning: scene f: visual.source: no file photos/none.jpg\n",
		"pieces/p.yaml: warning: scene g: visual.source: \"photos/dir\" is a directory, not a file\n",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("findings lack %q\n%s", want, got)
		}
	}
	for _, not := range []string{"STYLE.md", "fonts/f.ttf", "ok.svg", "a.jpg"} {
		if strings.Contains(got, not) {
			t.Errorf("a file that exists drew a finding: %s", not)
		}
	}
	// Without media_root, the media paths wait and one note counts them.
	rep = checkDir(t, dir, Options{})
	got = noPos(lines(rep.Findings))
	if !strings.Contains(got, "note: media_root is not configured; 3 media files not checked\n") || strings.Contains(got, "photos/none.jpg") {
		t.Errorf("without media_root:\n%s", got)
	}
}

// T25: upper case, a dot, a repeated piece name, a piece unlike its file name, a mismatched first key.
func TestNames(t *testing.T) {
	dir := workspaceOf(t, map[string]string{
		"pieces/Upper.yaml":   "piece: Upper\n",
		"pieces/dot.yaml":     "piece: a.b\n",
		"pieces/zeta.yaml":    "piece: p\n",
		"pieces/unlike.yaml":  "piece: someone\n",
		"motifs/s.theme.yaml": "theme: t\nbrand: ws\n",
		"series/s.yaml":       "series: z\ntheme: s\npieces: [p]\n",
	})
	got := noPos(lines(checkDir(t, dir, Options{}).Findings))
	for _, want := range []string{
		"pieces/Upper.yaml: warning: piece: \"Upper\" is not a name of lower-case letters, digits and hyphens; the file's base name names the cut\n",
		"pieces/dot.yaml: warning: piece: \"a.b\" is not a name of lower-case letters, digits and hyphens; the file's base name names the cut\n",
		"pieces/zeta.yaml: warning: the piece name \"p\" repeats the piece in pieces/p.yaml; the two cuts share cuts/p.mp4 and a takes directory\n",
		"pieces/zeta.yaml: warning: piece \"p\" differs from the file's name \"zeta\"; the cut takes the piece's name\n",
		"pieces/unlike.yaml: warning: piece \"someone\" differs from the file's name \"unlike\"; the cut takes the piece's name\n",
		"motifs/s.theme.yaml: warning: theme \"t\" differs from the file's name \"s\"; the file's name wins\n",
		"series/s.yaml: warning: series \"z\" differs from the file's name \"s\"; the file's name wins\n",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("findings lack %q\n%s", want, got)
		}
	}
}

// T26: extension fields are accepted at the top of each author's file, and warned in a scene, a record and the
// configuration.
func TestExtensionFields(t *testing.T) {
	for _, c := range []struct{ schema, src string }{
		{"programme", "programme: a\nlanguage: 1\nx-session: &s {a: 1}\n"},
		{"series", "series: a\ntheme: t\nx-note: [1, 2]\n"},
		{"piece", "piece: a\nx-base: &b {form: text}\nscenes:\n  - id: x\n    <<: *b\n"},
		{"brand", "brand: a\ncolours: {c: '#000000'}\nx-n: 1\n"},
		{"theme", "theme: a\nbrand: b\nx-n: 1\n"},
	} {
		if got := validate(t, c.schema, c.src); got != "" {
			t.Errorf("%s: an x- field warned:\n%s", c.schema, got)
		}
	}
	for _, c := range []struct{ schema, src, want string }{
		{"piece", "piece: a\nscenes:\n  - {id: x, form: text, x-n: 1}\n", "f.yaml:3:25: warning: scene x: unknown field \"x-n\" ignored\n"},
		{"piece", "piece: a\ngoals: {x-n: 1}\n", "f.yaml:2:9: warning: goals: unknown field \"x-n\" ignored\n"},
		{"audit", "piece: a\nnext: 1\naudit: {date: 2026-12-01, brief: b-000000000000, prompt: audit/1, model: m}\nx-n: 1\n",
			"f.yaml:4:1: warning: unknown field \"x-n\" ignored\n"},
		{"takes", "piece: a\nx-n: 1\n", "f.yaml:2:1: warning: unknown field \"x-n\" ignored\n"},
		{"config", "x-n: 1\n", "f.yaml:1:1: warning: unknown field \"x-n\" ignored\n"},
	} {
		if got := validate(t, c.schema, c.src); got != c.want {
			t.Errorf("%s: got %q want %q", c.schema, got, c.want)
		}
	}
}

// T27: Describe lists every field of the piece schema with its type, enumeration and description, and the visual
// schemas through if-then.
func TestDescribePiece(t *testing.T) {
	fs := Describe("piece")
	by := map[string]Field{}
	for _, f := range fs {
		if f.When == "" {
			by[f.Path] = f
		}
	}
	for path, typ := range map[string]string{
		"piece": "name", "title": "text", "estimate": "duration", "goals": "mapping", "goals.read": "list", "goals.read[]": "cite",
		"sources": "list", "sources[].commit": "commit", "sources[].paths": "list", "scenes": "list", "scenes[].id": "name",
		"scenes[].form": "text", "scenes[].visual": "mapping", "scenes[].cites[]": "cite", "prompt": "prompt",
	} {
		if f, ok := by[path]; !ok || f.Type != typ {
			t.Errorf("Describe(piece)[%s] = %+v, want type %s", path, f, typ)
		}
	}
	if !by["piece"].Required || !by["sources[].id"].Required || by["title"].Required {
		t.Error("required fields are wrong")
	}
	if f := by["scenes[].form"]; !reflect.DeepEqual(f.Values, Forms) || !f.Required {
		t.Errorf("form: %+v", f)
	}
	if f := by["scenes[].fidelity"]; !reflect.DeepEqual(f.Values, []string{"proxy", "sketch", "rendered", "final"}) {
		t.Errorf("fidelity: %+v", f)
	}
	if by["sources[].paths"].Description == "" {
		t.Error("no description for sources[].paths")
	}
	seen := map[string]bool{}
	for _, f := range fs {
		if f.When != "" {
			seen[f.When+":"+f.Path] = true
		}
	}
	for _, want := range []string{"text:scenes[].visual.heading", "terminal-static:scenes[].visual.lines", "terminal-interactive:scenes[].visual.steps[].wait",
		"vector:scenes[].visual.source", "screen-capture:scenes[].visual.serve", "photograph:scenes[].visual.source", "video:scenes[].visual.describe"} {
		if !seen[want] {
			t.Errorf("Describe(piece) lacks the visual field %s", want)
		}
	}
	// The order follows the schema's: piece comes before title, and scenes last.
	idx := map[string]int{}
	for i, f := range fs {
		if _, ok := idx[f.Path]; !ok {
			idx[f.Path] = i
		}
	}
	if !(idx["piece"] < idx["title"] && idx["title"] < idx["scenes"]) {
		t.Errorf("order %v", idx)
	}
	if Describe("nothing") != nil {
		t.Error("an unknown schema describes fields")
	}
}

func TestLanguage(t *testing.T) {
	dir := t.TempDir()
	for _, c := range []struct{ src, want string }{
		{"programme: a\nlanguage: 1\n", ""},
		{"programme: a\n", "programme.yaml:1:1: error: language: missing or not a language this tudeo reads (1)\n"},
		{"programme: a\nlanguage: one\n", "programme.yaml:2:11: error: language: missing or not a language this tudeo reads (1)\n"},
		{"programme: a\nlanguage: 0\n", "programme.yaml:2:11: error: language: missing or not a language this tudeo reads (1)\n"},
		{"programme: a\nlanguage: 2\n", "programme.yaml:2:11: error: language 2 is newer than this tudeo, which reads 1; upgrade tudeo\n"},
	} {
		writeFiles(t, dir, map[string]string{"programme.yaml": c.src})
		t.Chdir(dir)
		_, f := Language(".")
		got := ""
		if f != nil {
			got = f.String() + "\n"
		}
		if got != c.want {
			t.Errorf("%q: got %q want %q", c.src, got, c.want)
		}
	}
	// An unknown language stops the check after its error.
	rep, err := Check(context.Background(), ".", Options{Offline: true, Mirrors: t.TempDir()})
	if err != nil || len(rep.Findings) != 1 || rep.Findings[0].Sev != Error {
		t.Errorf("check = %+v, %v", rep.Findings, err)
	}
}

// D10: a takes entry's text goes with take or final; pinned and rebound only with take.
func TestTakesRules(t *testing.T) {
	ok := []string{
		"piece: a\nscenes:\n  s: {take: s.1.wav, text: hi}\n",
		"piece: a\nscenes:\n  s: {final: true, text: hi}\n",
		"piece: a\nscenes:\n  s: {take: s.1.wav, pinned: true}\n",
	}
	for _, src := range ok {
		if got := validate(t, "takes", src); got != "" {
			t.Errorf("%q: unexpected findings %q", src, got)
		}
	}
	bad := []string{
		"piece: a\nscenes:\n  s: {text: hi}\n",
		"piece: a\nscenes:\n  s: {pinned: true}\n",
	}
	for _, src := range bad {
		if got := validate(t, "takes", src); got == "" {
			t.Errorf("%q: no finding", src)
		}
	}
}

// Pieces maps each piece's name to its file, the first in path order, and skips records.
func TestPieces(t *testing.T) {
	root := t.TempDir()
	put := func(rel, text string) {
		p := filepath.Join(root, filepath.FromSlash(rel))
		os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	put("pieces/b.yaml", "piece: shared\ntitle: B\n")
	put("pieces/a/x.yaml", "piece: shared\ntitle: A\n")
	put("pieces/plain.yaml", "title: P\n")
	put("pieces/bad.yaml", "piece: Not A Name\n")
	put("pieces/plain.audit.yaml", "x: 1\n")
	put("pieces/plain.takes.yaml", "x: 1\n")
	put("pieces/notes.txt", "x")
	got := Pieces(root)
	want := map[string]string{"shared": "pieces/a/x.yaml", "plain": "pieces/plain.yaml", "bad": "pieces/bad.yaml"}
	if len(got) != len(want) {
		t.Fatalf("got %v", got)
	}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("%s: %q, want %q", k, got[k], v)
		}
	}
}

// 1caa A1, D9: a field whose schema is an anyOf of common definitions takes their names; any other anyOf, such as the
// theme's palette, keeps no type.
func TestDescribeAnyOf(t *testing.T) {
	typ := func(schema, path string) string {
		for _, f := range Describe(schema) {
			if f.Path == path {
				return f.Type
			}
		}
		t.Fatalf("Describe(%s) lacks %s", schema, path)
		return ""
	}
	for _, c := range []struct{ schema, path, want string }{
		{"visual/terminal-interactive", "session.setup", "text or texts"},
		{"piece", "scenes[].visual.session.setup", "text or texts"},
		{"theme", "terminal.palette", ""},
	} {
		if got := typ(c.schema, c.path); got != c.want {
			t.Errorf("%s %s: type %q, want %q", c.schema, c.path, got, c.want)
		}
	}
}
