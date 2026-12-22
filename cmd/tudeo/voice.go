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
	"regexp"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/nbyoung/tudeo/internal/audit"
	"github.com/nbyoung/tudeo/internal/config"
	"github.com/nbyoung/tudeo/internal/cut"
	"github.com/nbyoung/tudeo/internal/lang"
	"github.com/nbyoung/tudeo/internal/media"
	"github.com/nbyoung/tudeo/internal/narrate"
	"github.com/nbyoung/tudeo/internal/piece"
	"github.com/nbyoung/tudeo/internal/takes"
	"github.com/nbyoung/tudeo/internal/workspace"
)

// takesContext is what voice and publish read before they act.
type takesContext struct {
	cfg    config.Config
	p      *piece.Piece
	ws     workspace.Workspace
	series workspace.Series
	ff     *media.FFmpeg
	out    string // the cuts directory
	synth  narrate.Synth
}

func (c *takesContext) cache() string          { return filepath.Join(c.out, ".cache") }
func (c *takesContext) narrationCache() string { return filepath.Join(c.cache(), "narration") }

func loadTakesContext(ctx context.Context, path, out string, stderr io.Writer) (*takesContext, error) {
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
	series, sw := ws.Series(p.Name, p.Series, workspace.Place{File: p.File, Pos: p.Pos, SeriesPos: p.SeriesPos})
	printWarnings(stderr, sw)
	ff, err := media.Probe(ctx)
	if err != nil {
		return nil, err
	}
	if out == "" {
		out = filepath.Join(ws.Root, "cuts")
	}
	if out, err = filepath.Abs(out); err != nil {
		return nil, err
	}
	return &takesContext{cfg: cfg, p: p, ws: ws, series: series, ff: ff, out: out,
		synth: narrate.Synth{Template: cfg.Synth, VoicesDir: cfg.VoicesDir, FFmpeg: ff}}, nil
}

