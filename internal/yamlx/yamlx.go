// Package yamlx decodes YAML for the Tudeo languages and keeps the position of every node.
//
// Every reader of a language file decodes through it, so that the cut, tudeo check and an editor that reads YAML 1.2
// types agree on what a file holds (D2).
package yamlx

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"regexp"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"
)

// Pos is a position in a file, counted from 1.
type Pos struct{ Line, Col int }

// Issue is a problem found while decoding. A fatal issue leaves no document.
type Issue struct {
	Pos
	Msg   string
	Fatal bool
}

// Doc is a file's first YAML document.
type Doc struct {
	File  string
	Root  *yaml.Node // the top-level mapping
	Value any        // what the validator reads: map[string]any, []any, string, json.Number, bool or nil
}

var yamlLineRe = regexp.MustCompile(`line (\d+)`)

// Decode reads data under the rules of D2. It returns nil and the fatal issue when the file leaves no document.
func Decode(file string, data []byte) (*Doc, []Issue) {
	dec := yaml.NewDecoder(bytes.NewReader(data))
	var doc yaml.Node
	if err := dec.Decode(&doc); err != nil {
		if errors.Is(err, io.EOF) {
			return nil, []Issue{{Pos{1, 1}, "the file is empty, not a mapping", true}}
		}
		return nil, []Issue{{Pos{errLine(err), 1}, errText(err), true}}
	}
	root := doc.Content[0]
	if root.Kind == yaml.AliasNode && root.Alias != nil {
		root = root.Alias
	}
	if root.Kind != yaml.MappingNode {
		return nil, []Issue{{Pos{root.Line, root.Column}, "the file is not a mapping", true}}
	}
	var issues []Issue
	// Only the first document counts.
	var second yaml.Node
	switch err := dec.Decode(&second); {
	case err == nil:
		if len(second.Content) > 0 {
			issues = append(issues, Issue{Pos{second.Content[0].Line, second.Content[0].Column}, "a second YAML document is ignored", false})
		} else {
			issues = append(issues, Issue{Pos{second.Line, second.Column}, "a second YAML document is ignored", false})
		}
	case !errors.Is(err, io.EOF):
		issues = append(issues, Issue{Pos{errLine(err), 1}, "a second YAML document is ignored", false})
	}
	d := &decoder{}
	v := d.value(root)
	issues = append(issues, d.issues...)
	for _, is := range issues {
		if is.Fatal {
			return nil, issues
		}
	}
	return &Doc{File: file, Root: root, Value: v}, issues
}

// errText returns yaml.v3's message without its `yaml: ` and `line N: ` prefixes, which the position carries.
func errText(err error) string {
	return lineRe.ReplaceAllString(strings.TrimPrefix(err.Error(), "yaml: "), "")
}

var lineRe = regexp.MustCompile(`^line \d+: `)

func errLine(err error) int {
	if m := yamlLineRe.FindStringSubmatch(err.Error()); m != nil {
		n, _ := strconv.Atoi(m[1])
		return n
	}
	return 1
}

type decoder struct {
	issues []Issue
	seen   map[*yaml.Node]bool // mappings already reported, which an alias reaches twice
}

func (d *decoder) report(n *yaml.Node, fatal bool, format string, args ...any) {
	d.issues = append(d.issues, Issue{Pos{n.Line, n.Column}, fmt.Sprintf(format, args...), fatal})
}

func (d *decoder) value(n *yaml.Node) any {
	for n.Kind == yaml.AliasNode && n.Alias != nil {
		n = n.Alias
	}
	switch n.Kind {
	case yaml.MappingNode:
		first := d.checkRepeats(n)
		out := map[string]any{}
		for _, f := range Fields(n) {
			if f.Key.Kind != yaml.ScalarNode {
				if first {
					d.report(f.Key, false, "a key that is a mapping or a list is ignored, with its value")
				}
				continue
			}
			out[f.Key.Value] = d.value(f.Value)
		}
		return out
	case yaml.SequenceNode:
		out := make([]any, 0, len(n.Content))
		for _, c := range n.Content {
			out = append(out, d.value(c))
		}
		return out
	case yaml.ScalarNode:
		return scalar(n)
	}
	return nil
}

