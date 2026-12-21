package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/nbyoung/tudeo/internal/config"
	"github.com/nbyoung/tudeo/internal/lang"
	"github.com/nbyoung/tudeo/internal/workspace"
)

const checkUsage = "usage: tudeo check [--strict] [--offline] [file ...]"

// runCheck validates a production workspace, or the named files in it, against the schemas of language 1, enforces the
// references between files and reports source drift (D19). It returns the exit status: 1 for an error, or for a
// warning under --strict; never for drift or a note (M3); 2 for a usage error; 130 for an interrupt.
func runCheck(args []string, stdout, stderr io.Writer) int {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	return checkWith(ctx, args, stdout, stderr, nil)
}

// checkWith runs the check under a context and an optional clock, which tests inject.
func checkWith(ctx context.Context, args []string, stdout, stderr io.Writer, now func() time.Time) int {
	fs := flag.NewFlagSet("check", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	strict := fs.Bool("strict", false, "fail on a warning too")
	offline := fs.Bool("offline", false, "fetch no source")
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
	o := lang.Options{Offline: *offline, Now: now}
	root, inWorkspace := workspace.FindRoot(start)
	display := ""
	switch {
	case inWorkspace:
		display, _ = filepath.Rel(cwd, root)
		for _, f := range files {
			abs, _ := filepath.Abs(f)
			rel, _ := filepath.Rel(cwd, abs)
			o.Files = append(o.Files, rel)
		}
		if len(files) == 0 {
			o.Config = config.Path()
		}
	case len(files) == 1 && !isRecordOrMotif(files[0]):
		o.Files = files
	case len(files) >= 1:
		fmt.Fprintln(stderr, "tudeo: "+"outside a workspace, check takes one piece file; "+strings.TrimPrefix(checkUsage, "usage: "))
		return exitUsage
	default:
		fmt.Fprintln(stderr, "tudeo: no programme.yaml in . or above; run tudeo init, or name a piece file")
		return exitError
	}
	rep, err := lang.Check(ctx, display, o)
	if errors.Is(err, context.Canceled) || ctx.Err() != nil {
		fmt.Fprintln(stderr, "tudeo: interrupted")
		return exitInterrupt
	}
	if err != nil {
		fmt.Fprintln(stderr, "tudeo: "+err.Error())
		return exitError
	}
	if now == nil {
		now = time.Now
	}
	switch {
	case !inWorkspace:
		fmt.Fprintf(stdout, "tudeo check: %s, no workspace (no programme.yaml above it); language %d assumed\n", filepath.ToSlash(files[0]), rep.Language)
	case len(files) == 1:
		fmt.Fprintf(stdout, "tudeo check: %s in workspace %s (programme %s, language %d)\n", filepath.ToSlash(files[0]), rep.Root, rep.Programme, rep.Language)
	case rep.Programme == "":
		fmt.Fprintf(stdout, "tudeo check: workspace %s\n", rep.Root)
	default:
		fmt.Fprintf(stdout, "tudeo check: workspace %s (programme %s, language %d), %s\n", rep.Root, rep.Programme, rep.Language, count(rep.Files, "file"))
	}
	for _, f := range rep.Findings {
		if f.Sev != lang.Drift {
			fmt.Fprintln(stdout, f)
		}
	}
	if line := sourcesLine(rep, *offline, now()); line != "" {
		fmt.Fprintln(stdout, "sources: "+line)
	}
	for _, f := range rep.Findings {
		if f.Sev == lang.Drift {
			fmt.Fprintln(stdout, f)
		}
	}
	errs, warns := rep.Count(lang.Error), rep.Count(lang.Warning)
	fmt.Fprintf(stdout, "tudeo check: %s, %s, %d drift, %s in %s\n", count(errs, "error"), count(warns, "warning"),
		rep.Count(lang.Drift), count(rep.Count(lang.Note), "note"), count(rep.Files, "file"))
	if errs > 0 || *strict && warns > 0 {
		return exitError
	}
	return 0
}

// isRecordOrMotif reports whether a file's name says it is no piece.
func isRecordOrMotif(path string) bool {
	b := filepath.Base(path)
	if b == "programme.yaml" {
		return true
	}
	for _, s := range []string{".brand.yaml", ".theme.yaml", ".audit.yaml", ".takes.yaml"} {
		if strings.HasSuffix(b, s) {
			return true
		}
	}
	return false
}

// sourcesLine states how each cited source's mirror stands (D19), or "" when no source takes part.
func sourcesLine(rep lang.Report, offline bool, now time.Time) string {
	if len(rep.Sources) == 0 {
		return "no citation names a commit"
	}
	age := func(t time.Time) string { return ageText(now.Sub(t)) }
	var fetched, parts []string
	oldest := time.Time{}
	allMirrored := true
	for _, s := range rep.Sources {
		switch {
		case s.Fetched:
			fetched = append(fetched, s.ID)
		case s.Age.IsZero():
			allMirrored = false
			if offline {
				parts = append(parts, fmt.Sprintf("%s has no mirror; its citations go unmeasured", s.ID))
			} else {
				reason := "no reason"
				if s.Err != nil {
					reason = s.Err.Error()
				}
				parts = append(parts, fmt.Sprintf("%s not fetched (%s), and has no mirror; its citations go unmeasured", s.ID, reason))
			}
		case offline:
			if oldest.IsZero() || s.Age.Before(oldest) {
				oldest = s.Age
			}
		default:
			reason := "no reason"
			if s.Err != nil {
				reason = s.Err.Error()
			}
			parts = append(parts, fmt.Sprintf("%s not fetched (%s), measured against its mirror as fetched %s ago", s.ID, reason, age(s.Age)))
		}
		if s.Trunk == "" && !s.Age.IsZero() || s.Trunk == "" && s.Fetched {
			parts = append(parts, fmt.Sprintf("%s has no trunk (its HEAD names no branch); no drift measured", s.ID))
		}
	}
	var out []string
	if offline && !oldest.IsZero() {
		out = append(out, fmt.Sprintf("--offline; measured against the mirrors as fetched %s ago", age(oldest)))
	} else if offline && allMirrored {
		out = append(out, "--offline")
	}
	if len(fetched) > 0 {
		out = append(out, "fetched "+strings.Join(fetched, ", "))
	}
	return strings.Join(append(out, parts...), "; ")
}

// ageText renders a duration in minutes, hours or days.
func ageText(d time.Duration) string {
	switch {
	case d < time.Minute:
		return "under a minute"
	case d < time.Hour:
		return plural(int(d/time.Minute), "minute")
	case d < 48*time.Hour:
		return plural(int(d/time.Hour), "hour")
	}
	return plural(int(d/(24*time.Hour)), "day")
}

func plural(n int, w string) string {
	if n == 1 {
		return "1 " + w
	}
	return fmt.Sprintf("%d %ss", n, w)
}

func count(n int, w string) string { return plural(n, w) }
