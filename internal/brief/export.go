package brief

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/nbyoung/tudeo/internal/lang"
	"github.com/nbyoung/tudeo/internal/mirror"
)

// Export is what one source's export wrote.
type Export struct {
	Files   []string // slash paths written, in tree order
	Bytes   int64
	Skipped []Skip
}

// Skip is an entry the export left out, and why.
type Skip struct{ Path, Why string }

// unsafe reports whether a `read` path leaves the source: absolute, or holding a `..` segment.
func unsafe(p string) bool {
	if strings.HasPrefix(p, "/") {
		return true
	}
	for _, seg := range strings.Split(p, "/") {
		if seg == ".." {
			return true
		}
	}
	return false
}

// isBinary applies Git's own rule: a NUL byte in the first 8000 bytes.
func isBinary(b []byte) bool {
	if len(b) > 8000 {
		b = b[:8000]
	}
	return bytes.IndexByte(b, 0) >= 0
}

// ExportSource writes the root's files and each read path of a commit into dir, through m.Tree and m.Blob. A read
// path that the export cannot serve returns a warning whose Loc names the path, for the caller to place; the source's
// id is dir's base name.
func ExportSource(ctx context.Context, m *mirror.Mirror, commit, dir string, read []string) (Export, []lang.Finding, error) {
	var ex Export
	var fs []lang.Finding
	id := filepath.Base(dir)
	done := map[string]bool{}
	write := func(es []mirror.Entry) error {
		for _, e := range es {
			if err := ctx.Err(); err != nil {
				return err
			}
			if done[e.Path] || e.Kind == "dir" {
				continue
			}
			done[e.Path] = true
			switch e.Kind {
			case "link":
				ex.Skipped = append(ex.Skipped, Skip{e.Path, "symbolic link"})
				continue
			case "module":
				ex.Skipped = append(ex.Skipped, Skip{e.Path, "submodule"})
				continue
			}
			data, ok := m.Blob(ctx, commit, e.Path)
			if !ok {
				if err := ctx.Err(); err != nil {
					return err
				}
				return fmt.Errorf("%s: cannot read %s at %s", id, e.Path, commit[:12])
			}
			if isBinary(data) {
				ex.Skipped = append(ex.Skipped, Skip{e.Path, "binary file"})
				continue
			}
			dst := filepath.Join(dir, filepath.FromSlash(e.Path))
			if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
				return err
			}
			if err := os.WriteFile(dst, data, 0o644); err != nil {
				return err
			}
			ex.Files = append(ex.Files, e.Path)
			ex.Bytes += int64(len(data))
		}
		return nil
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return ex, nil, err
	}
	root, ok, err := m.Tree(ctx, commit, "", false)
	if err != nil {
		return ex, nil, err
	}
	if ok {
		if err := write(root); err != nil {
			return ex, nil, err
		}
	}
	for _, p := range read {
		clean := path.Clean(strings.TrimSuffix(p, "/"))
		if clean == "." || unsafe(clean) {
			fs = append(fs, lang.Finding{Sev: lang.Warning, Loc: []string{p},
				Msg: fmt.Sprintf("%s: %q leaves the source; not exported", id, p)})
			continue
		}
		es, ok, err := m.Tree(ctx, commit, clean, true)
		if err != nil {
			return ex, fs, err
		}
		if !ok {
			fs = append(fs, lang.Finding{Sev: lang.Warning, Loc: []string{p},
				Msg: fmt.Sprintf("%s has no %s at %s; not exported", id, clean, commit[:12])})
			continue
		}
		if err := write(es); err != nil {
			return ex, fs, err
		}
	}
	return ex, fs, nil
}
