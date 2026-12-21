// Command tudeo turns a piece's YAML into a scratch cut.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"runtime/debug"
	"syscall"
	"time"

	_ "github.com/nbyoung/tudeo/internal/capture" // registers the screen-capture renderer
	"github.com/nbyoung/tudeo/internal/config"
	"github.com/nbyoung/tudeo/internal/cut"
	"github.com/nbyoung/tudeo/internal/lang"
	"github.com/nbyoung/tudeo/internal/piece"
	_ "github.com/nbyoung/tudeo/internal/proxy"        // registers the proxy renderer of every form
	_ "github.com/nbyoung/tudeo/internal/terminal"     // registers the terminal forms at rendered fidelity
	_ "github.com/nbyoung/tudeo/internal/text"         // registers the text form at rendered fidelity
	_ "github.com/nbyoung/tudeo/internal/theme/swatch" // registers the theme swatch demonstration form
	_ "github.com/nbyoung/tudeo/internal/vector"
	"github.com/nbyoung/tudeo/internal/workspace"
)

const usage = `usage: tudeo cut <piece.yaml> [--fresh] [--out DIR] [--jobs N] [--verbose]
       tudeo check [--strict] [--offline] [FILE ...]
       tudeo init [DIR] [--programme NAME] [--title TEXT] [--series NAME] [--source ID=URL]...
       tudeo schema [NAME] [--yaml]
       tudeo voice <piece.yaml> [--use <scene>.<n>]... [--out DIR]
       tudeo publish <piece.yaml> [--out DIR]
       tudeo audit <piece.yaml> [--no-fetch | --record FILE | --status]
       tudeo theme <workspace> [--series NAME | --theme NAME] [--swatch FILE.png]
       tudeo version
       tudeo help`

// Exit codes (D12).
const (
	exitError     = 1
	exitUsage     = 2
	exitInterrupt = 130
)

type usageError struct{ msg string }

func (e usageError) Error() string { return e.msg }

func main() { os.Exit(run(os.Args[1:], os.Stdout, os.Stderr)) }

func run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprintln(stderr, usage)
		return exitUsage
	}
	switch args[0] {
	case "help", "--help", "-h":
		fmt.Fprintln(stdout, usage)
		return 0
	case "version":
		fmt.Fprintln(stdout, "tudeo "+version())
		return 0
	case "check":
		return runCheck(args[1:], stdout, stderr)
	case "init":
		return runInit(args[1:], stdout, stderr)
	case "schema":
		return runSchema(args[1:], stdout, stderr)
	case "audit":
		return runErr(runAudit(context.Background(), args[1:], stdout, stderr, false), stderr)
	case "brief":
		if err := runBrief(args[1:], stdout, stderr); err != nil {
			fmt.Fprintln(stderr, "tudeo: "+err.Error())
			var ue usageError
			if errors.As(err, &ue) {
				return exitUsage
			}
			return exitError
		}
		return 0
	case "voice":
		return runTakesCommand(runVoice, args[1:], stdout, stderr)
	case "publish":
		return runTakesCommand(runPublish, args[1:], stdout, stderr)
	case "theme":
		ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
		defer stop()
		if err := runTheme(ctx, args[1:], stdout, stderr); err != nil {
			fmt.Fprintln(stderr, "tudeo: "+err.Error())
			var ue usageError
			if errors.As(err, &ue) {
				return exitUsage
			}
			return exitError
		}
		return 0
	case "cut":
		ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
		defer stop()
		err := runCut(ctx, args[1:], stdout, stderr)
		var ue usageError
		switch {
		case err == nil:
			return 0
		case errors.As(err, &ue):
			fmt.Fprintln(stderr, "tudeo: "+err.Error())
			fmt.Fprintln(stderr, usage)
			return exitUsage
		case errors.Is(err, context.Canceled):
			fmt.Fprintln(stderr, "tudeo: interrupted")
			return exitInterrupt
		}
		fmt.Fprintln(stderr, "tudeo: "+err.Error())
		return exitError
	}
	fmt.Fprintf(stderr, "tudeo: unknown command %q\n%s\n", args[0], usage)
	return exitUsage
}

// runErr maps a command's error to its exit code (D12).
func runErr(err error, stderr io.Writer) int {
	var ue usageError
	switch {
	case err == nil:
		return 0
	case errors.As(err, &ue):
		fmt.Fprintln(stderr, "tudeo: "+err.Error())
		return exitUsage
	}
	fmt.Fprintln(stderr, "tudeo: "+err.Error())
	return exitError
}

// version returns the module version from the build information.
func version() string {
	if info, ok := debug.ReadBuildInfo(); ok && info.Main.Version != "" {
		return info.Main.Version
	}
	return "(devel)"
}

func runCut(ctx context.Context, args []string, stdout, stderr io.Writer) error {
	fs := flag.NewFlagSet("cut", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fresh := fs.Bool("fresh", false, "render every scene and narration again")
	out := fs.String("out", "", "output directory")
	jobs := fs.Int("jobs", 0, "scenes rendered at once")
	verbose := fs.Bool("verbose", false, "print the elapsed time")
	var path string
	for len(args) > 0 { // flags before or after the piece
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
	if *jobs < 0 {
		return usageError{"--jobs is negative"}
	}
	start := time.Now()
	cfg, cfgFindings, err := config.Load()
	if err != nil {
		return fmt.Errorf("configuration %s: %w", config.Path(), err)
	}
	printFindings(stderr, cfgFindings)
	cwd, err := os.Getwd()
	if err != nil {
		return err
	}
	ws, err := workspace.Find(path, cwd)
	if err != nil {
		return err
	}
	if ws.Programme { // the workspace's language governs the piece (D22)
		if _, bad := lang.Language(ws.Root); bad != nil {
			return errors.New(bad.String())
		}
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	p, found := lang.ReadPiece(path, data)
	errs := 0
	for _, f := range found {
		if f.Sev == lang.Error || f.Sev == lang.Warning {
			fmt.Fprintln(stderr, f)
		}
		if f.Sev == lang.Error {
			errs++
		}
	}
	if p == nil {
		return fmt.Errorf("%s: %s; nothing was cut", path, count(errs, "error"))
	}
	src, err := takesSource(ctx, cfg, p, ws)
	if err != nil {
		return err
	}
	res, err := cut.Run(ctx, p, ws, cut.Options{Out: *out, Fresh: *fresh, Jobs: *jobs, Config: cfg, Log: stdout, Source: src})
	printWarnings(stderr, res.Warnings)
	if *verbose {
		fmt.Fprintf(stdout, "%d rendered, %d cached, %d narrations synthesised, %.1fs elapsed\n",
			res.Rendered, res.Cached, res.Synthesised, time.Since(start).Seconds())
	}
	return err
}

func printFindings(w io.Writer, fs []lang.Finding) {
	for _, f := range fs {
		fmt.Fprintln(w, f.String())
	}
}

func printWarnings(w io.Writer, ws []piece.Warning) {
	for _, x := range ws {
		fmt.Fprintln(w, x)
	}
}
