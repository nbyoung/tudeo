// Package doctor reports which tools a host has and what each enables (6e8c M1 to M5).
//
// Each row reads what the design that owns the tool exports, and no probe runs a trial or contacts OBS (M3). The
// probes run one after another, in the fixed table's order, each under a limit (6e8c D12).
package doctor

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"time"

	"github.com/nbyoung/tudeo/internal/capture"
	"github.com/nbyoung/tudeo/internal/config"
	"github.com/nbyoung/tudeo/internal/media"
	"github.com/nbyoung/tudeo/internal/scene"
	"github.com/nbyoung/tudeo/internal/terminal"
	"github.com/nbyoung/tudeo/internal/vector"
)

// State is a tool's state (M2).
type State string

// The three states. ok: found, new enough, with every feature tudeo uses. old: found, but below a minimum or
// lacking a feature tudeo uses. missing: not found, or it does not run.
const (
	OK      State = "ok"
	Old     State = "old"
	Missing State = "missing"
)

// Group is where a row prints; the report prints the groups in this order.
type Group int

const (
	Cut     Group = iota // what tudeo cut runs
	Source               // git, for check, brief extract, audit and publish
	Capture              // OBS, which records by hand
)

var groupTitles = []string{Cut: "Cut tools", Source: "Source tools", Capture: "Capture tools"}

// Row is one tool's line.
type Row struct {
	Name    string
	Group   Group
	State   State
	Version string // "" when none is known; printed as "-"
	Enables string // what the tool enables
	Reason  string // why the state is not ok; on an ok row, a note (the voices, a Windows browser)
	Install string // one command that installs the tool; printed only when State is not ok (M4)
	Fatal   bool   // a state other than ok makes the exit status 1 (M2): ffmpeg and ffprobe
}

// Host describes the machine (unknown 9).
type Host struct {
	Distribution string // PRETTY_NAME from /etc/os-release, else "Linux"
	Arch         string // runtime.GOARCH
	Kind         string // "native", "WSL2", "WSL2 with WSLg" or "WSL1 (not supported)"
}

// Report is the whole report.
type Report struct {
	Tudeo     string // tudeo's version, as tudeo version prints it
	Host      Host
	Config    string // config.Path()
	ConfigSet bool   // the file exists
	Rows      []Row  // in the order of the fixed table (D2)
	MediaRoot string // the configuration's media_root, "" when unset
	MediaDir  bool   // MediaRoot names a directory that exists
	MediaFile bool   // MediaRoot names something that is not a directory
}

// Options holds what Run needs.
type Options struct {
	Config config.Config
	Tudeo  string
	Each   time.Duration // each probe's limit; 0 means 10 s (D12)
	Limit  time.Duration // the run's limit; 0 means 30 s (D12)
}

// The places and lookups that describe the host; tests point them at fakes.
var (
	osReleasePath     = "/etc/os-release"
	kernelReleasePath = "/proc/sys/kernel/osrelease"
	wslgPath          = "/mnt/wslg"
	obsWindowsPath    = "/mnt/c/Program Files/obs-studio/bin/64bit/obs64.exe"
	emojiFont         = terminal.EmojiFont
	findBrowser       = capture.Find
)

// tool is one line of the fixed table.
type tool struct {
	name    string
	group   Group
	enables string
	install string // "" when no one command serves
	fatal   bool
	probe   func(*prober, context.Context) result
}

// result is what a probe learns of its tool.
type result struct {
	state     State
	version   string
	reason    string
	noInstall bool // the table's install command does not serve this case
}

func ok(version, note string) result { return result{state: OK, version: version, reason: note} }

func missing(reason string) result { return result{state: Missing, reason: reason} }

const (
	installFFmpeg = "sudo apt install ffmpeg"
	installOBS    = "sudo apt install obs-studio"
)

