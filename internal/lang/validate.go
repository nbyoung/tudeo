package lang

import (
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/nbyoung/tudeo/internal/yamlx"
	"github.com/santhosh-tekuri/jsonschema/v6"
	"github.com/santhosh-tekuri/jsonschema/v6/kind"
	"gopkg.in/yaml.v3"
)

// Default effect of a violation that the schema states none for (D3).
const defaultEffect = "it is ignored"

// Validate checks a decoded file against the schema of a name and returns each violation as a finding at its position
// in the file, worded by D12 from the schema's own annotations. A violation is a warning: only the decoder and Go
// make errors (D12). The findings come in file order.
func Validate(file, schemaName string, d *yamlx.Doc) []Finding {
	sch, err := schemaFor(schemaName)
	if err != nil {
		return []Finding{{File: file, Line: 1, Col: 1, Sev: Error, Msg: err.Error()}}
	}
	err = sch.Validate(d.Value)
	if err == nil {
		return nil
	}
	var ve *jsonschema.ValidationError
	if !errors.As(err, &ve) {
		return []Finding{{File: file, Line: 1, Col: 1, Sev: Error, Msg: err.Error()}}
	}
	var out []Finding
	seen := map[string]bool{}
	var walk func(e *jsonschema.ValidationError, chain []*jsonschema.ValidationError)
	walk = func(e *jsonschema.ValidationError, chain []*jsonschema.ValidationError) {
		// The validator builds instance locations on shared slices, which a sibling's evaluation can overwrite; a
		// location begins with its parent's, so it takes the parent's copy.
		if n := len(chain); n > 0 {
			if pl := chain[n-1].InstanceLocation; len(e.InstanceLocation) >= len(pl) {
				e.InstanceLocation = append(append([]string(nil), pl...), e.InstanceLocation[len(pl):]...)
			}
		}
		chain = append(chain[:len(chain):len(chain)], e)
		_, anyOf := e.ErrorKind.(*kind.AnyOf)
		_, oneOf := e.ErrorKind.(*kind.OneOf)
		_, propNames := e.ErrorKind.(*kind.PropertyNames)
		if len(e.Causes) == 0 || anyOf || oneOf || propNames {
			for _, f := range describe(file, d.Root, chain) {
				if k := fmt.Sprintf("%v|%d:%d|%s", f.Loc, f.Line, f.Col, f.Msg); !seen[k] {
					seen[k] = true
					out = append(out, f)
				}
			}
			return
		}
		for _, c := range e.Causes {
			walk(c, chain)
		}
	}
	walk(ve, nil)
	out = dedupeKinds(out)
	sortFindings(out)
	return out
}

// dedupeKinds keeps the first finding of a message form at one place, so that a value that two schemas reject reads
// once.
func dedupeKinds(fs []Finding) []Finding {
	var out []Finding
	seen := map[string]bool{}
	for _, f := range fs {
		k := fmt.Sprintf("%v|%d:%d|%s", f.Loc, f.Line, f.Col, strings.SplitN(f.Msg, ";", 2)[0])
		if seen[k] {
			continue
		}
		seen[k] = true
		out = append(out, f)
	}
	return out
}

// annotation returns an annotation of the schema at a url, or "".
func annotation(url, key string) string {
	if s, ok := schemaAt(url).(map[string]any); ok {
		v, _ := s[key].(string)
		return v
	}
	return ""
}

// schemaAt returns the schema value at `<$id>#<json pointer>`.
func schemaAt(url string) any {
	schemaFor("common") // compiles the schemas once, which fills rawDocs
	base, ptr, _ := strings.Cut(url, "#")
	v := rawDocs[base]
	for _, seg := range strings.Split(ptr, "/") {
		if seg == "" {
			continue
		}
		seg = strings.ReplaceAll(strings.ReplaceAll(seg, "~1", "/"), "~0", "~")
		switch t := v.(type) {
		case map[string]any:
			v = t[seg]
		case []any:
			i, err := strconv.Atoi(seg)
			if err != nil || i < 0 || i >= len(t) {
				return nil
			}
			v = t[i]
		default:
			return nil
		}
	}
	return v
}

// nearest returns the annotation that the nearest schema states, walking from the violation up through the schemas
// that reach the same value.
func nearest(chain []*jsonschema.ValidationError, key string) string {
	leaf := chain[len(chain)-1]
	for i := len(chain) - 1; i >= 0; i-- {
		if !sameLoc(chain[i].InstanceLocation, leaf.InstanceLocation) {
			break
		}
		if s := annotation(chain[i].SchemaURL, key); s != "" {
			return s
		}
	}
	return ""
}

