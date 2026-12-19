package lang

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/santhosh-tekuri/jsonschema/v6"
	"github.com/santhosh-tekuri/jsonschema/v6/kind"
	"golang.org/x/text/language"
	"golang.org/x/text/message"
	"gopkg.in/yaml.v3"
)

// Severity is the kind of a finding (M3).
type Severity string

// The four kinds of finding. This prototype emits no drift, which waits for the source mirror (M9).
const (
	Error   Severity = "error"
	Warning Severity = "warning"
	Drift   Severity = "drift"
	Note    Severity = "note"
)

// Finding is one problem at a position in a file; Line and Col count from 1.
type Finding struct {
	File      string
	Line, Col int
	Sev       Severity
	Msg       string
}

// String returns `<file>:<line>:<column>: <kind>: <message>`, the form of the cut's own warnings.
func (f Finding) String() string {
	return fmt.Sprintf("%s:%d:%d: %s: %s", f.File, f.Line, f.Col, f.Sev, f.Msg)
}

// Parsed is a file read as YAML: the first document's node tree, and its value as the validator sees it.
type Parsed struct {
	Root  *yaml.Node
	Value any
}

var yamlLineRe = regexp.MustCompile(`line (\d+)`)

// Parse reads YAML data. A file that is empty, malformed, not a mapping or not expressible as JSON returns an error
// finding at the position the parser reports.
func Parse(file string, data []byte) (*Parsed, *Finding) {
	var doc yaml.Node
	if err := yaml.NewDecoder(bytes.NewReader(data)).Decode(&doc); err != nil {
		if errors.Is(err, io.EOF) {
			return nil, &Finding{File: file, Line: 1, Col: 1, Sev: Error, Msg: "the file is empty, not a mapping"}
		}
		line := 1
		if m := yamlLineRe.FindStringSubmatch(err.Error()); m != nil {
			line, _ = strconv.Atoi(m[1])
		}
		return nil, &Finding{File: file, Line: line, Col: 1, Sev: Error, Msg: strings.TrimPrefix(err.Error(), "yaml: ")}
	}
	root := doc.Content[0]
	if root.Kind != yaml.MappingNode {
		return nil, &Finding{File: file, Line: root.Line, Col: root.Column, Sev: Error, Msg: "the file is not a mapping"}
	}
	var v any
	if err := root.Decode(&v); err != nil {
		return nil, &Finding{File: file, Line: root.Line, Col: root.Column, Sev: Error, Msg: err.Error()}
	}
	b, err := json.Marshal(v)
	if err != nil { // such as a mapping with a key that is not text
		return nil, &Finding{File: file, Line: root.Line, Col: root.Column, Sev: Error, Msg: "the file does not read as JSON: " + err.Error()}
	}
	jv, err := jsonschema.UnmarshalJSON(bytes.NewReader(b))
	if err != nil {
		return nil, &Finding{File: file, Line: root.Line, Col: root.Column, Sev: Error, Msg: err.Error()}
	}
	return &Parsed{Root: root, Value: jv}, nil
}

var printer = message.NewPrinter(language.English)

// Validate checks a parsed file against the schema of a name and returns each violation at its position in the file.
// A violation is a warning, since a cut can proceed; the few that the cut itself refuses are errors (M3).
func Validate(file, schemaName string, p *Parsed) []Finding {
	sch, err := schemaFor(schemaName)
	if err != nil {
		return []Finding{{File: file, Line: 1, Col: 1, Sev: Error, Msg: err.Error()}}
	}
	err = sch.Validate(p.Value)
	if err == nil {
		return nil
	}
	var ve *jsonschema.ValidationError
	if !errors.As(err, &ve) {
		return []Finding{{File: file, Line: 1, Col: 1, Sev: Error, Msg: err.Error()}}
	}
	var leaves []*jsonschema.ValidationError
	var walk func(*jsonschema.ValidationError)
	walk = func(e *jsonschema.ValidationError) {
		if len(e.Causes) == 0 {
			leaves = append(leaves, e)
			return
		}
		for _, c := range e.Causes {
			walk(c)
		}
	}
	walk(ve)
	var out []Finding
	seen := map[string]bool{}
	for _, e := range leaves {
		for _, f := range describe(file, p.Root, e) {
			if k := fmt.Sprint(f); !seen[k] {
				seen[k] = true
				out = append(out, f)
			}
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		return out[i].Line < out[j].Line || out[i].Line == out[j].Line && out[i].Col < out[j].Col
	})
	return out
}

