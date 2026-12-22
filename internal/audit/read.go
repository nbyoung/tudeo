package audit

import (
	"errors"
	"os"
	"path"
	"strings"

	"github.com/nbyoung/tudeo/internal/lang"
	"github.com/nbyoung/tudeo/internal/piece"
	"github.com/nbyoung/tudeo/internal/yamlx"
	"gopkg.in/yaml.v3"
)

// Citation is one entry of a piece's `sources`, as the piece writes it.
type Citation struct {
	ID, URL, Commit string
	Paths           []string
	Pos, CommitPos  piece.Pos // the entry, and its `commit` value or the entry without one
}

// sceneDoc is what the audit reads of a scene from the piece's document: its visual block as the piece writes it,
// and its cites.
type sceneDoc struct {
	visual *yaml.Node // the visual mapping, or nil
	cites  []cite
}

type cite struct {
	raw          string
	id, path     string
	anchor       string
	line, column int
}

// pieceFile is a piece as the audit reads it: through lang.ReadPiece, as the cut does, and the fields the decoder
// drops, `title`, `open`, `sources` and `cites`, from the same document.
type pieceFile struct {
	file    string
	p       *piece.Piece
	title   string
	open    []string
	sources []Citation
	scenes  map[string]sceneDoc // by scene id
	warns   []string
}

// StubError is a stub: a piece without scenes, which is valid (6d63 D12) and holds nothing to audit.
type StubError struct{ File, Piece string }

func (e *StubError) Error() string {
	return e.File + ": " + StubNote
}

// StubNote says why a stub is not audited.
const StubNote = "a stub: the piece has no scenes yet, so there is nothing to audit"

// stubName returns the name of the piece that doc holds when it is a stub: `scenes` is absent or an empty list, and
// no error concerns anything else.
func stubName(doc *yamlx.Doc, found []lang.Finding) (string, bool) {
	if v := yamlx.Value(doc.Root, "scenes"); v != nil && (v.Kind != yaml.SequenceNode || len(v.Content) > 0) {
		return "", false
	}
	for _, f := range found {
		if f.Sev == lang.Error && !(len(f.Loc) == 1 && f.Loc[0] == "scenes") {
			return "", false
		}
	}
	return scalarOf(doc.Root, "piece"), true
}

// loadPiece reads a piece file. A stub is a *StubError; another piece with errors is an error that lists them.
func loadPiece(file string) (*pieceFile, error) {
	data, err := os.ReadFile(file)
	if err != nil {
		return nil, err
	}
	p, found := lang.ReadPiece(file, data)
	if p == nil {
		if doc, _ := yamlx.Decode(file, data); doc != nil {
			if name, ok := stubName(doc, found); ok {
				return nil, &StubError{file, name}
			}
		}
		var lines []string
		for _, f := range found {
			if f.Sev == lang.Error {
				lines = append(lines, f.String())
			}
		}
		return nil, errors.New(strings.Join(lines, "\n"))
	}
	pf := &pieceFile{file: file, p: p, scenes: map[string]sceneDoc{}}
	for _, f := range found {
		if f.Sev == lang.Warning {
			pf.warns = append(pf.warns, f.String())
		}
	}
	doc, _ := yamlx.Decode(file, data)
	if doc == nil {
		return nil, errors.New(file + ": the piece cannot be read")
	}
	pf.title = scalarOf(doc.Root, "title")
	for _, it := range yamlx.Items(yamlx.Value(doc.Root, "open")) {
		if it.Kind == yaml.ScalarNode {
			pf.open = append(pf.open, strings.TrimSpace(it.Value))
		}
	}
	pf.sources = citations(doc.Root)
	for _, s := range yamlx.Items(yamlx.Value(doc.Root, "scenes")) {
		id := scalarOf(s, "id")
		var d sceneDoc
		if v := yamlx.Value(s, "visual"); v != nil && v.Kind == yaml.MappingNode {
			d.visual = v
		}
		for _, c := range yamlx.Items(yamlx.Value(s, "cites")) {
			if c.Kind != yaml.ScalarNode {
				continue
			}
			src, rest, ok := strings.Cut(c.Value, ":")
			rest, anchor, _ := strings.Cut(rest, "#")
			if !ok || src == "" || rest == "" {
				continue // the schema's warning stands
			}
			d.cites = append(d.cites, cite{raw: c.Value, id: src, path: rest, anchor: anchor, line: c.Line, column: c.Column})
		}
		pf.scenes[id] = d
	}
	return pf, nil
}

func citations(root *yaml.Node) []Citation {
	var out []Citation
	for _, s := range yamlx.Items(yamlx.Value(root, "sources")) {
		if s.Kind != yaml.MappingNode {
			continue
		}
		c := Citation{ID: scalarOf(s, "id"), URL: scalarOf(s, "url"), Commit: scalarOf(s, "commit"),
			Pos: piece.Pos{Line: s.Line, Col: s.Column}}
		c.CommitPos = c.Pos
		if v := yamlx.Value(s, "commit"); v != nil {
			c.CommitPos = piece.Pos{Line: v.Line, Col: v.Column}
		}
		for _, p := range yamlx.Items(yamlx.Value(s, "paths")) {
			if p.Kind == yaml.ScalarNode {
				c.Paths = append(c.Paths, p.Value)
			}
		}
		if c.ID != "" {
			out = append(out, c)
		}
	}
	return out
}

// ReadSources returns a piece file's title and its cited sources, each URL as the workspace's programme.yaml gives it
// for the source's id, or the piece's own outside a workspace (043c D14).
func ReadSources(root, file string) (title string, sources []Citation, err error) {
	data, err := os.ReadFile(file)
	if err != nil {
		return "", nil, err
	}
	doc, _ := yamlx.Decode(file, data)
	if doc == nil {
		return "", nil, errors.New(file + ": the piece cannot be read")
	}
	urls := programmeURLs(root)
	sources = citations(doc.Root)
	for i, s := range sources {
		if u := urls[s.ID]; u != "" {
			sources[i].URL = u
		}
	}
	return scalarOf(doc.Root, "title"), sources, nil
}

// programmeURLs returns the URL that programme.yaml at root gives each source id, read leniently; nil without one.
func programmeURLs(root string) map[string]string {
	if root == "" {
		return nil
	}
	file := path.Join(root, "programme.yaml")
	data, err := os.ReadFile(file)
	if err != nil {
		return nil
	}
	urls := map[string]string{}
	doc, _ := yamlx.Decode(file, data)
	if doc == nil {
		return urls
	}
	for _, it := range yamlx.Items(yamlx.Value(doc.Root, "sources")) {
		if id := scalarOf(it, "id"); id != "" {
			if _, dup := urls[id]; !dup {
				urls[id] = scalarOf(it, "url")
			}
		}
	}
	return urls
}

func scalarOf(m *yaml.Node, key string) string {
	if v := yamlx.Value(m, key); v != nil && v.Kind == yaml.ScalarNode {
		return v.Value
	}
	return ""
}
