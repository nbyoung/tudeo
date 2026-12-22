package audit

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"

	"github.com/nbyoung/tudeo/internal/mirror"
)

// Exported is one file the export considered.
type Exported struct {
	Path    string // slash path from the source's root
	Object  string // the blob's id, from mirror.Object
	Lines   int    // the count of lines, for a file written
	Skipped string // why the file was not written: "binary", "submodule", "symbolic link" or "Git LFS pointer"; ""
}

var lfsHead = []byte("version https://git-lfs.github.com/spec/v1")

// export writes path at commit beneath dest, at dest/<path>: a file, or every file beneath a directory, listed by
// m.Tree with deep true and read by m.Blob. It writes regular files alone and skips the rest with a reason. ok is
// false when the commit holds no such path.
func export(ctx context.Context, m *mirror.Mirror, commit, path, dest string) (files []Exported, ok bool, err error) {
	entries, ok, err := m.Tree(ctx, commit, path, true)
	if err != nil || !ok {
		return nil, ok, err
	}
	for _, e := range entries {
		if err := ctx.Err(); err != nil {
			return nil, false, err
		}
		if e.Kind == "dir" || !plainPath(e.Path) {
			continue
		}
		x := Exported{Path: e.Path}
		x.Object, _, _ = m.Object(ctx, commit, e.Path)
		switch e.Kind {
		case "link":
			x.Skipped = "symbolic link"
		case "module":
			x.Skipped = "submodule"
		default:
			data, found := m.Blob(ctx, commit, e.Path)
			if !found {
				if err := ctx.Err(); err != nil {
					return nil, false, err
				}
				return nil, false, &readError{path: e.Path, commit: commit}
			}
			switch {
			case binary(data):
				x.Skipped = "binary"
			case bytes.HasPrefix(data, lfsHead):
				x.Skipped = "Git LFS pointer"
			default:
				dst := filepath.Join(dest, filepath.FromSlash(e.Path))
				if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
					return nil, false, err
				}
				if err := os.WriteFile(dst, data, 0o644); err != nil {
					return nil, false, err
				}
				x.Lines = countLines(data)
			}
		}
		files = append(files, x)
	}
	return files, true, nil
}

type readError struct{ path, commit string }

func (e *readError) Error() string { return "cannot read " + e.path + " at " + short(e.commit) }

// binary applies Git's own rule: a NUL byte in the first 8,000 bytes.
func binary(b []byte) bool {
	return bytes.IndexByte(b[:min(len(b), 8000)], 0) >= 0
}

// countLines is the number of newline characters, plus one when the last line has none; an empty file has none.
func countLines(b []byte) int {
	n := bytes.Count(b, []byte("\n"))
	if len(b) > 0 && b[len(b)-1] != '\n' {
		n++
	}
	return n
}

// plainPath reports whether a path names one file or directory beneath a source's root.
func plainPath(p string) bool {
	if p == "" || p == "." || strings.HasPrefix(p, "/") || strings.ContainsAny(p, "*?[") {
		return false
	}
	for _, seg := range strings.Split(p, "/") {
		if seg == ".." {
			return false
		}
	}
	return true
}
