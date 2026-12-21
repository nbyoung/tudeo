package lang

import (
	"fmt"
	"path/filepath"
	"sort"
	"strings"

	"github.com/nbyoung/tudeo/internal/theme"
	"github.com/nbyoung/tudeo/internal/yamlx"
	"gopkg.in/yaml.v3"
)

// wfile is one workspace file as the check reads it.
type wfile struct {
	path   string // as displayed
	rel    string // slash path from the workspace root
	kind   Kind
	doc    *yamlx.Doc // nil when the file did not decode
	name   string     // the name that references resolve to
	annots []Annot
	scenes []string // a piece's scene ids, in order
}

// wset holds the files of a workspace, by kind and name.
type wset struct {
	root    string // the directory of the workspace on disk
	files   []*wfile
	by      map[Kind]map[string]*wfile // the first file of each name, in path order
	prog    *wfile
	sources map[string]string // programme source id -> url
	out     []Finding
}

func (w *wset) add(f *wfile, n *yaml.Node, sev Severity, loc []string, format string, args ...any) {
	if n == nil {
		n = f.doc.Root
	}
	w.out = append(w.out, Finding{File: f.path, Line: n.Line, Col: n.Column, Sev: sev, Loc: loc, Msg: fmt.Sprintf(format, args...)})
}

func (w *wset) warn(f *wfile, n *yaml.Node, format string, args ...any) {
	w.add(f, n, Warning, nil, format, args...)
}

// firstValue returns the value of the file's first key, where a name finding sits.
func firstValue(f *wfile) *yaml.Node {
	if fs := yamlx.Fields(f.doc.Root); len(fs) > 0 {
		return yamlx.Resolve(fs[0].Value)
	}
	return f.doc.Root
}

func stem(rel string) string {
	b := filepath.Base(rel)
	for _, suf := range []string{".brand.yaml", ".theme.yaml", ".audit.yaml", ".takes.yaml", ".yaml"} {
		if strings.HasSuffix(b, suf) {
			return strings.TrimSuffix(b, suf)
		}
	}
	return b
}

// referResolvers holds one resolver per `x-tudeo-refers` target (D14). It returns what the reference should read
// as when it resolves to nothing, as `no <kind> <name> (<where it looked>)`, or "" when it resolves. A test keeps this
// list equal to the annotations of the schemas.
var referResolvers = map[string]func(w *wset, f *wfile, a Annot) string{
	"brand": func(w *wset, f *wfile, a Annot) string {
		return missing(w.by[Brand][a.Node.Value] != nil, "brand", a.Node.Value, "motifs/"+a.Node.Value+".brand.yaml")
	},
	"theme": func(w *wset, f *wfile, a Annot) string {
		return missing(w.by[Theme][a.Node.Value] != nil, "theme", a.Node.Value, "motifs/"+a.Node.Value+".theme.yaml")
	},
	"series": func(w *wset, f *wfile, a Annot) string {
		return missing(w.by[Series][a.Node.Value] != nil, "series", a.Node.Value, "series/"+a.Node.Value+".yaml")
	},
	"piece": func(w *wset, f *wfile, a Annot) string {
		return missing(w.by[Piece][a.Node.Value] != nil, "piece", a.Node.Value, "a file in pieces/")
	},
	"programme.sources": func(w *wset, f *wfile, a Annot) string {
		if w.prog == nil {
			return ""
		}
		id := a.Node.Value
		if len(a.Loc) >= 2 && a.Loc[0] == "goals" { // a cite names its source before the colon
			id, _, _ = strings.Cut(id, ":")
		}
		_, ok := w.sources[id]
		return missing(ok, "source", id, "programme.yaml")
	},
	"piece.sources": func(w *wset, f *wfile, a Annot) string { return resolvePieceSources(f, a) },
	// A theme's names of brand colours and typefaces resolve in theme.Resolve, which checkThemes calls once for each
	// theme file (a214 D10); the annotations stay in the schemas for Describe and for editors.
	"brand.colours":   func(w *wset, f *wfile, a Annot) string { return "" },
	"brand.typefaces": func(w *wset, f *wfile, a Annot) string { return "" },
}

func missing(ok bool, kind, name, looked string) string {
	if ok {
		return ""
	}
	return fmt.Sprintf("no %s %s (%s)", kind, name, looked)
}

// pieceSources returns a piece's own sources: each id with its paths, nil for a source that lists none.
func pieceSources(f *wfile) map[string][]string {
	out := map[string][]string{}
	for _, s := range yamlx.Items(yamlx.Value(f.doc.Root, "sources")) {
		id := yamlx.Value(s, "id")
		if id == nil || id.Kind != yaml.ScalarNode {
			continue
		}
		if _, ok := out[id.Value]; !ok {
			out[id.Value] = nil
		}
		for _, p := range yamlx.Items(yamlx.Value(s, "paths")) {
			if p.Kind == yaml.ScalarNode {
				out[id.Value] = append(out[id.Value], p.Value)
			}
		}
	}
	return out
}