// table is the fixed table of D2 (M5): it alone decides which rows exist, and their order.
var table = []tool{
	{"ffmpeg", Cut, "every cut: encoding, the proxy card and the segments", installFFmpeg, true, (*prober).ffmpeg},
	{"ffprobe", Cut, "every cut: durations and streams", installFFmpeg, true, (*prober).ffprobe},
	{"synthesiser", Cut, "narration for scenes without a take", "", false, (*prober).synthesiser},
	{"svg decoder", Cut, "vector scenes, and lockups on text cards", "", false, (*prober).svgDecoder},
	{"dot", Cut, "vector scenes", "sudo apt install graphviz", false, (*prober).dot},
	{"vhs", Cut, "terminal scenes", "go install charm.land/vhs/v2@latest", false, (*prober).vhs},
	{"emoji font", Cut, "colour emoji in terminal scenes", "sudo apt install fonts-noto-color-emoji", false, (*prober).emoji},
	{"browser", Cut, "screen-capture scenes", "sudo apt install chromium", false, (*prober).browser},
	{"git", Source, "sources: check, brief extract, audit, publish", "sudo apt install git", false, (*prober).git},
	{"obs", Capture, "application captures, recorded by hand", installOBS, false, (*prober).obs},
}

// prober holds what the probes share.
type prober struct {
	o    Options
	host Host

	ffm   *media.FFmpeg // the pair that the ffmpeg row probes
	ffErr error

	envDone bool
	env     scene.Env
	envErr  error
	cleanup func()
}

// Run probes every tool of the fixed table in order and returns the report. It never fails: a probe that fails
// gives its row a state and a reason.
func Run(ctx context.Context, o Options) Report {
	if o.Each <= 0 {
		o.Each = 10 * time.Second
	}
	if o.Limit <= 0 {
		o.Limit = 30 * time.Second
	}
	r := Report{Tudeo: o.Tudeo, Host: host(), Config: config.Path(), MediaRoot: o.Config.MediaRoot}
	_, err := os.Stat(r.Config)
	r.ConfigSet = err == nil
	if r.MediaRoot != "" {
		if st, err := os.Stat(r.MediaRoot); err == nil {
			r.MediaDir, r.MediaFile = st.IsDir(), !st.IsDir()
		}
	}
	p := &prober{o: o, host: r.Host}
	defer func() {
		if p.cleanup != nil {
			p.cleanup()
		}
	}()
	ctx, cancel := context.WithTimeout(ctx, o.Limit)
	defer cancel()
	for _, t := range table {
		var res result
		switch ctx.Err() {
		case nil:
			res = t.probe(p, ctx)
		case context.DeadlineExceeded:
			res = result{state: Missing, noInstall: true,
				reason: "not probed: doctor's " + span(o.Limit) + " limit ran out"}
		default: // an interrupt: the command prints no report
			res = result{state: Missing, noInstall: true, reason: "not probed: interrupted"}
		}
		row := Row{Name: t.name, Group: t.group, State: res.state, Version: res.version, Enables: t.enables,
			Reason: res.reason, Install: t.install, Fatal: t.fatal}
		if res.noInstall {
			row.Install = ""
		}
		r.Rows = append(r.Rows, row)
	}
	return r
}

// ExitCode is 1 when a fatal row is not ok, else 0 (M2).
func (r Report) ExitCode() int {
	for _, row := range r.Rows {
		if row.Fatal && row.State != OK {
			return 1
		}
	}
	return 0
}

