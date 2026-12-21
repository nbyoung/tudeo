package yamlx

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

func decode(t *testing.T, src string) (*Doc, []Issue) {
	t.Helper()
	return Decode("f.yaml", []byte(src))
}

// T1: each scalar tag, a timestamp and binary as text, keys of other tags, a non-scalar key, a repeated key with
// both positions, an alias, merge keys and their precedence, a second document, an empty file, a non-mapping and
// malformed YAML.
func TestDecodeScalars(t *testing.T) {
	d, is := decode(t, "s: text\ni: 12\nf: 1.5\nb: true\nn: null\ne:\nq: '12'\nd: 2026-12-19\nx: 0x1F\nbin: !!binary aGk=\n")
	if len(is) != 0 {
		t.Fatalf("issues %v", is)
	}
	want := map[string]any{
		"s": "text", "i": json.Number("12"), "f": json.Number("1.5"), "b": true, "n": nil, "e": nil, "q": "12",
		"d": "2026-12-19", "x": json.Number("31"), "bin": "aGk=",
	}
	if !reflect.DeepEqual(d.Value, want) {
		t.Errorf("value\n got %#v\nwant %#v", d.Value, want)
	}
}

func TestDecodeKeys(t *testing.T) {
	d, is := decode(t, "1: a\ntrue: b\n? [x, y]\n: c\nk: d\n")
	if len(is) != 1 || is[0].Fatal || is[0].Line != 3 || !strings.Contains(is[0].Msg, "mapping or a list") {
		t.Fatalf("issues %v", is)
	}
	want := map[string]any{"1": "a", "true": "b", "k": "d"}
	if !reflect.DeepEqual(d.Value, want) {
		t.Errorf("value %#v", d.Value)
	}
}

func TestDecodeRepeatedKey(t *testing.T) {
	d, is := decode(t, "a: 1\nb: 2\na: 3\n")
	if d != nil || len(is) != 1 || !is[0].Fatal || is[0].Line != 3 || is[0].Col != 1 ||
		!strings.Contains(is[0].Msg, `"a"`) || !strings.Contains(is[0].Msg, "line 1, column 1") {
		t.Errorf("doc %v issues %v", d, is)
	}
}

func TestDecodeAliasAndMerge(t *testing.T) {
	src := "base: &b {x: 1, y: 2}\nuse:\n  <<: *b\n  y: 9\n  z: 3\nlist:\n  <<: [*b, {x: 7, w: 8}]\nalias: *b\n"
	d, is := decode(t, src)
	if len(is) != 0 {
		t.Fatalf("issues %v", is)
	}
	v := d.Value.(map[string]any)
	if got := v["use"]; !reflect.DeepEqual(got, map[string]any{"x": json.Number("1"), "y": json.Number("9"), "z": json.Number("3")}) {
		t.Errorf("own keys win: %#v", got)
	}
	if got := v["list"]; !reflect.DeepEqual(got, map[string]any{"x": json.Number("1"), "y": json.Number("2"), "w": json.Number("8")}) {
		t.Errorf("earlier merge wins: %#v", got)
	}
	if !reflect.DeepEqual(v["alias"], v["base"]) {
		t.Errorf("alias %#v", v["alias"])
	}
	// A finding inside an alias sits at the anchor.
	n, key := Locate(d.Root, []string{"alias", "y"})
	if n.Line != 1 || key == nil || key.Line != 1 {
		t.Errorf("alias position %d:%d", n.Line, n.Column)
	}
	// A merged key resolves through Locate.
	n, _ = Locate(d.Root, []string{"use", "x"})
	if n.Line != 1 {
		t.Errorf("merged key position %d", n.Line)
	}
	n, _ = Locate(d.Root, []string{"use", "y"})
	if n.Line != 4 {
		t.Errorf("own key position %d", n.Line)
	}
}

func TestDecodeFatal(t *testing.T) {
	for name, c := range map[string]struct {
		src  string
		line int
		msg  string
	}{
		"empty":      {"", 1, "empty"},
		"comment":    {"# nothing\n", 1, "empty"},
		"list":       {"- a\n- b\n", 1, "not a mapping"},
		"scalar":     {"just text\n", 1, "not a mapping"},
		"malformed":  {"a: [1, 2\nb: 3\n", 1, "did not find"},
		"null first": {"~\n", 1, "not a mapping"},
	} {
		d, is := decode(t, c.src)
		if d != nil || len(is) == 0 || !is[0].Fatal || is[0].Line != c.line || !strings.Contains(is[0].Msg, c.msg) {
			t.Errorf("%s: doc %v issues %v", name, d, is)
		}
	}
}

func TestDecodeSecondDocument(t *testing.T) {
	d, is := decode(t, "a: 1\n---\nb: 2\n")
	if d == nil || len(is) != 1 || is[0].Fatal || is[0].Line != 3 || !strings.Contains(is[0].Msg, "second") {
		t.Errorf("doc %v issues %v", d, is)
	}
	if _, ok := d.Value.(map[string]any)["b"]; ok {
		t.Error("the second document counts")
	}
}

// T2 (positions): Locate returns the key and value of a nested location, and the deepest node for a missing one.
func TestLocate(t *testing.T) {
	d, _ := decode(t, "scenes:\n  - id: a\n    visual:\n      steps:\n        - type: x\n        - wait: 2s\n")
	n, key := Locate(d.Root, []string{"scenes", "0", "visual", "steps", "1", "wait"})
	if n.Line != 6 || n.Column != 17 || key.Line != 6 || key.Column != 11 {
		t.Errorf("value %d:%d key %d:%d", n.Line, n.Column, key.Line, key.Column)
	}
	n, key = Locate(d.Root, []string{"scenes", "0", "nothing"})
	if n.Line != 2 || key != nil && key.Value == "nothing" {
		t.Errorf("deepest %d:%d", n.Line, n.Column)
	}
}

func TestJSONKeepsOrder(t *testing.T) {
	b, err := JSON([]byte("z: 1\na: [x, '<y>']\nm: {}\ne: []\n"))
	if err != nil {
		t.Fatal(err)
	}
	want := "{\n  \"z\": 1,\n  \"a\": [\n    \"x\",\n    \"<y>\"\n  ],\n  \"m\": {},\n  \"e\": []\n}\n"
	if string(b) != want {
		t.Errorf("got\n%s\nwant\n%s", b, want)
	}
}
