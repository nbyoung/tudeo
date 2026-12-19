package terminal

import (
	"bytes"
	"context"
	"image"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/nbyoung/tudeo/internal/fonts"
	"github.com/nbyoung/tudeo/internal/media"
	_ "github.com/nbyoung/tudeo/internal/proxy"
	"github.com/nbyoung/tudeo/internal/scene"
)

func sc(form string, v map[string]any) scene.Scene {
	return scene.Scene{ID: "s1", Form: form, Visual: v}
}

func lines(n int, width int) []string {
	out := make([]string, n)
	for i := range out {
		out[i] = strings.Repeat("x", width)
	}
	return out
}

// A static scene sizes its type to its own lines, 24 to 40 px; a short listing stays at 40.
func TestStaticPx(t *testing.T) {
	cases := []struct {
		name  string
		lines []string
		px    int
		fits  bool
	}{
		{"short listing", lines(6, 20), 40, true},
		{"the first piece's widest listing", append(lines(5, 20), strings.Repeat("y", 64)), 40, true},
		{"wide", lines(3, 90), 29, true},
		{"too wide for 24 px", lines(3, 130), 24, false},
		{"tall", lines(26, 10), 25, true},
		{"too tall", lines(40, 10), 24, false},
	}
	for _, c := range cases {
		px, fits := staticPx(c.lines)
		if px != c.px || fits != c.fits {
			t.Errorf("%s: %d px, fits %v; want %d, %v", c.name, px, fits, c.px, c.fits)
		}
	}
}

func TestStaticTape(t *testing.T) {
	tape := staticTape(standIn(), 40)
	for _, want := range []string{
		"Set FontFamily \"DejaVu Sans Mono\"", "Set FontSize 40", "Set LineHeight 1.2", "Set Padding 0",
		"Set Width 1690", "Set Height 950", `"background":"#212326"`, `"foreground":"#E6E6E3"`,
	} {
		if !strings.Contains(tape, want) {
			t.Errorf("static tape lacks %q", want)
		}
	}
	body := tape[strings.Index(tape, "Hide"):]
	if want := "Hide\nType \"source show.sh\"\nEnter\nSleep 1.5s\nShow\nSleep 100ms\nScreenshot still.png\n"; body != want {
		t.Errorf("static tape body:\n%s", body)
	}
	if got := listing(standIn(), []string{"$ ls", "plain"}); got != "\x1b[38;2;200;166;221m$\x1b[0m ls\nplain\n" {
		t.Errorf("listing = %q", got)
	}
}

func TestSessionTape(t *testing.T) {
	tape, err := sessionTape(standIn(), []step{{wait: 600e6}, {typ: "echo 'hi'", isT: true}, {wait: 3e9}})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(tape, "Set FontSize 24") {
		t.Error("an interactive scene's type is 24 px")
	}
	body := tape[strings.Index(tape, "Hide"):]
	want := "Hide\nType \"source setup.sh\"\nEnter\nWait\nShow\nSleep 600ms\nType \"echo 'hi'\"\nEnter\nWait\nSleep 3000ms\n"
	if strings.Replace(body, `Type "echo 'hi'"`, `Type "echo 'hi'"`, 1) != want {
		// the quote picked for a text that holds an apostrophe is the double quote
		t.Errorf("session tape body:\n%s\nwant\n%s", body, want)
	}
	if _, err := sessionTape(standIn(), []step{{typ: "a\"b'c`d", isT: true}}); err == nil {
		t.Error("a command with all three quotes was accepted")
	}
	if q, _ := quote(`say "hi"`); q != `'say "hi"'` {
		t.Errorf("quote = %s", q)
	}
}

func TestSetupScript(t *testing.T) {
	got := setupScript(standIn(), []string{"sh b.sh demo", "cd demo"})
	for _, want := range []string{"export PS1='", "{\nsh b.sh demo\ncd demo\n} >setup.log 2>&1\nclear\n"} {
		if !strings.Contains(got, want) {
			t.Errorf("setup script lacks %q:\n%s", want, got)
		}
	}
}

func TestCheck(t *testing.T) {
	r := &Renderer{form: Interactive}
	steps := []any{map[string]any{"type": "x"}, map[string]any{"wait": "1s", "pause": 1}}
	got := r.Check(sc(Interactive, map[string]any{
		"session": map[string]any{"setup": []any{}, "env": map[string]any{"A": "b"}, "shell": "zsh"},
		"steps":   steps, "lines": []any{},
	}))
	if want := []string{"lines", "session.shell", "steps[1].pause"}; !reflect.DeepEqual(got, want) {
		t.Errorf("interactive: %v want %v", got, want)
	}
	s := &Renderer{form: Static}
	if got := s.Check(sc(Static, map[string]any{"lines": []any{"a"}, "steps": []any{}})); !reflect.DeepEqual(got, []string{"steps"}) {
		t.Errorf("static: %v", got)
	}
}