// Write prints the report (D11).
func (r Report) Write(w io.Writer) {
	home, _ := os.UserHomeDir()
	fmt.Fprintln(w, "Tudeo    "+r.Tudeo)
	fmt.Fprintf(w, "Host     %s, %s, %s\n", r.Host.Distribution, r.Host.Arch, r.Host.Kind)
	conf := tilde(r.Config, home)
	if !r.ConfigSet {
		conf += " (absent; the defaults serve)"
	}
	fmt.Fprintln(w, "Config   "+conf)
	name, version := 0, 0
	for _, row := range r.Rows {
		name = max(name, len([]rune(row.Name)))
		version = max(version, len([]rune(shown(row.Version))))
	}
	for g, title := range groupTitles {
		titled := false
		for _, row := range r.Rows {
			if row.Group != Group(g) {
				continue
			}
			if !titled {
				fmt.Fprintln(w, title)
				titled = true
			}
			line := fmt.Sprintf("  %-9s%-*s%-*s%s", row.State, name+2, row.Name, version+2, shown(row.Version), row.Enables)
			fmt.Fprintln(w, strings.TrimRight(line, " "))
			const indent = "           " // the name's column
			if row.Reason != "" {
				fmt.Fprintln(w, strings.TrimRight(indent+tilde(oneLine(row.Reason), home), " "))
			}
			if row.Install != "" && row.State != OK {
				fmt.Fprintln(w, indent+"install: "+row.Install)
			}
		}
	}
	media := tilde(r.MediaRoot, home)
	switch {
	case r.MediaRoot == "":
		media = "media_root is not set"
	case r.MediaDir:
		media += " exists"
	case r.MediaFile:
		media += " is not a directory"
	default:
		media += " does not exist"
	}
	fmt.Fprintln(w, "Media    "+media)
}

func shown(version string) string {
	if version == "" {
		return "-"
	}
	return version
}

func oneLine(s string) string {
	var out []string
	for _, l := range strings.Split(s, "\n") {
		if l = strings.TrimSpace(l); l != "" {
			out = append(out, l)
		}
	}
	return strings.Join(out, " ")
}

// tilde writes each path in s that lies at or under home as ~ or ~/….
func tilde(s, home string) string {
	if home == "" || home == "/" {
		return s
	}
	// A path begins at the start of s or after a space, a quote or a bracket, and home ends at a separator or at the
	// path's end.
	re := regexp.MustCompile(`(^|[\s"'(=])` + regexp.QuoteMeta(strings.TrimSuffix(home, "/")) + `(/|$|[\s"',;:)])`)
	return re.ReplaceAllString(s, "${1}~${2}")
}

// host reads the distribution, the architecture and the kind (D11).
func host() Host {
	h := Host{Distribution: "Linux", Arch: runtime.GOARCH, Kind: "native"}
	if b, err := os.ReadFile(osReleasePath); err == nil {
		for _, l := range strings.Split(string(b), "\n") {
			if v, found := strings.CutPrefix(l, "PRETTY_NAME="); found {
				h.Distribution = strings.Trim(v, `"'`)
			}
		}
	}
	b, err := os.ReadFile(kernelReleasePath)
	switch {
	case err != nil:
	case strings.Contains(string(b), "microsoft-standard"):
		h.Kind = "WSL2"
		if _, err := os.Stat(wslgPath); err == nil {
			h.Kind = "WSL2 with WSLg"
		}
	case strings.Contains(string(b), "Microsoft"):
		h.Kind = "WSL1 (not supported)"
	}
	return h
}

// lateError says that a probe reached a limit.
type lateError string

func (e lateError) Error() string { return string(e) }

func late(err error) bool {
	var l lateError
	return errors.As(err, &l)
}

// span writes a limit as the report does, such as "10 s".
func span(d time.Duration) string {
	if d%time.Second == 0 {
		return fmt.Sprintf("%d s", d/time.Second)
	}
	return d.String()
}

// grace is how long a probe past its limit has to stop its program before doctor leaves it behind.
const grace = 500 * time.Millisecond

