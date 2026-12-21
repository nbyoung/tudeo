package lang

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"

	"github.com/nbyoung/tudeo/internal/piece"
	"github.com/nbyoung/tudeo/internal/yamlx"
)

func pointer_(loc []string) string { return "/" + strings.Join(loc, "/") }

// schemaLocations returns the instance locations of the schema's findings at the piece's own fields: the scenes'
// visual blocks, the missing fields and the narration that nothing speaks apart.
func schemaLocations(t *testing.T, file string, data []byte, errs []piece.Error) []string {
	t.Helper()
	d, _ := yamlx.Decode(file, data)
	seen := map[string]bool{}
	var out []string
	for _, f := range Validate(file, "piece", d) {
		if strings.Contains(f.Msg, `missing field "`) || rejected(f.Loc, errs) {
			continue
		}
		if len(f.Loc) > 3 && f.Loc[0] == "scenes" && f.Loc[2] == "visual" {
			continue
		}
		if p := pointer_(f.Loc); !seen[p] {
			seen[p] = true
			out = append(out, p)
		}
	}
	sort.Strings(out)
	return out
}

// T5: the schema's findings at the piece's own fields fall at exactly the locations that the decoder lists in
// Ignored, and the file has an error exactly when the decoder returns none.
func TestSchemasAndDecoderAgree(t *testing.T) {
	files, _ := filepath.Glob("testdata/agree/*.yaml")
	if len(files) < 7 {
		t.Fatalf("only %d fixtures", len(files))
	}
	for _, path := range files {
		name := filepath.Base(path)
		t.Run(name, func(t *testing.T) {
			data, _ := os.ReadFile(path)
			p, _, err := piece.Parse(data, name)
			if hasErr := err != nil; hasErr != strings.HasPrefix(name, "err-") {
				t.Fatalf("decoder error %v, but the fixture is named %s", err, name)
			}
			if err != nil {
				_, fs := ReadPiece(name, data)
				if n := 0; true {
					for _, f := range fs {
						if f.Sev == Error {
							n++
						}
					}
					if n == 0 {
						t.Error("the decoder fails and the findings hold no error")
					}
				}
				return
			}
			got := schemaLocations(t, name, data, nil)
			want := append([]string(nil), p.Ignored...)
			sort.Strings(want)
			if !reflect.DeepEqual(got, want) {
				t.Errorf("the schemas flag\n  %s\nthe decoder ignores\n  %s", strings.Join(got, "\n  "), strings.Join(want, "\n  "))
			}
			if clean := len(want) == 0; clean != strings.HasPrefix(name, "ok-") {
				t.Errorf("clean is %v, but the fixture is named %s", clean, name)
			}
		})
	}
}

// example returns a valid value for the schema at url, with every property present.
func example(t *testing.T, s map[string]any, base string) any {
	t.Helper()
	if ref, ok := s["$ref"].(string); ok {
		full := resolveRef(base, ref)
		b, _, _ := strings.Cut(full, "#")
		t2, _ := schemaAt(full).(map[string]any)
		if t2 == nil {
			t.Fatalf("no schema at %s", full)
		}
		if strings.HasSuffix(b, "/common.schema.json") {
			name := full[strings.Index(full, "#/$defs/")+len("#/$defs/"):]
			if v, ok := commonExamples[name]; ok {
				var c any
				b, _ := json.Marshal(v)
				json.Unmarshal(b, &c)
				return c
			}
		}
		return example(t, t2, b)
	}
	if e, ok := s["enum"].([]any); ok {
		return e[0]
	}
	switch s["type"] {
	case "array":
		it, _ := s["items"].(map[string]any)
		return []any{example(t, it, base)}
	case "object":
		out := map[string]any{}
		props, _ := s["properties"].(map[string]any)
		for k, v := range props {
			out[k] = example(t, v.(map[string]any), base)
		}
		return out
	case "string":
		return "text"
	}
	t.Fatalf("no example for %v", s)
	return nil
}

var commonExamples = map[string]any{
	"name": "example", "text": "text", "texts": []any{"text"}, "duration": "1s", "commit": "abc1234", "path": "docs/a.md",
	"cite": "src:docs/a.md", "voice": "v", "prompt": "extract/1", "colour": "#102030",
}

