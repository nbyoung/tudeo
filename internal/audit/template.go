package audit

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/nbyoung/tudeo/internal/lang"
)

// template returns the findings file prefilled from the brief (D7).
func findingsTemplate(st *state, record *Record) string {
	var b strings.Builder
	w := func(format string, args ...any) { fmt.Fprintf(&b, format, args...) }
	w("# yaml-language-server: $schema=%s\n", schemaID("findings"))
	w("piece: %s\n", st.Piece)
	w("brief: %s\n", st.Brief)
	w("model: <your model's identifier>\n")
	w("sources:\n")
	for _, s := range st.Sources {
		var files []string
		seen := map[string]bool{}
		for _, f := range s.Files {
			if f.Skipped == "" && !seen[f.Path] {
				seen[f.Path] = true
				files = append(files, f.Path)
			}
		}
		w("  - id: %s\n", s.ID)
		if s.Cited != "" {
			w("    cited: \"%s\"\n", short(s.Cited))
		}
		w("    read: \"%s\"\n", short(s.Read))
		w("    paths: []   # exported: %s\n", strings.Join(files, ", "))
	}
	w("findings: []\n")
	id, commit := "<source>", "<commit>"
	if len(st.Sources) > 0 {
		id, commit = st.Sources[0].ID, short(st.Sources[0].Read)
	}
	scene := "<scene>"
	if len(st.Scenes) > 0 {
		scene = st.Scenes[0].ID
	}
	w("# findings:\n")
	w("#   - where: %s\n", scene)
	w("#     kind: imprecise   # changed, tip-only, contradicted, unsupported, imprecise or uncited\n")
	w("#     claim: \"<the piece's words>\"\n")
	w("#     evidence:\n")
	w("#       - { source: %s, commit: \"%s\", path: <path>, lines: 12-18 }\n", id, commit)
	w("#     note: <why the claim falls under its kind>\n")
	w("#     suggestion: <a repair, optional>\n")
	if record != nil && len(record.Findings) > 0 {
		w("previous:\n")
		for _, f := range record.Findings {
			w("  - id: %s\n    answer:   # stands or gone\n", f.ID)
		}
	}
	w("# notes: <what fits no kind, and the claims you could not judge>\n")
	return b.String()
}

func schemaID(name string) string {
	return "https://raw.githubusercontent.com/nbyoung/tudeo/main/schemas/" + fmt.Sprint(lang.Version) + "/" + name + ".schema.json"
}

// writeTemplate writes findings.yaml when the directory holds none, keeps one that names the new brief, and moves one
// that names another brief aside (D2).
func writeTemplate(dir string, st *state, record *Record) (moved string, err error) {
	file := filepath.Join(dir, "findings.yaml")
	data, err := os.ReadFile(file)
	switch {
	case err == nil:
		m := briefLine.FindSubmatch(data)
		if m == nil || string(m[1]) == st.Brief {
			return "", nil
		}
		moved = "findings." + string(m[1]) + ".yaml"
		if err := os.Rename(file, filepath.Join(dir, moved)); err != nil {
			return "", err
		}
	case !os.IsNotExist(err):
		return "", err
	}
	return moved, os.WriteFile(file, []byte(findingsTemplate(st, record)), 0o644)
}