// limited runs f under one probe's limit (D12). A failure at a limit returns a lateError that names the program. f
// runs apart, so that a program that keeps a pipe open after its end cannot hold the report.
func limited[T any](p *prober, ctx context.Context, program string, f func(context.Context) (T, error)) (T, error) {
	cctx, cancel := context.WithTimeout(ctx, p.o.Each)
	defer cancel()
	type answer struct {
		v   T
		err error
	}
	ch := make(chan answer, 1)
	go func() {
		v, err := f(cctx)
		ch <- answer{v, err}
	}()
	var a answer
	select {
	case a = <-ch:
	case <-cctx.Done():
		select {
		case a = <-ch:
		case <-time.After(grace):
			a.err = cctx.Err()
		}
	}
	if a.err != nil && cctx.Err() != nil {
		switch ctx.Err() {
		case nil:
			return a.v, lateError(program + " did not answer within " + span(p.o.Each))
		case context.DeadlineExceeded:
			return a.v, lateError(program + " did not answer before doctor's " + span(p.o.Limit) + " limit ran out")
		}
	}
	return a.v, a.err
}

// output runs a program, with an empty standard input, and returns its combined output.
func (p *prober) output(ctx context.Context, bin string, args ...string) (string, error) {
	return limited(p, ctx, filepath.Base(bin), func(ctx context.Context) (string, error) {
		var b bytes.Buffer
		cmd := exec.CommandContext(ctx, bin, args...)
		cmd.Stdout, cmd.Stderr = &b, &b
		cmd.WaitDelay = grace / 2
		err := cmd.Run()
		if errors.Is(err, exec.ErrWaitDelay) && ctx.Err() == nil {
			err = nil // the program ended and left a child that holds its pipes
		}
		return b.String(), err
	})
}

var numRe = regexp.MustCompile(`\d+(\.\d+)+`)

// firstVersion returns the first dotted number in s.
func firstVersion(s string) string { return numRe.FindString(s) }

// present probes a program that stands on PATH: it is ok when a run of args succeeds.
func (p *prober) present(ctx context.Context, name string, args ...string) result {
	path, err := exec.LookPath(name)
	if err != nil {
		return missing(name + " is not on PATH")
	}
	out, err := p.output(ctx, path, args...)
	switch {
	case late(err):
		return missing(err.Error())
	case err != nil:
		return missing(path + " does not run: " + err.Error())
	}
	return ok(firstVersion(out), "")
}

// ffmpeg reads media.Probe, then the encoders and filters (D3, D4).
func (p *prober) ffmpeg(ctx context.Context) result {
	p.ffm, p.ffErr = limited(p, ctx, "ffmpeg", media.Probe)
	if p.ffErr != nil {
		_, noFFmpeg := exec.LookPath("ffmpeg")
		_, noFFprobe := exec.LookPath("ffprobe")
		switch {
		case noFFmpeg != nil:
			return missing("ffmpeg is not on PATH")
		case noFFprobe != nil:
			res := p.present(ctx, "ffmpeg", "-version")
			if res.state == OK {
				res.reason = "its encoders and filters go unchecked until ffprobe is installed"
			}
			return res
		}
		return missing(p.ffErr.Error())
	}
	version := firstVersion(p.ffm.Version)
	lacks, err := limited(p, ctx, "ffmpeg", p.ffm.Lacks)
	switch {
	case late(err):
		return missing(err.Error())
	case err != nil:
		return result{state: Old, version: version, reason: "cannot list its encoders and filters: " + err.Error()}
	case len(lacks) > 0:
		return result{state: Old, version: version, reason: "lacks " + strings.Join(lacks, ", ")}
	}
	return ok(version, "")
}

func (p *prober) ffprobe(ctx context.Context) result { return p.present(ctx, "ffprobe", "-version") }