func resolveRef(base, ref string) string {
	if strings.HasPrefix(ref, "#") {
		b, _, _ := strings.Cut(base, "#")
		return b + ref
	}
	dir := base[:strings.LastIndex(base, "/")+1]
	for strings.HasPrefix(ref, "../") {
		ref = ref[3:]
		dir = dir[:strings.LastIndex(dir[:len(dir)-1], "/")+1]
	}
	return dir + ref
}

// pieceExample builds a valid piece holding every property of the piece schema.
func pieceExample(t *testing.T) map[string]any {
	root := rawDocs[idPrefix+"piece.schema.json"].(map[string]any)
	doc := map[string]any{}
	for k, v := range root["properties"].(map[string]any) {
		doc[k] = example(t, v.(map[string]any), idPrefix+"piece.schema.json")
	}
	doc["piece"] = "example"
	src := doc["sources"].([]any)[0].(map[string]any)
	src["id"] = "src"
	sc := doc["scenes"].([]any)[0].(map[string]any)
	sc["id"], sc["form"], sc["visual"] = "one", "text", map[string]any{}
	return doc
}

func yamlOf(t *testing.T, v any) []byte {
	// JSON is YAML.
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// walkDoc calls f with each location of a document that holds a value to replace, with a function that sets it.
func walkDoc(v any, loc []string, f func(loc []string, v any, set func(any))) {
	switch t := v.(type) {
	case map[string]any:
		for k, c := range t {
			k, c := k, c
			l := append(append([]string(nil), loc...), k)
			f(l, c, func(n any) { t[k] = n })
			walkDoc(c, l, f)
		}
	case []any:
		for i, c := range t {
			i, c := i, c
			l := append(append([]string(nil), loc...), fmt.Sprint(i))
			f(l, c, func(n any) { t[i] = n })
			walkDoc(c, l, f)
		}
	}
}

// T6: a valid example of every property gives no finding and no Ignored, and a value of the wrong shape at each gives
// one finding and one Ignored entry, at that location.
func TestGeneratedAgreement(t *testing.T) {
	data := yamlOf(t, pieceExample(t))
	p, fs := ReadPiece("gen.yaml", data)
	if p == nil || len(fs) != 0 || len(p.Ignored) != 0 {
		t.Fatalf("the valid example gives %v and ignores %v\n%s", fs, p, data)
	}
	// Every property of the schema, one level at a time, appears in the example.
	count := 0
	probe := pieceExample(t)
	var locs [][]string
	walkDoc(probe, nil, func(loc []string, v any, set func(any)) { locs = append(locs, loc) })
	for _, loc := range locs {
		p := pointer_(loc)
		if p == "/scenes" || p == "/scenes/0" || p == "/scenes/0/id" || strings.HasPrefix(p, "/scenes/0/visual") {
			continue
		}
		doc := pieceExample(t)
		if strings.HasPrefix(p, "/sources") {
			delete(doc["scenes"].([]any)[0].(map[string]any), "cites")
		}
		walkDoc(doc, nil, func(l []string, v any, set func(any)) {
			if pointer_(l) != p {
				return
			}
			switch v.(type) {
			case map[string]any:
				set(5)
			case []any:
				set(map[string]any{"zz": 1})
			default:
				set([]any{0})
			}
		})
		file := "wrong.yaml"
		pc, found := ReadPiece(file, yamlOf(t, doc))
		var real []Finding
		for _, f := range found {
			if !strings.Contains(f.Msg, "no narration to speak") {
				real = append(real, f)
			}
		}
		if pc == nil {
			t.Errorf("%s: the piece has errors: %v", p, found)
			continue
		}
		if len(real) != 1 || pointer_(real[0].Loc) != p || !reflect.DeepEqual(pc.Ignored, []string{p}) {
			t.Errorf("%s: findings %v, Ignored %v", p, real, pc.Ignored)
		}
		count++
	}
	if count < 30 {
		t.Errorf("only %d properties generated", count)
	}
	// An unknown field at each level is flagged by both.
	for _, c := range []struct{ loc, key string }{{"", "zz"}, {"goals", "zz"}, {"sources/0", "zz"}, {"scenes/0", "zz"}} {
		doc := pieceExample(t)
		var m map[string]any = doc
		for _, seg := range strings.Split(c.loc, "/") {
			switch {
			case seg == "":
			case seg == "0":
			default:
				switch n := m[seg].(type) {
				case map[string]any:
					m = n
				case []any:
					m = n[0].(map[string]any)
				}
			}
		}
		if c.loc == "sources/0" || c.loc == "scenes/0" {
			// m is already the list's first mapping after the loop
		}
		m[c.key] = 1
		pc, found := ReadPiece("u.yaml", yamlOf(t, doc))
		want := "/" + strings.Trim(c.loc+"/"+c.key, "/")
		if pc == nil || len(found) != 1 || pointer_(found[0].Loc) != want || !reflect.DeepEqual(pc.Ignored, []string{want}) {
			t.Errorf("unknown field at %s: findings %v ignored %v", want, found, pc)
		}
	}
}

// T13: a stub draws the note in check and the error in the cut.
func TestStubDrawsANote(t *testing.T) {
	for _, src := range []string{"piece: stub\ngoals:\n  aim: A stub that an agent completes.\n", "piece: stub\nscenes: []\n"} {
		p, fs := ReadPiece("stub.yaml", []byte(src))
		if p != nil || len(fs) != 1 || fs[0].Sev != Error || !isStub(fs[0]) {
			t.Errorf("the cut reads %v, %v; want one error", p, fs)
		}
		_, fs = readPiece("stub.yaml", []byte(src))
		if len(fs) != 1 || fs[0].Sev != Note || fs[0].Msg != stubNote {
			t.Errorf("check reads %v; want one note", fs)
		}
	}
	// Scenes that are no list stay an error in both.
	_, fs := readPiece("x.yaml", []byte("piece: x\nscenes: one\n"))
	if len(fs) != 1 || fs[0].Sev != Error {
		t.Errorf("scenes that are no list: %v", fs)
	}
}

// T15: a piece with two D12 errors reports both, in check and in the cut.
func TestEveryErrorIsReported(t *testing.T) {
	src := "piece: p\nscenes:\n  - form: text\n  - nothing\n  - {id: a, form: text, narr: x}\n  - {id: a, form: text}\n"
	p, fs := ReadPiece("p.yaml", []byte(src))
	if p != nil {
		t.Fatal("a piece with errors decoded")
	}
	var errs []string
	for _, f := range fs {
		if f.Sev == Error {
			errs = append(errs, fmt.Sprintf("%d:%d", f.Line, f.Col))
		}
	}
	if !reflect.DeepEqual(errs, []string{"3:5", "4:5", "6:10"}) {
		t.Errorf("errors at %v\n%s", errs, lines(fs))
	}
	// A scene without an id draws one line: the schema's findings inside it fall away.
	n := 0
	for _, f := range fs {
		if f.Line == 3 {
			n++
		}
	}
	if n != 1 {
		t.Errorf("the scene without an id draws %d lines", n)
	}
	_, cfs := readPiece("p.yaml", []byte(src))
	if lines(cfs) != lines(fs) {
		t.Errorf("check and the cut differ:\n%s\n%s", lines(cfs), lines(fs))
	}
}

// fcb6 T1: every row of D12 that the reader owns, with positions and document order, golden.
func TestPieceCases(t *testing.T) {
	files, _ := filepath.Glob("../../testdata/pieces/cases/*.yaml")
	if len(files) < 15 {
		t.Fatalf("found %d cases", len(files))
	}
	for _, f := range files {
		name := filepath.Base(f)
		t.Run(name, func(t *testing.T) {
			data, _ := os.ReadFile(f)
			_, fs := ReadPiece(name, data)
			var b strings.Builder
			for _, x := range fs {
				b.WriteString(x.String() + "\n")
			}
			golden := strings.TrimSuffix(f, ".yaml") + ".warnings"
			if *update {
				os.WriteFile(golden, []byte(b.String()), 0o644)
			}
			want, err := os.ReadFile(golden)
			if err != nil {
				t.Fatal(err)
			}
			if b.String() != string(want) {
				t.Errorf("got:\n%s\nwant:\n%s", b.String(), want)
			}
			hasErr := strings.Contains(b.String(), ": error: ")
			if strings.HasPrefix(name, "error-") != hasErr {
				t.Errorf("error prefix mismatch: %s", b.String())
			}
		})
	}
}