func sameLoc(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// propertyNames returns the properties that the schema at a url names, in the order the schema writes them.
func propertyNames(url string) []string {
	s, _ := schemaAt(url).(map[string]any)
	props, _ := s["properties"].(map[string]any)
	// The published JSON is a map; the order of the YAML comes from the source.
	var names []string
	for _, n := range orderedKeys(url) {
		if _, ok := props[n]; ok {
			names = append(names, n)
		}
	}
	return names
}

// orderedKeys returns the keys of the `properties` of the schema at a url in the order of the YAML source.
func orderedKeys(url string) []string {
	base, ptr, _ := strings.Cut(url, "#")
	name := strings.TrimSuffix(strings.TrimPrefix(base, idPrefix), ".schema.json")
	b, err := SchemaYAML(name)
	if err != nil {
		return nil
	}
	var doc yaml.Node
	if yaml.Unmarshal(b, &doc) != nil || len(doc.Content) == 0 {
		return nil
	}
	n := doc.Content[0]
	for _, seg := range strings.Split(ptr, "/") {
		if seg == "" || n == nil {
			continue
		}
		seg = strings.ReplaceAll(strings.ReplaceAll(seg, "~1", "/"), "~0", "~")
		n = yamlx.Resolve(n)
		switch n.Kind {
		case yaml.MappingNode:
			n = yamlx.Value(n, seg)
		case yaml.SequenceNode:
			i, err := strconv.Atoi(seg)
			if err != nil || i < 0 || i >= len(n.Content) {
				return nil
			}
			n = n.Content[i]
		}
	}
	if n == nil {
		return nil
	}
	props := yamlx.Value(n, "properties")
	var out []string
	if props != nil {
		for _, f := range yamlx.Fields(props) {
			out = append(out, f.Key.Value)
		}
	}
	return out
}

const idPrefix = "https://raw.githubusercontent.com/nbyoung/tudeo/main/schemas/1/"

// describe turns one violation into findings at the key or value that the violation names (D12).
func describe(file string, root *yaml.Node, chain []*jsonschema.ValidationError) []Finding {
	e := chain[len(chain)-1]
	loc := e.InstanceLocation
	node, _ := yamlx.Locate(root, loc)
	expect := nearest(chain, "x-tudeo-expect")
	effect := nearest(chain, "x-tudeo-effect")
	at := func(n *yaml.Node, sev Severity, format string, args ...any) Finding {
		return Finding{File: file, Line: n.Line, Col: n.Column, Sev: sev, Loc: loc,
			Msg: where(root, loc) + fmt.Sprintf(format, args...)}
	}
	follows := func(eff string) string {
		if eff == "" {
			eff = defaultEffect
		}
		return "; " + eff
	}
	switch k := e.ErrorKind.(type) {
	case *kind.AdditionalProperties:
		var out []Finding
		known := propertyNames(e.SchemaURL)
		for _, name := range k.Properties {
			kn := yamlx.Key(node, name)
			if kn == nil {
				kn = node
			}
			msg := fmt.Sprintf("unknown field %q ignored", name)
			if g := suggest(name, known); g != "" {
				msg += fmt.Sprintf(" (did you mean %q?)", g)
			}
			f := at(kn, Warning, "%s", msg)
			f.Loc = append(append([]string(nil), loc...), name)
			out = append(out, f)
		}
		return out
	case *kind.Required:
		var out []Finding
		for _, name := range k.Missing {
			eff := annotation(e.SchemaURL+"/properties/"+name, "x-tudeo-effect")
			out = append(out, at(node, Warning, "missing field %q%s", name, follows(eff)))
		}
		return out
	case *kind.PropertyNames:
		kn := yamlx.Key(node, k.Property)
		if kn == nil {
			kn = node
		}
		if len(e.Causes) > 0 {
			sub := append(append([]*jsonschema.ValidationError(nil), chain...), e.Causes[0])
			for len(sub[len(sub)-1].Causes) > 0 {
				sub = append(sub, sub[len(sub)-1].Causes[0])
			}
			if x := annotationOf(sub, "x-tudeo-expect"); x != "" {
				expect = x
			}
		}
		return []Finding{at(kn, Warning, "the key %q is not %s%s", k.Property, orText(expect), follows(effect))}
	case *kind.DependentRequired:
		return []Finding{at(node, Warning, "%s needs %s%s", strings.Join(quoteAll([]string{k.Prop}), ""), strings.Join(quoteAll(k.Missing), ", "), follows(effect))}
	case *kind.Enum:
		vals := make([]string, len(k.Want))
		for i, w := range k.Want {
			vals[i] = fmt.Sprint(w)
		}
		if expect == "" {
			expect = "one of " + strings.Join(vals, ", ")
		}
		hint := ""
		if g := suggest(node.Value, vals); g != "" && node.Kind == yaml.ScalarNode {
			hint = fmt.Sprintf(" (did you mean %q?)", g)
		}
		return []Finding{at(node, Warning, "%s is not %s%s%s", valueText(node), expect, hint, follows(effect))}
	case *kind.MinItems, *kind.MaxItems, *kind.MinProperties, *kind.MaxProperties, *kind.Not:
		return []Finding{at(node, Warning, "%s%s", orText(expect), follows(effect))}
	case *kind.Type:
		msg := fmt.Sprintf("%s is not %s", valueText(node), orText(expectOrType(expect, k)))
		eff := follows(effect)
		if node.Kind == yaml.ScalarNode && node.ShortTag() != "!!str" && node.ShortTag() != "!!null" && wantsString(k) {
			eff += fmt.Sprintf("; quote it: '%s'", strings.ReplaceAll(node.Value, "'", "''"))
		}
		return []Finding{at(node, Warning, "%s%s", msg, eff)}
	case *kind.Pattern, *kind.Const, *kind.AnyOf, *kind.OneOf, *kind.Minimum, *kind.Maximum, *kind.MinLength, *kind.MaxLength:
		return []Finding{at(node, Warning, "%s is not %s%s", valueText(node), orText(expect), follows(effect))}
	}
	return []Finding{at(node, Warning, "%s is not %s%s", valueText(node), orText(expect), follows(effect))}
}

func annotationOf(chain []*jsonschema.ValidationError, key string) string {
	for i := len(chain) - 1; i >= 0; i-- {
		if s := annotation(chain[i].SchemaURL, key); s != "" {
			return s
		}
	}
	return ""
}

func orText(expect string) string {
	if expect == "" {
		return "valid"
	}
	return expect
}

// expectOrType names what a type violation wanted when the schema states no expectation (D3).
func expectOrType(expect string, k *kind.Type) string {
	if expect != "" {
		return expect
	}
	var names []string
	for _, w := range k.Want {
		switch w {
		case "string", "number", "integer":
			names = append(names, "text")
			if w != "string" {
				names[len(names)-1] = "a number"
			}
		case "array":
			names = append(names, "a list")
		case "object":
			names = append(names, "a mapping")
		case "boolean":
			names = append(names, "true or false")
		default:
			names = append(names, w)
		}
	}
	return strings.Join(names, " or ")
}

func wantsString(k *kind.Type) bool {
	for _, w := range k.Want {
		if w == "string" {
			return len(k.Want) == 1
		}
	}
	return false
}

func quoteAll(ss []string) []string {
	out := make([]string, len(ss))
	for i, s := range ss {
		out[i] = strconv.Quote(s)
	}
	return out
}

// valueText returns a scalar quoted as Go's %q writes it, or `a list` or `a mapping`.
func valueText(n *yaml.Node) string {
	n = yamlx.Resolve(n)
	switch n.Kind {
	case yaml.SequenceNode:
		return "a list"
	case yaml.MappingNode:
		return "a mapping"
	}
	return strconv.Quote(n.Value)
}

// where names where a finding lies: `scene <id>: ` for a location in a scene, then the path below it joined as
// `visual.steps[1].wait`; otherwise the path from the file's root, such as `sources[0].commit: `.
func where(root *yaml.Node, loc []string) string {
	if len(loc) == 0 {
		return ""
	}
	prefix := ""
	rest := loc
	if loc[0] == "scenes" && len(loc) >= 2 {
		sn, _ := yamlx.Locate(root, loc[:2])
		sn = yamlx.Resolve(sn)
		prefix = "scenes[" + loc[1] + "]"
		if sn != nil && sn.Kind == yaml.MappingNode {
			if id := yamlx.Value(sn, "id"); id != nil && id.Kind == yaml.ScalarNode && id.Value != "" {
				prefix = "scene " + id.Value
			}
		}
		rest = loc[2:]
	}
	p := joinPath(rest)
	switch {
	case prefix != "" && p != "":
		return prefix + ": " + p + ": "
	case prefix != "":
		return prefix + ": "
	}
	return p + ": "
}

// joinPath joins an instance location as `visual.steps[1].wait`.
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

// suggest names the closest candidate by Damerau–Levenshtein distance, case folded, when the distance is at most 2 and
// under half the name's length; ties go to the first (D12).
func suggest(name string, candidates []string) string {
	best, bestD := "", 3
	lname := strings.ToLower(name)
	for _, c := range candidates {
		d := distance(lname, strings.ToLower(c))
		if d < bestD && d*2 < utf8.RuneCountInString(name) {
			best, bestD = c, d
		}
	}
	return best
}

// distance is the optimal-string-alignment Damerau–Levenshtein distance.
func distance(a, b string) int {
	ra, rb := []rune(a), []rune(b)
	d := make([][]int, len(ra)+1)
	for i := range d {
		d[i] = make([]int, len(rb)+1)
		d[i][0] = i
	}
	for j := range d[0] {
		d[0][j] = j
	}
	for i := 1; i <= len(ra); i++ {
		for j := 1; j <= len(rb); j++ {
			cost := 1
			if ra[i-1] == rb[j-1] {
				cost = 0
			}
			d[i][j] = min(d[i-1][j]+1, d[i][j-1]+1, d[i-1][j-1]+cost)
			if i > 1 && j > 1 && ra[i-1] == rb[j-2] && ra[i-2] == rb[j-1] {
				d[i][j] = min(d[i][j], d[i-2][j-2]+1)
			}
		}
	}
	return d[len(ra)][len(rb)]
}

// sortedKeys returns a map's keys in order.
func sortedKeys[V any](m map[string]V) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
