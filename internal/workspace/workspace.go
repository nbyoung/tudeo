// Package workspace finds a piece's production workspace and its series.
package workspace

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/nbyoung/tudeo/internal/piece"
	"github.com/nbyoung/tudeo/internal/yamlx"
	"gopkg.in/yaml.v3"
)

// Workspace is a production workspace.
type Workspace struct {
	Root      string
	Programme bool   // Root holds programme.yaml
	Name      string // programme.yaml's `programme`; "" without the file or the field
	Media     string // programme.yaml's `media`; ""
	// Warnings are the problems Find met in programme.yaml, such as a `media` that is no name (043c D2).
	Warnings []piece.Warning
}

// namePattern is the pattern of a name in the schemas (6d63): it names one directory and never climbs out of it.
var namePattern = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*$`)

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
		return readProgramme(root), nil
	}
	return Workspace{Root: cwd}, nil
}

// readProgramme reads `programme` and `media` from programme.yaml leniently: a malformed file leaves both empty, since
// tudeo check reports it, and a `media` that is no name warns at its position and leaves it empty (043c D2).
func readProgramme(root string) Workspace {
	w := Workspace{Root: root, Programme: true}
	path := filepath.Join(root, "programme.yaml")
	data, err := os.ReadFile(path)
	if err != nil {
		return w
	}
	doc, _ := yamlx.Decode(path, data)
	if doc == nil || doc.Root == nil || doc.Root.Kind != yaml.MappingNode {
		return w
	}
	if v := yamlx.Value(doc.Root, "programme"); v != nil && v.Kind == yaml.ScalarNode {
		w.Name = v.Value
	}
	if v := yamlx.Value(doc.Root, "media"); v != nil && v.Kind == yaml.ScalarNode {
		if namePattern.MatchString(v.Value) {
			w.Media = v.Value
		} else {
			w.Warnings = append(w.Warnings, piece.Warning{File: path, Pos: piece.Pos{Line: v.Line, Col: v.Column},
				Msg: fmt.Sprintf("media %q is not a name; the programme's name applies", v.Value)})
		}
	}
	return w
}

// ErrNoMediaRoot and ErrNoMedia say why no media directory resolves.
var (
	ErrNoMediaRoot = errors.New("the configuration states no media_root")
	ErrNoMedia     = errors.New("no media name: state `media` in the piece, the series or programme.yaml")
)

// MediaDir returns <mediaRoot>/<media>, the piece's media directory (S6). The name resolves from the piece's `media`,
// then the series', then the programme's, then the programme's name. It returns ErrNoMediaRoot when mediaRoot is
// empty and ErrNoMedia when nothing names the directory, as for a piece outside a workspace that states no `media`.
// It neither creates nor checks the directory.
func (w Workspace) MediaDir(mediaRoot string, p *piece.Piece, s Series) (string, error) {
	if mediaRoot == "" {
		return "", ErrNoMediaRoot
	}
	for _, name := range []string{p.Media, s.Media, w.Media, w.Name} {
		if name != "" {
			return filepath.Join(mediaRoot, name), nil
		}
	}
	return "", ErrNoMedia
}

// Series holds what the cut reads of a piece's series (fcb6 D3, as a214 D11 amends it).
type Series struct {
	Media    string // the series file's `media`; ""
	Name     string // "" when the piece has no series
	File     string // the series file; "" when the piece has no series
	Voice    string
	Theme    string    // the series' `theme`; "" when absent
	ThemePos piece.Pos // the position of the `theme` value, for theme.Ref
}

type seriesFile struct {
	Media    string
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
	var warns []piece.Warning
	if v := yamlx.Value(doc.Root, "media"); v != nil && v.Kind == yaml.ScalarNode {
		if namePattern.MatchString(v.Value) {
			f.Media = v.Value
		} else {
			warns = append(warns, piece.Warning{File: path, Pos: piece.Pos{Line: v.Line, Col: v.Column},
				Msg: fmt.Sprintf("media %q is not a name; the programme's media applies", v.Value)})
		}
	}
	for _, it := range yamlx.Items(yamlx.Value(doc.Root, "pieces")) {
		if it.Kind == yaml.ScalarNode {
			f.Pieces = append(f.Pieces, it.Value)
		}
	}
	return f, warns, true
}

func (f seriesFile) resolve(name, path string) Series {
	return Series{Name: name, File: path, Voice: f.Voice, Media: f.Media, Theme: f.Theme, ThemePos: f.ThemePos}
}
