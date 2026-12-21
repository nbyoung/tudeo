package lang

import (
	"os"
	"path/filepath"
	"sort"

	"github.com/nbyoung/tudeo/internal/yamlx"
	"gopkg.in/yaml.v3"
)

// Pieces returns the workspace's piece index (6d63 D4): each piece's name, which is its `piece` field when that holds
// a valid name and the file's base name otherwise, mapped to its slash path from root. Of two files that claim one
// name, the first in path order holds it. Audit and takes files are no pieces.
func Pieces(root string) map[string]string {
	base := filepath.Join(root, "pieces")
	var rels []string
	filepath.WalkDir(base, func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() || d.Type()&os.ModeSymlink != 0 {
			return nil
		}
		rel, _ := filepath.Rel(root, p)
		rel = filepath.ToSlash(rel)
		if k, ok := KindOf(rel); ok && k == Piece {
			rels = append(rels, rel)
		}
		return nil
	})
	sort.Strings(rels)
	out := map[string]string{}
	for _, rel := range rels {
		name := stem(rel)
		if data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel))); err == nil {
			if d, _ := yamlx.Decode(rel, data); d != nil {
				if v := yamlx.Value(d.Root, "piece"); v != nil && v.Kind == yaml.ScalarNode && nameRe.MatchString(v.Value) {
					name = v.Value
				}
			}
		}
		if _, dup := out[name]; !dup {
			out[name] = rel
		}
	}
	return out
}
