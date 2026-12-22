package audit

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/nbyoung/tudeo/internal/piece"
	"github.com/nbyoung/tudeo/internal/yamlx"
	"gopkg.in/yaml.v3"
)

// SceneHash holds a scene's digests by field (M7). An empty digest means the scene has no such text.
type SceneHash struct {
	ID        string `yaml:"id" json:"id"`
	Narration string `yaml:"narration,omitempty" json:"narration,omitempty"` // piece.FoldDigest of the narration
	Visual    string `yaml:"visual,omitempty" json:"visual,omitempty"`       // the visual text and a vector source
	Describe  string `yaml:"describe,omitempty" json:"describe,omitempty"`   // the describe text, whitespace collapsed
}

func (h SceneHash) empty() bool { return h.Narration == "" && h.Visual == "" && h.Describe == "" }

// same reports whether every digest is equal.
func (h SceneHash) same(o SceneHash) bool {
	return h.Narration == o.Narration && h.Visual == o.Visual && h.Describe == o.Describe
}

// fields names the digests that differ.
func (h SceneHash) fields(o SceneHash) []string {
	var out []string
	if h.Narration != o.Narration {
		out = append(out, "narration")
	}
	if h.Visual != o.Visual {
		out = append(out, "visual")
	}
	if h.Describe != o.Describe {
		out = append(out, "describe")
	}
	return out
}

func digest8(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:4])
}

func collapse(s string) string { return strings.Join(strings.Fields(s), " ") }

// canonical returns a value with every scalar as its text, whitespace collapsed; encoding/json sorts the keys.
func canonical(v any) any {
	switch t := v.(type) {
	case map[string]any:
		m := map[string]any{}
		for k, e := range t {
			m[k] = canonical(e)
		}
		return m
	case map[any]any:
		m := map[string]any{}
		for k, e := range t {
			m[fmt.Sprint(k)] = canonical(e)
		}
		return m
	case []any:
		l := make([]any, len(t))
		for i, e := range t {
			l[i] = canonical(e)
		}
		return l
	case nil:
		return ""
	case time.Time:
		return t.Format(time.RFC3339Nano)
	case string:
		return collapse(t)
	}
	return collapse(fmt.Sprint(v))
}

// vectorSource returns the file that a vector scene's `source` names, resolved against dir, or "".
func vectorSource(s piece.Scene, dir string) string {
	if s.Form != "vector" {
		return ""
	}
	name, _ := s.Visual["source"].(string)
	if name == "" {
		return ""
	}
	return filepath.Join(dir, filepath.FromSlash(name))
}

// Hashes returns the hashes of every scene of p, in order. dir is the piece file's directory, against which a
// vector source resolves.
func Hashes(p *piece.Piece, dir string) []SceneHash {
	out := make([]SceneHash, 0, len(p.Scenes))
	for _, s := range p.Scenes {
		h := SceneHash{ID: s.ID}
		if piece.Fold(s.Narration) != "" {
			h.Narration = piece.FoldDigest(s.Narration)
		}
		rest := map[string]any{}
		for k, v := range s.Visual {
			if k == "describe" {
				if d := collapse(fmt.Sprint(v)); v != nil && d != "" {
					h.Describe = digest8([]byte(d))
				}
				continue
			}
			rest[k] = v
		}
		if len(rest) > 0 {
			b, err := json.Marshal(canonical(rest))
			if err != nil {
				b = []byte(fmt.Sprint(rest))
			}
			if src := vectorSource(s, dir); src != "" {
				sum := "missing"
				if data, err := os.ReadFile(src); err == nil {
					x := sha256.Sum256(data)
					sum = hex.EncodeToString(x[:])
				}
				b = append(append(b, 0), sum...)
			}
			h.Visual = digest8(b)
		}
		out = append(out, h)
	}
	return out
}

// sceneFolds returns each scene's folded text: its narration, each text of its visual block and its describe (D8).
func (pf *pieceFile) sceneFolds() map[string]string {
	out := map[string]string{}
	for _, s := range pf.p.Scenes {
		parts := []string{piece.Fold(s.Narration)}
		var walk func(n *yaml.Node, depth int)
		walk = func(n *yaml.Node, depth int) {
			if n == nil || depth > 16 {
				return
			}
			n = yamlx.Resolve(n)
			switch n.Kind {
			case yaml.MappingNode:
				for _, f := range yamlx.Fields(n) {
					walk(f.Value, depth+1)
				}
			case yaml.SequenceNode:
				for _, c := range n.Content {
					walk(c, depth+1)
				}
			case yaml.ScalarNode:
				parts = append(parts, piece.Fold(n.Value))
			}
		}
		walk(pf.scenes[s.ID].visual, 0)
		out[s.ID] = collapse(strings.Join(parts, " "))
	}
	return out
}

// quotes reports whether the folded words of claim occur as a contiguous run in folded.
func quotes(folded, claim string) bool {
	c := piece.Fold(claim)
	return c != "" && strings.Contains(" "+folded+" ", " "+c+" ")
}

// comparison is the scenes of a piece now against those the record holds (D12).
type comparison struct {
	changed map[string][]string // id → the fields that differ
	added   []string
	removed []string
	renamed map[string]string // old id → new id
}

func compareScenes(recorded, now []SceneHash) comparison {
	c := comparison{changed: map[string][]string{}, renamed: map[string]string{}}
	was := map[string]SceneHash{}
	for _, h := range recorded {
		was[h.ID] = h
	}
	have := map[string]bool{}
	for _, h := range now {
		have[h.ID] = true
	}
	taken := map[string]bool{}
	for _, h := range now {
		if old, ok := was[h.ID]; ok {
			if !old.same(h) {
				c.changed[h.ID] = old.fields(h)
			}
			continue
		}
		if h.empty() {
			continue
		}
		renamed := false
		for _, old := range recorded {
			if !have[old.ID] && !taken[old.ID] && old.same(h) {
				c.renamed[old.ID], taken[old.ID], renamed = h.ID, true, true
				break
			}
		}
		if !renamed {
			c.added = append(c.added, h.ID)
		}
	}
	for _, h := range recorded {
		if !have[h.ID] && !taken[h.ID] {
			c.removed = append(c.removed, h.ID)
		}
	}
	return c
}

// rename maps scene ids of the record to their names now.
func (c comparison) rename(ids []string) []string {
	out := make([]string, len(ids))
	for i, id := range ids {
		out[i] = id
		if n, ok := c.renamed[id]; ok {
			out[i] = n
		}
	}
	return out
}
