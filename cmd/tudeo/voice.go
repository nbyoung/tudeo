package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"

	"github.com/nbyoung/tudeo/internal/config"
	"github.com/nbyoung/tudeo/internal/cut"
	"github.com/nbyoung/tudeo/internal/media"
	"github.com/nbyoung/tudeo/internal/narrate"
	"github.com/nbyoung/tudeo/internal/piece"
	"github.com/nbyoung/tudeo/internal/takes"
	"github.com/nbyoung/tudeo/internal/workspace"
	"gopkg.in/yaml.v3"
)

// takesContext is what voice and publish read before they act.
type takesContext struct {
	cfg  config.Config
	p    *piece.Piece
	ws   workspace.Workspace
	ff   *media.FFmpeg
	dir  string // the takes directory
	out  string
	rec  takes.Record
	synt narrate.Synth
}

func loadTakes(ctx context.Context, path, out string, stderr io.Writer) (*takesContext, error) {
	cfg, cfgFindings, err := config.Load()
	if err != nil {
		return nil, fmt.Errorf("configuration %s: %w", config.Path(), err)
	}
	printFindings(stderr, cfgFindings)
	p, warns, err := piece.Load(path)
	if err != nil {
		return nil, err
	}
	printWarnings(stderr, warns)
	cwd, err := os.Getwd()
	if err != nil {
		return nil, err
	}
	ws, err := workspace.Find(p.File, cwd)
	if err != nil {
		return nil, err
	}
	ff, err := media.Probe(ctx)
	if err != nil {
		return nil, err
	}
	dir, err := takes.Dir(cfg.MediaRoot, p, ws.Root)
	if err != nil {
		return nil, err
	}
	rec, err := takes.LoadRecord(p)
	if err != nil {
		return nil, err
	}
	if out == "" {
		out = filepath.Join(ws.Root, "cuts")
	}
	out, _ = filepath.Abs(out)
	return &takesContext{cfg: cfg, p: p, ws: ws, ff: ff, dir: dir, out: out, rec: rec,
		synt: narrate.Synth{Template: cfg.Synth, VoicesDir: cfg.VoicesDir, FFmpeg: ff}}, nil
}

func (c *takesContext) source() cut.SourceFunc { return takes.Selector(c.ff, c.dir, c.rec, c.synt) }

// takesSource returns the cut's narration selector, which places recorded takes. A piece on a machine without
// media_root has no takes, and the cut keeps the synthetic voice.
func takesSource(ctx context.Context, cfg config.Config, p *piece.Piece, ws workspace.Workspace) (cut.SourceFunc, error) {
	if cfg.MediaRoot == "" {
		return nil, nil
	}
	c, err := loadTakes(ctx, p.File, "", io.Discard)
	if err != nil {
		return nil, err
	}
	return c.source(), nil
}

type useFlag map[string]int

func (u useFlag) String() string { return "" }
func (u useFlag) Set(v string) error {
	i := strings.LastIndex(v, ".")
	n, err := strconv.Atoi(v[i+1:])
	if i <= 0 || err != nil || n < 1 {
		return fmt.Errorf("--use takes <scene>.<n>, such as title.1")
	}
	u[v[:i]] = n
	return nil
}

func runVoice(ctx context.Context, args []string, stdout, stderr io.Writer) error {
	fs := flag.NewFlagSet("voice", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	out := fs.String("out", "", "directory for the recording script")
	use := useFlag{}
	fs.Var(use, "use", "pin an earlier attempt, as <scene>.<n>")
	var path string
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
	c, err := loadTakes(ctx, path, *out, stderr)
	if err != nil {
		return err
	}
	files, err := takes.List(c.dir)
	if err != nil {
		return err
	}
	for sc, fl := range files { // a file that ffprobe cannot read as audio never serves
		var ok []takes.File
		for _, f := range fl {
			if _, err := c.ff.AudioDuration(ctx, filepath.Join(c.dir, f.Name)); err != nil {
				fmt.Fprintf(stderr, "tudeo: %s is no audio and is ignored\n", filepath.Join(c.dir, f.Name))
				continue
			}
			ok = append(ok, f)
		}
		files[sc] = ok
	}
	rec, sts, err := takes.Bind(c.p, files, c.rec, use)
	if err != nil {
		return usageError{err.Error()}
	}
	if err := rec.Save(c.p); err != nil {
		return err
	}
	title := c.p.Name
	if data, err := os.ReadFile(c.p.File); err == nil {
		var m struct{ Title string }
		if yaml.Unmarshal(data, &m) == nil && m.Title != "" {
			title = m.Title
		}
	}
	script := filepath.Join(c.out, c.p.Name+".script.md")
	if err := os.MkdirAll(c.out, 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(script, []byte(takes.Script(c.p, title, c.dir, sts)), 0o644); err != nil {
		return err
	}
	fmt.Fprintf(stdout, "takes directory %s\n", c.dir)
	for _, s := range sts {
		note := s.State
		switch {
		case s.State == "placed" || s.State == "stale":
			note += " " + s.Take
		case s.State == "unrecorded":
			note += ", next " + s.Next
		}
		fmt.Fprintf(stdout, "%-16s %s\n", s.Scene, note)
	}
	fmt.Fprintf(stdout, "%s\n%s\n", takes.RecordPath(c.p), script)
	return nil
}

// runTakesCommand runs voice or publish with the exit codes of D12.
func runTakesCommand(f func(context.Context, []string, io.Writer, io.Writer) error, args []string, stdout, stderr io.Writer) int {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	err := f(ctx, args, stdout, stderr)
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
