package lang

import (
	"net/url"
	"strings"

	"github.com/nbyoung/tudeo/internal/yamlx"
	"gopkg.in/yaml.v3"
)

// Annot is a value that a schema marks as a reference to another file (`x-tudeo-refers`) or as a path to a file
// (`x-tudeo-file`).
type Annot struct {
	Refers string     // the target, for x-tudeo-refers; "" otherwise
	File   string     // the base, for x-tudeo-file; "" otherwise
	Effect string     // what follows when the reference or file fails
	Loc    []string   // the instance location
	Node   *yaml.Node // the value
}

// annotations walks a decoded file along its schema and returns every annotated scalar, in file order. The schemas
// say where a reference or a path lies; the resolvers of refs.go say how it resolves (D3).
func annotations(schemaName string, d *yamlx.Doc) []Annot {
	if _, err := schemaFor(schemaName); err != nil {
		return nil
	}
	base := idPrefix + schemaName + ".schema.json"
	var out []Annot
	var walk func(base string, s map[string]any, n *yaml.Node, loc []string, effect string)
	walk = func(base string, s map[string]any, n *yaml.Node, loc []string, effect string) {
		n = yamlx.Resolve(n)
		if n == nil || s == nil {
			return
		}
		if e, _ := s["x-tudeo-effect"].(string); e != "" && effect == "" {
			effect = e
		}
		if ref, ok := s["$ref"].(string); ok {
			if u, err := url.Parse(base); err == nil {
				if r, err := u.Parse(ref); err == nil {
					full := r.String()
					if t, ok := schemaAt(full).(map[string]any); ok {
						b, _, _ := strings.Cut(full, "#")
						walk(b, t, n, loc, effect)
					}
				}
			}
		}
		if n.Kind == yaml.ScalarNode {
			r, _ := s["x-tudeo-refers"].(string)
			f, _ := s["x-tudeo-file"].(string)
			if r != "" || f != "" {
				out = append(out, Annot{Refers: r, File: f, Effect: effect, Loc: append([]string(nil), loc...), Node: n})
			}
			return
		}
		sub := func(key string) []map[string]any {
			switch t := s[key].(type) {
			case map[string]any:
				return []map[string]any{t}
			case []any:
				var ms []map[string]any
				for _, e := range t {
					if m, ok := e.(map[string]any); ok {
						ms = append(ms, m)
					}
				}
				return ms
			}
			return nil
		}
		for _, a := range sub("allOf") {
			if cond, ok := a["if"].(map[string]any); ok {
				if matches(cond, n) {
					for _, t := range sub2(a["then"]) {
						walk(base, t, n, loc, effect)
					}
				}
				continue
			}
			walk(base, a, n, loc, effect)
		}
		for _, a := range sub("anyOf") {
			walk(base, a, n, loc, effect)
		}
		switch n.Kind {
		case yaml.MappingNode:
			props, _ := s["properties"].(map[string]any)
			addl, _ := s["additionalProperties"].(map[string]any)
			for _, f := range yamlx.Fields(n) {
				if f.Key.Kind != yaml.ScalarNode {
					continue
				}
				name := f.Key.Value
				if p, ok := props[name].(map[string]any); ok {
					walk(base, p, f.Value, append(append([]string(nil), loc...), name), effect)
				} else if addl != nil {
					walk(base, addl, f.Value, append(append([]string(nil), loc...), name), effect)
				}
			}
		case yaml.SequenceNode:
			if it, ok := s["items"].(map[string]any); ok {
				for i, c := range n.Content {
					walk(base, it, c, append(append([]string(nil), loc...), itoa(i)), effect)
				}
			}
		}
	}
	root, _ := rawDocs[base].(map[string]any)
	walk(base, root, d.Root, nil, "")
	return out
}

func sub2(v any) []map[string]any {
	if m, ok := v.(map[string]any); ok {
		return []map[string]any{m}
	}
	return nil
}

// matches reports whether a mapping satisfies an `if` clause of the shape `{properties: {x: {const: v}}, required: [x]}`.
func matches(cond map[string]any, n *yaml.Node) bool {
	if n.Kind != yaml.MappingNode {
		return false
	}
	if req, ok := cond["required"].([]any); ok {
		for _, r := range req {
			if s, _ := r.(string); yamlx.Value(n, s) == nil {
				return false
			}
		}
	}
	if props, ok := cond["properties"].(map[string]any); ok {
		for name, p := range props {
			c, _ := p.(map[string]any)
			want, has := c["const"]
			if !has {
				continue
			}
			v := yamlx.Value(n, name)
			if v == nil || v.Kind != yaml.ScalarNode || v.Value != toText(want) {
				return false
			}
		}
	}
	return true
}

func toText(v any) string {
	switch t := v.(type) {
	case string:
		return t
	case bool:
		if t {
			return "true"
		}
		return "false"
	}
	return strings.TrimSpace(strings.Trim(fmtSprint(v), "\""))
}
