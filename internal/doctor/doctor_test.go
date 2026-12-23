package doctor

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/nbyoung/tudeo/internal/capture"
	"github.com/nbyoung/tudeo/internal/config"
	"github.com/nbyoung/tudeo/internal/media"
)

// fake writes an executable shell script named name into dir. A script runs with only the fakes on PATH, so it
// uses the shell's builtins and names other programs by their paths.
func fake(t *testing.T, dir, name, body string) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"+body+"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	return path
}

func write(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

// ffmpegFake lists every name of media's lists except drop, and fails on an SVG input, as an ffmpeg without librsvg
// does.
func ffmpegFake(drop string) string {
	var enc, fil []string
	for _, n := range media.Encoders {
		if n.Name != drop {
			enc = append(enc, n.Name)
		}
	}
	for _, n := range media.Filters {
		if n.Name != drop {
			fil = append(fil, n.Name)
		}
	}
	return `for a; do case "$a" in *.svg) exit 1;; esac; done
case "$*" in
*-version*) echo "ffmpeg version 7.1.5-test";;
*-encoders*) for f in ` + strings.Join(enc, " ") + `; do echo " V....D $f x"; done;;
*-filters*) for f in ` + strings.Join(fil, " ") + `; do echo " T.. $f A->A x"; done;;
esac`
}

const ffprobeFake = `echo "ffprobe version 7.1.5-test"`

// dotFake answers `dot -V` and, when pango, the probe's verbose run, as 0ed2's TestProbe does.
func dotFake(pango bool) string {
	body := `case "$1" in
-V) echo "dot - graphviz version 2.42.4 (0)" >&2;;
*) echo "dot - graphviz version 2.42.4 (0)" >&2`
	if pango {
		body += "\n" + `echo "fontname: \"DejaVu Sans\" resolved to: (ps:pango Sans) ${FONTCONFIG_FILE%/*}/fonts/0-sans.ttf" >&2`
	}
	return body + ";;\nesac"
}

// sandbox puts only the fakes on PATH, stubs the host's files and lookups, gives the run a home and a configuration
// of its own, and returns the fakes' directory.
func sandbox(t *testing.T) string {
	t.Helper()
	dir, home := t.TempDir(), t.TempDir()
	t.Setenv("PATH", dir)
	t.Setenv("HOME", home)
	t.Setenv("WSL_INTEROP", "")
	t.Setenv("TUDEO_CONFIG", filepath.Join(home, "absent.yaml"))
	stub(t, &osReleasePath, filepath.Join(home, "os-release"))
	stub(t, &kernelReleasePath, filepath.Join(home, "osrelease"))
	stub(t, &wslgPath, filepath.Join(home, "wslg"))
	stub(t, &obsWindowsPath, filepath.Join(home, "obs64.exe"))
	stub(t, &emojiFont, func() string { return "" })
	return dir
}

func stub[T any](t *testing.T, at *T, v T) {
	t.Helper()
	old := *at
	*at = v
	t.Cleanup(func() { *at = old })
}

// pair puts the fake ffmpeg and ffprobe into dir.
func pair(t *testing.T, dir string) {
	t.Helper()
	fake(t, dir, "ffmpeg", ffmpegFake(""))
	fake(t, dir, "ffprobe", ffprobeFake)
}

func run(t *testing.T) Report {
	t.Helper()
	cfg, _, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	return Run(context.Background(), Options{Config: cfg, Tudeo: "(devel)"})
}

func row(t *testing.T, r Report, name string) Row {
	t.Helper()
	for _, x := range r.Rows {
		if x.Name == name {
			return x
		}
	}
	t.Fatalf("no row %s", name)
	return Row{}
}

func want(t *testing.T, r Report, name string, state State, version, reason string) Row {
	t.Helper()
	x := row(t, r, name)
	if x.State != state || x.Version != version || x.Reason != reason {
		t.Errorf("%s: %s %q %q, want %s %q %q", name, x.State, x.Version, x.Reason, state, version, reason)
	}
	return x
}

func text(r Report) string {
	var b bytes.Buffer
	r.Write(&b)
	return b.String()
}

// T1
func TestWithoutFFmpeg(t *testing.T) {
	dir := sandbox(t)
	fake(t, dir, "ffprobe", ffprobeFake)
	const reason = "the probe of its text layout needs ffmpeg and ffprobe"
	r := run(t)
	want(t, r, "ffmpeg", Missing, "", "ffmpeg is not on PATH")
	want(t, r, "ffprobe", OK, "7.1.5", "")
	want(t, r, "svg decoder", Missing, "", "needs ffmpeg and ffprobe")
	want(t, r, "dot", Missing, "", reason)
	if r.ExitCode() != 1 {
		t.Errorf("exit %d", r.ExitCode())
	}
	fake(t, dir, "dot", dotFake(true))
	want(t, run(t), "dot", OK, "2.42.4", reason)
}

// T2
func TestWithoutFFprobe(t *testing.T) {
	dir := sandbox(t)
	fake(t, dir, "ffmpeg", ffmpegFake("libx264")) // unchecked, so the lack does not show
	r := run(t)
	want(t, r, "ffprobe", Missing, "", "ffprobe is not on PATH")
	want(t, r, "ffmpeg", OK, "7.1.5", "its encoders and filters go unchecked until ffprobe is installed")
	want(t, r, "svg decoder", Missing, "", "needs ffmpeg and ffprobe")
	if r.ExitCode() != 1 {
		t.Errorf("exit %d", r.ExitCode())
	}
	fake(t, dir, "ffmpeg", "exit 1")
	if x := row(t, run(t), "ffmpeg"); x.State != Missing || !strings.Contains(x.Reason, "does not run") {
		t.Errorf("%+v", x)
	}
}

// T3
func TestOnlyFFmpeg(t *testing.T) {
	dir := sandbox(t)
	pair(t, dir)
	r := run(t)
	if r.ExitCode() != 0 {
		t.Errorf("exit %d", r.ExitCode())
	}
	installs := map[string]string{
		"dot":        "sudo apt install graphviz",
		"vhs":        "go install charm.land/vhs/v2@latest",
		"emoji font": "sudo apt install fonts-noto-color-emoji",
		"browser":    "sudo apt install chromium",
		"git":        "sudo apt install git",
		"obs":        "sudo apt install obs-studio",
	}
	out := text(r)
	for _, x := range r.Rows {
		if x.Name == "ffmpeg" || x.Name == "ffprobe" {
			if x.State != OK {
				t.Errorf("%+v", x)
			}
			continue
		}
		if x.State != Missing || x.Reason == "" || x.Install != installs[x.Name] {
			t.Errorf("%s: %s, reason %q, install %q", x.Name, x.State, x.Reason, x.Install)
		}
	}
	if n := strings.Count(out, "install: "); n != len(installs) {
		t.Errorf("%d install lines\n%s", n, out)
	}
}

// T4
func TestFFmpegLacks(t *testing.T) {
	dir := sandbox(t)
	pair(t, dir)
	for drop, reason := range map[string]string{"libx264": "lacks encoder libx264", "loudnorm": "lacks filter loudnorm"} {
		fake(t, dir, "ffmpeg", ffmpegFake(drop))
		r := run(t)
		x := want(t, r, "ffmpeg", Old, "7.1.5", reason)
		if r.ExitCode() != 1 || x.Install != "sudo apt install ffmpeg" {
			t.Errorf("exit %d, %+v", r.ExitCode(), x)
		}
	}
	fake(t, dir, "ffmpeg", `case "$*" in *-filters*) exit 1;; *-version*) echo "ffmpeg version 7.1.5";; esac`)
	r := run(t)
	if x := row(t, r, "ffmpeg"); x.State != Old || !strings.HasPrefix(x.Reason, "cannot list its encoders and filters: ") || r.ExitCode() != 1 {
		t.Errorf("exit %d, %+v", r.ExitCode(), x)
	}
}

// T7
func TestVHS(t *testing.T) {
	dir := sandbox(t)
	pair(t, dir)
	const install = "go install charm.land/vhs/v2@latest"
	r := run(t)
	want(t, r, "vhs", Missing, "", "vhs is not on PATH")
	for _, c := range []struct {
		line, version, reason string
		state                 State
	}{
		{"vhs version v0.11.0 (abc)", "0.11.0", "version 0.11.0 is below the minimum 2.0.0", Old},
		{"vhs version v2.0.0 (dda4e9d)", "2.0.0", "", OK},
		{"vhs version v2.0.1", "2.0.1", "", OK},
		{"vhs devel", "", `vhs reports no version: "vhs devel"; tudeo needs 2.0.0 or later`, Old},
	} {
		fake(t, dir, "vhs", `echo "`+c.line+`"`)
		r := run(t)
		x := want(t, r, "vhs", c.state, c.version, c.reason)
		if x.Install != install || r.ExitCode() != 0 {
			t.Errorf("%q: exit %d, install %q", c.line, r.ExitCode(), x.Install)
		}
	}
	fake(t, dir, "vhs", "exit 1")
	if x := row(t, run(t), "vhs"); x.State != Missing || !strings.Contains(x.Reason, "vhs --version") {
		t.Errorf("%+v", x)
	}
}

// T8
func TestDot(t *testing.T) {
	realDot, errDot := exec.LookPath("dot")
	realFF, errFF := exec.LookPath("ffmpeg")
	realProbe, errProbe := exec.LookPath("ffprobe")
	dir := sandbox(t)
	pair(t, dir)
	r := run(t)
	x := want(t, r, "dot", Missing, "", "dot is not on PATH")
	if x.Install != "sudo apt install graphviz" {
		t.Errorf("install %q", x.Install)
	}
	fake(t, dir, "dot", dotFake(true))
	want(t, run(t), "dot", OK, "2.42.4", "")
	fake(t, dir, "dot", dotFake(false))
	x = want(t, run(t), "dot", Old, "2.42.4", "dot cannot measure DejaVu Sans; its text layout plugin is missing")
	if x.Install != "" {
		t.Errorf("install %q", x.Install)
	}
	t.Run("real", func(t *testing.T) {
		if errDot != nil || errFF != nil || errProbe != nil {
			t.Skip("no dot, ffmpeg or ffprobe")
		}
		dir := sandbox(t)
		for name, path := range map[string]string{"dot": realDot, "ffmpeg": realFF, "ffprobe": realProbe} {
			if err := os.Symlink(path, filepath.Join(dir, name)); err != nil {
				t.Fatal(err)
			}
		}
		if x := row(t, run(t), "dot"); x.State != OK || x.Version == "" || x.Reason != "" {
			t.Errorf("%+v", x)
		}
	})
}

// T9
func TestSVGDecoder(t *testing.T) {
	realFF, errFF := exec.LookPath("ffmpeg")
	realProbe, errProbe := exec.LookPath("ffprobe")
	if errFF != nil || errProbe != nil {
		t.Skip("no ffmpeg or ffprobe")
	}
	dir := sandbox(t)
	fake(t, dir, "dot", dotFake(true))
	if err := os.Symlink(realProbe, filepath.Join(dir, "ffprobe")); err != nil {
		t.Fatal(err)
	}
	ff := filepath.Join(dir, "ffmpeg")
	if err := os.Symlink(realFF, ff); err != nil {
		t.Fatal(err)
	}
	r := run(t)
	want(t, r, "svg decoder", OK, "librsvg", "")
	want(t, r, "ffmpeg", OK, firstVersion(row(t, r, "ffmpeg").Version), "")
	os.Remove(ff)
	fake(t, dir, "ffmpeg", `for a; do case "$a" in *.svg) exit 1;; esac; done
exec `+realFF+` "$@"`)
	r = run(t)
	x := want(t, r, "svg decoder", Missing, "", "ffmpeg cannot decode SVG; it needs the librsvg decoder")
	if x.Install != "" || r.ExitCode() != 0 {
		t.Errorf("exit %d, install %q", r.ExitCode(), x.Install)
	}
	want(t, r, "dot", OK, "2.42.4", "")
}

// T10
func TestEmojiFont(t *testing.T) {
	dir := sandbox(t)
	pair(t, dir)
	x := want(t, run(t), "emoji font", Missing, "", "terminal scenes draw emoji in monochrome, as blanks or as boxes")
	if x.Install != "sudo apt install fonts-noto-color-emoji" {
		t.Errorf("install %q", x.Install)
	}
	emojiFont = func() string { return "/somewhere/NotoColorEmoji.ttf" }
	want(t, run(t), "emoji font", OK, "Noto Color Emoji", "")
}

// T11
func TestBrowser(t *testing.T) {
	dir := sandbox(t)
	pair(t, dir)
	conf := filepath.Join(t.TempDir(), "config.yaml")
	t.Setenv("TUDEO_CONFIG", conf)
	browser := fake(t, dir, "mybrowser", `echo "Chromium 159.0.0.0"`)
	write(t, conf, "browser: "+browser+"\n")
	want(t, run(t), "browser", OK, "Chromium 159.0.0.0", "")

	absent := filepath.Join(dir, "nowhere")
	write(t, conf, "browser: "+absent+"\n")
	r := run(t)
	x := want(t, r, "browser", Missing, "", "the browser key names "+absent+", which is not there")
	if x.Install != "sudo apt install chromium" || r.ExitCode() != 0 {
		t.Errorf("exit %d, install %q", r.ExitCode(), x.Install)
	}

	stub(t, &findBrowser, func(context.Context) (capture.Browser, error) {
		return capture.Browser{Path: "/x/chrome.exe", Windows: true, Version: "Google Chrome 159.0.8154.108"}, nil
	})
	r = run(t)
	want(t, r, "browser", OK, "Google Chrome 159.0.8154.108", "Windows, through WSL interop")
	if out := text(r); !strings.Contains(out, "screen-capture scenes\n           Windows, through WSL interop\n") {
		t.Errorf("no note below the row\n%s", out)
	}
}

// T12
func TestSynthesiser(t *testing.T) {
	dir := sandbox(t)
	pair(t, dir)
	home := os.Getenv("HOME")
	voices := filepath.Join(home, ".local/share/piper-voices")
	conf := filepath.Join(t.TempDir(), "config.yaml")
	t.Setenv("TUDEO_CONFIG", conf)
	write(t, conf, "")
	synth := func() Row { return row(t, run(t), "synthesiser") }

	want(t, run(t), "synthesiser", Missing, "", "piper (from the synth template) is not on PATH")
	fake(t, dir, "piper", `echo "piper 1.9.1"`)
	write(t, filepath.Join(voices, "en_US-ljspeech-medium.onnx"), "")
	want(t, run(t), "synthesiser", Missing, "piper 1.9.1",
		"the default voice en_US-bryce-medium is not in "+voices+"; voices: en_US-ljspeech-medium")
	write(t, filepath.Join(voices, "en_US-bryce-medium.onnx"), "")
	x := want(t, run(t), "synthesiser", OK, "piper 1.9.1", "voices: en_US-bryce-medium, en_US-ljspeech-medium")
	if x.Install != "" {
		t.Errorf("install %q", x.Install)
	}

	write(t, conf, "synth: FOO=1 piper -f {out}\n")
	want(t, run(t), "synthesiser", OK, "piper 1.9.1", "")

	os.MkdirAll(filepath.Join(home, "bin"), 0o755)
	for _, prefix := range []string{"~/", "$HOME/", "${HOME}/"} {
		fake(t, filepath.Join(home, "bin"), "synth", `echo "synth 2.5"`)
		write(t, conf, "synth: '"+prefix+"bin/synth -f {out}'\n")
		if x := synth(); x.State != OK || x.Version != "synth 2.5" {
			t.Errorf("%s: %+v", prefix, x)
		}
	}

	marker := filepath.Join(home, "ran")
	fake(t, dir, "say.exe", "echo ran >"+marker)
	write(t, conf, "synth: say.exe {out}\n")
	if x := synth(); x.State != OK || x.Version != "say.exe" {
		t.Errorf("%+v", x)
	}
	if _, err := os.Stat(marker); err == nil {
		t.Error("doctor runs a .exe")
	}

	write(t, conf, "synth: mute {out}\n")
	fake(t, dir, "mute", "exit 1")
	if x := synth(); x.State != OK || x.Version != "mute" {
		t.Errorf("%+v", x)
	}

	// An empty template cannot come from the configuration, whose synth needs {out}.
	r := Run(context.Background(), Options{Config: config.Config{}})
	want(t, r, "synthesiser", Missing, "", "the synth template is empty")

	// A program that reads its standard input ends at once.
	write(t, conf, "synth: reader {out}\n")
	fake(t, dir, "reader", `while read -r line; do :; done; echo "reader 4.0"`)
	if x := synth(); x.State != OK || x.Version != "reader 4.0" {
		t.Errorf("%+v", x)
	}
}

// T13
func TestGit(t *testing.T) {
	dir := sandbox(t)
	pair(t, dir)
	want(t, run(t), "git", Missing, "", "git is not on PATH")
	log := filepath.Join(t.TempDir(), "args")
	fake(t, dir, "git", `echo "$*" >>`+log+`; echo "git version 2.47.3"`)
	r := run(t)
	want(t, r, "git", OK, "2.47.3", "")
	if b, _ := os.ReadFile(log); string(b) != "--version\n" {
		t.Errorf("git ran with %q", b)
	}
}

// T14
func TestOBS(t *testing.T) {
	dir := sandbox(t)
	pair(t, dir)
	x := want(t, run(t), "obs", Missing, "", "obs is not on PATH")
	if x.Install != "sudo apt install obs-studio" {
		t.Errorf("install %q", x.Install)
	}
	log := filepath.Join(t.TempDir(), "args")
	fake(t, dir, "obs", `echo "$*" >>`+log+`; echo "OBS Studio - 30.0.2 (linux)"`)
	want(t, run(t), "obs", OK, "30.0.2", "")
	fake(t, dir, "obs", `echo "$*" >>`+log+`; echo "OBS Studio"`)
	want(t, run(t), "obs", OK, "", "")
	if b, _ := os.ReadFile(log); string(b) != "--version\n--version\n" {
		t.Errorf("obs ran with %q", b)
	}
	os.Remove(filepath.Join(dir, "obs"))

	write(t, kernelReleasePath, "5.15.1-microsoft-standard-WSL2\n")
	x = want(t, run(t), "obs", Missing, "",
		"obs is not on PATH, and OBS Studio is not at "+obsWindowsPath+"; install it on Windows or in WSL2")
	if x.Install != "" {
		t.Errorf("install %q", x.Install)
	}
	write(t, obsWindowsPath, "MZ")
	want(t, run(t), "obs", OK, "Windows", "")
}

// T15
func TestMediaLine(t *testing.T) {
	dir := sandbox(t)
	pair(t, dir)
	root := t.TempDir()
	file := filepath.Join(root, "file")
	write(t, file, "")
	absent := filepath.Join(root, "absent")
	for path, line := range map[string]string{
		"":     "Media    media_root is not set\n",
		root:   "Media    " + root + " exists\n",
		absent: "Media    " + absent + " does not exist\n",
		file:   "Media    " + file + " is not a directory\n",
	} {
		r := Run(context.Background(), Options{Config: config.Config{MediaRoot: path}})
		if out := text(r); !strings.HasSuffix(out, line) || r.ExitCode() != 0 {
			t.Errorf("%q: exit %d, want %q in\n%s", path, r.ExitCode(), line, out)
		}
	}
}

// T17
func TestWrite(t *testing.T) {
	t.Setenv("HOME", "/home/a")
	r := Report{
		Tudeo:  "(devel)",
		Host:   Host{Distribution: "Debian GNU/Linux 13 (trixie)", Arch: "amd64", Kind: "WSL2 with WSLg"},
		Config: "/home/a/.config/tudeo/config.yaml",
		Rows: []Row{
			{Name: "ffmpeg", Group: Cut, State: OK, Version: "7.1.5", Enables: "every cut", Install: "sudo apt install ffmpeg", Fatal: true},
			{Name: "synthesiser", Group: Cut, State: Missing, Enables: "narration",
				Reason: "the default voice v is not in /home/a/voices; no voices in /home/a/voices"},
			{Name: "browser", Group: Cut, State: OK, Version: "Google Chrome 159.0.8154.108", Enables: "screen-capture scenes",
				Reason: "Windows, through WSL interop"},
			{Name: "obs", Group: Capture, State: Missing, Enables: "application captures",
				Reason: "/home/alice and /srv/home/a/x are not under /home/a", Install: "sudo apt install obs-studio"},
		},
		MediaRoot: "/home/a/media", MediaDir: true,
	}
	const golden = `Tudeo    (devel)
Host     Debian GNU/Linux 13 (trixie), amd64, WSL2 with WSLg
Config   ~/.config/tudeo/config.yaml (absent; the defaults serve)
Cut tools
  ok       ffmpeg       7.1.5                         every cut
  missing  synthesiser  -                             narration
           the default voice v is not in ~/voices; no voices in ~/voices
  ok       browser      Google Chrome 159.0.8154.108  screen-capture scenes
           Windows, through WSL interop
Capture tools
  missing  obs          -                             application captures
           /home/alice and /srv/home/a/x are not under ~
           install: sudo apt install obs-studio
Media    ~/media exists
`
	if got := text(r); got != golden {
		t.Errorf("got:\n%s\nwant:\n%s", got, golden)
	}
	r.ConfigSet = true
	if got := text(r); !strings.Contains(got, "Config   ~/.config/tudeo/config.yaml\n") {
		t.Errorf("got:\n%s", got)
	}
}

// T18
func TestHost(t *testing.T) {
	const debian = "NAME=x\nPRETTY_NAME=\"Debian GNU/Linux 13 (trixie)\"\n"
	const mint = "PRETTY_NAME=\"Linux Mint 22.3\"\n"
	for _, c := range []struct {
		osRelease, kernel string
		wslg              bool
		name, kind        string
	}{
		{debian, "6.6.87.2-microsoft-standard-WSL2", true, "Debian GNU/Linux 13 (trixie)", "WSL2 with WSLg"},
		{debian, "6.6.87.2-microsoft-standard-WSL2", false, "Debian GNU/Linux 13 (trixie)", "WSL2"},
		{debian, "4.4.0-19041-Microsoft", false, "Debian GNU/Linux 13 (trixie)", "WSL1 (not supported)"},
		{mint, "6.8.0-45-generic", false, "Linux Mint 22.3", "native"},
		{"", "", false, "Linux", "native"},
	} {
		sandbox(t)
		if c.osRelease != "" {
			write(t, osReleasePath, c.osRelease)
		}
		if c.kernel != "" {
			write(t, kernelReleasePath, c.kernel+"\n")
		}
		if c.wslg {
			write(t, filepath.Join(wslgPath, "x"), "")
		}
		if h := host(); h.Distribution != c.name || h.Kind != c.kind || h.Arch == "" {
			t.Errorf("%q: %+v", c.kernel, h)
		}
	}
}

// T19
func TestLimits(t *testing.T) {
	dir := sandbox(t)
	pair(t, dir)
	fake(t, dir, "vhs", "exec /bin/sleep 5")
	r := Run(context.Background(), Options{Config: config.Defaults(), Each: 200 * time.Millisecond})
	want(t, r, "vhs", Missing, "", "vhs did not answer within 200ms")

	start := time.Now()
	r = Run(context.Background(), Options{Config: config.Defaults(), Limit: 300 * time.Millisecond})
	if d := time.Since(start); d > 4*time.Second {
		t.Errorf("the run takes %v", d)
	}
	if x := row(t, r, "vhs"); x.State != Missing {
		t.Errorf("%+v", x)
	}
	for _, name := range []string{"emoji font", "browser", "git", "obs"} {
		x := want(t, r, name, Missing, "", "not probed: doctor's 300ms limit ran out")
		if x.Install != "" {
			t.Errorf("%s: install %q", name, x.Install)
		}
	}

	// A program that leaves a child holding its pipes does not hold the report.
	fake(t, dir, "vhs", "/bin/sleep 5")
	start = time.Now()
	r = Run(context.Background(), Options{Config: config.Defaults(), Each: 200 * time.Millisecond})
	want(t, r, "vhs", Missing, "", "vhs did not answer within 200ms")
	if d := time.Since(start); d > 4*time.Second {
		t.Errorf("the run takes %v", d)
	}
}

// T20
func TestTable(t *testing.T) {
	sandbox(t)
	r := run(t)
	wanted := []struct {
		name  string
		group Group
		fatal bool
	}{
		{"ffmpeg", Cut, true}, {"ffprobe", Cut, true}, {"synthesiser", Cut, false}, {"svg decoder", Cut, false},
		{"dot", Cut, false}, {"vhs", Cut, false}, {"emoji font", Cut, false}, {"browser", Cut, false},
		{"git", Source, false}, {"obs", Capture, false},
	}
	if len(r.Rows) != len(wanted) {
		t.Fatalf("%d rows", len(r.Rows))
	}
	for i, w := range wanted {
		x := r.Rows[i]
		if x.Name != w.name || x.Group != w.group || x.Fatal != w.fatal || x.Name == "ttyd" || x.Enables == "" {
			t.Errorf("row %d: %+v, want %+v", i, x, w)
		}
	}
}

// T22 (with cmd/tudeo's TestDoctorInterrupt): a cancelled context ends a sleeping probe at once.
func TestCancel(t *testing.T) {
	dir := sandbox(t)
	pair(t, dir)
	started := filepath.Join(t.TempDir(), "started")
	fake(t, dir, "vhs", ": >"+started+"; exec /bin/sleep 30")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() {
		for ctx.Err() == nil {
			if _, err := os.Stat(started); err == nil {
				cancel()
			}
			time.Sleep(10 * time.Millisecond)
		}
	}()
	done := make(chan Report)
	go func() { done <- Run(ctx, Options{Config: config.Defaults()}) }()
	select {
	case r := <-done:
		want(t, r, "git", Missing, "", "not probed: interrupted")
	case <-time.After(8 * time.Second): // under each probe's limit of 10 s
		t.Fatal("the probe goes on")
	}
}
