package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/nbyoung/tudeo/internal/brief"
	"github.com/nbyoung/tudeo/internal/config"
	"github.com/nbyoung/tudeo/internal/workspace"
)

const briefUsage = `usage: tudeo brief extract <piece.yaml> [--offline] [--out DIR]
       tudeo brief refine <piece.yaml> [SCENE ...] [--direct SCENE=TEXT]... [--out DIR]
       tudeo brief audit <piece.yaml> [--no-fetch | --record FILE | --status]`

// runBrief runs `tudeo brief` (8f24 D2): extract, and audit (3fac).
func runBrief(ctx context.Context, args []string, stdout, stderr io.Writer) error {
	if len(args) == 0 {
		return usageError{"brief takes a subcommand: extract, refine or audit\n" + briefUsage}
	}
	switch args[0] {
	case "audit":
		return runAudit(ctx, args[1:], stdout, stderr, true)
	case "extract":
		return runExtract(ctx, args[1:], stdout, stderr)
	case "refine":
		return runRefine(ctx, args[1:], stdout, stderr)
	}
	return usageError{fmt.Sprintf("unknown brief subcommand %q: extract, refine or audit\n%s", args[0], briefUsage)}
}

func runExtract(ctx context.Context, args []string, stdout, stderr io.Writer) error {
	fs := flag.NewFlagSet("brief extract", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	offline := fs.Bool("offline", false, "fetch no source")
	out := fs.String("out", "", "the brief's directory (default cuts/extract/<piece>)")
	var path string
	for len(args) > 0 { // flags before or after the piece
		if err := fs.Parse(args); err != nil {
			return usageError{err.Error() + "\n" + briefUsage}
		}
		args = fs.Args()
		if len(args) > 0 {
			if path != "" {
				return usageError{"more than one piece given\n" + briefUsage}
			}
			path, args = args[0], args[1:]
		}
	}
	if path == "" {
		return usageError{"no piece given\n" + briefUsage}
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
	abs := path
	if !filepath.IsAbs(abs) {
		abs = filepath.Join(cwd, abs)
	}
	abs = filepath.Clean(abs)
	root, ok := workspace.FindRoot(filepath.Dir(abs))
	if !ok {
		return fmt.Errorf("no programme.yaml above %s; extraction pins the programme's sources", path)
	}
	shown := func(p string) string {
		if r, err := filepath.Rel(cwd, p); err == nil {
			return r
		}
		return p
	}
	o := brief.Options{Offline: *offline, Config: cfg, Tool: version(), Log: stderr}
	if *out != "" {
		o.Out = shown(filepath.Join(cwd, *out))
		if filepath.IsAbs(*out) {
			o.Out = shown(*out)
		}
	}
	res, err := brief.Run(ctx, shown(root), shown(abs), o)
	if err != nil {
		return err
	}
	if _, err := stdout.Write(res.Brief); err != nil {
		return err
	}
	return nil
}

// briefExit maps a brief command's error to its exit code (8f24 D2).
func briefExit(err error, stderr io.Writer) int {
	if errors.Is(err, context.Canceled) {
		fmt.Fprintln(stderr, "tudeo: interrupted")
		return exitInterrupt
	}
	return runErr(err, stderr)
}
