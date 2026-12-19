package lang

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/nbyoung/tudeo/internal/piece"
	"gopkg.in/yaml.v3"
)

// Report is the outcome of a check.
type Report struct {
	Root      string // the workspace root as displayed, "" outside a workspace
	Programme string // the programme's name
	Language  int    // the language version the check read
	Files     int    // the files read
	Findings  []Finding
}

// Count returns the number of findings of a severity.
func (r Report) Count(s Severity) int {
	n := 0
	for _, f := range r.Findings {
		if f.Sev == s {
			n++
		}
	}
	return n
}

// file is one workspace file as the check reads it.
type file struct {
	path string // as displayed
	rel  string // slash path from the workspace root
	kind Kind
	p    *Parsed
	name string // the first key's value
}

// KindOf returns the kind of a workspace file by its place and suffix (M4); ok is false for a file the languages do
// not name.
func KindOf(rel string) (Kind, bool) {
	rel = filepath.ToSlash(rel)
	base := filepath.Base(rel)
	if !strings.HasSuffix(base, ".yaml") {
		return "", false
	}
	switch {
	case rel == "programme.yaml":
		return Programme, true
	case strings.HasPrefix(rel, "motifs/") && strings.Count(rel, "/") == 1:
		switch {
		case strings.HasSuffix(base, ".brand.yaml"):
			return Brand, true
		case strings.HasSuffix(base, ".theme.yaml"):
			return Theme, true
		}
	case strings.HasPrefix(rel, "series/") && strings.Count(rel, "/") == 1:
		return Series, true
	case strings.HasPrefix(rel, "pieces/"):
		switch {
		case strings.HasSuffix(base, ".audit.yaml"):
			return Audit, true
		case strings.HasSuffix(base, ".takes.yaml"):
			return Takes, true
		}
		return Piece, true
	}
	return "", false
}

// FindRoot returns the nearest directory, from dir upward, that holds programme.yaml.
func FindRoot(dir string) (string, bool) {
	dir, _ = filepath.Abs(dir)
	for {
		if st, err := os.Stat(filepath.Join(dir, "programme.yaml")); err == nil && !st.IsDir() {
			return dir, true
		}
		up := filepath.Dir(dir)
		if up == dir {
			return "", false
		}
		dir = up
	}
}

// Check reads the workspace at root and returns its findings in file and document order. Files, when given, are paths
// whose findings the report keeps; every file is still read, so that references resolve. display is the path the
// findings name the root by ("." when the caller stands in the root).
func Check(root, display string, only []string) Report {
	r := Report{Root: display, Language: Version}
	disp := func(rel string) string { return filepath.ToSlash(filepath.Clean(filepath.Join(display, rel))) }
	add := func(fs ...Finding) { r.Findings = append(r.Findings, fs...) }

	progPath := filepath.Join(root, "programme.yaml")
	data, err := os.ReadFile(progPath)
	if err != nil {
		add(Finding{File: disp("programme.yaml"), Line: 1, Col: 1, Sev: Error, Msg: err.Error()})
		return r
	}
	r.Files = 1
	prog, bad := Parse(disp("programme.yaml"), data)
	if bad != nil {
		add(*bad)
		return r
	}
	// An unknown language is an error and stops the check: the other files' meaning is unknown (M2, M3).
	if lang := valueNode(prog.Root, "language"); lang == nil || lang.Value != strconv.Itoa(Version) {
		fs := Validate(disp("programme.yaml"), "programme", prog)
		var keep []Finding
		for _, f := range fs {
			if f.Sev == Error {
				keep = append(keep, f)
			}
		}
		if len(keep) == 0 {
			keep = []Finding{{File: disp("programme.yaml"), Line: prog.Root.Line, Col: prog.Root.Column, Sev: Error, Msg: "no readable language"}}
		}
		add(keep...)
		return r
	}
	if n := valueNode(prog.Root, "programme"); n != nil {
		r.Programme = n.Value
	}

	files := []*file{{path: disp("programme.yaml"), rel: "programme.yaml", kind: Programme, p: prog}}
	files[0].name = r.Programme
	for _, dir := range []string{"motifs", "series", "pieces"} {
		var rels []string
		filepath.WalkDir(filepath.Join(root, dir), func(p string, d os.DirEntry, err error) error {
			if err == nil && !d.IsDir() && strings.HasSuffix(d.Name(), ".yaml") {
				rel, _ := filepath.Rel(root, p)
				rels = append(rels, filepath.ToSlash(rel))
			}
			return nil
		})
		sort.Strings(rels)
		for _, rel := range rels {
			fl := &file{path: disp(rel), rel: rel}
			k, ok := KindOf(rel)
			if !ok {
				add(Finding{File: fl.path, Line: 1, Col: 1, Sev: Warning, Msg: "not a brand or a theme file (.brand.yaml, .theme.yaml); ignored"})
				continue
			}
			fl.kind = k
			r.Files++
			b, err := os.ReadFile(filepath.Join(root, rel))
			if err != nil {
				add(Finding{File: fl.path, Line: 1, Col: 1, Sev: Error, Msg: err.Error()})
				continue
			}
			files = append(files, fl)
			if k == Piece {
				add(checkPiece(fl, b)...)
				continue
			}
			var bad *Finding
			if fl.p, bad = Parse(fl.path, b); bad != nil {
				if k == Audit || k == Takes { // a malformed record is a warning (M3)
					bad.Sev = Warning
				}
				add(*bad)
				continue
			}
			f := Validate(fl.path, string(k), fl.p)
			if k == Audit || k == Takes {
				for i := range f {
					f[i].Sev = Warning
				}
			}
			add(f...)
			if first := firstKey(fl.p.Root); first != nil {
				fl.name = first.Value
			}
		}
	}
	add(checkRefs(files)...)
	r.Findings = finish(r.Findings, only, display)
	return r
}