func TestParse(t *testing.T) {
	bad := []scene.Scene{
		sc(Static, map[string]any{}),
		sc(Static, map[string]any{"lines": "one"}),
		sc(Static, map[string]any{"lines": []any{1}}),
		sc(Interactive, map[string]any{}),
		sc(Interactive, map[string]any{"steps": []any{map[string]any{"type": "a", "wait": "1s"}}}),
		sc(Interactive, map[string]any{"steps": []any{map[string]any{"wait": "soon"}}}),
	}
	for i, s := range bad {
		if _, err := parse(s); err == nil {
			t.Errorf("case %d parsed", i)
		}
	}
	v, err := parse(sc(Interactive, map[string]any{
		"session": map[string]any{"setup": []any{"cd /"}, "env": map[string]any{"N": 1}},
		"steps":   []any{map[string]any{"wait": "0.6s"}, map[string]any{"type": "ls"}},
	}))
	if err != nil || len(v.steps) != 2 || v.steps[0].wait.Milliseconds() != 600 || !v.steps[1].isT || v.env["N"] != "1" {
		t.Errorf("parse = %+v, %v", v, err)
	}
}

func TestRegistered(t *testing.T) {
	for _, form := range []string{Static, Interactive} {
		if r, f := scene.Lookup(form, scene.Rendered, nil); f != scene.Rendered || r.Name() != form+"/1" {
			t.Errorf("%s at rendered: %v at %v", form, r.Name(), f)
		}
		if _, f := scene.Lookup(form, scene.Sketch, nil); f != scene.Proxy { // M9: no sketch renderer
			t.Errorf("%s at sketch delivers %v", form, f)
		}
	}
}

// fakeVHS puts a vhs that prints a version on a PATH of its own.
func fakeVHS(t *testing.T, version string) {
	t.Helper()
	dir := t.TempDir()
	if version != "" {
		os.WriteFile(filepath.Join(dir, "vhs"), []byte("#!/bin/sh\necho '"+version+"'\n"), 0o755)
	}
	t.Setenv("PATH", dir)
}

// M9 and M5: a probe requires VHS 2.0 or later, and VHS's version enters the key.
func TestProbeAndKey(t *testing.T) {
	ctx := context.Background()
	for _, c := range []struct {
		version string
		ok      bool
		msg     string
	}{
		{"vhs version v2.0.0 (dda4e9d)", true, ""},
		{"vhs version v2.3.1 (abc)", true, ""},
		{"vhs version v1.9.9 (abc)", false, "older than 2.0"},
		{"vhs version dev", false, "no version"},
		{"", false, "vhs is not on PATH"},
	} {
		fakeVHS(t, c.version)
		err := (&Renderer{form: Static}).Probe(ctx, scene.Env{})
		if (err == nil) != c.ok || err != nil && !strings.Contains(err.Error(), c.msg) {
			t.Errorf("%q: %v", c.version, err)
		}
	}
	keyOf := func(version string) string {
		fakeVHS(t, version)
		k, err := (&Renderer{form: Static}).Key(ctx, sc(Static, nil), scene.Env{})
		if err != nil {
			t.Fatal(err)
		}
		return k
	}
	a, b := keyOf("vhs version v2.0.0 (aaa)"), keyOf("vhs version v2.0.1 (bbb)")
	if a == b || !strings.Contains(a, "v2.0.0 (aaa)") {
		t.Errorf("keys %q and %q", a, b)
	}
	if keyOf("vhs version v2.0.0 (aaa)") != a {
		t.Error("the key is not stable")
	}
}

// M4: a session starts from a small environment of its own, and the scene's variables join it.
func TestSessionEnv(t *testing.T) {
	t.Setenv("SECRET_TOKEN", "x")
	t.Setenv("GIT_AUTHOR_NAME", "Host Person")
	set, err := fonts.Install(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	work := t.TempDir()
	s, err := newSession(scene.Env{Work: work, Fonts: set}, "/piece", map[string]string{"GIT_AUTHOR_NAME": "Ada Lovelace"})
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, kv := range s.env {
		k, v, _ := strings.Cut(kv, "=")
		got[k] = v
	}
	for k := range got {
		switch k {
		case "PATH", "HOME", "TZ", "LANG", "FONTCONFIG_FILE", "TUDEO_PIECE_DIR", "GIT_AUTHOR_NAME":
		default:
			t.Errorf("the session inherits %s", k)
		}
	}
	if got["TZ"] != "UTC" || got["LANG"] != "C.UTF-8" || got["GIT_AUTHOR_NAME"] != "Ada Lovelace" || got["TUDEO_PIECE_DIR"] != "/piece" {
		t.Errorf("env = %v", got)
	}
	if !strings.HasPrefix(got["HOME"], work) || !strings.HasPrefix(s.dir, work) {
		t.Errorf("the session sits outside the scratch directory: %s %s", got["HOME"], s.dir)
	}
	conf, _ := os.ReadFile(got["FONTCONFIG_FILE"])
	if !strings.Contains(string(conf), filepath.Dir(set.Path(fonts.Mono))) || strings.Contains(string(conf), "/usr/share/fonts</") {
		t.Errorf("fontconfig:\n%s", conf)
	}
}

// vhsHost skips a test that needs VHS 2 and ffmpeg, and returns the environment for it.
func vhsHost(t *testing.T) scene.Env {
	t.Helper()
	for _, tool := range []string{"vhs", "ffmpeg", "ffprobe"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skip(tool + " is not on PATH")
		}
	}
	if err := (&Renderer{form: Static}).Probe(context.Background(), scene.Env{}); err != nil {
		t.Skip(err)
	}
	ff, err := media.Probe(context.Background())
	if err != nil {
		t.Skip(err)
	}
	set, err := fonts.Install(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return scene.Env{Fonts: set, FFmpeg: ff, Work: t.TempDir()}
}

func decode(t *testing.T, path string) image.Image {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	img, err := png.Decode(bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	return img
}

// inkOutside reports whether any pixel inside (in=true) or outside the margin box differs from the background.
func ink(img image.Image, inside bool) bool {
	bg := img.At(0, 0)
	b := img.Bounds()
	box := image.Rect(marginX, marginY, frameW-marginX, frameH-marginY)
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			if image.Pt(x, y).In(box) == inside && img.At(x, y) != bg {
				return true
			}
		}
	}
	return false
}

