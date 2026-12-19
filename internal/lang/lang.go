// Package lang holds the Tudeo languages: the schemas of language 1, a validator that reports each violation at its
// line and column in the YAML file, the check of a production workspace and the skeleton that init writes.
//
// The schemas are JSON Schema 2020-12 written in YAML and embedded in the executable. A validator reads them as JSON
// (github.com/santhosh-tekuri/jsonschema/v6). References between files, which JSON Schema cannot express, are
// enforced in Go (refs.go) and marked in the schemas by `x-tudeo-refers`.
package lang

import (
	"bytes"
	"embed"
	"encoding/json"
	"fmt"
	"io/fs"
	"path"
	"sort"
	"strings"
	"sync"

	"github.com/santhosh-tekuri/jsonschema/v6"
	"gopkg.in/yaml.v3"
)

// Version is the language version this build reads (M2).
const Version = 1

//go:embed schemas/1
var schemaFS embed.FS

// Kind names a kind of file.
type Kind string

// The kinds of file (M4), the audit record and the takes record among them.
const (
	Programme Kind = "programme"
	Brand     Kind = "brand"
	Theme     Kind = "theme"
	Series    Kind = "series"
	Piece     Kind = "piece"
	Audit     Kind = "audit"
	Takes     Kind = "takes"
	Config    Kind = "config" // the machine's configuration, not a workspace file
)

// Forms lists the visual forms, one visual schema each (M6).
var Forms = []string{"text", "terminal-static", "terminal-interactive", "vector", "screen-capture", "photograph", "video"}

// Names returns the names of the embedded schemas in order: the kinds, then `visual/<form>`.
func Names() []string {
	out := []string{"programme", "brand", "theme", "series", "piece", "audit", "takes", "config"}
	for _, f := range Forms {
		out = append(out, "visual/"+f)
	}
	return out
}

// SchemaYAML returns an embedded schema as written, in YAML.
func SchemaYAML(name string) ([]byte, error) {
	b, err := schemaFS.ReadFile("schemas/1/" + name + ".schema.yaml")
	if err != nil {
		return nil, fmt.Errorf("no schema %q in language %d", name, Version)
	}
	return b, nil
}

// SchemaJSON returns an embedded schema as published, in indented JSON.
func SchemaJSON(name string) ([]byte, error) {
	b, err := SchemaYAML(name)
	if err != nil {
		return nil, err
	}
	doc, err := toJSONValue(b)
	if err != nil {
		return nil, err
	}
	return json.MarshalIndent(doc, "", "  ")
}

func toJSONValue(yamlData []byte) (any, error) {
	var v any
	if err := yaml.Unmarshal(yamlData, &v); err != nil {
		return nil, err
	}
	return v, nil
}

var (
	compileOnce sync.Once
	compiled    map[string]*jsonschema.Schema
	compileErr  error
)

// schemaFor returns the compiled schema of a name. The `$id` of each schema names language 1 at a stable address, and
// a relative `$ref` between schemas resolves against it.
func schemaFor(name string) (*jsonschema.Schema, error) {
	compileOnce.Do(func() {
		c := jsonschema.NewCompiler()
		ids := map[string]string{}
		for _, n := range Names() {
			b, err := SchemaJSON(n)
			if err != nil {
				compileErr = err
				return
			}
			doc, err := jsonschema.UnmarshalJSON(bytes.NewReader(b))
			if err != nil {
				compileErr = fmt.Errorf("schema %s: %w", n, err)
				return
			}
			id, _ := doc.(map[string]any)["$id"].(string)
			if id == "" || !strings.Contains(id, fmt.Sprintf("/schemas/%d/", Version)) {
				compileErr = fmt.Errorf("schema %s: $id %q does not name language %d", n, id, Version)
				return
			}
			if err := c.AddResource(id, doc); err != nil {
				compileErr = fmt.Errorf("schema %s: %w", n, err)
				return
			}
			ids[n] = id
		}
		compiled = map[string]*jsonschema.Schema{}
		for n, id := range ids {
			s, err := c.Compile(id)
			if err != nil {
				compileErr = fmt.Errorf("schema %s: %w", n, err)
				return
			}
			compiled[n] = s
		}
	})
	if compileErr != nil {
		return nil, compileErr
	}
	s, ok := compiled[name]
	if !ok {
		return nil, fmt.Errorf("no schema %q", name)
	}
	return s, nil
}

// refersValues returns every `x-tudeo-refers` annotation of the embedded schemas, sorted and without repeats.
func refersValues() ([]string, error) {
	seen := map[string]bool{}
	err := fs.WalkDir(schemaFS, "schemas/1", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || path.Ext(p) != ".yaml" {
			return err
		}
		b, _ := schemaFS.ReadFile(p)
		var v any
		if err := yaml.Unmarshal(b, &v); err != nil {
			return err
		}
		var walk func(any)
		walk = func(x any) {
			switch t := x.(type) {
			case map[string]any:
				for k, e := range t {
					if s, ok := e.(string); ok && k == "x-tudeo-refers" {
						seen[s] = true
					}
					walk(e)
				}
			case []any:
				for _, e := range t {
					walk(e)
				}
			}
		}
		walk(v)
		return nil
	})
	var out []string
	for s := range seen {
		out = append(out, s)
	}
	sort.Strings(out)
	return out, err
}
