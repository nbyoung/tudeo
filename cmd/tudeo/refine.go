package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/nbyoung/tudeo/internal/brief"
	"github.com/nbyoung/tudeo/internal/config"
	"github.com/nbyoung/tudeo/internal/workspace"
)

// directs collects each `--direct SCENE=TEXT` (1caa M2).
type directs []brief.Direct

func (d *directs) String() string { return "" }

func (d *directs) Set(s string) error {
	id, text, ok := strings.Cut(s, "=")
	if !ok || id == "" || strings.TrimSpace(text) == "" {
		return fmt.Errorf("--direct takes SCENE=TEXT, not %q", s)
	}
	*d = append(*d, brief.Direct{Scene: id, Text: text})
	return nil
}

// runRefine runs `tudeo brief refine` (1caa).
func runRefine(ctx context.Context, args []string, stdout, stderr io.Writer) error {
	fs := flag.NewFlagSet("brief refine", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	var ds directs
	fs.Var(&ds, "direct", "a direction for one scene")
	out := fs.String("out", "", "the brief's directory (default cuts/refine/<piece>)")
	var pos []string
	for len(args) > 0 { // flags before or after the piece and the scenes
		if err := fs.Parse(args); err != nil {
			return usageError{err.Error() + "\n" + briefUsage}
		}
		args = fs.Args()
		if len(args) > 0 {
			pos, args = append(pos, args[0]), args[1:]
		}
	}
	if len(pos) == 0 {
		return usageError{"no piece given\n" + briefUsage}
	}
	given := map[string]bool{}
	fs.Visit(func(f *flag.Flag) { given[f.Name] = true })
	if len(pos) == 1 && (given["direct"] || given["out"]) {
		return usageError{"--direct and --out need a scene to raise\n" + briefUsage}
	}
	for _, d := range ds {
		if !slices.Contains(pos[1:], d.Scene) {
			return usageError{fmt.Sprintf("--direct %s: the scene is not among those to raise\n%s", d.Scene, briefUsage)}
		}
	}
	cfg, cfgFindings, err := config.Load()
	if err != nil {
		return fmt.Errorf("configuration %s: %w", config.Path(), err)
	}
	printFindings(stderr, cfgFindings)
	cwd, err := os.Getwd()
	if err != nil {
		return err
	}
	abs := pos[0]
	if !filepath.IsAbs(abs) {
		abs = filepath.Join(cwd, abs)
	}
	abs = filepath.Clean(abs)
	root, ok := workspace.FindRoot(filepath.Dir(abs))
	if !ok {
		return fmt.Errorf("no programme.yaml above %s; refinement reads the workspace's series, theme and brand", pos[0])
	}
	shown := func(p string) string {
		if r, err := filepath.Rel(cwd, p); err == nil {
			return r
		}
		return p
	}
	o := brief.RefineOptions{Scenes: pos[1:], Directs: ds, Config: cfg, Tool: version(), Log: stderr}
	if *out != "" { // resolved against the current directory
		o.Out = *out
		if !filepath.IsAbs(o.Out) {
			o.Out = filepath.Join(cwd, o.Out)
		}
		o.Out = shown(o.Out)
	}
	res, err := brief.RunRefine(ctx, shown(root), shown(abs), o)
	if err != nil {
		return err
	}
	if res.Listing != "" {
		_, err = io.WriteString(stdout, res.Listing)
		return err
	}
	_, err = stdout.Write(res.Brief)
	return err
}