// checkRepeats reports a repeated key of the mapping once, and reports whether this is the mapping's first visit.
func (d *decoder) checkRepeats(m *yaml.Node) bool {
	if d.seen == nil {
		d.seen = map[*yaml.Node]bool{}
	}
	if d.seen[m] {
		return false
	}
	d.seen[m] = true
	first := map[string]*yaml.Node{}
	for i := 0; i+1 < len(m.Content); i += 2 {
		k := m.Content[i]
		if k.Kind != yaml.ScalarNode || isMerge(k) {
			continue
		}
		if f, dup := first[k.Value]; dup {
			d.report(k, true, "the key %q repeats the key at line %d, column %d", k.Value, f.Line, f.Column)
			continue
		}
		first[k.Value] = k
	}
	return true
}

func scalar(n *yaml.Node) any {
	switch n.ShortTag() {
	case "!!null":
		return nil
	case "!!bool":
		b, err := strconv.ParseBool(n.Value)
		if err != nil { // YAML 1.1 spellings such as yes, which yaml.v3 reads as a string unless it resolves a bool
			var v bool
			if n.Decode(&v) == nil {
				return v
			}
			return n.Value
		}
		return b
	case "!!int":
		s := strings.ReplaceAll(n.Value, "_", "")
		if i, err := strconv.ParseInt(s, 0, 64); err == nil {
			return json.Number(strconv.FormatInt(i, 10))
		}
		if u, err := strconv.ParseUint(s, 0, 64); err == nil {
			return json.Number(strconv.FormatUint(u, 10))
		}
		return n.Value
	case "!!float":
		s := strings.ReplaceAll(n.Value, "_", "")
		f, err := strconv.ParseFloat(s, 64)
		if err != nil || math.IsInf(f, 0) || math.IsNaN(f) {
			return n.Value
		}
		return json.Number(strconv.FormatFloat(f, 'g', -1, 64))
	}
	return n.Value // a string, a timestamp or a binary scalar: the text as written
}

func isMerge(k *yaml.Node) bool { return k.Kind == yaml.ScalarNode && k.ShortTag() == "!!merge" }

// Field is one entry of a mapping.
type Field struct{ Key, Value *yaml.Node }

// Fields returns a mapping's effective entries in order, with merge keys applied and aliases resolved. A merged entry
// stands where its merge key stands, unless the mapping's own keys, or an earlier merge, define the name.
func Fields(m *yaml.Node) []Field {
	m = resolve(m)
	if m == nil || m.Kind != yaml.MappingNode {
		return nil
	}
	own := map[string]bool{}
	for i := 0; i+1 < len(m.Content); i += 2 {
		if k := m.Content[i]; k.Kind == yaml.ScalarNode && !isMerge(k) {
			own[k.Value] = true
		}
	}
	var out []Field
	have := map[string]bool{}
	var add func(m *yaml.Node, depth int)
	add = func(m *yaml.Node, depth int) {
		for i := 0; i+1 < len(m.Content); i += 2 {
			k, v := m.Content[i], m.Content[i+1]
			if isMerge(k) && depth < 8 {
				v = resolve(v)
				switch {
				case v.Kind == yaml.MappingNode:
					add(v, depth+1)
				case v.Kind == yaml.SequenceNode:
					for _, e := range v.Content {
						if e = resolve(e); e.Kind == yaml.MappingNode {
							add(e, depth+1)
						}
					}
				}
				continue
			}
			if depth == 0 {
				out = append(out, Field{k, v})
				have[keyText(k)] = true
				continue
			}
			if name := keyText(k); k.Kind != yaml.ScalarNode || (!own[name] && !have[name]) {
				out = append(out, Field{k, v})
				have[name] = true
			}
		}
	}
	add(m, 0)
	return out
}

func keyText(k *yaml.Node) string {
	if k.Kind == yaml.ScalarNode {
		return k.Value
	}
	return ""
}

func resolve(n *yaml.Node) *yaml.Node {
	for n != nil && n.Kind == yaml.AliasNode && n.Alias != nil {
		n = n.Alias
	}
	return n
}

// Resolve returns the node an alias names, or the node itself.
func Resolve(n *yaml.Node) *yaml.Node { return resolve(n) }

