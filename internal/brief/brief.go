// Package brief composes the extraction brief: the prompt that leads an agent from a subject's artefacts, a series and
// the author's goals to a piece's YAML (task 8f24).
package brief

import (
	"bytes"
	_ "embed"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"text/template"
	"time"

	"gopkg.in/yaml.v3"
)

var cueRe = regexp.MustCompile(`\s*\[\[[^\]]*\]\]`) // the brief quotes narration without cue markers (M7)

// Prompt names the embedded prompt and its version (M8).
const Prompt = "extract/1"

// WordsPerMinute is the synthetic voice's pace the budget assumes; the prototype does not read it from the voice (M5).
const WordsPerMinute = 140

//go:embed prompt/extract-1.md
var promptText string

// ErrHasScenes reports a piece that already holds scenes: extraction starts from a stub.
var ErrHasScenes = errors.New("the piece already holds scenes; extraction starts from a stub, and the refinement brief revises a piece")

// Goals is the author's `goals` block (M3).
type Goals struct {
	Aim       string   `yaml:"aim"`
	Takeaways []string `yaml:"takeaways"`
	Show      []string `yaml:"show"`
	Avoid     []string `yaml:"avoid"`
	Read      []string `yaml:"read"`
}

// Any reports whether the block states anything.
func (g Goals) Any() bool {
	return g.Aim != "" || len(g.Takeaways)+len(g.Show)+len(g.Avoid)+len(g.Read) > 0
}

type stub struct {
	Piece    string `yaml:"piece"`
	Title    string `yaml:"title"`
	Series   string `yaml:"series"`
	Estimate string `yaml:"estimate"`
	Goals    Goals  `yaml:"goals"`
	Scenes   []any  `yaml:"scenes"`
}

type seriesFile struct {
	Series   string   `yaml:"series"`
	Title    string   `yaml:"title"`
	Audience string   `yaml:"audience"`
	Thread   string   `yaml:"thread"`
	Style    string   `yaml:"style"` // a workspace-relative file of house style (M8)
	Pieces   []string `yaml:"pieces"`
}

type programmeFile struct {
	Programme string `yaml:"programme"`
	Sources   []struct {
		ID  string `yaml:"id"`
		URL string `yaml:"url"`
	} `yaml:"sources"`
}

// Source is one of the programme's sources, pinned or not.
type Source struct {
	ID, URL, Commit string
}

// Neighbour is a row of the series table.
type Neighbour struct {
	N                int
	Name, Title, Aim string
	This             bool
}

// Previous is the preceding piece, quoted.
type Previous struct {
	Name     string
	Scenes   []PrevScene
	Terminal string
}

// PrevScene is one scene's narration.
type PrevScene struct{ ID, Narration string }

// Budget is the guidance derived from the estimate (M5).
type Budget struct{ MinScenes, MaxScenes, Words, WPM int }

// Input is what the command reads before it composes.
type Input struct {
	Workspace  string            // the workspace root
	PieceFile  string            // the stub's path, relative to the workspace root
	Pins       map[string]string // source id -> commit; absent means unpinned
	SourcesDir string            // where the exported files sit, as the brief names it
	Version    string            // tudeo's version
}

// Data is the template's input.
type Data struct {
	Prompt, Version, Piece, Title, PieceFile, SourcesDir, KeepFields  string
	Series, SeriesTitle, Audience, Thread, Estimate, Style, StyleFile string
	Goals                                                             Goals
	Index, Count                                                      int
	Neighbours                                                        []Neighbour
	Previous                                                          *Previous
	Next                                                              *Neighbour
	Sources                                                           []Source
	Unpinned                                                          bool
	Budget                                                            Budget
	NoMedia                                                           bool
}

func readYAML(path string, v any) error {
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if err := yaml.Unmarshal(b, v); err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	return nil
}