// CheckPiece checks a piece file read outside a workspace: language 1 is assumed and only the file's own findings
// appear, with the series and the sources unresolvable.
func CheckPiece(path string) Report {
	r := Report{Language: Version, Files: 1}
	b, err := os.ReadFile(path)
	if err != nil {
		r.Findings = []Finding{{File: path, Line: 1, Col: 1, Sev: Error, Msg: err.Error()}}
		return r
	}
	fl := &file{path: path, rel: "pieces/" + filepath.Base(path), kind: Piece}
	r.Findings = checkPiece(fl, b)
	if fl.p != nil {
		if s := valueNode(fl.p.Root, "series"); s != nil {
			r.Findings = append(r.Findings, Finding{File: path, Line: s.Line, Col: s.Column, Sev: Warning,
				Msg: fmt.Sprintf("series: no workspace holds series %s", s.Value)})
		}
	}
	r.Findings = finish(r.Findings, nil, "")
	return r
}

// CheckConfig reads the machine configuration at path, if it exists.
func CheckConfig(path string) []Finding {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	p, bad := Parse(path, b)
	if bad != nil {
		return []Finding{*bad}
	}
	return Validate(path, "config", p)
}

var errPosRe = regexp.MustCompile(`^(.*?):(\d+):(\d+): (.*)$`)

// checkPiece validates a piece. The cut's own reader (piece.Parse) supplies the errors, so that check and cut agree on
// what stops a cut; the schemas supply the warnings.
func checkPiece(fl *file, data []byte) []Finding {
	p, bad := Parse(fl.path, data)
	if bad != nil {
		return []Finding{*bad}
	}
	fl.p = p
	if n := valueNode(p.Root, "piece"); n != nil {
		fl.name = n.Value
	}
	var out []Finding
	cut, _, err := piece.Parse(data, fl.path)
	if err != nil {
		if m := errPosRe.FindStringSubmatch(err.Error()); m != nil {
			line, _ := strconv.Atoi(m[2])
			col, _ := strconv.Atoi(m[3])
			f := Finding{File: fl.path, Line: line, Col: col, Sev: Error, Msg: m[4]}
			if strings.HasPrefix(m[4], "the piece has no `scenes`") || strings.HasPrefix(m[4], "`scenes` is empty") {
				f.Sev, f.Msg = Note, "a stub: the piece has no scenes yet, so tudeo cut has nothing to cut"
			}
			out = append(out, f)
		} else {
			out = append(out, Finding{File: fl.path, Line: 1, Col: 1, Sev: Error, Msg: err.Error()})
		}
	}
	for _, f := range Validate(fl.path, "piece", p) {
		if f.Sev == Error && strings.Contains(f.Msg, `missing field "id"`) {
			continue // piece.Parse reports it
		}
		out = append(out, f)
	}
	if cut != nil {
		for _, s := range cut.Scenes {
			if len(strings.Fields(piece.Speech(s.Narration))) == 0 {
				out = append(out, Finding{File: fl.path, Line: s.NarrPos.Line, Col: s.NarrPos.Col, Sev: Warning,
					Msg: fmt.Sprintf("scene %s has no narration to speak; it is silent and holds for its pad", s.ID)})
			}
		}
	}
	return out
}

// finish drops a warning at the position of an error, drops findings outside only, and orders what remains by file
// and position.
func finish(fs []Finding, only []string, display string) []Finding {
	errAt := map[string]bool{}
	for _, f := range fs {
		if f.Sev == Error {
			errAt[fmt.Sprintf("%s:%d:%d", f.File, f.Line, f.Col)] = true
		}
	}
	want := map[string]bool{}
	for _, o := range only {
		want[filepath.ToSlash(filepath.Clean(o))] = true
	}
	var out []Finding
	for _, f := range fs {
		if f.Sev == Warning && errAt[fmt.Sprintf("%s:%d:%d", f.File, f.Line, f.Col)] {
			continue
		}
		if len(want) > 0 && !want[f.File] {
			continue
		}
		out = append(out, f)
	}
	sort.SliceStable(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if a.File != b.File {
			return a.File < b.File
		}
		return a.Line < b.Line || a.Line == b.Line && a.Col < b.Col
	})
	return out
}

func firstKey(m *yaml.Node) *yaml.Node {
	if m.Kind == yaml.MappingNode && len(m.Content) >= 2 {
		return m.Content[1]
	}
	return m
}