// describe turns one violation into findings at the key or value that the violation names.
func describe(file string, root *yaml.Node, e *jsonschema.ValidationError) []Finding {
	loc := e.InstanceLocation
	node, _ := locate(root, loc)
	at := func(n *yaml.Node, sev Severity, format string, args ...any) Finding {
		return Finding{File: file, Line: n.Line, Col: n.Column, Sev: sev, Msg: pathPrefix(root, loc) + fmt.Sprintf(format, args...)}
	}
	switch k := e.ErrorKind.(type) {
	case *kind.AdditionalProperties:
		var out []Finding
		for _, name := range k.Properties {
			kn := keyNode(node, name)
			out = append(out, at(kn, Warning, "unknown field %q ignored", name))
		}
		return out
	case *kind.Required:
		var out []Finding
		for _, name := range k.Missing {
			sev := Warning
			switch {
			case len(loc) == 0 && name == "language":
				sev = Error
			case len(loc) == 2 && loc[0] == "scenes" && name == "id":
				sev = Error
			}
			out = append(out, at(node, sev, "missing field %q", name))
		}
		return out
	case *kind.Const:
		if len(loc) == 1 && loc[0] == "language" {
			return []Finding{at(node, Error, "language %s is not a language this tudeo reads (%d)", node.Value, Version)}
		}
	case *kind.Pattern:
		if len(loc) > 0 && loc[len(loc)-1] == "commit" {
			return []Finding{at(node, Warning, "commit %q is a branch or tag, not 7 to 40 hexadecimal digits; check measures no drift for it", node.Value)}
		}
		return []Finding{at(node, Warning, "%q does not match the pattern %s", node.Value, k.Want)}
	case *kind.Enum:
		return []Finding{at(node, Warning, "%q is not allowed: %s", node.Value, k.LocalizedString(printer))}
	}
	return []Finding{at(node, Warning, "%s", e.ErrorKind.LocalizedString(printer))}
}

// pathPrefix names where a finding lies, as `scene <id>: ` and the path below it, or the path alone.
func pathPrefix(root *yaml.Node, loc []string) string {
	if len(loc) == 0 {
		return ""
	}
	rest := loc
	prefix := ""
	if loc[0] == "scenes" && len(loc) >= 2 {
		if sn, _ := locate(root, loc[:2]); sn != nil && sn.Kind == yaml.MappingNode {
			if id := valueNode(sn, "id"); id != nil {
				prefix = "scene " + id.Value
			}
		}
		rest = loc[2:]
		if len(rest) > 0 && rest[0] == "visual" {
			rest = rest[1:]
			if prefix != "" {
				prefix += ": visual"
			}
		}
	}
	p := joinPath(rest)
	switch {
	case prefix != "" && p != "":
		return prefix + ": " + p + ": "
	case prefix != "":
		return prefix + ": "
	case p != "":
		return p + ": "
	}
	return ""
}

func joinPath(loc []string) string {
	var sb strings.Builder
	for _, s := range loc {
		if _, err := strconv.Atoi(s); err == nil {
			sb.WriteString("[" + s + "]")
			continue
		}
		if sb.Len() > 0 {
			sb.WriteString(".")
		}
		sb.WriteString(s)
	}
	return sb.String()
}

// locate follows a JSON location through a YAML tree and returns the deepest node it reaches, with the key node that
// names it in a mapping (nil for a sequence's item or the root).
func locate(root *yaml.Node, loc []string) (node, key *yaml.Node) {
	node = root
	for _, seg := range loc {
		n := resolve(node)
		var next, nk *yaml.Node
		switch n.Kind {
		case yaml.MappingNode:
			for i := 0; i+1 < len(n.Content); i += 2 {
				if n.Content[i].Value == seg {
					next, nk = n.Content[i+1], n.Content[i]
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

func resolve(n *yaml.Node) *yaml.Node {
	for n.Kind == yaml.AliasNode && n.Alias != nil {
		n = n.Alias
	}
	return n
}

// keyNode returns the key of a field in a mapping, or the mapping itself when the key is absent.
func keyNode(m *yaml.Node, name string) *yaml.Node {
	m = resolve(m)
	for i := 0; i+1 < len(m.Content); i += 2 {
		if m.Content[i].Value == name {
			return m.Content[i]
		}
	}
	return m
}

// valueNode returns the value of a field in a mapping, or nil.
func valueNode(m *yaml.Node, name string) *yaml.Node {
	m = resolve(m)
	if m.Kind != yaml.MappingNode {
		return nil
	}
	for i := 0; i+1 < len(m.Content); i += 2 {
		if m.Content[i].Value == name {
			return resolve(m.Content[i+1])
		}
	}
	return nil
}
