package lang

import (
	"encoding/json"
	"regexp"
	"sort"
	"strings"
)

// Sentinel is the field that Probe puts in every mapping that its schema closes, which a renderer's Check must report.
const Sentinel = "zz-probe"

var commonExamples = map[string]any{
	"name": "example", "text": "text", "texts": []any{"text"}, "duration": "1s", "commit": "abc1234", "path": "docs/a.md",
	"cite": "src:docs/a.md", "voice": "v", "prompt": "extract/1", "colour": "#102030", "envname": "EXAMPLE", "ref": "main",
}

var candidates = []string{"text", "docs/a.md", "https://example.org/", "diagram.svg", "diagram.dot"}

func resolveRef(base, ref string) string {
	if strings.HasPrefix(ref, "#") {
		b, _, _ := strings.Cut(base, "#")
		return b + ref
	}
	b, _, _ := strings.Cut(base, "#")
	dir := b[:strings.LastIndex(b, "/")+1]
	for strings.HasPrefix(ref, "../") {
		ref = ref[3:]
		dir = dir[:strings.LastIndex(dir[:len(dir)-1], "/")+1]
	}
	return dir + ref
}

// Example returns a valid value for a schema, with every property of an object present. base is the $id (with an
// optional pointer) of the schema's document, which resolves its relative $ref.
func Example(s map[string]any, base string) any {
	if pat, ok := s["pattern"].(string); ok {
		re := regexp.MustCompile(pat)
		for _, c := range candidates {
			if re.MatchString(c) {
				return c
			}
		}
	}
	if ref, ok := s["$ref"].(string); ok {
		full := resolveRef(base, ref)
		if i := strings.Index(full, "/common.schema.json#/$defs/"); i >= 0 {
			if v, ok := commonExamples[full[i+len("/common.schema.json#/$defs/"):]]; ok {
				b, _ := json.Marshal(v)
				var c any
				json.Unmarshal(b, &c)
				return c
			}
		}
		if t, _ := schemaAt(full).(map[string]any); t != nil {
			return Example(t, full)
		}
	}
	if e, ok := s["enum"].([]any); ok {
		return e[0]
	}
	if a, ok := s["anyOf"].([]any); ok {
		return Example(a[0].(map[string]any), base)
	}
	switch s["type"] {
	case "array":
		it, _ := s["items"].(map[string]any)
		if variants, ok := it["oneOf"].([]any); ok { // one item for each way the schema allows
			var out []any
			for _, v := range variants {
				item := map[string]any{}
				for _, r := range v.(map[string]any)["required"].([]any) {
					item[r.(string)] = Example(it["properties"].(map[string]any)[r.(string)].(map[string]any), base)
				}
				out = append(out, item)
			}
			return out
		}
		return []any{Example(it, base)}
	case "object":
		out := map[string]any{}
		if props, ok := s["properties"].(map[string]any); ok {
			for k, v := range props {
				out[k] = Example(v.(map[string]any), base)
			}
		} else if addl, ok := s["additionalProperties"].(map[string]any); ok {
			out[commonExamples["envname"].(string)] = Example(addl, base)
		}
		return out
	case "string":
		return "text"
	}
	if _, ok := s["type"].([]any); ok { // text: a string, a number or a Boolean
		return "text"
	}
	return nil
}

// Probe builds from the visual schema of a form one visual block that holds every property at every depth, each with
// a valid example, and the Sentinel in every mapping that the schema closes. It returns the block and the schema's field
// paths in the form a renderer reports them, such as "steps[0].wait".
func Probe(form string) (block map[string]any, fields []string) {
	id := idPrefix + "visual/" + form + ".schema.json"
	root, _ := schemaAt(id).(map[string]any)
	if root == nil {
		return nil, nil
	}
	v, _ := Example(root, id).(map[string]any)
	var walk func(s map[string]any, base string, val any, path string)
	walk = func(s map[string]any, base string, val any, path string) {
		if ref, ok := s["$ref"].(string); ok {
			full := resolveRef(base, ref)
			if t, _ := schemaAt(full).(map[string]any); t != nil && !strings.Contains(full, "/common.schema.json") {
				walk(t, full, val, path)
				return
			}
		}
		switch t := val.(type) {
		case map[string]any:
			props, _ := s["properties"].(map[string]any)
			if props == nil {
				return
			}
			if s["additionalProperties"] == false {
				t[Sentinel] = 1
			}
			names := make([]string, 0, len(props))
			for k := range props {
				names = append(names, k)
			}
			sort.Strings(names)
			for _, k := range names {
				if _, present := t[k]; !present {
					continue
				}
				p := k
				if path != "" {
					p = path + "." + k
				}
				fields = append(fields, p)
				walk(props[k].(map[string]any), base, t[k], p)
			}
		case []any:
			it, _ := s["items"].(map[string]any)
			for i, item := range t {
				p := path + "[" + itoa(i) + "]"
				if it != nil {
					if _, isMap := item.(map[string]any); isMap {
						walk(it, base, item, p)
					}
				}
			}
		}
	}
	walk(root, id, v, "")
	return v, fields
}

// ProbeFormFields returns the top-level field names of the visual schema of a form.
func ProbeFormFields(form string) []string {
	root, _ := schemaAt(idPrefix + "visual/" + form + ".schema.json").(map[string]any)
	props, _ := root["properties"].(map[string]any)
	return sortedKeys(props)
}