// resolvePieceSources resolves a `cites` entry against the piece's own sources and their paths.
func resolvePieceSources(f *wfile, a Annot) string {
	id, rest, ok := strings.Cut(a.Node.Value, ":")
	if !ok {
		return "" // the schema's pattern reports it
	}
	rest, _, _ = strings.Cut(rest, "#")
	paths, listed := pieceSources(f)[id]
	switch {
	case !listed:
		return fmt.Sprintf("no source %s (the piece's sources)", id)
	case len(paths) > 0 && !covered(paths, rest):
		return fmt.Sprintf("no path %s (the paths of source %s)", rest, id)
	}
	return ""
}

func covered(listed []string, path string) bool {
	for _, p := range listed {
		p = strings.TrimSuffix(p, "/")
		if path == p || strings.HasPrefix(path, p+"/") {
			return true
		}
	}
	return false
}

// checkRefs resolves each annotated reference of every file, then the checks that no single annotation carries
// (D14). The references of a piece to its own sources belong to the piece's reader.
func (w *wset) checkRefs() {
	for _, f := range w.files {
		if f.doc == nil {
			continue
		}
		for _, a := range f.annots {
			if a.Refers == "" || a.Refers == "piece.sources" {
				continue
			}
			res := referResolvers[a.Refers]
			if res == nil {
				continue
			}
			if msg := res(w, f, a); msg != "" {
				w.add(f, a.Node, Warning, a.Loc, "%s%s%s", where(f.doc.Root, a.Loc), msg, effectOf(a.Effect))
			}
		}
	}
	w.checkThemes()
	w.checkNames()
	w.checkSources()
	w.checkLists()
	w.checkRecords()
}

func effectOf(e string) string {
	if e == "" {
		return ""
	}
	return "; " + e
}

// checkThemes resolves each theme file against the brand it names and reports the resolver's findings: a name that
// the brand lacks, a margin out of range, a lockup the brand does not provide and each pair below the floor (a214 D10).
// The cut calls the same Resolve, so the two say one thing.
func (w *wset) checkThemes() {
	for _, f := range w.sortedFiles(Theme) {
		var br *yamlx.Doc
		if n := yamlx.Value(f.doc.Root, "brand"); n != nil && n.Kind == yaml.ScalarNode {
			if bf := w.by[Brand][n.Value]; bf != nil {
				br = bf.doc
			}
		}
		_, fs := theme.Resolve(w.root, f.doc, br)
		for _, x := range fs {
			w.out = append(w.out, Finding{File: x.File, Line: x.Line, Col: x.Col, Sev: Warning, Msg: x.Msg})
		}
	}
}

// checkNames checks each file's own name against its place (D4).
func (w *wset) checkNames() {
	for _, f := range w.files {
		if f.doc == nil || f.kind == Programme {
			continue
		}
		key, tail := string(f.kind), "the file's name wins"
		if f.kind == Audit || f.kind == Takes {
			key = "piece"
		}
		if f.kind == Piece {
			tail = "the cut takes the piece's name"
		}
		v := yamlx.Value(f.doc.Root, key)
		if v != nil && v.Kind == yaml.ScalarNode && v.Value != stem(f.rel) {
			w.add(f, v, Warning, []string{key}, "%s %q differs from the file's name %q; %s", key, v.Value, stem(f.rel), tail)
		}
	}
	// A piece name that repeats anywhere under pieces/ warns at the second file.
	first := map[string]*wfile{}
	for _, f := range w.files {
		if f.kind != Piece || f.doc == nil {
			continue
		}
		if p, dup := first[f.name]; dup {
			w.add(f, nodeOr(yamlx.Value(f.doc.Root, "piece"), f.doc.Root), Warning, []string{"piece"},
				"the piece name %q repeats the piece in %s; the two cuts share cuts/%s.mp4 and a takes directory", f.name, p.rel, f.name)
			continue
		}
		first[f.name] = f
	}
	// Two sources with one id warn at the second.
	if w.prog != nil {
		seen := map[string]bool{}
		for i, s := range yamlx.Items(yamlx.Value(w.prog.doc.Root, "sources")) {
			id := yamlx.Value(s, "id")
			if id == nil || id.Kind != yaml.ScalarNode {
				continue
			}
			if seen[id.Value] {
				w.add(w.prog, id, Warning, []string{"sources", itoa(i), "id"}, "sources[%d].id: the source id %q repeats", i, id.Value)
			}
			seen[id.Value] = true
		}
	}
}

func nodeOr(n, def *yaml.Node) *yaml.Node {
	if n == nil {
		return def
	}
	return n
}

