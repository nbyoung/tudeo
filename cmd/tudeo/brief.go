package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/nbyoung/tudeo/internal/brief"
	"github.com/nbyoung/tudeo/internal/workspace"
)

const briefUsage = `usage: tudeo brief extract <piece.yaml> --source ID=CLONE [--source ID=CLONE ...] [--out DIR]`

type multiFlag []string

func (m *multiFlag) String() string     { return strings.Join(*m, ",") }
func (m *multiFlag) Set(v string) error { *m = append(*m, v); return nil }

// runBrief runs `tudeo brief`. The prototype pins each source from a local clone (`--source`), because the mirror of
// DESCRIPTION.md § 12 does not exist yet.
func runBrief(args []string, stdout, stderr io.Writer) error {
	if len(args) > 0 && args[0] == "audit" {
		return runAudit(context.Background(), args[1:], stdout, stderr, true)
	}
	if len(args) == 0 || args[0] != "extract" {
		return usageError{"brief takes the subcommand extract or audit\n" + briefUsage}
	}
	fs := flag.NewFlagSet("brief extract", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	var sources multiFlag
	fs.Var(&sources, "source", "ID=CLONE: the local clone that holds source ID")
	out := fs.String("out", "", "directory for the exported sources and the brief (default cuts/extract/<piece>)")
	var path string
	args = args[1:]
	for len(args) > 0 {
		if err := fs.Parse(args); err != nil {
			return usageError{err.Error()}
		}
		args = fs.Args()
		if len(args) > 0 {
			if path != "" {
				return usageError{"more than one piece given"}
			}
			path, args = args[0], args[1:]
		}
	}
	if path == "" {
		return usageError{"no piece given"}
	}
	cwd, err := os.Getwd()
	if err != nil {
		return err
	}
	abs := path
	if !filepath.IsAbs(abs) {
		abs = filepath.Join(cwd, abs)
	}
	ws, err := workspace.Find(abs, cwd)
	if err != nil {
		return err
	}
	rel, err := filepath.Rel(ws.Root, abs)
	if err != nil {
		return err
	}
	clones := map[string]string{}
	pins := map[string]string{}
	for _, s := range sources {
		id, dir, ok := strings.Cut(s, "=")
		if !ok || id == "" || dir == "" {
			return usageError{"--source takes ID=CLONE"}
		}
		commit, err := brief.Pin(dir)
		if err != nil {
			return err
		}
		clones[id], pins[id] = dir, commit
	}
	name := strings.TrimSuffix(filepath.Base(rel), filepath.Ext(rel))
	dest := *out
	if dest == "" {
		dest = filepath.Join(ws.Root, "cuts", "extract", name)
	}
	if err := os.MkdirAll(dest, 0o755); err != nil {
		return err
	}
	srcDir := filepath.Join(dest, "sources")
	named := srcDir // how the brief names the directory: from the workspace root when it lies inside
	if r, err := filepath.Rel(ws.Root, srcDir); err == nil && !strings.HasPrefix(r, "..") {
		named = r
	}
	d, err := brief.Load(brief.Input{Workspace: ws.Root, PieceFile: filepath.ToSlash(rel), Pins: pins,
		SourcesDir: filepath.ToSlash(named), Version: version()})
	if errors.Is(err, brief.ErrHasScenes) {
		return fmt.Errorf("%w (%s)", err, path)
	}
	if err != nil {
		return err
	}
	for _, s := range d.Sources {
		if s.Commit == "" {
			fmt.Fprintf(stderr, "tudeo: source %s has no clone; it stays unpinned\n", s.ID)
			continue
		}
		var extra []string
		for _, r := range d.Goals.Read {
			if id, p, _, ok := brief.ReadRef(r); ok && id == s.ID {
				extra = append(extra, p)
			}
		}
		files, err := brief.Export(clones[s.ID], s.Commit, filepath.Join(srcDir, s.ID), extra)
		if err != nil {
			return err
		}
		fmt.Fprintf(stderr, "tudeo: %s pinned at %s, %d files exported\n", s.ID, s.Commit[:12], len(files))
	}
	b, err := brief.Compose(d)
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(dest, "brief.md"), b, 0o644); err != nil {
		return err
	}
	fmt.Fprintf(stderr, "tudeo: brief written to %s: %d lines, prompt %s\n", filepath.Join(dest, "brief.md"),
		strings.Count(string(b), "\n"), brief.Prompt)
	_, err = stdout.Write(b)
	return err
}
