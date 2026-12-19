package audit

import (
	"fmt"
	"os"
	"path/filepath"

	"gopkg.in/yaml.v3"
)

// FileInfo records a cited path's length in lines at the cited commit and at the tip; -1 means the commit lacks it.
type FileInfo struct {
	Path       string `yaml:"path"`
	CitedLines int    `yaml:"cited_lines"`
	TipLines   int    `yaml:"tip_lines"`
}

// Resolved is a source as the brief read it.
type Resolved struct {
	ID     string     `yaml:"id"`
	URL    string     `yaml:"url"`
	Trunk  string     `yaml:"trunk"`
	Paths  []string   `yaml:"paths"`
	Cited  string     `yaml:"cited"` // the full commit the piece cites, or the branch tip it names (M8)
	Read   string     `yaml:"read"`  // the trunk's tip the brief gave
	Branch bool       `yaml:"branch,omitempty"`
	Files  []FileInfo `yaml:"files"`
}

// SceneDigest is a scene's id and the digest of its text.
type SceneDigest struct {
	ID     string `yaml:"id"`
	Digest string `yaml:"digest"`
}

// State is what `tudeo audit` leaves beside the brief, so that --record can reject findings for another brief.
type State struct {
	Piece   string        `yaml:"piece"`
	Brief   string        `yaml:"brief"`
	Sources []Resolved    `yaml:"sources"`
	Scenes  []SceneDigest `yaml:"scenes"`
}

// StateFile is the path of the state inside an audit directory.
func StateFile(dir string) string { return filepath.Join(dir, "state.yaml") }

func (s *State) save(dir string) error {
	b, err := yaml.Marshal(s)
	if err != nil {
		return err
	}
	return os.WriteFile(StateFile(dir), b, 0o644)
}

func loadState(dir string) (*State, error) {
	b, err := os.ReadFile(StateFile(dir))
	if err != nil {
		return nil, fmt.Errorf("no brief to record against (%s): run tudeo audit first", StateFile(dir))
	}
	var s State
	if err := yaml.Unmarshal(b, &s); err != nil {
		return nil, fmt.Errorf("%s: %w", StateFile(dir), err)
	}
	return &s, nil
}
