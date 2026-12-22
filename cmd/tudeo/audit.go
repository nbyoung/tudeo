package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"

	"github.com/nbyoung/tudeo/internal/audit"
	"github.com/nbyoung/tudeo/internal/lang"
	"github.com/nbyoung/tudeo/internal/workspace"
)

const auditUsage = `usage: tudeo audit <piece.yaml> [--offline] [--out DIR]
       tudeo audit <piece.yaml> --record <findings.yaml> [--out DIR]
       tudeo audit --status [<piece.yaml> ...] [--offline]
       tudeo brief audit <piece.yaml> [--offline] [--out DIR]`

// runAudit runs `tudeo audit` (3fac D1). With briefOnly it runs `tudeo brief audit`, the same command without
// --record or --status.
func runAudit(ctx context.Context, args []string, stdout, stderr io.Writer, briefOnly bool) error {
	fs := flag.NewFlagSet("audit", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	record := fs.String("record", "", "record the findings in this file")
	status := fs.Bool("status", false, "report what has moved since the last audit")
	offline := fs.Bool("offline", false, "fetch nothing")
	out := fs.String("out", "", "the cuts directory, as for `tudeo cut`")
	var paths []string
	for len(args) > 0 { // flags before or after the files
		if err := fs.Parse(args); err != nil {
			return usageError{err.Error() + "\n" + auditUsage}
		}
		args = fs.Args()
		if len(args) > 0 {
			paths, args = append(paths, args[0]), args[1:]
		}
	}
	recording := false
	outSet := false
	fs.Visit(func(f *flag.Flag) {
		recording = recording || f.Name == "record"
		outSet = outSet || f.Name == "out"
	})
	bad := func(msg string) error { return usageError{msg + "\n" + auditUsage} }
	switch {
	case briefOnly && (recording || *status):
		return bad("tudeo brief audit takes neither --record nor --status")
	case recording && (*status || *offline):
		return bad("--record takes neither --status nor --offline")
	case recording && *record == "":
		return bad("--record needs a findings file")
	case *status && outSet:
		return bad("--status takes no --out")
	case !*status && len(paths) == 0:
		return bad("no piece given")
	case !*status && len(paths) > 1:
		return bad("more than one piece given")
	}
	cwd, err := os.Getwd()
	if err != nil {
		return err
	}
	options := func(path string) (audit.Options, error) {
		abs := path
		if !filepath.IsAbs(abs) {
			abs = filepath.Join(cwd, abs)
		}
		ws, err := workspace.Find(abs, cwd)
		if err != nil {
			return audit.Options{}, err
		}
		o := audit.Options{Piece: path, Out: *out, Offline: *offline}
		if ws.Programme {
			o.Root = ws.Root
		}
		return o, nil
	}
	if *status {
		return auditStatus(ctx, paths, *offline, cwd, options, stdout, stderr)
	}
	o, err := options(paths[0])
	if err != nil {
		return err
	}
	if recording {
		res, err := audit.RecordFindings(ctx, o, *record)
		var rej *audit.Rejected
		if errors.As(err, &rej) {
			printFindings(stderr, rej.Findings)
			return err
		} else if err != nil {
			return err
		}
		printFindings(stderr, res.Warnings)
		_, err = io.WriteString(stdout, res.Report)
		return err
	}
	res, err := audit.Compose(ctx, o)
	if err != nil {
		return err
	}
	for _, w := range res.Warnings {
		fmt.Fprintln(stderr, w)
	}
	shown := func(p string) string {
		if r, err := filepath.Rel(cwd, p); err == nil && filepath.IsLocal(r) {
			return r
		}
		return p
	}
	findings := shown(filepath.Join(res.Dir, "findings.yaml"))
	fmt.Fprintf(stdout, "brief:    %s (%s, %s)\n", shown(filepath.Join(res.Dir, "brief.md")), res.Brief, count(res.Lines, "line"))
	fmt.Fprintf(stdout, "findings: %s\n", findings)
	if res.Moved != "" {
		fmt.Fprintf(stdout, "          the findings for another brief are now %s\n", shown(filepath.Join(res.Dir, res.Moved)))
	}
	fmt.Fprintf(stdout, "sources:  %s\n", shown(filepath.Join(res.Dir, "sources")))
	fmt.Fprintf(stdout, "next:     an agent follows the brief, then run\n  tudeo audit %s --record %s\n", o.Piece, findings)
	return nil
}

// auditStatus reports each named piece, or every piece of the workspace in path order, a blank line between them. It
// fails only when a piece or its record cannot be read, after it reports the others.
func auditStatus(ctx context.Context, paths []string, offline bool, cwd string, options func(string) (audit.Options, error), stdout, stderr io.Writer) error {
	if len(paths) == 0 {
		root, ok := workspace.FindRoot(cwd)
		if !ok {
			return errors.New("no programme.yaml in . or above; run tudeo init, or name a piece file")
		}
		var err error
		if paths, err = workspacePieces(root, cwd); err != nil {
			return err
		}
	}
	shared := audit.Options{Offline: offline}.Shared()
	failed, printed := 0, false
	for _, path := range paths {
		o, err := options(path)
		if err != nil {
			return err
		}
		o = o.Fetching(shared)
		r, err := audit.Status(ctx, o)
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err == nil && r.Stub { // nothing to audit: a note, and no line of the report
			fmt.Fprintln(stderr, lang.Finding{File: r.File, Line: 1, Col: 1, Sev: lang.Note,
				Msg: audit.StubNote})
			continue
		}
		if printed {
			fmt.Fprintln(stdout)
		}
		printed = true
		if err != nil {
			failed++
			var bad *audit.RecordError
			if errors.As(err, &bad) {
				fmt.Fprintf(stdout, "%s: cannot read %s: %s\n", bad.Piece, bad.File, bad.Reason)
			} else {
				fmt.Fprintf(stdout, "%s: cannot read %v\n", path, err)
			}
			continue
		}
		for _, n := range r.Notes {
			fmt.Fprintln(stderr, lang.Finding{File: r.File, Line: 1, Col: 1, Sev: lang.Warning, Msg: n})
		}
		io.WriteString(stdout, r.String())
	}
	if failed > 0 {
		return fmt.Errorf("%s cannot be read", count(failed, "piece"))
	}
	return nil
}

// workspacePieces returns every piece file of the workspace at root, in path order, named from cwd.
func workspacePieces(root, cwd string) ([]string, error) {
	var out []string
	err := filepath.WalkDir(filepath.Join(root, "pieces"), func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || d.Type()&fs.ModeSymlink != 0 {
			return nil
		}
		rel, err := filepath.Rel(root, p)
		if err != nil {
			return err
		}
		if k, ok := lang.KindOf(rel); ok && k == lang.Piece {
			if r, err := filepath.Rel(cwd, p); err == nil {
				p = r
			}
			out = append(out, p)
		}
		return nil
	})
	slices.Sort(out)
	return out, err
}
