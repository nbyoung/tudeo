package lang

import (
	"net/url"
	"strings"

	"github.com/nbyoung/tudeo/internal/yamlx"
	"github.com/nbyoung/tudeo/schemas"
	"gopkg.in/yaml.v3"
)

// Field describes one field of a schema for a brief.
type Field struct {
	Path        string // such as "scenes[].visual" or "goals.read[]"
	Type        string // text, name, duration, commit, cite, list, mapping, number, Boolean
	Required    bool
	Values      []string // an enumeration's values
	Description string   // the schema's description
	When        string   // for a visual block's field: the form it belongs to, such as "text"; "" otherwise
}

// schemaNodes holds each schema's YAML as written, by $id; the order of the YAML is the order of Describe.
func schemaNode(id string) *yaml.Node {
	name := strings.TrimSuffix(strings.TrimPrefix(id, idPrefix), ".schema.json")
	b, err := schemas.FS.ReadFile("1/" + name + ".schema.yaml")
	if err != nil {
		return nil
	}
	var doc yaml.Node
	if yaml.Unmarshal(b, &doc) != nil || len(doc.Content) == 0 {
		return nil
	}
	return doc.Content[0]
}

// pointer follows a `#/a/b` fragment through a schema node.
func pointer(n *yaml.Node, frag string) *yaml.Node {
	for _, seg := range strings.Split(strings.TrimPrefix(frag, "/"), "/") {
		if seg == "" || n == nil {
			continue
		}
		n = yamlx.Resolve(n)
		switch n.Kind {
		case yaml.MappingNode:
			n = yamlx.Value(n, seg)
		default:
			return nil
		}
	}
	return n
}

// Describe returns a schema's fields in the order the schema writes them, $ref and if-then followed, for the
// extraction and refinement briefs (8f24 M8, 1caa).
func Describe(name string) []Field {
	base := idPrefix + name + ".schema.json"
	root := schemaNode(base)
	if root == nil {
		return nil
	}
	var out []Field
	var walk func(base string, s *yaml.Node, path string, required bool, when string, top bool)
	walk = func(base string, s *yaml.Node, path string, required bool, when string, top bool) {
		s = yamlx.Resolve(s)
		if s == nil || s.Kind != yaml.MappingNode {
			return
		}
		typ := ""
		desc := scalarOf(s, "description")
		var enum []string
		cur := s
		curBase := base
		// Follow a $ref chain, keeping the nearest description and the common definition's name as the type.
		for i := 0; i < 8; i++ {
			ref := scalarOf(cur, "$ref")
			if ref == "" {
				break
			}
			u, err := url.Parse(curBase)
			if err != nil {
				break
			}
			r, err := u.Parse(ref)
			if err != nil {
				break
			}
			full := r.String()
			b, frag, _ := strings.Cut(full, "#")
			doc := schemaNode(b)
			target := pointer(doc, frag)
			if target == nil {
				break
			}
			if strings.HasSuffix(b, "/common.schema.json") && typ == "" {
				typ = strings.TrimPrefix(frag, "/$defs/")
			}
			if desc == "" {
				desc = scalarOf(target, "description")
			}
			cur, curBase = target, b
			for _, f := range yamlx.Fields(target) {
				if f.Key.Value == "properties" || f.Key.Value == "items" || f.Key.Value == "allOf" || f.Key.Value == "enum" {
					s = target
				}
			}
		}
		if e := yamlx.Value(s, "enum"); e != nil {
			for _, v := range yamlx.Items(e) {
				enum = append(enum, v.Value)
			}
		}
		if typ == "" {
			typ = typeName(s)
			if typ == "" {
				typ = typeName(cur)
			}
			if typ == "" {
				typ = alternatives(curBase, cur)
			}
		}
		if !top {
			out = append(out, Field{Path: path, Type: typ, Required: required, Values: enum, Description: desc, When: when})
		}
		req := map[string]bool{}
		for _, r := range yamlx.Items(yamlx.Value(s, "required")) {
			req[r.Value] = true
		}
		join := func(p, k string) string {
			if p == "" {
				return k
			}
			return p + "." + k
		}
		if props := yamlx.Value(s, "properties"); props != nil {
			for _, f := range yamlx.Fields(props) {
				walk(curBase, f.Value, join(path, f.Key.Value), req[f.Key.Value], when, false)
			}
		}
		if it := yamlx.Value(s, "items"); it != nil {
			itm := yamlx.Resolve(it)
			object := yamlx.Value(itm, "properties") != nil || yamlx.Value(itm, "allOf") != nil
			walk(curBase, itm, path+"[]", false, when, object)
		}
		if all := yamlx.Value(s, "allOf"); all != nil {
			for _, a := range yamlx.Items(all) {
				cond := yamlx.Value(a, "if")
				then := yamlx.Value(a, "then")
				if cond == nil || then == nil {
					continue
				}
				form := ""
				if p := yamlx.Value(yamlx.Value(cond, "properties"), "form"); p != nil {
					form = scalarOf(p, "const")
				}
				// then: properties: visual: $ref ...
				for _, f := range yamlx.Fields(yamlx.Value(then, "properties")) {
					ref := scalarOf(f.Value, "$ref")
					u, _ := url.Parse(curBase)
					r, err := u.Parse(ref)
					if err != nil || ref == "" {
						continue
					}
					b, _, _ := strings.Cut(r.String(), "#")
					walk(b, schemaNode(b), join(path, f.Key.Value), false, form, true)
				}
			}
		}
	}
	walk(base, root, "", false, "", true)
	return out
}

// alternatives names the type of an anyOf whose every alternative refers to a common definition, such as
// "text or texts" (1caa D9); it returns "" for any other schema.
func alternatives(base string, s *yaml.Node) string {
	var names []string
	for _, a := range yamlx.Items(yamlx.Value(s, "anyOf")) {
		u, err := url.Parse(base)
		if err != nil {
			return ""
		}
		r, err := u.Parse(scalarOf(a, "$ref"))
		if err != nil {
			return ""
		}
		doc, frag, _ := strings.Cut(r.String(), "#")
		name, ok := strings.CutPrefix(frag, "/$defs/")
		if !ok || !strings.HasSuffix(doc, "/common.schema.json") {
			return ""
		}
		names = append(names, name)
	}
	return strings.Join(names, " or ")
}

func scalarOf(n *yaml.Node, key string) string {
	if v := yamlx.Value(n, key); v != nil && v.Kind == yaml.ScalarNode {
		return strings.TrimSpace(v.Value)
	}
	return ""
}

func typeName(s *yaml.Node) string {
	t := yamlx.Value(s, "type")
	if t == nil {
		if yamlx.Value(s, "enum") != nil {
			return "text"
		}
		return ""
	}
	name := t.Value
	if t.Kind == yaml.SequenceNode {
		name = "text"
	}
	switch name {
	case "array":
		return "list"
	case "object":
		return "mapping"
	case "integer", "number":
		return "number"
	case "boolean":
		return "Boolean"
	}
	return "text"
}