// Locate follows an instance location, such as ["scenes", "2", "visual", "steps", "1"], through the tree and returns
// the deepest node it reaches and the key that names it (nil for a list item or the root).
func Locate(root *yaml.Node, loc []string) (node, key *yaml.Node) {
	node = root
	for _, seg := range loc {
		n := resolve(node)
		var next, nk *yaml.Node
		switch n.Kind {
		case yaml.MappingNode:
			for _, f := range Fields(n) {
				if f.Key.Kind == yaml.ScalarNode && f.Key.Value == seg {
					next, nk = f.Value, f.Key
					break
				}
			}
		case yaml.SequenceNode:
			if i, err := strconv.Atoi(seg); err == nil && i >= 0 && i < len(n.Content) {
				next = n.Content[i]
			}
		}
		if next == nil {
			break
		}
		node, key = next, nk
	}
	return node, key
}

// Value returns the field's value in a mapping, alias resolved, or nil.
func Value(m *yaml.Node, name string) *yaml.Node {
	for _, f := range Fields(m) {
		if f.Key.Kind == yaml.ScalarNode && f.Key.Value == name {
			return resolve(f.Value)
		}
	}
	return nil
}

// Key returns the key node of a field in a mapping, or nil.
func Key(m *yaml.Node, name string) *yaml.Node {
	for _, f := range Fields(m) {
		if f.Key.Kind == yaml.ScalarNode && f.Key.Value == name {
			return f.Key
		}
	}
	return nil
}

// JSON writes a YAML document as JSON indented by two spaces, with its keys in the order the YAML writes them and a
// final newline: the form in which the schemas are published (D1).
func JSON(data []byte) ([]byte, error) {
	var doc yaml.Node
	if err := yaml.Unmarshal(data, &doc); err != nil {
		return nil, err
	}
	if len(doc.Content) == 0 {
		return nil, errors.New("empty document")
	}
	var b bytes.Buffer
	if err := writeJSON(&b, doc.Content[0], 0); err != nil {
		return nil, err
	}
	b.WriteByte('\n')
	return b.Bytes(), nil
}

func jsonString(s string) string {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	enc.Encode(s)
	return strings.TrimSuffix(b.String(), "\n")
}

func writeJSON(b *bytes.Buffer, n *yaml.Node, depth int) error {
	n = resolve(n)
	ind := strings.Repeat("  ", depth+1)
	end := strings.Repeat("  ", depth)
	switch n.Kind {
	case yaml.MappingNode:
		fs := Fields(n)
		if len(fs) == 0 {
			b.WriteString("{}")
			return nil
		}
		b.WriteString("{\n")
		for i, f := range fs {
			b.WriteString(ind + jsonString(f.Key.Value) + ": ")
			if err := writeJSON(b, f.Value, depth+1); err != nil {
				return err
			}
			if i < len(fs)-1 {
				b.WriteByte(',')
			}
			b.WriteByte('\n')
		}
		b.WriteString(end + "}")
	case yaml.SequenceNode:
		if len(n.Content) == 0 {
			b.WriteString("[]")
			return nil
		}
		b.WriteString("[\n")
		for i, c := range n.Content {
			b.WriteString(ind)
			if err := writeJSON(b, c, depth+1); err != nil {
				return err
			}
			if i < len(n.Content)-1 {
				b.WriteByte(',')
			}
			b.WriteByte('\n')
		}
		b.WriteString(end + "]")
	case yaml.ScalarNode:
		switch v := scalar(n).(type) {
		case nil:
			b.WriteString("null")
		case bool:
			b.WriteString(strconv.FormatBool(v))
		case json.Number:
			b.WriteString(string(v))
		case string:
			b.WriteString(jsonString(v))
		}
	default:
		return fmt.Errorf("unsupported node at line %d", n.Line)
	}
	return nil
}

// Items returns the items of a sequence node, aliases resolved; nil for anything else.
func Items(n *yaml.Node) []*yaml.Node {
	n = resolve(n)
	if n == nil || n.Kind != yaml.SequenceNode {
		return nil
	}
	out := make([]*yaml.Node, len(n.Content))
	for i, c := range n.Content {
		out[i] = resolve(c)
	}
	return out
}
