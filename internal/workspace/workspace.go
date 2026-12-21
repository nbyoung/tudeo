// Package workspace finds a piece's production workspace and its series.
package workspace

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/nbyoung/tudeo/internal/piece"
	"github.com/nbyoung/tudeo/internal/yamlx"
	"gopkg.in/yaml.v3"
)

// Workspace is a production workspace.
type Workspace struct {
	Root      string
	Programme bool // Root holds programme.yaml
}

// FindRoot returns the nearest directory, from dir upward, that holds programme.yaml (fcb6 D2). It serves tudeo check,
// tudeo init and Find.
func FindRoot(dir string) (string, bool) {
	dir, err := filepath.Abs(dir)
	if err != nil {
		return "", false
	}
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

// Find returns the workspace of the piece at piecePath: the nearest directory, from the piece file's own directory
// upward, that holds programme.yaml. Without one, cwd is the root (D2).
func Find(piecePath, cwd string) (Workspace, error) {
	if !filepath.IsAbs(piecePath) {
		piecePath = filepath.Join(cwd, piecePath)
	}
	if root, ok := FindRoot(filepath.Dir(filepath.Clean(piecePath))); ok {
		return Workspace{Root: root, Programme: true}, nil
	}
	return Workspace{Root: cwd}, nil
}

// Series holds what the cut reads of a piece's series (fcb6 D3, as a214 D11 amends it).
type Series struct {
	Name     string // "" when the piece has no series
	File     string // the series file; "" when the piece has no series
	Voice    string
	Theme    string    // the series' `theme`; "" when absent
	ThemePos piece.Pos // the position of the `theme` value, for theme.Ref
}

type seriesFile struct {
	Series   string
	Pieces   []string
	Voice    string
	Theme    string
	ThemePos piece.Pos
}

// Place is where a piece's warnings of the series' resolution point: the piece's file, the position of the piece and
// the position of its `series` value.
type Place struct {
	File      string
	Pos       piece.Pos
	SeriesPos piece.Pos
}

// Series returns the series of the piece called name, which states the series `stated` ("" when it states none):
// `<root>/series/<stated>.yaml` when the piece states one, else the series file whose `pieces` list names the piece,
// the first by file name when two do (fcb6 D3). It needs no parsed piece, so a stub resolves its series too (8f24 A4);
// at locates the warnings.
func (w Workspace) Series(name, stated string, at Place) (Series, []piece.Warning) {
	var warns []piece.Warning
	dir := filepath.Join(w.Root, "series")
	here := func(pos piece.Pos, format string, args ...any) {
		warns = append(warns, piece.Warning{File: at.File, Pos: pos, Msg: fmt.Sprintf(format, args...)})
	}
	if stated != "" {
		if stated != filepath.Base(stated) || strings.HasPrefix(stated, ".") {
			here(at.SeriesPos, "series %q is not a plain name; the piece has no series voice", stated)
			return Series{Name: stated}, warns
		}
		path := filepath.Join(dir, stated+".yaml")
		f, ws, ok := readSeries(path)
		warns = append(warns, ws...)
		if !ok && len(ws) == 0 {
			here(at.SeriesPos, "series file %s does not exist; the piece has no series voice", path)
		}
		if !ok {
			path = ""
		}
		return f.resolve(stated, path), warns
	}
	entries, _ := os.ReadDir(dir)
	var names []string
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".yaml") {
			names = append(names, e.Name())
		}
	}
	sort.Strings(names)
	var hits []string
	var first seriesFile
	var firstPath string
	for _, n := range names {
		path := filepath.Join(dir, n)
		f, ws, ok := readSeries(path)
		warns = append(warns, ws...)
		if !ok {
			continue
		}
		for _, n2 := range f.Pieces {
			if n2 == name {
				if len(hits) == 0 {
					first, firstPath = f, path
				}
				hits = append(hits, n)
				break
			}
		}
	}
	switch len(hits) {
	case 0:
		return Series{}, warns
	case 1:
	default:
		here(at.Pos, "series files %s name the piece; %s applies", strings.Join(hits, " and "), hits[0])
	}
	sname := first.Series
	if sname == "" {
		sname = strings.TrimSuffix(filepath.Base(firstPath), ".yaml")
	}
	return first.resolve(sname, firstPath), warns
}

// readSeries reads a series file. A missing file returns ok false with no warning; an unreadable or malformed
// one returns ok false with a warning.
func readSeries(path string) (seriesFile, []piece.Warning, bool) {
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return seriesFile{}, nil, false
	}
	bad := func(msg string) (seriesFile, []piece.Warning, bool) {
		return seriesFile{}, []piece.Warning{{File: path, Pos: piece.Pos{Line: 1, Col: 1}, Msg: msg + "; it supplies no voice or theme"}}, false
	}
	if err != nil {
		return bad("the series file is unreadable (" + err.Error() + ")")
	}
	doc, issues := yamlx.Decode(path, data)
	if doc == nil {
		msg := "is empty"
		if len(issues) > 0 {
			msg = issues[0].Msg
		}
		return bad("the series file is malformed (" + msg + ")")
	}
	var f seriesFile
	// The cut reads only series, pieces and voice (fcb6 D3); tudeo check reports the rest.
	if v := yamlx.Value(doc.Root, "series"); v != nil && v.Kind == yaml.ScalarNode {
		f.Series = v.Value
	}
	if v := yamlx.Value(doc.Root, "voice"); v != nil && v.Kind == yaml.ScalarNode {
		f.Voice = v.Value
	}
	if v := yamlx.Value(doc.Root, "theme"); v != nil && v.Kind == yaml.ScalarNode {
		f.Theme, f.ThemePos = v.Value, piece.Pos{Line: v.Line, Col: v.Column}
	}
	for _, it := range yamlx.Items(yamlx.Value(doc.Root, "pieces")) {
		if it.Kind == yaml.ScalarNode {
			f.Pieces = append(f.Pieces, it.Value)
		}
	}
	return f, nil, true
}

func (f seriesFile) resolve(name, path string) Series {
	return Series{Name: name, File: path, Voice: f.Voice, Theme: f.Theme, ThemePos: f.ThemePos}
}
