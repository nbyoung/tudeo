package lang

import (
	"fmt"
	"path/filepath"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"
)

// Refers lists the references between files that checkRefs enforces, each named as the schemas' `x-tudeo-refers`
// annotations name it. A test keeps the list and the annotations equal.
var Refers = []string{
	"brand", "series", "theme", "piece", "programme.sources", "piece.sources.paths", "brand.colours", "brand.typefaces",
}

// Slot lists the theme slots that name a brand's colours and typefaces. A stand-in until a214 owns the slot list (M7).
var (
	colourSlots = [][]string{{"background"}, {"text"}, {"emphasis"}, {"muted"}}
	faceSlots   = [][]string{{"faces", "heading"}, {"faces", "body"}, {"terminal", "font"}}
)

func stem(rel string) string {
	b := filepath.Base(rel)
	for _, suf := range []string{".brand.yaml", ".theme.yaml", ".audit.yaml", ".takes.yaml", ".yaml"} {
		if strings.HasSuffix(b, suf) {
			return strings.TrimSuffix(b, suf)
		}
	}
	return b
}

// checkRefs enforces the references between files and the agreement of each file's name with its place (M4, M8).
func checkRefs(files []*file) []Finding {
	var out []Finding
	warn := func(f *file, n *yaml.Node, format string, args ...any) {
		out = append(out, Finding{File: f.path, Line: n.Line, Col: n.Column, Sev: Warning, Msg: fmt.Sprintf(format, args...)})
	}
	by := map[Kind]map[string]*file{}
	for _, f := range files {
		if f.p == nil {
			continue
		}
		if by[f.kind] == nil {
			by[f.kind] = map[string]*file{}
		}
		by[f.kind][stem(f.rel)] = f
	}
	var prog *file
	if len(by[Programme]) > 0 {
		prog = by[Programme]["programme"]
	}

	// Each file's own name agrees with its file name.
	for _, f := range files {
		if f.p == nil || f.kind == Programme {
			continue
		}
		key := string(f.kind)
		if f.kind == Audit || f.kind == Takes {
			key = "piece"
		}
		if v := valueNode(f.p.Root, key); v != nil && v.Value != stem(f.rel) {
			warn(f, v, "%s %q differs from the file's name %q; the file's name wins", key, v.Value, stem(f.rel))
		}
	}

	// programme.yaml: its brand and its series.
	progSources := map[string]string{} // id -> url
	if prog != nil {
		if b := valueNode(prog.p.Root, "brand"); b != nil && by[Brand][b.Value] == nil {
			warn(prog, b, "brand: no file motifs/%s.brand.yaml", b.Value)
		}
		listed := map[string]bool{}
		if l := valueNode(prog.p.Root, "series"); l != nil {
			for _, it := range l.Content {
				listed[it.Value] = true
				if by[Series][it.Value] == nil {
					warn(prog, it, "series: no file series/%s.yaml", it.Value)
				}
			}
		}
		for n, f := range by[Series] {
			if !listed[n] {
				warn(f, firstKey(f.p.Root), "series %s is not listed in programme.yaml", n)
			}
		}
		if l := valueNode(prog.p.Root, "sources"); l != nil {
			for _, it := range l.Content {
				if id := valueNode(it, "id"); id != nil {
					url := ""
					if u := valueNode(it, "url"); u != nil {
						url = u.Value
					}
					progSources[id.Value] = url
				}
			}
		}
	}

	// Series: its theme, and its pieces.
	pieceNames := map[string]*file{}
	for _, f := range by[Piece] {
		name := f.name
		if name == "" {
			name = stem(f.rel)
		}
		if first, dup := pieceNames[name]; dup {
			n := valueNode(f.p.Root, "piece")
			if n == nil {
				n = f.p.Root
			}
			warn(f, n, "piece name %q repeats the piece in %s", name, first.rel)
			continue
		}
		pieceNames[name] = f
	}
	inSeries := map[string]bool{}
	for _, f := range by[Series] {
		if t := valueNode(f.p.Root, "theme"); t != nil && by[Theme][t.Value] == nil {
			warn(f, t, "theme: no file motifs/%s.theme.yaml", t.Value)
		}
		if l := valueNode(f.p.Root, "pieces"); l != nil {
			for _, it := range l.Content {
				inSeries[it.Value] = true
				if pieceNames[it.Value] == nil {
					warn(f, it, "pieces: no file in pieces/ holds piece %s", it.Value)
				}
			}
		}
	}

	// Themes: the brand, and each slot against the brand's names.
	for _, f := range by[Theme] {
		bn := valueNode(f.p.Root, "brand")
		if bn == nil {
			continue
		}
		bf := by[Brand][bn.Value]
		if bf == nil {
			warn(f, bn, "brand: no file motifs/%s.brand.yaml", bn.Value)
			continue
		}
		slots := func(slots [][]string, group, what string) {
			have := keysOf(valueNode(bf.p.Root, group))
			for _, path := range slots {
				n := f.p.Root
				for _, seg := range path {
					if n = valueNode(n, seg); n == nil {
						break
					}
				}
				if n == nil || n.Kind != yaml.ScalarNode || have[n.Value] {
					continue
				}
				warn(f, n, "%s: brand %s has no %s %q (%s); renderers use their default", strings.Join(path, "."), bn.Value, what, n.Value, joinSet(have))
			}
		}
		slots(colourSlots, "colours", "colour")
		slots(faceSlots, "typefaces", "typeface")
	}

	// Pieces: the series, the sources, the cites, and a place in a series.
	for _, f := range by[Piece] {
		name := f.name
		if name == "" {
			name = stem(f.rel)
		}
		if v := valueNode(f.p.Root, "piece"); v != nil && v.Value != stem(f.rel) && v.Kind == yaml.ScalarNode {
			warn(f, v, "piece %q differs from the file's name %q; the cut takes the piece's name", v.Value, stem(f.rel))
		}
		if s := valueNode(f.p.Root, "series"); s != nil && by[Series][s.Value] == nil {
			warn(f, s, "series: no file series/%s.yaml", s.Value)
		}
		if !inSeries[name] {
			warn(f, firstKey(f.p.Root), "piece %s is in no series' `pieces` list", name)
		}
		paths := map[string][]string{} // source id -> cited paths; nil for a source with none
		known := map[string]bool{}
		if l := valueNode(f.p.Root, "sources"); l != nil {
			for _, it := range l.Content {
				id := valueNode(it, "id")
				if id == nil {
					continue
				}
				known[id.Value] = true
				if prog != nil {
					url, ok := progSources[id.Value]
					switch {
					case !ok:
						warn(f, id, "sources: programme.yaml declares no source %q", id.Value)
					default:
						if u := valueNode(it, "url"); u != nil && u.Value != url {
							warn(f, u, "sources: url %q differs from programme.yaml's %q", u.Value, url)
						}
					}
				}
				if ps := valueNode(it, "paths"); ps != nil {
					for _, p := range ps.Content {
						paths[id.Value] = append(paths[id.Value], p.Value)
					}
				}
			}
		}
		scenes := valueNode(f.p.Root, "scenes")
		if scenes == nil {
			continue
		}
		for _, sc := range scenes.Content {
			cites := valueNode(sc, "cites")
			if cites == nil {
				continue
			}
			sid := ""
			if i := valueNode(sc, "id"); i != nil {
				sid = i.Value
			}
			for _, c := range cites.Content {
				id, rest, ok := strings.Cut(c.Value, ":")
				if !ok {
					continue // the schema's pattern reports it
				}
				rest, _, _ = strings.Cut(rest, "#")
				ps, listed := paths[id]
				switch {
				case !known[id]:
					warn(f, c, "scene %s: cites %s, but the piece's sources do not list %s", sid, c.Value, id)
				case listed && !covered(ps, rest):
					warn(f, c, "scene %s: cites %s:%s, which the piece's sources do not list", sid, id, rest)
				}
			}
		}
	}

	// Records: each belongs to a piece.
	for _, k := range []Kind{Audit, Takes} {
		for n, f := range by[k] {
			if pieceNames[n] == nil {
				warn(f, firstKey(f.p.Root), "%s record for piece %s, which has no file in pieces/", k, n)
			}
		}
	}
	return out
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

func keysOf(m *yaml.Node) map[string]bool {
	out := map[string]bool{}
	if m == nil || m.Kind != yaml.MappingNode {
		return out
	}
	for i := 0; i+1 < len(m.Content); i += 2 {
		out[m.Content[i].Value] = true
	}
	return out
}

func joinSet(s map[string]bool) string {
	var ks []string
	for k := range s {
		ks = append(ks, k)
	}
	sort.Strings(ks)
	return strings.Join(ks, ", ")
}