var assignRe = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*=`)

// synthesiser names the program that the synth template starts, and the voices that the template reads (D5).
func (p *prober) synthesiser(ctx context.Context) result {
	cfg := p.o.Config
	word := ""
	for _, f := range strings.Fields(cfg.Synth) {
		if !assignRe.MatchString(f) {
			word = f
			break
		}
	}
	if word == "" {
		return missing("the synth template is empty")
	}
	bin := word
	for _, prefix := range []string{"~/", "$HOME/", "${HOME}/"} {
		if rest, found := strings.CutPrefix(word, prefix); found {
			home, _ := os.UserHomeDir()
			bin = filepath.Join(home, rest)
		}
	}
	path, err := exec.LookPath(bin)
	if err != nil {
		return missing(word + " (from the synth template) is not on PATH")
	}
	version := filepath.Base(path)
	// A Windows program might open a window, so doctor never runs one.
	if !strings.HasSuffix(strings.ToLower(path), ".exe") {
		if out, err := p.output(ctx, path, "--version"); err == nil {
			if v := firstVersion(out); v != "" {
				version += " " + v
			}
		}
	}
	if !strings.Contains(cfg.Synth, "{voices_dir}") {
		return ok(version, "")
	}
	var voices []string
	entries, _ := os.ReadDir(cfg.VoicesDir)
	for _, e := range entries {
		if v, found := strings.CutSuffix(e.Name(), ".onnx"); found {
			voices = append(voices, v)
		}
	}
	sort.Strings(voices)
	found := "no voices in " + cfg.VoicesDir
	if len(voices) > 0 {
		found = "voices: " + strings.Join(voices, ", ")
	}
	if _, err := os.Stat(filepath.Join(cfg.VoicesDir, cfg.DefaultVoice+".onnx")); err != nil {
		return result{state: Missing, version: version,
			reason: "the default voice " + cfg.DefaultVoice + " is not in " + cfg.VoicesDir + "; " + found}
	}
	return ok(version, found)
}

// probeEnv builds, once, the environment that the renderers' probes read (D15).
func (p *prober) probeEnv(ctx context.Context) (scene.Env, error) {
	if p.envDone {
		return p.env, p.envErr
	}
	p.envDone = true
	type built struct {
		env  scene.Env
		done func()
	}
	b, err := limited(p, ctx, "ffmpeg", func(ctx context.Context) (built, error) {
		env, done, err := ProbeEnv(ctx)
		if err == nil && ctx.Err() != nil {
			done()
			return built{}, ctx.Err()
		}
		return built{env, done}, err
	})
	p.env, p.cleanup, p.envErr = b.env, b.done, err
	return p.env, p.envErr
}

const needsPair = "needs ffmpeg and ffprobe"

// tinySVG is the 8×8 document that the vector renderer's probe draws.
const tinySVG = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 8 8"><rect width="8" height="8" fill="#ffffff"/></svg>`

// svgDecoder draws the vector probe's document by itself, so that a host without dot still learns of the decoder (D6).
func (p *prober) svgDecoder(ctx context.Context) result {
	env, err := p.probeEnv(ctx)
	switch {
	case err != nil:
		return missing(err.Error())
	case env.FFmpeg == nil:
		return missing(needsPair)
	}
	dir := filepath.Join(env.Work, "svg")
	conf, err := env.Fonts.WriteConfig(dir)
	if err != nil {
		return missing(err.Error())
	}
	_, err = limited(p, ctx, "ffmpeg", func(ctx context.Context) (struct{}, error) {
		return struct{}{}, env.FFmpeg.DrawSVG(ctx, media.SVG{Doc: []byte(tinySVG), Canvas: image.Pt(8, 8),
			At: image.Rect(0, 0, 8, 8), Fontconfig: conf}, filepath.Join(dir, "probe.png"))
	})
	switch {
	case late(err):
		return missing(err.Error())
	case err != nil:
		return missing(vector.ErrNoSVG.Error())
	}
	return ok("librsvg", "")
}

// dotVersion returns the number in dot's version line, or an error when dot does not run.
func (p *prober) dotVersion(ctx context.Context) (string, error) {
	line, err := limited(p, ctx, "dot", func(ctx context.Context) (string, error) {
		if line := vector.DotVersion(ctx); line != "" {
			return line, nil
		}
		return "", errors.New("dot does not run")
	})
	return firstVersion(line), err
}

