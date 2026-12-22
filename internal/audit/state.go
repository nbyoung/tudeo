package audit

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"gopkg.in/yaml.v3"
)

// exportedFile is one file the brief exported at one of its commits.
type exportedFile struct {
	Commit  string `yaml:"commit"`
	Path    string `yaml:"path"`
	Lines   int    `yaml:"lines"`
	Skipped string `yaml:"skipped,omitempty"`
}

// stateSource is a source as the brief read it.
type stateSource struct {
	ID    string         `yaml:"id"`
	URL   string         `yaml:"url"`
	Ref   string         `yaml:"ref"`
	Kind  string         `yaml:"kind"`
	Cited string         `yaml:"cited,omitempty"` // with two commits
	Read  string         `yaml:"read"`
	Files []exportedFile `yaml:"files,omitempty"` // at the brief's commits alone
	Paths []PathState    `yaml:"paths,omitempty"` // each path of the source with its object at the read commit
}

// commits returns the brief's commits of the source.
func (s stateSource) commits() []string {
	if s.Cited == "" {
		return []string{s.Read}
	}
	return []string{s.Cited, s.Read}
}

// fact is what Tudeo computes of an earlier finding (D10).
type fact struct {
	ID       string `yaml:"id"`
	Reads    bool   `yaml:"reads"` // the claim reads as recorded
	Advanced bool   `yaml:"advanced"`
	Changed  []bool `yaml:"changed,omitempty"` // per evidence item
}

// state is what --record needs of the brief (D2).
type state struct {
	Brief    string        `yaml:"brief"`
	Date     string        `yaml:"date"`
	Prompt   string        `yaml:"prompt"`
	Piece    string        `yaml:"piece"`
	Baseline string        `yaml:"baseline,omitempty"` // the SHA-256 of the record the brief carried
	Sources  []stateSource `yaml:"sources"`
	Scenes   []SceneHash   `yaml:"scenes"`
	Facts    []fact        `yaml:"facts,omitempty"`
}

func (s *state) source(id string) *stateSource {
	for i := range s.Sources {
		if s.Sources[i].ID == id {
			return &s.Sources[i]
		}
	}
	return nil
}

// id returns the brief's id: `b-` and 12 hexadecimal digits of the SHA-256 of what the brief carries. The date is
// left out (D2).
func (s *state) id(objects map[string][]string) string {
	type source struct {
		ID, URL, Ref, Cited, Read string
		Objects                   []string
	}
	v := struct {
		Piece, Prompt string
		Sources       []source
		Scenes        []SceneHash
		Baseline      string
	}{Piece: s.Piece, Prompt: s.Prompt, Scenes: s.Scenes, Baseline: s.Baseline}
	for _, x := range s.Sources {
		v.Sources = append(v.Sources, source{x.ID, x.URL, x.Ref, x.Cited, x.Read, objects[x.ID]})
	}
	b, err := json.Marshal(v)
	if err != nil {
		panic(err) // plain strings alone
	}
	sum := sha256.Sum256(b)
	return "b-" + hex.EncodeToString(sum[:6])
}

func stateFile(dir string) string { return filepath.Join(dir, "state.yaml") }

func loadState(dir string) (*state, error) {
	b, err := os.ReadFile(stateFile(dir))
	if err != nil {
		return nil, err
	}
	var s state
	if err := yaml.Unmarshal(b, &s); err != nil {
		return nil, fmt.Errorf("%s: %w", stateFile(dir), err)
	}
	return &s, nil
}
