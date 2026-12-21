package brief

import (
	"fmt"
	"strings"

	"github.com/nbyoung/tudeo/internal/lang"
)

// Field is one row of a brief's field table: the schema's facts and the prompt's guidance.
type Field struct {
	lang.Field
	Guide string
}

// Fields returns the rows for the paths a prompt names, in its order; a path that no schema describes is an error.
// schema is a name that lang.Describe takes, such as "piece" or "visual/text".
func Fields(schema string, paths []string) ([]Field, error) {
	described := lang.Describe(schema)
	if described == nil {
		return nil, fmt.Errorf("no schema %q describes any field", schema)
	}
	var out []Field
	for _, p := range paths {
		found := false
		for _, f := range described {
			if f.Path == p {
				out = append(out, Field{Field: f})
				found = true
				break
			}
		}
		if !found {
			return nil, fmt.Errorf("the %s schema describes no field %q", schema, p)
		}
	}
	return out, nil
}

// named is a field that a prompt names, in the order the prompt names it.
type named struct{ Schema, Path, Guide string }

// cell makes text safe inside a table cell.
func cell(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	return strings.ReplaceAll(s, "|", `\|`)
}

// fieldRow returns the table row of a named field, taking its type and description from the schema (D11).
func fieldRow(schema, path, guide string) (string, error) {
	fs, err := Fields(schema, []string{path})
	if err != nil {
		return "", err
	}
	f := fs[0]
	desc := f.Description
	if desc == "" {
		desc = "—"
	}
	return fmt.Sprintf("| `%s` | %s | %s | %s |", f.Path, f.Type, cell(desc), cell(guide)), nil
}
