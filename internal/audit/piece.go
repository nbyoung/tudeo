// Package audit composes the content audit's brief, validates and records an agent's findings, and reports what has
// moved since the last audit (§ 12). It reads sources through internal/mirror and never edits a piece.
package audit

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path"
	"strings"

	"gopkg.in/yaml.v3"
)

// Source is one entry of a piece's `sources`.
type Source struct {
	ID     string   `yaml:"id"`
	URL    string   `yaml:"url"`
	Commit string   `yaml:"commit"`
	Paths  []string `yaml:"paths"`
}

// Scene is the part of a scene that the audit reads.
type Scene struct {
	ID        string    `yaml:"id"`
	Form      string    `yaml:"form"`
	Cites     []string  `yaml:"cites"`
	Narration string    `yaml:"narration"`
	Visual    yaml.Node `yaml:"visual"`
}

// Piece is the part of a piece that the audit reads. Unknown fields pass: the cut warns of them.
type Piece struct {
	Piece   string   `yaml:"piece"`
	Title   string   `yaml:"title"`
	Series  string   `yaml:"series"`
	Sources []Source `yaml:"sources"`
	Scenes  []Scene  `yaml:"scenes"`
}

// LoadPiece reads a piece file.
func LoadPiece(file string) (*Piece, error) {
	data, err := os.ReadFile(file)
	if err != nil {
		return nil, err
	}
	var p Piece
	if err := yaml.Unmarshal(data, &p); err != nil {
		return nil, fmt.Errorf("%s: %w", file, err)
	}
	return &p, nil
}

// Cite splits a cite, `<id>:<path>#<anchor>`.
func Cite(s string) (id, p string, ok bool) {
	id, rest, ok := strings.Cut(s, ":")
	if !ok || id == "" {
		return "", "", false
	}
	rest, _, _ = strings.Cut(rest, "#")
	return id, path.Clean(rest), rest != ""
}

// VisualText returns the scene's visual block as YAML, in the author's order.
func (s Scene) VisualText() string {
	if s.Visual.IsZero() {
		return ""
	}
	v := unflow(&s.Visual)
	b, err := yaml.Marshal(v)
	if err != nil {
		return ""
	}
	return strings.TrimRight(string(b), "\n")
}

// Digest hashes the scene's narration and visual text. The prototype hashes them as written, cue markers included.
func (s Scene) Digest() string {
	h := sha256.Sum256([]byte(s.Narration + "\x00" + s.VisualText()))
	return hex.EncodeToString(h[:6])
}

// paths returns the paths the audit reads of source id: the source's own `paths` and the scenes' cites, in order.
func (p *Piece) paths(id string, own []string) []string {
	seen := map[string]bool{}
	var out []string
	add := func(x string) {
		x = path.Clean(x)
		if !seen[x] {
			seen[x] = true
			out = append(out, x)
		}
	}
	for _, x := range own {
		add(x)
	}
	for _, sc := range p.Scenes {
		for _, c := range sc.Cites {
			if cid, cp, ok := Cite(c); ok && cid == id {
				add(cp)
			}
		}
	}
	return out
}

// unflow copies a node without flow style, so that the brief shows each field on its own line.
func unflow(n *yaml.Node) *yaml.Node {
	c := *n
	c.Style &^= yaml.FlowStyle
	c.Content = nil
	for _, x := range n.Content {
		c.Content = append(c.Content, unflow(x))
	}
	return &c
}