// dot runs the probe that the cut runs (D6).
func (p *prober) dot(ctx context.Context) result {
	env, err := p.probeEnv(ctx)
	if err != nil {
		return missing(err.Error())
	}
	if env.FFmpeg == nil { // the probe's third step needs the pair
		const reason = "the probe of its text layout needs ffmpeg and ffprobe"
		if _, err := exec.LookPath("dot"); err != nil {
			return missing(reason)
		}
		version, err := p.dotVersion(ctx)
		switch {
		case late(err):
			return missing(err.Error())
		case err != nil:
			return missing(reason)
		}
		return ok(version, reason)
	}
	_, err = limited(p, ctx, "dot", func(ctx context.Context) (struct{}, error) {
		return struct{}{}, vector.Renderer{}.Probe(ctx, env)
	})
	switch {
	case err == nil, errors.Is(err, vector.ErrNoSVG): // the svg decoder's row reports the decoder
		version, _ := p.dotVersion(ctx)
		return ok(version, "")
	case errors.Is(err, vector.ErrNoPango):
		version, _ := p.dotVersion(ctx)
		return result{state: Old, version: version, reason: err.Error(), noInstall: true}
	case errors.Is(err, vector.ErrNoDot), late(err):
		return missing(err.Error())
	}
	return result{state: Missing, reason: err.Error(), noInstall: true}
}

// vhs compares VHS's version with the renderers' minimum (D7).
func (p *prober) vhs(ctx context.Context) result {
	type answer struct {
		line    string
		version [3]int
	}
	a, err := limited(p, ctx, "vhs", func(ctx context.Context) (answer, error) {
		line, major, minor, patch, err := terminal.VHSVersion(ctx, "vhs")
		return answer{line, [3]int{major, minor, patch}}, err
	})
	switch {
	case late(err), err != nil && a.line == "":
		return missing(err.Error())
	case err != nil:
		return result{state: Old, reason: fmt.Sprintf("vhs reports no version: %q; tudeo needs %s or later", a.line, terminal.MinVHS)}
	}
	var min [3]int
	fmt.Sscanf(terminal.MinVHS, "%d.%d.%d", &min[0], &min[1], &min[2])
	version := fmt.Sprintf("%d.%d.%d", a.version[0], a.version[1], a.version[2])
	for i, v := range a.version {
		if v > min[i] {
			break
		}
		if v < min[i] {
			return result{state: Old, version: version, reason: "version " + version + " is below the minimum " + terminal.MinVHS}
		}
	}
	return ok(version, "")
}

func (p *prober) emoji(context.Context) result {
	if emojiFont() == "" {
		return missing("terminal scenes draw emoji in monochrome, as blanks or as boxes")
	}
	return ok("Noto Color Emoji", "")
}

// browser resolves the browser as the cut does (D8).
func (p *prober) browser(ctx context.Context) result {
	b, err := limited(p, ctx, "the browser", findBrowser)
	if err != nil {
		return missing(err.Error())
	}
	note := ""
	if b.Windows {
		note = "Windows, through WSL interop"
	}
	return ok(b.Version, note)
}

// git runs `git --version` and nothing else (D9).
func (p *prober) git(ctx context.Context) result { return p.present(ctx, "git", "--version") }

// obs reports OBS by presence and version alone (D10). It connects to nothing, and runs no Windows program.
func (p *prober) obs(ctx context.Context) result {
	if path, err := exec.LookPath("obs"); err == nil {
		out, err := p.output(ctx, path, "--version")
		if late(err) {
			return missing(err.Error())
		}
		return ok(firstVersion(out), "")
	}
	if !strings.HasPrefix(p.host.Kind, "WSL2") {
		return missing("obs is not on PATH")
	}
	if st, err := os.Stat(obsWindowsPath); err == nil && st.Mode().IsRegular() {
		return ok("Windows", "")
	}
	return result{state: Missing, noInstall: true,
		reason: "obs is not on PATH, and OBS Studio is not at " + obsWindowsPath + "; install it on Windows or in WSL2"}
}
