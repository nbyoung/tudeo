package brief

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/nbyoung/tudeo/internal/lang"
	"github.com/nbyoung/tudeo/internal/piece"
	"github.com/nbyoung/tudeo/internal/yamlx"
	"gopkg.in/yaml.v3"
)

var nameRe = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,62}$`)

// scalar returns a scalar node's text; a value of any other kind reads as absent (D3).
func scalar(n *yaml.Node) (string, bool) {
	n = yamlx.Resolve(n)
	if n == nil || n.Kind != yaml.ScalarNode {
		return "", false
	}
	return n.Value, true
}

func text(m *yaml.Node, key string) string {
	s, _ := scalar(yamlx.Value(m, key))
	return strings.TrimSpace(s)
}

// texts returns the scalar items of a list; a value that is no list reads as absent.
func texts(n *yaml.Node) []string {
	n = yamlx.Resolve(n)
	if n == nil || n.Kind != yaml.SequenceNode {
		return nil
	}
	var out []string
	for _, it := range yamlx.Items(n) {
		if s, ok := scalar(it); ok && strings.TrimSpace(s) != "" {
			out = append(out, strings.TrimSpace(s))
		}
	}
	return out
}

// Goals is the author's `goals` block (M3).
type Goals struct {
	Aim       string
	Takeaways []string
	Show      []string
	Avoid     []string
	Read      []ReadRef
}

// ReadRef is one `goals.read` entry, `<id>:<path>#<anchor>`, with its position in the stub.
type ReadRef struct {
	Text            string
	ID, Path, Hint  string // the source, the path and the anchor, which is a hint
	Line, Col       int
	Index           int
	Served, Skipped bool // set by the export: the path reached the brief's list
}

// Any reports whether the block states anything.
func (g Goals) Any() bool {
	return g.Aim != "" || len(g.Takeaways)+len(g.Show)+len(g.Avoid)+len(g.Read) > 0
}

func readGoals(n *yaml.Node) Goals {
	var g Goals
	n = yamlx.Resolve(n)
	if n == nil || n.Kind != yaml.MappingNode {
		return g
	}
	g.Aim = text(n, "aim")
	g.Takeaways = texts(yamlx.Value(n, "takeaways"))
	g.Show = texts(yamlx.Value(n, "show"))
	g.Avoid = texts(yamlx.Value(n, "avoid"))
	for i, it := range yamlx.Items(yamlx.Value(n, "read")) {
		s, ok := scalar(it)
		if !ok {
			continue
		}
		r := ReadRef{Text: s, Line: it.Line, Col: it.Column, Index: i}
		id, rest, ok := strings.Cut(s, ":")
		if ok {
			r.ID = id
			r.Path, r.Hint, _ = strings.Cut(rest, "#")
		}
		g.Read = append(g.Read, r)
	}
	return g
}

// stub is what the brief reads of the piece being extracted (D3).
type stub struct {
	File       string // as displayed
	Name       string
	Title      string
	Series     string
	SeriesPos  piece.Pos
	Pos        piece.Pos
	Estimate   string
	Voice      string
	Pad        string
	Goals      Goals
	HasGoals   bool
	Open       []string
	Scenes     int
	Keys       []string
	SourcesPos *piece.Pos // the stub's own `sources`, when it has some
}

func readStub(file, rel string, data []byte) (*stub, bool) {
	doc, _ := yamlx.Decode(file, data)
	if doc == nil {
		return nil, false
	}
	r := doc.Root
	s := &stub{File: file, Pos: piece.Pos{Line: r.Line, Col: r.Column}}
	for _, f := range yamlx.Fields(r) {
		s.Keys = append(s.Keys, f.Key.Value)
	}
	s.Name = strings.TrimSuffix(filepath.Base(rel), filepath.Ext(rel))
	if v := text(r, "piece"); nameRe.MatchString(v) {
		s.Name = v
	}
	s.Title = text(r, "title")
	s.Series = text(r, "series")
	if n := yamlx.Value(r, "series"); n != nil {
		s.SeriesPos = piece.Pos{Line: n.Line, Col: n.Column}
	}
	s.Estimate = text(r, "estimate")
	s.Voice = text(r, "voice")
	s.Pad = text(r, "pad")
	gn := yamlx.Value(r, "goals")
	s.Goals = readGoals(gn)
	s.HasGoals = s.Goals.Any()
	s.Open = texts(yamlx.Value(r, "open"))
	if sc := yamlx.Resolve(yamlx.Value(r, "scenes")); sc != nil && sc.Kind == yaml.SequenceNode {
		s.Scenes = len(sc.Content)
	}
	if k := yamlx.Key(r, "sources"); k != nil {
		s.SourcesPos = &piece.Pos{Line: k.Line, Col: k.Column}
	}
	return s, true
}

// progSource is a source of the programme.
type progSource struct {
	ID, URL, Ref string
	RefPos       piece.Pos
	Index        int
}

type programme struct {
	Name    string
	Sources []progSource
	Style   string
}

