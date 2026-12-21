package lang

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/nbyoung/tudeo/internal/piece"
	"github.com/nbyoung/tudeo/internal/yamlx"
	"gopkg.in/yaml.v3"
)

// Options govern a check.
type Options struct {
	Files   []string         // the files whose findings to report; nil for all
	Offline bool             // fetch nothing
	Mirrors string           // the mirrors' directory; "" for mirror.Dir()
	Config  string           // the configuration file to report on; "" for none
	Now     func() time.Time // the clock for ages; nil for time.Now
}

// SourceState is one source's line in the report.
type SourceState struct {
	ID, URL string
	Fetched bool      // fetched by this run
	Err     error     // why the fetch failed, or nil
	Age     time.Time // the last successful fetch; zero for no mirror
	Trunk   string    // "" when HEAD names no branch
}

// Report is the outcome of a check.
type Report struct {
	Root      string // the workspace root as displayed; "" outside one
	Programme string
	Language  int
	Files     int // files read
	Findings  []Finding
	Sources   []SourceState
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

// Kind is a kind of file in the Tudeo languages.
type Kind string

// The kinds of file (D4).
const (
	Programme Kind = "programme" // programme.yaml
	Brand     Kind = "brand"     // motifs/<name>.brand.yaml
	Theme     Kind = "theme"     // motifs/<name>.theme.yaml
	Series    Kind = "series"    // series/<name>.yaml
	Piece     Kind = "piece"     // pieces/**/<name>.yaml
	Audit     Kind = "audit"     // pieces/**/<piece>.audit.yaml
	Takes     Kind = "takes"     // pieces/**/<piece>.takes.yaml
	Config    Kind = "config"    // the machine's configuration, outside every workspace
	Findings  Kind = "findings"  // an audit's findings file, which tudeo audit --record reads
)

// Forms lists the visual forms in the order of DESCRIPTION.md § 5. The piece schema's `form` enumeration, the visual
// schemas and the cut's registry follow it (M6).
var Forms = []string{"text", "terminal-static", "terminal-interactive", "vector", "screen-capture", "photograph", "video"}

// KindOf returns the kind of a file by its slash path from the workspace root; ok is false for a path that no kind
// claims.
func KindOf(rel string) (k Kind, ok bool) {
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

// Language returns the language of the workspace at root, or an error finding (D22).
func Language(root string) (int, *Finding) {
	path := filepath.Join(root, "programme.yaml")
	disp := filepath.ToSlash(filepath.Clean(path))
	data, err := os.ReadFile(path)
	if err != nil {
		return 0, &Finding{File: disp, Line: 1, Col: 1, Sev: Error, Msg: err.Error()}
	}
	d, issues := yamlx.Decode(disp, data)
	if d == nil {
		is := issues[0]
		for _, i := range issues {
			if i.Fatal {
				is = i
				break
			}
		}
		return 0, &Finding{File: disp, Line: is.Line, Col: is.Col, Sev: Error, Msg: is.Msg}
	}
	n := yamlx.Value(d.Root, "language")
	if n == nil {
		return 0, &Finding{File: disp, Line: d.Root.Line, Col: d.Root.Column, Sev: Error,
			Msg: fmt.Sprintf("language: missing or not a language this tudeo reads (%d)", Version)}
	}
	v, err := strconv.Atoi(n.Value)
	if n.Kind != yaml.ScalarNode || n.ShortTag() != "!!int" || err != nil || v < 1 {
		return 0, &Finding{File: disp, Line: n.Line, Col: n.Column, Sev: Error,
			Msg: fmt.Sprintf("language: missing or not a language this tudeo reads (%d)", Version)}
	}
	if v > Version {
		return 0, &Finding{File: disp, Line: n.Line, Col: n.Column, Sev: Error,
			Msg: fmt.Sprintf("language %d is newer than this tudeo, which reads %d; upgrade tudeo", v, Version)}
	}
	return v, nil
}

// Check reads the workspace at root, or the piece file named by o.Files when root is "", and returns its report. root is
// the path the findings name the workspace by, such as "." or "../ws". Only a cancelled context returns an error.
func Check(ctx context.Context, root string, o Options) (Report, error) {
	var r Report
	if root == "" {
		r = checkLoose(o)
	} else {
		var err error
		if r, err = checkWorkspace(ctx, root, o); err != nil {
			return r, err
		}
	}
	if o.Config != "" {
		r.Findings = append(r.Findings, ConfigFindings(o.Config)...)
	}
	r.Findings = finish(r.Findings, o.Files)
	return r, ctx.Err()
}

func checkWorkspace(ctx context.Context, root string, o Options) (Report, error) {
	r := Report{Root: root, Language: Version}
	disp := func(rel string) string { return filepath.ToSlash(filepath.Clean(filepath.Join(root, rel))) }
	if _, bad := Language(root); bad != nil {
		r.Findings = []Finding{*bad}
		r.Files = 1
		return r, nil
	}
	w := &wset{root: root, by: map[Kind]map[string]*wfile{}}
	add := func(fs ...Finding) { w.out = append(w.out, fs...) }

	read := func(rel string, k Kind) *wfile {
		f := &wfile{path: disp(rel), rel: rel, kind: k}
		w.files = append(w.files, f)
		r.Files++
		data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
		if err != nil {
			add(Finding{File: f.path, Line: 1, Col: 1, Sev: Error, Msg: err.Error()})
			return f
		}
		record := k == Audit || k == Takes
		if k == Piece {
			var fs []Finding
			f.doc, fs = readPiece(f.path, data)
			add(fs...)
		} else {
			var issues []yamlx.Issue
			f.doc, issues = yamlx.Decode(f.path, data)
			for _, is := range issues {
				sev := Warning
				if is.Fatal && !record {
					sev = Error
				}
				add(Finding{File: f.path, Line: is.Line, Col: is.Col, Sev: sev, Msg: is.Msg})
			}
			if f.doc != nil {
				add(Validate(f.path, string(k), f.doc)...)
			}
		}
		if f.doc == nil {
			return f
		}
		f.annots = annotations(string(k), f.doc)
		switch k {
		case Piece:
			f.name = stem(rel)
			if v := yamlx.Value(f.doc.Root, "piece"); v != nil && v.Kind == yaml.ScalarNode && nameRe.MatchString(v.Value) {
				f.name = v.Value
			}
			for _, s := range yamlx.Items(yamlx.Value(f.doc.Root, "scenes")) {
				if id := yamlx.Value(s, "id"); id != nil && id.Kind == yaml.ScalarNode {
					f.scenes = append(f.scenes, id.Value)
				}
			}
		case Programme:
			f.name = "programme"
		default:
			f.name = stem(rel)
		}
		if w.by[k] == nil {
			w.by[k] = map[string]*wfile{}
		}
		if _, dup := w.by[k][f.name]; !dup {
			w.by[k][f.name] = f
		}
		return f
	}

	w.prog = read("programme.yaml", Programme)
	if w.prog.doc == nil {
		w.prog = nil
	} else {
		w.sources = map[string]string{}
		for _, s := range yamlx.Items(yamlx.Value(w.prog.doc.Root, "sources")) {
			id, u := yamlx.Value(s, "id"), yamlx.Value(s, "url")
			if id != nil && id.Kind == yaml.ScalarNode {
				if _, dup := w.sources[id.Value]; !dup {
					w.sources[id.Value] = ""
					if u != nil && u.Kind == yaml.ScalarNode {
						w.sources[id.Value] = u.Value
					}
				}
			}
		}
	}
	for _, dir := range []string{"motifs", "series", "pieces"} {
		if err := ctx.Err(); err != nil {
			return r, err
		}
		var rels []string
		base := filepath.Join(root, dir)
		filepath.WalkDir(base, func(p string, d os.DirEntry, err error) error {
			if err != nil || d.Type()&os.ModeSymlink != 0 {
				return nil
			}
			if d.IsDir() {
				if p != base && dir != "pieces" {
					return filepath.SkipDir
				}
				return nil
			}
			rel, _ := filepath.Rel(root, p)
			rels = append(rels, filepath.ToSlash(rel))
			return nil
		})
		sort.Strings(rels)
		for _, rel := range rels {
			switch {
			case strings.HasSuffix(rel, ".yml"):
				add(Finding{File: disp(rel), Line: 1, Col: 1, Sev: Warning, Msg: "a .yml file is ignored; rename it to .yaml"})
			case !strings.HasSuffix(rel, ".yaml"):
			default:
				k, ok := KindOf(rel)
				if !ok {
					add(Finding{File: disp(rel), Line: 1, Col: 1, Sev: Warning, Msg: "not a brand or a theme file (.brand.yaml, .theme.yaml); ignored"})
					continue
				}
				read(rel, k)
			}
		}
	}
	w.checkRefs()
	w.checkFiles(mediaRootOf(o.Config))
	r.Findings = w.out
	if w.prog != nil {
		if n := yamlx.Value(w.prog.doc.Root, "programme"); n != nil {
			r.Programme = n.Value
		}
	}
	return r, nil
}

// checkLoose checks the one piece file that o.Files names, outside any workspace (D19).
func checkLoose(o Options) Report {
	r := Report{Language: Version, Files: 1}
	if len(o.Files) == 0 {
		return r
	}
	path := o.Files[0]
	disp := filepath.ToSlash(filepath.Clean(path))
	data, err := os.ReadFile(path)
	if err != nil {
		r.Findings = []Finding{{File: disp, Line: 1, Col: 1, Sev: Error, Msg: err.Error()}}
		return r
	}
	doc, fs := readPiece(disp, data)
	r.Findings = fs
	if doc == nil {
		return r
	}
	if s := yamlx.Value(doc.Root, "series"); s != nil && s.Kind == yaml.ScalarNode {
		r.Findings = append(r.Findings, Finding{File: disp, Line: s.Line, Col: s.Column, Sev: Warning, Loc: []string{"series"},
			Msg: fmt.Sprintf("series: no workspace holds series %s", s.Value)})
	}
	for i, s := range yamlx.Items(yamlx.Value(doc.Root, "sources")) {
		if yamlx.Value(s, "url") == nil {
			n := nodeOr(yamlx.Value(s, "id"), s)
			r.Findings = append(r.Findings, Finding{File: disp, Line: n.Line, Col: n.Column, Sev: Warning,
				Loc: []string{"sources", itoa(i)}, Msg: fmt.Sprintf("sources[%d]: no workspace declares the source, so it needs its own url", i)})
		}
	}
	return r
}

var errPosRe = regexp.MustCompile(`^(.*?):(\d+):(\d+): (.*)$`)

// readPiece decodes a piece and returns its findings: the decoder's errors, the schema's findings, the narration that
// nothing speaks, the stub's note and the references within the piece.
func readPiece(file string, data []byte) (*yamlx.Doc, []Finding) {
	doc, issues := yamlx.Decode(file, data)
	var out []Finding
	for _, is := range issues {
		sev := Warning
		if is.Fatal {
			sev = Error
		}
		out = append(out, Finding{File: file, Line: is.Line, Col: is.Col, Sev: sev, Msg: is.Msg})
	}
	if doc == nil {
		return nil, out
	}
	cut, _, err := piece.Parse(data, file)
	if err != nil {
		if m := errPosRe.FindStringSubmatch(err.Error()); m != nil {
			line, _ := strconv.Atoi(m[2])
			col, _ := strconv.Atoi(m[3])
			f := Finding{File: file, Line: line, Col: col, Sev: Error, Msg: m[4]}
			if strings.HasPrefix(m[4], "the piece has no `scenes`") || strings.HasPrefix(m[4], "`scenes` is empty") {
				f.Sev, f.Msg = Note, "a stub: the piece has no scenes yet, so tudeo cut has nothing to cut"
			}
			out = append(out, f)
		} else {
			out = append(out, Finding{File: file, Line: 1, Col: 1, Sev: Error, Msg: err.Error()})
		}
	}
	for _, f := range Validate(file, "piece", doc) {
		if f.Sev == Error {
			continue
		}
		out = append(out, f)
	}
	if cut != nil {
		for _, s := range cut.Scenes {
			if len(strings.Fields(piece.Speech(s.Narration))) == 0 {
				out = append(out, Finding{File: file, Line: s.NarrPos.Line, Col: s.NarrPos.Col, Sev: Warning,
					Msg: fmt.Sprintf("scene %s has no narration to speak; it is silent and holds for its pad", s.ID)})
			}
		}
	}
	out = append(out, pieceRefs(file, doc)...)
	return doc, out
}

// pieceRefs resolves the references within a piece: each `cites` entry against the piece's own sources.
func pieceRefs(file string, doc *yamlx.Doc) []Finding {
	f := &wfile{path: file, doc: doc}
	var out []Finding
	for _, a := range annotations("piece", doc) {
		if a.Refers != "piece.sources" {
			continue
		}
		if msg := resolvePieceSources(f, a); msg != "" {
			out = append(out, Finding{File: file, Line: a.Node.Line, Col: a.Node.Column, Sev: Warning, Loc: a.Loc,
				Msg: where(doc.Root, a.Loc) + msg + effectOf(a.Effect)})
		}
	}
	return out
}

// ConfigFindings reads the configuration file at path, if it exists, and returns its findings.
func ConfigFindings(path string) []Finding {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	disp := filepath.ToSlash(path)
	d, issues := yamlx.Decode(disp, data)
	var out []Finding
	for _, is := range issues {
		sev := Warning
		if is.Fatal {
			sev = Error
		}
		out = append(out, Finding{File: disp, Line: is.Line, Col: is.Col, Sev: sev, Msg: is.Msg})
	}
	if d != nil {
		out = append(out, Validate(disp, "config", d)...)
	}
	return out
}

// finish drops a warning at the position of an error, drops findings outside the named files, and orders what remains.
func finish(fs []Finding, only []string) []Finding {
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
	sortFindings(out)
	return out
}
