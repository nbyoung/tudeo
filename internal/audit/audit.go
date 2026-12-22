// Package audit composes the content audit's brief, validates and records an agent's findings, and reports what has
// moved since the last audit (§ 12, 3fac). It reads sources through internal/mirror, never edits a piece, and binds
// nothing: no finding stops a cut, a check or a release.
package audit

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"syscall"
	"time"

	"github.com/nbyoung/tudeo/internal/lang"
	"github.com/nbyoung/tudeo/internal/mirror"
)

// Prompt is the brief's version, which enters the record (D6).
const Prompt = "audit/1"

// Options govern the audit commands.
type Options struct {
	Root    string           // the workspace root (fcb6 D2); "" outside one
	Piece   string           // the piece file
	Out     string           // the cuts directory; "" for <Root>/cuts
	Mirrors string           // the mirrors' directory; "" for mirror.Dir()
	Offline bool             // fetch nothing
	Now     func() time.Time // the clock; nil for time.Now

	fetches *fetches // the mirrors this run has fetched, shared among pieces
}

func (o Options) now() time.Time {
	if o.Now != nil {
		return o.Now().UTC()
	}
	return time.Now().UTC()
}

func (o Options) mirrorDir() string {
	if o.Mirrors != "" {
		return o.Mirrors
	}
	return mirror.Dir()
}

// root is the workspace root, or the current directory outside a workspace.
func (o Options) root() string {
	if o.Root != "" {
		return o.Root
	}
	wd, _ := os.Getwd()
	return wd
}

// outDir is the cuts directory, absolute.
func (o Options) outDir() (string, error) {
	out := o.Out
	if out == "" {
		out = filepath.Join(o.root(), "cuts")
	}
	return filepath.Abs(out)
}

// Dir returns the audit directory of a piece, `<out>/audit/<piece>/` (D2).
func (o Options) Dir(piece string) (string, error) {
	out, err := o.outDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(out, "audit", piece), nil
}

// RecordPath returns the record beside the piece file: <its directory>/<piece>.audit.yaml (M4).
func RecordPath(pieceFile, piece string) string {
	return filepath.Join(filepath.Dir(pieceFile), piece+".audit.yaml")
}

// lockDir takes the audit directory's lock, which composing and recording hold for their whole run (D2).
func lockDir(dir string) (unlock func(), err error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(filepath.Join(dir, ".lock"), os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		return nil, err
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		f.Close()
		return nil, fmt.Errorf("another command holds the lock on %s", dir)
	}
	return func() { syscall.Flock(int(f.Fd()), syscall.LOCK_UN); f.Close() }, nil
}

// writeAtomic writes through a .part file and a rename, unless the context has ended.
func writeAtomic(ctx context.Context, path string, data []byte) error {
	part := path + ".part"
	if err := os.WriteFile(part, data, 0o644); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		os.Remove(part)
		return err
	}
	if err := os.Rename(part, path); err != nil {
		os.Remove(part)
		return err
	}
	return nil
}

// warning words a warning at a position, in fcb6 D12's form.
func warning(file string, line, col int, format string, args ...any) string {
	if line == 0 {
		line, col = 1, 1
	}
	return lang.Finding{File: file, Line: line, Col: col, Sev: lang.Warning, Msg: fmt.Sprintf(format, args...)}.String()
}

func short(commit string) string {
	if len(commit) > 12 {
		return commit[:12]
	}
	return commit
}

func plural(n int, word string) string {
	if n == 1 {
		return "1 " + word
	}
	return fmt.Sprintf("%d %ss", n, word)
}

func firstLine(err error) string {
	l, _, _ := strings.Cut(err.Error(), "\n")
	return l
}

// covers reports whether dir, a file or a directory, holds path.
func covers(dir, path string) bool {
	return dir == path || strings.HasPrefix(path, dir+"/")
}

func ageText(now, at time.Time) string { return lang.AgeText(now.Sub(at)) }

func sortedNames[V any](m map[string]V) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
