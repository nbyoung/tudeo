package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/nbyoung/tudeo/internal/audit"
	"github.com/nbyoung/tudeo/internal/workspace"
)

const auditUsage = `usage: tudeo audit <piece.yaml> [--no-fetch]
       tudeo audit <piece.yaml> --record <findings.yaml>
       tudeo audit <piece.yaml> --status [--no-fetch]
       tudeo brief audit <piece.yaml> [--no-fetch]`

// runAudit runs `tudeo audit` (§ 12). With briefOnly it runs `tudeo brief audit`, which writes the same brief and
// prints it.
func runAudit(ctx context.Context, args []string, stdout, stderr io.Writer, briefOnly bool) error {
	fs := flag.NewFlagSet("audit", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	record := fs.String("record", "", "record the findings in this file")
	status := fs.Bool("status", false, "report what has moved since the last audit")
	noFetch := fs.Bool("no-fetch", false, "read the mirrors as last fetched")
	cache := fs.String("cache", "", "mirror cache directory (default: the user's cache)")
	var path string
	for len(args) > 0 {
		if err := fs.Parse(args); err != nil {
			return usageError{err.Error() + "\n" + auditUsage}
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
		return usageError{"no piece given\n" + auditUsage}
	}
	if *record != "" && (*status || briefOnly) {
		return usageError{"--record takes neither --status nor brief"}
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
	o := audit.Options{Root: ws.Root, PieceRel: rel, Cache: *cache, NoFetch: *noFetch,
		Warn: func(s string) { fmt.Fprintln(stderr, "tudeo: warning: "+s) }}
	switch {
	case *record != "":
		res, err := audit.RecordFindings(o, *record)
		if err != nil {
			return err
		}
		fmt.Fprintf(stdout, "recorded %d findings in %s\n", res.Count, res.File)
		if len(res.Citations) == 0 {
			fmt.Fprintln(stdout, "each citation already names the commit the audit read")
			return nil
		}
		fmt.Fprintln(stdout, "tudeo never edits the piece. To cite the commits the audit read, replace the matching lines of `sources`:")
		for _, c := range res.Citations {
			fmt.Fprintln(stdout, "  - "+c)
		}
		return nil
	case *status:
		s, err := audit.Status(ctx, o)
		if err != nil {
			return err
		}
		_, err = io.WriteString(stdout, s)
		return err // the report exits 0 whatever it finds
	}
	b, err := audit.Prepare(ctx, o)
	if err != nil {
		return err
	}
	dir := o.Dir()
	fmt.Fprintf(stderr, "tudeo: brief written to %s: %d lines\n", filepath.Join(dir, "brief.md"), strings.Count(string(b), "\n"))
	if briefOnly {
		_, err = stdout.Write(b)
		return err
	}
	fmt.Fprintf(stdout, "brief:    %s\ntemplate: %s\nsources:  %s\nnext:     an agent follows the brief, then run\n  tudeo audit %s --record %s\n",
		filepath.Join(dir, "brief.md"), filepath.Join(dir, "findings.template.yaml"), filepath.Join(dir, "sources"),
		filepath.ToSlash(rel), filepath.Join(dir, "findings.yaml"))
	return nil
}
