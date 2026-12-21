// Package doctor reports which tools a host has and what each enables (6e8c M1 to M5).
//
// This is a functional prototype: the fixed table of tools, the probes and the report's layout are the smallest that
// show the rulings can be met. Each probe reads a version or a listing; none runs a trial and none contacts OBS (M3).
package doctor

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/nbyoung/tudeo/internal/config"
)

// State is a tool's state (M2).
type State string

// The three states. A tool that is old counts as missing for the forms it enables.
const (
	OK      State = "ok"
	Old     State = "old"
	Missing State = "missing"
)

// Group names where a row belongs: a cut's tools and the capture tools are reported apart.
const (
	Cut     = "cut"
	Capture = "capture"
)

// Row is one tool's line.
type Row struct {
	Name    string
	Group   string
	State   State
	Version string // empty when none is known
	Enables string // what the tool enables
	Reason  string // why the state is not ok, or a note on an ok row
	Install string // one command that installs the tool, where one command serves
	Fatal   bool   // a state other than ok makes the exit status 1 (M2): ffmpeg alone
}

// Report is the whole report.
type Report struct {
	Host      string
	Rows      []Row
	MediaRoot string // empty when the configuration names none
	MediaOK   bool   // MediaRoot exists as a directory
	Findings  []string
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

// Minimums holds the version floors; a tool without one has no `old` state by version (M3).
const MinVHS = "2.0.0" // 082b M9; a stand-in until internal/terminal's own constant lands

// The encoders and filters that the cut uses (M3): internal/cut's segment call, the proxy card and the text form.
var (
	needEncoders = []string{"libx264", "aac"}
	needFilters  = []string{"drawtext", "drawbox", "overlay", "scale", "pad", "apad", "fps", "format", "color"}
)

// Run probes every tool of the fixed table (M5) and returns the report. cfg supplies the synthesiser template, the
// voices directory, the browser key and media_root.
func Run(ctx context.Context, cfg config.Config) Report {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	r := Report{Host: host()}
	ff := ffmpegRows(ctx)
	r.Rows = append(r.Rows, ff...)
	r.Rows = append(r.Rows, synthRow(ctx, cfg))
	r.Rows = append(r.Rows, gitRow(ctx), dotRow(ctx), vhsRow(ctx), ttydRow(ctx), browserRow(ctx, cfg), emojiRow(), obsRow(ctx))
	if cfg.MediaRoot != "" {
		r.MediaRoot = cfg.MediaRoot
		st, err := os.Stat(cfg.MediaRoot)
		r.MediaOK = err == nil && st.IsDir()
	}
	return r
}

// Write prints the report: a host line, one line per tool in two groups, and the media line (M1).
func (r Report) Write(w io.Writer) {
	fmt.Fprintln(w, "Host     "+r.Host)
	for _, g := range []struct{ id, title string }{{Cut, "Cut tools"}, {Capture, "Capture tools"}} {
		fmt.Fprintln(w, g.title)
		for _, row := range r.Rows {
			if row.Group != g.id {
				continue
			}
			ver := row.Version
			if ver == "" {
				ver = "-"
			}
			line := fmt.Sprintf("  %-8s %-14s %-22s %s", row.State, row.Name, ver, row.Enables)
			fmt.Fprintln(w, strings.TrimRight(line, " "))
			if row.Reason != "" {
				fmt.Fprintln(w, "           "+row.Reason)
			}
			if row.Install != "" && row.State != OK {
				fmt.Fprintln(w, "           install: "+row.Install)
			}
		}
	}
	switch {
	case r.MediaRoot == "":
		fmt.Fprintln(w, "Media    media_root is not set")
	case r.MediaOK:
		fmt.Fprintln(w, "Media    "+r.MediaRoot+" exists")
	default:
		fmt.Fprintln(w, "Media    "+r.MediaRoot+" does not exist")
	}
}

func host() string {
	name := "linux"
	if b, err := os.ReadFile("/etc/os-release"); err == nil {
		for _, l := range strings.Split(string(b), "\n") {
			if v, ok := strings.CutPrefix(l, "PRETTY_NAME="); ok {
				name = strings.Trim(v, `"`)
			}
		}
	}
	kind := "native"
	if b, err := os.ReadFile("/proc/sys/kernel/osrelease"); err == nil &&
		strings.Contains(strings.ToLower(string(b)), "microsoft") {
		kind = "WSL2"
		if _, err := os.Stat("/mnt/wslg"); err == nil {
			kind = "WSL2 with WSLg"
		}
	}
	return name + ", " + kind
}

// output runs a program and returns its combined output.
func output(ctx context.Context, bin string, args ...string) (string, error) {
	cctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	var b bytes.Buffer
	cmd := exec.CommandContext(cctx, bin, args...)
	cmd.Stdout, cmd.Stderr = &b, &b
	err := cmd.Run()
	return b.String(), err
}

var numRe = regexp.MustCompile(`\d+(\.\d+)*`)

// firstVersion returns the first dotted number in s.
func firstVersion(s string) string { return numRe.FindString(s) }

// older reports whether version v is below min, comparing dotted numbers.
func older(v, min string) bool {
	a, b := strings.Split(v, "."), strings.Split(min, ".")
	for i := 0; i < len(a) || i < len(b); i++ {
		var x, y int
		if i < len(a) {
			x, _ = strconv.Atoi(a[i])
		}
		if i < len(b) {
			y, _ = strconv.Atoi(b[i])
		}
		if x != y {
			return x < y
		}
	}
	return false
}

func missing(name, group, enables, install string) Row {
	return Row{Name: name, Group: group, State: Missing, Enables: enables, Install: install, Reason: "not on PATH"}
}

// simple probes a program that prints its version on one run.
func simple(ctx context.Context, name, group, enables, install, bin string, args ...string) Row {
	path, err := exec.LookPath(bin)
	if err != nil {
		return missing(name, group, enables, install)
	}
	out, err := output(ctx, path, args...)
	if err != nil && strings.TrimSpace(out) == "" {
		return Row{Name: name, Group: group, State: Missing, Enables: enables, Install: install,
			Reason: path + " does not run: " + err.Error()}
	}
	return Row{Name: name, Group: group, State: OK, Version: firstVersion(out), Enables: enables}
}

func ffmpegRows(ctx context.Context) []Row {
	const cutEnables = "every cut: video and audio encoding"
	const install = "sudo apt install ffmpeg"
	ffprobe := simple(ctx, "ffprobe", Cut, "every cut: durations and streams", install, "ffprobe", "-version")
	path, err := exec.LookPath("ffmpeg")
	if err != nil {
		row := missing("ffmpeg", Cut, cutEnables, install)
		row.Fatal = true
		return []Row{row, ffprobe}
	}
	out, err := output(ctx, path, "-hide_banner", "-version")
	if err != nil {
		return []Row{{Name: "ffmpeg", Group: Cut, State: Missing, Fatal: true, Enables: cutEnables, Install: install,
			Reason: path + " does not run: " + err.Error()}, ffprobe}
	}
	row := Row{Name: "ffmpeg", Group: Cut, State: OK, Version: firstVersion(out), Enables: cutEnables, Fatal: true}
	enc, _ := output(ctx, path, "-hide_banner", "-encoders")
	fil, _ := output(ctx, path, "-hide_banner", "-filters")
	var lacks []string
	for _, n := range needEncoders {
		if !hasName(enc, n) {
			lacks = append(lacks, "encoder "+n)
		}
	}
	for _, n := range needFilters {
		if !hasName(fil, n) {
			lacks = append(lacks, "filter "+n)
		}
	}
	if len(lacks) > 0 {
		row.State, row.Reason, row.Install = Old, "lacks "+strings.Join(lacks, ", "), install
	}
	dec, _ := output(ctx, path, "-hide_banner", "-decoders")
	svg := Row{Name: "svg decoder", Group: Cut, State: OK, Version: "librsvg", Enables: "vector scenes at rendered fidelity"}
	if !hasName(dec, "librsvg") {
		svg.State, svg.Version, svg.Reason = Missing, "", "ffmpeg lacks the librsvg decoder; vector scenes take their proxy cards"
		svg.Install = "sudo apt install ffmpeg"
	}
	return []Row{row, ffprobe, svg}
}

// hasName reports whether a listing of `ffmpeg -encoders`, `-filters` or `-decoders` holds the name as a field.
func hasName(listing, name string) bool {
	for _, l := range strings.Split(listing, "\n") {
		f := strings.Fields(l)
		if len(f) >= 2 && f[1] == name {
			return true
		}
	}
	return false
}

func gitRow(ctx context.Context) Row {
	return simple(ctx, "git", Cut, "sources: mirrors, citations and drift", "sudo apt install git", "git", "--version")
}

func dotRow(ctx context.Context) Row {
	return simple(ctx, "dot", Cut, "vector scenes drawn from Graphviz", "sudo apt install graphviz", "dot", "-V")
}

func ttydRow(ctx context.Context) Row {
	return simple(ctx, "ttyd", Cut, "terminal scenes, where VHS needs it", "sudo apt install ttyd", "ttyd", "--version")
}

func vhsRow(ctx context.Context) Row {
	const enables = "terminal scenes at rendered fidelity"
	const install = "go install github.com/charmbracelet/vhs@latest"
	row := simple(ctx, "vhs", Cut, enables, install, "vhs", "--version")
	if row.State == OK && (row.Version == "" || older(row.Version, MinVHS)) {
		row.State = Old
		row.Reason = "version " + row.Version + " is below the minimum " + MinVHS
		row.Install = install
	}
	return row
}

// synthRow probes the executable that the configured template starts and counts the voices in the voices directory.
func synthRow(ctx context.Context, cfg config.Config) Row {
	const enables = "narration"
	words := strings.Fields(cfg.Synth)
	if len(words) == 0 {
		return Row{Name: "synthesiser", Group: Cut, State: Missing, Enables: enables, Reason: "the synth template is empty"}
	}
	bin := words[0]
	path, err := exec.LookPath(bin)
	if err != nil {
		return Row{Name: "synthesiser", Group: Cut, State: Missing, Enables: enables,
			Reason: bin + " (from the synth template) is not on PATH"}
	}
	row := Row{Name: "synthesiser", Group: Cut, State: OK, Enables: enables}
	row.Version = filepath.Base(path)
	if out, err := output(ctx, path, "--version"); err == nil {
		if v := firstVersion(out); v != "" {
			row.Version = filepath.Base(path) + " " + v
		}
	}
	voices, _ := filepath.Glob(filepath.Join(cfg.VoicesDir, "*.onnx"))
	for i, v := range voices {
		voices[i] = strings.TrimSuffix(filepath.Base(v), ".onnx")
	}
	sort.Strings(voices)
	switch {
	case len(voices) == 0:
		row.Reason = "no voices in " + cfg.VoicesDir
	default:
		row.Reason = "voices: " + strings.Join(voices, ", ")
	}
	return row
}

var browserNames = []string{"chromium", "chromium-browser", "google-chrome-stable", "google-chrome", "chrome"}

// browserRow follows 6ad6 D9: the `browser` key, else the first Chromium-family program on PATH. A stand-in for
// capture.Find, whose exported form this prototype does not use.
func browserRow(ctx context.Context, cfg config.Config) Row {
	const enables = "screen-capture scenes at rendered fidelity"
	const install = "sudo apt install chromium"
	miss := func(reason string) Row {
		return Row{Name: "browser", Group: Cut, State: Missing, Enables: enables, Reason: reason, Install: install}
	}
	bin := cfg.Browser
	switch {
	case strings.Contains(bin, "/"):
		if _, err := os.Stat(bin); err != nil {
			return miss("the browser key names " + bin + ", which is not there")
		}
	case bin != "":
		p, err := exec.LookPath(bin)
		if err != nil {
			return miss("the browser key names " + bin + ", which is not on PATH")
		}
		bin = p
	default:
		for _, n := range browserNames {
			if p, err := exec.LookPath(n); err == nil {
				bin = p
				break
			}
		}
		if bin == "" {
			return miss("no browser key and none of " + strings.Join(browserNames, ", ") + " is on PATH")
		}
	}
	win := strings.HasSuffix(strings.ToLower(bin), ".exe")
	cctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(cctx, bin, "--version")
	cmd.Env = os.Environ()
	if win {
		sock := os.Getenv("WSL_INTEROP")
		if _, err := os.Stat(sock); sock == "" || err != nil {
			sock = ""
			socks, _ := filepath.Glob("/run/WSL/*_interop")
			for _, s := range socks {
				p := exec.CommandContext(cctx, "/mnt/c/Windows/System32/cmd.exe", "/c", "ver")
				p.Env = append(os.Environ(), "WSL_INTEROP="+s)
				if p.Run() == nil {
					sock = s
					break
				}
			}
		}
		if sock == "" {
			return miss("the browser " + bin + " is a Windows program and no WSL interop socket answers")
		}
		cmd.Env = append(os.Environ(), "WSL_INTEROP="+sock)
	}
	out, err := cmd.Output()
	line, _, _ := strings.Cut(strings.TrimSpace(strings.ReplaceAll(string(out), "\r", "")), "\n")
	if err != nil || line == "" {
		return miss(bin + " --version fails")
	}
	row := Row{Name: "browser", Group: Cut, State: OK, Version: line, Enables: enables}
	if win {
		row.Reason = "Windows, through WSL interop"
	}
	return row
}

// emojiRow looks for the host's Noto Color Emoji (082b D5). A stand-in for terminal.EmojiFont.
func emojiRow() Row {
	const enables = "colour emoji in terminal scenes"
	const install = "sudo apt install fonts-noto-color-emoji"
	const debian = "/usr/share/fonts/truetype/noto/NotoColorEmoji.ttf"
	if _, err := os.Stat(debian); err == nil {
		return Row{Name: "emoji font", Group: Cut, State: OK, Version: "Noto Color Emoji", Enables: enables, Reason: debian}
	}
	if fc, err := exec.LookPath("fc-list"); err == nil {
		out, _ := exec.Command(fc, "Noto Color Emoji", "file").Output()
		if f, _, _ := strings.Cut(strings.TrimSpace(string(out)), ":"); f != "" {
			return Row{Name: "emoji font", Group: Cut, State: OK, Version: "Noto Color Emoji", Enables: enables, Reason: f}
		}
	}
	return Row{Name: "emoji font", Group: Cut, State: Missing, Enables: enables, Install: install,
		Reason: "terminal scenes draw emoji as blanks or boxes"}
}

// obsRow reports OBS by presence and version alone (M5): a native program on PATH, else a Windows install under
// WSL2, whose version a prototype does not read. It starts no connection (M3).
func obsRow(ctx context.Context) Row {
	const enables = "application captures, recorded by hand"
	if p, err := exec.LookPath("obs"); err == nil {
		row := Row{Name: "obs", Group: Capture, State: OK, Enables: enables}
		if out, err := output(ctx, p, "--version"); err == nil {
			line, _, _ := strings.Cut(strings.TrimSpace(out), "\n")
			row.Version = firstVersion(line)
		}
		return row
	}
	const win = "/mnt/c/Program Files/obs-studio/bin/64bit/obs64.exe"
	if _, err := os.Stat(win); err == nil {
		return Row{Name: "obs", Group: Capture, State: OK, Enables: enables, Reason: "Windows install; version not read"}
	}
	return Row{Name: "obs", Group: Capture, State: Missing, Enables: enables,
		Reason: "not on PATH and no Windows install at the usual path; install OBS Studio on either side"}
}
