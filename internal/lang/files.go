package lang

import (
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/nbyoung/tudeo/internal/yamlx"
	"gopkg.in/yaml.v3"
)

// fileBases lists the `x-tudeo-file` bases that checkFiles resolves (D15). A test keeps the list equal to the
// annotations of the schemas.
var fileBases = map[string]bool{"workspace": true, "piece": true, "media": true}

// mediaRootOf reads `media_root` from the configuration file at cfg, expanded, or "" when none is set.
func mediaRootOf(cfg string) string {
	if cfg == "" {
		return ""
	}
	data, err := os.ReadFile(cfg)
	if err != nil {
		return ""
	}
	d, _ := yamlx.Decode(cfg, data)
	if d == nil {
		return ""
	}
	v := yamlx.Value(d.Root, "media_root")
	if v == nil || v.Kind != yaml.ScalarNode || v.Value == "" {
		return ""
	}
	if v.Value == "~" || strings.HasPrefix(v.Value, "~/") {
		home, _ := os.UserHomeDir()
		return filepath.Join(home, v.Value[1:])
	}
	if !filepath.IsAbs(v.Value) {
		return ""
	}
	return v.Value
}

// mediaDir returns the name of a piece's media directory: the piece's `media`, then its series', then the
// programme's, then the programme's name (S6).
func (w *wset) mediaDir(f *wfile) string {
	if v := yamlx.Value(f.doc.Root, "media"); v != nil && v.Kind == yaml.ScalarNode && v.Value != "" {
		return v.Value
	}
	if sf := w.seriesOf(f); sf != nil {
		if v := yamlx.Value(sf.doc.Root, "media"); v != nil && v.Kind == yaml.ScalarNode && v.Value != "" {
			return v.Value
		}
	}
	if w.prog != nil {
		if v := yamlx.Value(w.prog.doc.Root, "media"); v != nil && v.Kind == yaml.ScalarNode && v.Value != "" {
			return v.Value
		}
		if v := yamlx.Value(w.prog.doc.Root, "programme"); v != nil && v.Kind == yaml.ScalarNode {
			return v.Value
		}
	}
	return ""
}

// seriesOf returns the series file that applies to a piece: its own `series` field, else the first series that lists it.
func (w *wset) seriesOf(f *wfile) *wfile {
	if v := yamlx.Value(f.doc.Root, "series"); v != nil && v.Kind == yaml.ScalarNode {
		return w.by[Series][v.Value]
	}
	for _, n := range sortedKeys(w.by[Series]) {
		sf := w.by[Series][n]
		for _, it := range yamlx.Items(yamlx.Value(sf.doc.Root, "pieces")) {
			if it.Kind == yaml.ScalarNode && it.Value == f.name {
				return sf
			}
		}
	}
	return nil
}

// checkFiles resolves each annotated path against its base and warns of one that climbs out of it, names a
// directory, or names no file (D15). Without media_root, the media paths wait and one note counts them.
func (w *wset) checkFiles(mediaRoot string) {
	skipped := 0
	var noteAt *wfile
	var noteNode *yaml.Node
	for _, f := range w.files {
		if f.doc == nil {
			continue
		}
		for _, a := range f.annots {
			if a.File == "" || !fileBases[a.File] {
				continue
			}
			p := a.Node.Value
			var base, desc string
			switch a.File {
			case "workspace":
				base, desc = w.root, "the workspace"
			case "piece":
				base, desc = filepath.Join(w.root, filepath.Dir(filepath.FromSlash(f.rel))), "the workspace"
			case "media":
				if mediaRoot == "" {
					if skipped == 0 {
						noteAt, noteNode = f, a.Node
					}
					skipped++
					continue
				}
				base, desc = filepath.Join(mediaRoot, w.mediaDir(f)), "the media directory"
			}
			wh := where(f.doc.Root, a.Loc)
			clean := path.Clean(filepath.ToSlash(p))
			outside := path.IsAbs(clean)
			if a.File != "piece" && !outside {
				outside = clean == ".." || strings.HasPrefix(clean, "../")
			}
			if a.File == "piece" && !outside { // a piece's path may climb, but only within the workspace
				full := filepath.Join(base, filepath.FromSlash(clean))
				if r, err := filepath.Rel(w.root, full); err != nil || r == ".." || strings.HasPrefix(r, ".."+string(filepath.Separator)) {
					outside = true
				}
			}
			if outside {
				w.add(f, a.Node, Warning, a.Loc, "%s%q lies outside %s%s", wh, p, desc, effectOf(a.Effect))
				continue
			}
			st, err := os.Stat(filepath.Join(base, filepath.FromSlash(clean)))
			switch {
			case err != nil:
				w.add(f, a.Node, Warning, a.Loc, "%sno file %s%s", wh, p, effectOf(a.Effect))
			case st.IsDir():
				w.add(f, a.Node, Warning, a.Loc, "%s%q is a directory, not a file%s", wh, p, effectOf(a.Effect))
			}
		}
	}
	if skipped > 0 {
		w.add(noteAt, noteNode, Note, nil, "media_root is not configured; %d media files not checked", skipped)
	}
}