// Load reads the workspace, the stub, the series and the neighbouring pieces. It returns ErrHasScenes for a piece that
// holds scenes.
func Load(in Input) (*Data, error) {
	piecePath := filepath.Join(in.Workspace, in.PieceFile)
	var st stub
	if err := readYAML(piecePath, &st); err != nil {
		return nil, err
	}
	if len(st.Scenes) > 0 {
		return nil, fmt.Errorf("%s holds %d scenes: %w", in.PieceFile, len(st.Scenes), ErrHasScenes)
	}
	if st.Piece == "" {
		base := filepath.Base(in.PieceFile)
		st.Piece = strings.TrimSuffix(base, filepath.Ext(base))
	}
	var prog programmeFile
	if err := readYAML(filepath.Join(in.Workspace, "programme.yaml"), &prog); err != nil {
		return nil, fmt.Errorf("the workspace needs a programme.yaml: %w", err)
	}
	d := &Data{Prompt: Prompt, Version: in.Version, Piece: st.Piece, Title: st.Title, PieceFile: in.PieceFile,
		SourcesDir: in.SourcesDir, Estimate: st.Estimate, Goals: st.Goals, Series: st.Series, NoMedia: true}
	d.KeepFields = keepFields(piecePath)
	d.Goals.Aim = strings.TrimSpace(d.Goals.Aim)
	for _, s := range prog.Sources {
		src := Source{ID: s.ID, URL: s.URL, Commit: in.Pins[s.ID]}
		if src.Commit == "" {
			d.Unpinned = true
		}
		d.Sources = append(d.Sources, src)
	}
	if d.Series != "" {
		var sf seriesFile
		if err := readYAML(filepath.Join(in.Workspace, "series", d.Series+".yaml"), &sf); err != nil {
			return nil, fmt.Errorf("the piece's series: %w", err)
		}
		d.SeriesTitle, d.Audience, d.Thread = sf.Title, strings.TrimSpace(sf.Audience), strings.TrimSpace(sf.Thread)
		if d.SeriesTitle == "" {
			d.SeriesTitle = d.Series
		}
		if sf.Style != "" {
			b, err := os.ReadFile(filepath.Join(in.Workspace, sf.Style))
			if err != nil {
				return nil, fmt.Errorf("the series' style file: %w", err)
			}
			d.Style, d.StyleFile = strings.TrimSpace(string(b)), sf.Style
		}
		d.Count = len(sf.Pieces)
		files := map[string]string{}
		for i, name := range sf.Pieces {
			n := Neighbour{N: i + 1, Name: name, This: name == d.Piece}
			if n.This {
				n.Title, d.Index = st.Title, i+1
			} else if f, ok := findPiece(in.Workspace, name); ok {
				var ns stub
				if err := readYAML(f, &ns); err != nil {
					return nil, err
				}
				n.Title, n.Aim = ns.Title, ns.Goals.Aim
				files[name] = f
			}
			d.Neighbours = append(d.Neighbours, n)
		}
		if i := d.Index; i > 1 {
			if f, ok := files[d.Neighbours[i-2].Name]; ok {
				prev, err := loadPrevious(f, d.Neighbours[i-2].Name)
				if err != nil {
					return nil, err
				}
				d.Previous = prev
			}
		}
		if i := d.Index; i > 0 && i < len(d.Neighbours) {
			n := d.Neighbours[i]
			d.Next = &n
		}
	}
	d.Budget = BudgetFor(st.Estimate)
	return d, nil
}

// keepFields names the stub's top-level keys, in order, as the brief tells the agent to keep.
func keepFields(path string) string {
	var doc yaml.Node
	b, _ := os.ReadFile(path)
	if yaml.Unmarshal(b, &doc) != nil || len(doc.Content) == 0 {
		return "`piece`, `title`"
	}
	var ks []string
	for i := 0; i+1 < len(doc.Content[0].Content); i += 2 {
		ks = append(ks, "`"+doc.Content[0].Content[i].Value+"`")
	}
	return strings.Join(ks, ", ")
}

// findPiece looks for pieces/<name>.yaml, in the pieces directory or any subdirectory.
func findPiece(ws, name string) (string, bool) {
	var found string
	_ = filepath.WalkDir(filepath.Join(ws, "pieces"), func(p string, e os.DirEntry, err error) error {
		if err == nil && !e.IsDir() && e.Name() == name+".yaml" && found == "" {
			found = p
		}
		return nil
	})
	return found, found != ""
}

func loadPrevious(path, name string) (*Previous, error) {
	var raw struct {
		Scenes []struct {
			ID        string         `yaml:"id"`
			Form      string         `yaml:"form"`
			Narration string         `yaml:"narration"`
			Visual    map[string]any `yaml:"visual"`
		} `yaml:"scenes"`
	}
	if err := readYAML(path, &raw); err != nil {
		return nil, err
	}
	if len(raw.Scenes) == 0 {
		return nil, nil
	}
	p := &Previous{Name: name}
	var term []string
	for _, s := range raw.Scenes {
		p.Scenes = append(p.Scenes, PrevScene{s.ID, strings.Join(strings.Fields(cueRe.ReplaceAllString(s.Narration, "")), " ")})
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
				for _, l := range ls {
					if m, ok := l.(map[string]any); ok {
						if c, ok := m["type"]; ok {
							term = append(term, "$ "+fmt.Sprint(c))
						}
					}
				}
				term = append(term, "")
			}
		}
	}
	p.Terminal = strings.TrimSpace(strings.Join(term, "\n"))
	return p, nil
}

// BudgetFor derives the budget from an estimate such as "3m": three to four scenes a minute, and 140 words a minute.
func BudgetFor(estimate string) Budget {
	d, err := time.ParseDuration(estimate)
	if err != nil || d <= 0 {
		d = 3 * time.Minute
	}
	m := d.Minutes()
	return Budget{MinScenes: int(math.Round(m * 3)), MaxScenes: int(math.Round(m * 4)),
		Words: int(math.Round(m*WordsPerMinute/10) * 10), WPM: WordsPerMinute}
}

// Compose renders the brief.
func Compose(d *Data) ([]byte, error) {
	t, err := template.New(Prompt).Funcs(template.FuncMap{
		"inc":  func(i int) int { return i + 1 },
		"join": strings.Join,
	}).Parse(promptText)
	if err != nil {
		return nil, err
	}
	var b bytes.Buffer
	if err := t.Execute(&b, d); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}