// M1, M2, M8: a static scene prints its lines through VHS into a 1920×1080 still, inside the margin, emoji included.
func TestRenderStatic(t *testing.T) {
	env := vhsHost(t)
	r := &Renderer{form: Static}
	out, err := r.Render(context.Background(), sc(Static, map[string]any{"lines": []any{"$ echo hello", "hello", "gate: 📌 mockup"}}), env)
	if err != nil {
		t.Fatal(err)
	}
	if out.Duration != 0 {
		t.Errorf("a still has duration %v", out.Duration)
	}
	img := decode(t, out.Path)
	if b := img.Bounds(); b.Dx() != 1920 || b.Dy() != 1080 {
		t.Fatalf("still is %v", b)
	}
	if got := img.At(0, 0); got != img.At(1919, 1079) || !ink(img, true) || ink(img, false) {
		t.Error("the text does not sit alone inside the margin on the theme's ground")
	}
	if emojiFont() == "" {
		return
	}
	colourful := false
	for y := marginY; y < marginY+300 && !colourful; y++ {
		for x := marginX; x < 800; x++ {
			r, g, b, _ := img.At(x, y).RGBA()
			if hi, lo := max(r, g, b), min(r, g, b); hi-lo > 0x6000 && (r != g || g != b) {
				colourful = true // the prompt's plum has a spread near 0x4000; a colour emoji has more
				break
			}
		}
	}
	if !colourful {
		t.Error("no colour emoji in the still")
	}
}

// M3, M4, M6: an interactive scene runs hidden setup and typed steps in a throwaway directory and records a clip
// that ends at its last event.
func TestRenderInteractive(t *testing.T) {
	env := vhsHost(t)
	cwd, _ := os.Getwd()
	r := &Renderer{form: Interactive}
	s := sc(Interactive, map[string]any{
		"session": map[string]any{"setup": []any{"mkdir work", "cd work"}, "env": map[string]any{"GREETING": "hello"}},
		"steps": []any{map[string]any{"wait": "0.3s"}, map[string]any{"type": "echo $GREETING > marker.txt; cat marker.txt"},
			map[string]any{"wait": "0.5s"}},
	})
	out, err := r.Render(context.Background(), s, env)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(filepath.Join(env.Work, "session", "work", "marker.txt")); err != nil || string(got) != "hello\n" {
		t.Errorf("the session's command ran elsewhere or without its env: %q %v", got, err)
	}
	if _, err := os.Stat(filepath.Join(cwd, "work")); err == nil {
		t.Error("the session wrote into the process's directory")
	}
	if out.Duration < 1e9 || out.Duration > 15e9 {
		t.Errorf("clip length %v", out.Duration)
	}
	probe, err := exec.Command("ffprobe", "-v", "error", "-show_entries", "stream=codec_name,width,height,r_frame_rate",
		"-of", "csv=p=0", out.Path).Output()
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.TrimSpace(string(probe)); got != "h264,1920,1080,30/1" {
		t.Errorf("stream = %s", got)
	}
	last := filepath.Join(env.Work, "last.png")
	if err := env.FFmpeg.Run(context.Background(), "-y", "-sseof", "-0.1", "-i", out.Path, "-frames:v", "1", last); err != nil {
		t.Fatal(err)
	}
	if img := decode(t, last); !ink(img, true) || ink(img, false) {
		t.Error("the clip's last frame does not show text alone inside the margin")
	}
}

// A failing step names VHS's own message rather than hanging or passing.
func TestRenderFailure(t *testing.T) {
	env := vhsHost(t)
	_, err := (&Renderer{form: Interactive}).Render(context.Background(),
		sc(Interactive, map[string]any{"steps": []any{map[string]any{"type": "a\"b'c`d"}}}), env)
	if err == nil || !strings.Contains(err.Error(), "quote") {
		t.Errorf("err = %v", err)
	}
}