// takesSource returns the cut's narration selector and the warnings of loading the takes. A piece on a machine without
// media_root, or a record that binds nothing, cuts as fcb6 cuts.
func takesSource(ctx context.Context, cfg config.Config, p *piece.Piece, ws workspace.Workspace, out string) (cut.SourceFunc, []piece.Warning, error) {
	ff, err := media.Probe(ctx)
	if err != nil {
		return nil, nil, err
	}
	if out == "" {
		out = filepath.Join(ws.Root, "cuts")
	}
	if out, err = filepath.Abs(out); err != nil {
		return nil, nil, err
	}
	series, _ := ws.Series(p.Name, p.Series, workspace.Place{File: p.File, Pos: p.Pos, SeriesPos: p.SeriesPos}) // the cut reports the series' warnings
	set, warns, err := takes.Load(cfg, ws, p, series, filepath.Join(out, ".cache", "narration"))
	if err != nil {
		return nil, nil, err
	}
	synth := narrate.Synth{Template: cfg.Synth, VoicesDir: cfg.VoicesDir, FFmpeg: ff}
	return set.Selector(ff, synth), warns, nil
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

func splitScenes(v string) []string {
	var out []string
	for _, s := range strings.Split(v, ",") {
		if s = strings.TrimSpace(s); s != "" {
			out = append(out, s)
		}
	}
	return out
}

var sceneName = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*$`)

// auditSuggest is audit.Suggest; a test replaces it.
var auditSuggest = audit.Suggest

// printAuditSuggestion prints the audit suggestion that 3fac computes, where one is due (043c D10, D12; 3fac D14),
// each as a note at the piece. tudeo publish passes fetch and also learns why Tudeo cannot tell; tudeo voice fetches
// nothing. A suggestion that fails is a note, and the command goes on.
func printAuditSuggestion(ctx context.Context, w io.Writer, c *takesContext, fetch bool) {
	note := func(msg string) {
		fmt.Fprintln(w, lang.Finding{File: c.p.File, Line: 1, Col: 1, Sev: lang.Note, Msg: msg})
	}
	o := audit.Options{Piece: c.p.File}
	if c.ws.Programme {
		o.Root = c.ws.Root
	}
	s, err := auditSuggest(ctx, o, fetch)
	if err != nil {
		if ctx.Err() == nil {
			note("cannot tell whether an audit is due: " + err.Error())
		}
		return
	}
	for _, n := range s.Notes {
		note(n)
	}
	switch {
	case s.Due:
		note(s.String())
	case fetch && len(s.Reasons) > 0:
		note("cannot tell whether an audit is due: " + strings.Join(s.Reasons, "; "))
	}
}

func runVoice(ctx context.Context, args []string, stdout, stderr io.Writer) error {
	fs := flag.NewFlagSet("voice", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	out := fs.String("out", "", "the cuts directory, as for `tudeo cut`")
	rebind := fs.String("rebind", "", "keep the takes of these scenes, or all, after their words changed")
	accept := fs.String("accept", "", "raise the narration of these scenes, or all, to final")
	use := useFlag{}
	fs.Var(use, "use", "pin an attempt, as <scene>.<n>")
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
	c, err := loadTakesContext(ctx, path, *out, stderr)
	if err != nil {
		return err
	}
	// 1. The media directory.
	if c.cfg.MediaRoot == "" {
		return fmt.Errorf("the configuration %s states no media_root, so tudeo cannot find the takes", config.Path())
	}
	if st, err := os.Stat(c.cfg.MediaRoot); err != nil || !st.IsDir() {
		return fmt.Errorf("the media root %s does not exist; is the backup that holds it mounted?", c.cfg.MediaRoot)
	}
	mediaDir, err := c.ws.MediaDir(c.cfg.MediaRoot, c.p, c.series)
	if err != nil {
		return fmt.Errorf("%w; state `media` in the piece, the series or programme.yaml", err)
	}
	printWarnings(stderr, c.ws.Warnings)
	// 2. The takes directory.
	dir := takes.Dir(mediaDir, c.p)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	// 3. The lock, the listing and the probes.
	unlock, err := cut.Lock(c.out)
	if err != nil {
		return err
	}
	defer unlock()
	rec, rw, err := takes.LoadRecord(c.p)
	if err != nil {
		return err
	}
	printWarnings(stderr, rw)
	listing, err := takes.List(dir, c.p)
	if err != nil {
		return err
	}
	if listing, err = takes.Audible(ctx, c.ff, dir, listing); err != nil {
		return err
	}
	for _, s := range c.p.Scenes {
		if !sceneName.MatchString(s.ID) {
			fmt.Fprintf(stderr, "%s:%d:%d: warning: scene id %q is no name, so the scene takes no take\n", c.p.File, s.Pos.Line, s.Pos.Col, s.ID)
		}
	}
	// 4. Bind, apply the decisions, and level.
	voices := map[string]string{}
	for _, s := range c.p.Scenes {
		voices[s.ID] = c.p.ResolveVoice(s, c.series.Voice, c.cfg.DefaultVoice)
	}
	d := takes.Decisions{Use: use, Rebind: splitScenes(*rebind), Accept: splitScenes(*accept)}
	stamps := takes.LoadStamps(c.cache(), c.p.Name)
	narration := c.narrationCache()
	for _, sub := range []string{narration, filepath.Join(c.cache(), "pieces")} {
		if err := os.MkdirAll(sub, 0o755); err != nil {
			return err
		}
	}
	var (
		newRec *takes.Record
		sts    []takes.Status
		notes  []string
		keys   []string
	)
	for {
		var berr error
		newRec, sts, notes, berr = takes.Bind(c.p, listing, rec, d, voices, stamps)
		var ue takes.UsageError
		if errors.As(berr, &ue) {
			return usageError{ue.Msg}
		} else if berr != nil {
			return berr
		}
		keys = keys[:0]
		failed := false
		for i := range sts {
			s := &sts[i]
			if s.Take == "" {
				continue
			}
			path := filepath.Join(dir, s.Take)
			digest, err := takes.Digest(path)
			if err != nil {
				return err
			}
			t := takes.Take{Path: path, Digest: digest, Cache: narration, FFmpeg: c.ff}
			key := t.Key(narrate.Narration{})
			wav := filepath.Join(narration, key+".wav")
			if _, err := os.Stat(wav); err != nil {
				part := filepath.Join(narration, key+".part.wav")
				err := t.Audio(ctx, narrate.Narration{Scene: s.Scene}, part)
				if err == nil {
					err = os.Rename(part, wav)
				}
				os.Remove(part)
				if ctx.Err() != nil {
					return ctx.Err()
				}
				if err != nil { // a take that holds no words, or no usable audio, never binds
					reason := "levelling failed"
					if errors.Is(err, takes.ErrNoWords) {
						reason = "it holds no words, or under half a second of them"
					}
					fmt.Fprintf(stderr, "%s: warning: scene %q: the take %s is not bound: %s\n", dir, s.Scene, s.Take, reason)
					listing = dropTake(listing, s.Scene, s.Take, reason)
					failed = true
					break
				}
			}
			if m, ok := takes.LoadMeasurement(narration, key); ok {
				s.Level = &m
				if m.Quiet() {
					fmt.Fprintf(stderr, "%s:%d:%d: warning: scene %q: the take %s reaches only %.1f LUFS under the true-peak ceiling, %.1f LU under the target\n",
						c.p.File, c.sceneOf(s.Scene).Pos.Line, c.sceneOf(s.Scene).Pos.Col, s.Scene, s.Take, m.Reached, takes.TargetLUFS-m.Reached)
				}
			}
			keys = append(keys, "narration "+key)
		}
		if !failed {
			break
		}
	}
	if err := addKeys(filepath.Join(c.cache(), "pieces", c.p.Name+".keys"), keys); err != nil {
		return err
	}
	// 5. The record, the script and the stamps, and the report.
	for _, s := range listing.Strays {
		fmt.Fprintf(stderr, "%s:1:1: warning: %s: %s\n", dir, s.Name, s.Reason)
	}
	for _, n := range notes {
		c.warnNote(stderr, n)
	}
	pace := map[string]time.Duration{}
	next := takes.Stamps{}
	for i, s := range c.p.Scenes {
		st := sts[i]
		if st.State == takes.Stale {
			sc := c.sceneOf(s.ID)
			fmt.Fprintf(stderr, "%s:%d:%d: warning: scene %q: the take %s no longer fits the words; the synthetic voice reads the scene\n",
				c.p.File, sc.NarrPos.Line, sc.NarrPos.Col, s.ID, st.Take)
		}
		if st.State == takes.Silent {
			continue
		}
		next[st.Next] = st.Spoken
		n := narrate.Narration{Piece: c.p.Name, Scene: s.ID, Text: st.Spoken, Voice: voices[s.ID]}
		if d, err := c.ff.AudioDuration(ctx, filepath.Join(narration, c.synth.Key(n)+".wav")); err == nil {
			pace[s.ID] = d
		}
	}
	if err := os.MkdirAll(c.out, 0o755); err != nil {
		return err
	}
	if err := newRec.Save(c.p); err != nil {
		return err
	}
	script := filepath.Join(c.out, c.p.Name+".script.md")
	if err := writeFileAtomic(script, []byte(takes.Script(c.p, c.title(), dir, sts, pace))); err != nil {
		return err
	}
	if err := next.Save(c.cache(), c.p.Name); err != nil {
		return err
	}
	fmt.Fprintf(stdout, "takes directory %s\n", dir)
	if waiting(sts) {
		printAuditSuggestion(ctx, stdout, c, false)
	}
	printReport(stdout, sts)
	fmt.Fprintf(stdout, "%s\n%s\n", takes.RecordPath(c.p), script)
	return nil
}

func (c *takesContext) sceneOf(id string) piece.Scene {
	for _, s := range c.p.Scenes {
		if s.ID == id {
			return s
		}
	}
	return piece.Scene{}
}

func (c *takesContext) title() string {
	if title, _, err := audit.ReadSources("", c.p.File); err == nil && title != "" {
		return title
	}
	return c.p.Name
}

// warnNote prints a note of Bind, "scene <id>: ...", as a warning at the scene.
func (c *takesContext) warnNote(w io.Writer, note string) {
	rest := strings.TrimPrefix(note, "scene ")
	id, msg, _ := strings.Cut(rest, ": ")
	sc := c.sceneOf(id)
	if sc.ID == "" { // an entry for a scene that the piece lacks stands at the record
		fmt.Fprintf(w, "%s:1:1: warning: %s\n", takes.RecordPath(c.p), note)
		return
	}
	fmt.Fprintf(w, "%s:%d:%d: warning: scene %q: %s\n", c.p.File, sc.NarrPos.Line, sc.NarrPos.Col, id, msg)
}

// waiting reports whether a narrated scene still waits for a fitting take.
func waiting(sts []takes.Status) bool {
	for _, s := range sts {
		if s.State == takes.Unrecorded || s.State == takes.Stale {
			return true
		}
	}
	return false
}

// dropTake removes a file from the listing for the rest of the run and lists it as a stray.
func dropTake(l takes.Listing, scene, name, reason string) takes.Listing {
	out := takes.Listing{Takes: map[string][]takes.File{}, Strays: append([]takes.Stray(nil), l.Strays...)}
	for sc, fs := range l.Takes {
		for _, f := range fs {
			if sc == scene && f.Name == name {
				continue
			}
			out.Takes[sc] = append(out.Takes[sc], f)
		}
	}
	out.Strays = append(out.Strays, takes.Stray{Name: name, Reason: reason})
	return out
}

// addKeys adds the narration keys to the piece's list that pruning keeps, so another piece's cut does not remove
// the levelled takes (fcb6 D8).
func addKeys(path string, add []string) error {
	have := map[string]bool{}
	if data, err := os.ReadFile(path); err == nil {
		for _, l := range strings.Split(string(data), "\n") {
			if l != "" {
				have[l] = true
			}
		}
	}
	for _, k := range add {
		have[k] = true
	}
	var lines []string
	for l := range have {
		lines = append(lines, l)
	}
	sort.Strings(lines)
	return writeFileAtomic(path, []byte(strings.Join(lines, "\n")+"\n"))
}

func writeFileAtomic(path string, data []byte) error {
	part := path + ".part"
	if err := os.WriteFile(part, data, 0o644); err != nil {
		return err
	}
	if err := os.Rename(part, path); err != nil {
		os.Remove(part)
		return err
	}
	return nil
}

func printReport(w io.Writer, sts []takes.Status) {
	sw, tw := len("scene"), len("take")
	for _, s := range sts {
		sw, tw = max(sw, len(s.Scene)), max(tw, len(s.Take))
	}
	fmt.Fprintf(w, "\n #  %-*s %-*s %-10s %-12s %s\n", sw, "scene", tw, "take", "narration", "level", "words")
	narrated, placed, final := 0, 0, 0
	for i, s := range sts {
		if s.State == takes.Silent {
			fmt.Fprintf(w, "%2d  %-*s %-*s %-10s %-12s -\n", i+1, sw, s.Scene, tw, "-", "silent", "-")
			continue
		}
		narrated++
		take, level, narr, note := "-", "-", "", ""
		words := fmt.Sprintf("%3d %s", len(strings.Fields(s.Spoken)), piece.FoldDigest(s.Spoken))
		if s.Take != "" {
			take = s.Take
		}
		switch s.State {
		case takes.Placed, takes.Rebound:
			placed++
			narr = s.State.String()
			if s.Level != nil {
				level = fmt.Sprintf("%.1f LUFS", s.Level.Reached)
			}
			if s.State == takes.Rebound {
				note = "rebound after an edit of the words"
			}
		case takes.Stale:
			narr = "stale"
			if s.Level != nil {
				level = fmt.Sprintf("%.1f LUFS", s.Level.Reached)
			}
			note = fmt.Sprintf("words changed: record %s, or --rebind %s", s.Next, s.Scene)
		default:
			narr = "synthetic"
			note = "record " + s.Next
		}
		if s.Final {
			narr = "final"
			if s.Take == "" {
				level, note = "synthetic", s.Voice+" accepted"
			}
			final++
		}
		var extra []string
		if note != "" {
			extra = append(extra, note)
		}
		if len(s.Unused) > 0 {
			extra = append(extra, "pinned; "+strings.Join(s.Unused, ", ")+" unused")
		}
		fmt.Fprintln(w, strings.TrimRight(fmt.Sprintf("%2d  %-*s %-*s %-10s %-12s %s  %s", i+1, sw, s.Scene, tw, take, narr, level, words, strings.Join(extra, "; ")), " "))
	}
	fmt.Fprintf(w, "\nplaced %d of %d narrated scenes; narration final in %d of %d\n", placed, narrated, final, narrated)
}

// runTakesCommand runs voice or publish with the exit codes of D10.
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