// checkSources compares each piece's source URLs with the programme's.
func (w *wset) checkSources() {
	if w.prog == nil {
		return
	}
	for _, f := range w.by[Piece] {
		for i, s := range yamlx.Items(yamlx.Value(f.doc.Root, "sources")) {
			id, u := yamlx.Value(s, "id"), yamlx.Value(s, "url")
			if id == nil || u == nil || u.Kind != yaml.ScalarNode {
				continue
			}
			if want, ok := w.sources[id.Value]; ok && u.Value != want {
				w.add(f, u, Warning, []string{"sources", itoa(i), "url"}, "sources[%d].url: %q differs from the programme's %q", i, u.Value, want)
			}
		}
	}
}

// checkLists checks that the lists that give order agree with the places and fields that name the same things (M4).
func (w *wset) checkLists() {
	listed := map[string]bool{}
	if w.prog != nil {
		for _, it := range yamlx.Items(yamlx.Value(w.prog.doc.Root, "series")) {
			listed[it.Value] = true
		}
		for _, n := range sortedKeys(w.by[Series]) {
			if f := w.by[Series][n]; !listed[n] {
				w.warn(f, firstValue(f), "series %s is not listed in programme.yaml", n)
			}
		}
		// A programme has one brand (§ 6).
		pb := yamlx.Value(w.prog.doc.Root, "brand")
		if pb != nil && pb.Kind == yaml.ScalarNode {
			for _, n := range sortedKeys(w.by[Brand]) {
				if f := w.by[Brand][n]; n != pb.Value {
					w.warn(f, firstValue(f), "brand %s is not the programme's brand %s; a programme has one brand", n, pb.Value)
				}
			}
			for _, n := range sortedKeys(w.by[Theme]) {
				f := w.by[Theme][n]
				if b := yamlx.Value(f.doc.Root, "brand"); b != nil && b.Kind == yaml.ScalarNode && b.Value != pb.Value {
					w.add(f, b, Warning, []string{"brand"}, "brand: %s is not the programme's brand %s; a programme has one brand", b.Value, pb.Value)
				}
			}
		}
	}
	// Which series list each piece.
	lists := map[string][]string{}
	for _, n := range sortedKeys(w.by[Series]) {
		for _, it := range yamlx.Items(yamlx.Value(w.by[Series][n].doc.Root, "pieces")) {
			if it.Kind == yaml.ScalarNode {
				lists[it.Value] = append(lists[it.Value], n)
			}
		}
	}
	for _, name := range sortedKeys(w.by[Piece]) {
		f := w.by[Piece][name]
		own := yamlx.Value(f.doc.Root, "series")
		ls := lists[name]
		switch {
		case own != nil && own.Kind == yaml.ScalarNode:
			for _, l := range ls {
				if l != own.Value {
					w.add(f, own, Warning, []string{"series"}, "series: %s applies, but series %s also lists the piece", own.Value, l)
				}
			}
		case len(ls) == 0:
			w.warn(f, firstValue(f), "piece %s is in no series' `pieces` list", name)
		case len(ls) > 1:
			w.warn(f, firstValue(f), "piece %s is listed by series %s; %s applies", name, strings.Join(ls, " and "), ls[0])
		}
	}
}

// checkRecords checks that each audit and takes record belongs to a piece, and each takes entry to a scene.
func (w *wset) checkRecords() {
	for _, k := range []Kind{Audit, Takes} {
		for _, n := range sortedKeys(w.by[k]) {
			f := w.by[k][n]
			p := w.by[Piece][n]
			if p == nil {
				w.warn(f, firstValue(f), "%s record for piece %s, which has no file in pieces/", k, n)
				continue
			}
			if k != Takes {
				continue
			}
			have := map[string]bool{}
			for _, id := range p.scenes {
				have[id] = true
			}
			sc := yamlx.Value(f.doc.Root, "scenes")
			if sc == nil || sc.Kind != yaml.MappingNode {
				continue
			}
			for _, e := range yamlx.Fields(sc) {
				id := e.Key.Value
				if !have[id] {
					w.add(f, e.Key, Warning, []string{"scenes", id}, "scenes.%s: piece %s has no scene %s", id, n, id)
					continue
				}
				if t := yamlx.Value(e.Value, "take"); t != nil && t.Kind == yaml.ScalarNode && !strings.HasPrefix(t.Value, id+".") {
					w.add(f, t, Warning, []string{"scenes", id, "take"}, "scenes.%s.take: %q belongs to another scene than %s", id, t.Value, id)
				}
			}
		}
	}
}

// sortedFiles returns the files of a kind in path order.
func (w *wset) sortedFiles(k Kind) []*wfile {
	var out []*wfile
	for _, f := range w.files {
		if f.kind == k && f.doc != nil {
			out = append(out, f)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].rel < out[j].rel })
	return out
}
