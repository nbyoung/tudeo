package main

import (
	"flag"
	"fmt"
	"io"
	"path/filepath"

	"github.com/nbyoung/tudeo/internal/config"
	"github.com/nbyoung/tudeo/internal/lang"
	"github.com/nbyoung/tudeo/internal/workspace"
)

const checkUsage = "usage: tudeo check [--strict] [--offline] [file ...]"

// runCheck validates a production workspace, or the named files in it, against the schemas of language 1 and prints a
// line per finding. It returns the exit status: 1 for an error, or for a warning under --strict; never for drift (M3).
func runCheck(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("check", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	strict := fs.Bool("strict", false, "fail on a warning too")
	fs.Bool("offline", false, "accepted; this prototype fetches no source and reports no drift")
	var files []string
	for len(args) > 0 { // flags before or after the files
		if err := fs.Parse(args); err != nil {
			fmt.Fprintf(stderr, "tudeo: %v\n%s\n", err, checkUsage)
			return exitUsage
		}
		args = fs.Args()
		if len(args) > 0 {
			files, args = append(files, args[0]), args[1:]
		}
	}
	cwd, err := filepath.Abs(".")
	if err != nil {
		fmt.Fprintln(stderr, "tudeo: "+err.Error())
		return exitError
	}
	start := cwd
	if len(files) > 0 {
		abs, _ := filepath.Abs(files[0])
		start = filepath.Dir(abs)
	}
	root, ok := workspace.FindRoot(start)
	var rep lang.Report
	switch {
	case ok:
		display, _ := filepath.Rel(cwd, root)
		var only []string
		for _, f := range files {
			abs, _ := filepath.Abs(f)
			rel, _ := filepath.Rel(cwd, abs)
			only = append(only, rel)
		}
		rep = lang.Check(root, display, only)
		if len(files) == 0 {
			cfg := config.Path()
			rep.Findings = append(rep.Findings, lang.CheckConfig(cfg)...)
		}
		switch {
		case len(files) == 1:
			fmt.Fprintf(stdout, "tudeo check: %s in workspace %s (programme %s, language %d)\n", filepath.ToSlash(files[0]), rep.Root, rep.Programme, rep.Language)
		case rep.Programme == "":
			fmt.Fprintf(stdout, "tudeo check: workspace %s\n", rep.Root)
		default:
			fmt.Fprintf(stdout, "tudeo check: workspace %s (programme %s, language %d), %s\n", rep.Root, rep.Programme, rep.Language, count(rep.Files, "file"))
		}
	case len(files) == 1:
		rep = lang.CheckPiece(files[0])
		fmt.Fprintf(stdout, "tudeo check: %s, no workspace (no programme.yaml above it); language %d assumed\n", filepath.ToSlash(files[0]), rep.Language)
	case len(files) > 1:
		fmt.Fprintln(stderr, "tudeo: more than one file given outside a workspace")
		return exitUsage
	default:
		fmt.Fprintln(stderr, "tudeo: no programme.yaml in . or above; run tudeo init, or name a piece file")
		return exitError
	}
	for _, f := range rep.Findings {
		fmt.Fprintln(stdout, f)
	}
	errs, warns := rep.Count(lang.Error), rep.Count(lang.Warning)
	fmt.Fprintf(stdout, "tudeo check: %s, %s, %d drift, %s in %s\n", count(errs, "error"), count(warns, "warning"),
		rep.Count(lang.Drift), count(rep.Count(lang.Note), "note"), count(rep.Files, "file"))
	if errs > 0 || *strict && warns > 0 {
		return exitError
	}
	return 0
}

func count(n int, w string) string {
	if n == 1 {
		return "1 " + w
	}
	return fmt.Sprintf("%d %ss", n, w)
}