func readProgramme(root string) programme {
	var p programme
	data, err := os.ReadFile(filepath.Join(root, "programme.yaml"))
	if err != nil {
		return p
	}
	doc, _ := yamlx.Decode("programme.yaml", data)
	if doc == nil {
		return p
	}
	p.Name = text(doc.Root, "programme")
	p.Style = text(doc.Root, "style")
	seen := map[string]bool{}
	for i, it := range yamlx.Items(yamlx.Value(doc.Root, "sources")) {
		s := progSource{ID: text(it, "id"), URL: text(it, "url"), Ref: text(it, "ref"), Index: i}
		if n := yamlx.Value(it, "ref"); n != nil {
			s.RefPos = piece.Pos{Line: n.Line, Col: n.Column}
		}
		if s.ID == "" || s.URL == "" || seen[s.ID] {
			continue
		}
		seen[s.ID] = true
		p.Sources = append(p.Sources, s)
	}
	return p
}

// seriesFile is what the brief reads of the series file.
type seriesFile struct {
	File             string
	Name, Title      string
	Audience, Thread string
	Style, Voice     string
	Pieces           []string
}

func readSeriesFile(path string) (seriesFile, bool) {
	var s seriesFile
	data, err := os.ReadFile(path)
	if err != nil {
		return s, false
	}
	doc, _ := yamlx.Decode(path, data)
	if doc == nil {
		return s, false
	}
	r := doc.Root
	s = seriesFile{File: path, Name: text(r, "series"), Title: text(r, "title"), Audience: text(r, "audience"),
		Thread: text(r, "thread"), Style: text(r, "style"), Voice: text(r, "voice"), Pieces: texts(yamlx.Value(r, "pieces"))}
	return s, true
}

// Row is a piece of the series in the brief's table (D7).
type Row struct {
	N         int
	Name      string
	Title     string
	Aim       string
	Takeaways []string
	This      bool
	State     string // "", "no file yet" or "no goals"
}

// PrevScene is one scene's narration.
type PrevScene struct{ ID, Narration string }

// Previous is the preceding piece, quoted (D7).
type Previous struct {
	Name     string
	Scenes   []PrevScene
	Terminal string
	Note     string // why nothing is quoted
}

// readRow reads another piece of the series.
func readRow(root string, n int, name string, index map[string]string) (Row, string) {
	row := Row{N: n, Name: name}
	rel, ok := index[name]
	if !ok {
		row.State = "no file yet"
		return row, ""
	}
	data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
	if err != nil {
		row.State = "no file yet"
		return row, ""
	}
	doc, _ := yamlx.Decode(rel, data)
	if doc == nil {
		row.State = "no goals"
		return row, rel
	}
	row.Title = text(doc.Root, "title")
	g := readGoals(yamlx.Value(doc.Root, "goals"))
	row.Aim, row.Takeaways = g.Aim, g.Takeaways
	if !g.Any() {
		row.State = "no goals"
	}
	return row, rel
}

// readPrevious quotes the previous piece's narration and terminal text through lang.ReadPiece (D7).
func readPrevious(root, name, rel string) (*Previous, []lang.Finding) {
	pv := &Previous{Name: name}
	file := filepath.ToSlash(filepath.Clean(filepath.Join(root, rel)))
	data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
	if err != nil {
		pv.Note = "the previous piece has no file yet"
		return pv, nil
	}
	if doc, _ := yamlx.Decode(file, data); doc != nil {
		if sc := yamlx.Resolve(yamlx.Value(doc.Root, "scenes")); sc == nil || sc.Kind != yaml.SequenceNode || len(sc.Content) == 0 {
			pv.Note = "the previous piece has no scenes yet"
			return pv, nil
		}
	}
	p, found := lang.ReadPiece(file, data)
	if p == nil {
		msg := "the previous piece is no piece"
		for _, f := range found {
			if f.Sev == lang.Error {
				msg = fmt.Sprintf("%s:%d:%d: %s", f.File, f.Line, f.Col, f.Msg)
				break
			}
		}
		pv.Note = "the previous piece is refused, so the brief quotes nothing of it"
		return pv, []lang.Finding{{Sev: lang.Warning, Msg: fmt.Sprintf("the previous piece %s is refused (%s); the brief quotes nothing of it", name, msg)}}
	}
	var term []string
	for _, s := range p.Scenes {
		pv.Scenes = append(pv.Scenes, PrevScene{ID: s.ID, Narration: piece.Speech(s.Narration)})
		switch s.Form {
		case "terminal-static":
			if ls, ok := s.Visual["lines"].([]any); ok {
				for _, l := range ls {
					term = append(term, fmt.Sprint(l))
				}
				term = append(term, "")
			}
		case "terminal-interactive":
			if ls, ok := s.Visual["steps"].([]any); ok {
				had := false
				for _, l := range ls {
					if m, ok := l.(map[string]any); ok {
						if c, ok := m["type"]; ok {
							term = append(term, "$ "+fmt.Sprint(c))
							had = true
						}
					}
				}
				if had {
					term = append(term, "")
				}
			}
		}
	}
	pv.Terminal = strings.TrimSpace(strings.Join(term, "\n"))
	return pv, nil
}
