package lang

import (
	"flag"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

var update = flag.Bool("update", false, "rewrite the published JSON of the schemas")

const idBase = "https://raw.githubusercontent.com/nbyoung/tudeo/main/schemas/1/"

// T4 (published): the committed JSON beside each schema equals what tudeo schema prints, byte for byte. With
// -update the test rewrites it.
func TestPublished(t *testing.T) {
	for _, n := range Names() {
		want, err := SchemaJSON(n)
		if err != nil {
			t.Fatal(err)
		}
		path := filepath.Join("..", "..", "schemas", "1", filepath.FromSlash(n)+".schema.json")
		if *update {
			if err := os.WriteFile(path, want, 0o644); err != nil {
				t.Fatal(err)
			}
		}
		got, err := os.ReadFile(path)
		if err != nil {
			t.Errorf("%s: %v (run go test ./internal/lang -run TestPublished -update)", n, err)
			continue
		}
		if string(got) != string(want) {
			t.Errorf("%s: the committed JSON differs from the schema (run go test ./internal/lang -run TestPublished -update)", n)
		}
	}
}

var (
	lookaround   = regexp.MustCompile(`\(\?[=!<]`)
	backreferece = regexp.MustCompile(`\\[1-9]|\\k<`)
	possessive   = regexp.MustCompile(`[*+?}]\+`)
)

// T4: every schema compiles under its $id, every $ref resolves among the embedded schemas, and every pattern compiles
// under Go's regexp and uses none of the syntax that ECMA-262 and RE2 read differently.
func TestSchemasCompile(t *testing.T) {
	for _, n := range Names() {
		if _, err := schemaFor(n); err != nil {
			t.Errorf("%s: %v", n, err)
		}
	}
	for _, n := range Names() {
		doc, _ := rawDocs[idBase+n+".schema.json"].(map[string]any)
		if doc == nil {
			t.Errorf("%s: no schema registered under %s%s.schema.json", n, idBase, n)
			continue
		}
		if id, _ := doc["$id"].(string); id != idBase+n+".schema.json" {
			t.Errorf("%s: $id %q", n, id)
		}
		if doc["$schema"] != "https://json-schema.org/draft/2020-12/schema" {
			t.Errorf("%s: $schema %v", n, doc["$schema"])
		}
		walkSchema(doc, func(key, val string) {
			if key != "pattern" && key != "patternProperties" {
				return
			}
			if _, err := regexp.Compile(val); err != nil {
				t.Errorf("%s: pattern %q does not compile: %v", n, val, err)
			}
			for what, re := range map[string]*regexp.Regexp{"look-around": lookaround, "a back-reference": backreferece, "a possessive quantifier": possessive} {
				if re.MatchString(val) {
					t.Errorf("%s: pattern %q uses %s", n, val, what)
				}
			}
		})
	}
	if _, err := SchemaJSON("nothing"); err == nil {
		t.Error("an unknown schema name did not fail")
	}
}

// walkSchema calls f with each pattern and each key of a patternProperties of a schema document.
func walkSchema(v any, f func(key, val string)) {
	switch t := v.(type) {
	case map[string]any:
		for k, e := range t {
			switch {
			case k == "pattern":
				if s, ok := e.(string); ok {
					f("pattern", s)
				}
			case k == "patternProperties":
				if m, ok := e.(map[string]any); ok {
					for pk := range m {
						f("patternProperties", pk)
					}
				}
			}
			walkSchema(e, f)
		}
	case []any:
		for _, e := range t {
			walkSchema(e, f)
		}
	}
}

func TestIDsNameThePlace(t *testing.T) {
	for _, n := range Names() {
		b, _ := SchemaJSON(n)
		if !strings.Contains(string(b), `"$id": "`+idBase+n+`.schema.json"`) {
			t.Errorf("%s: the published schema does not state its $id", n)
		}
	}
}
