package doctor

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nbyoung/tudeo/internal/config"
)

// fake writes an executable shell script named name into dir.
func fake(t *testing.T, dir, name, body string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte("#!/bin/sh\n"+body+"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
}

const ffmpegFake = `case "$*" in
*-version*) echo "ffmpeg version 7.1.5-test";;
*-encoders*) echo " V....D libx264 H.264"; echo " A....D aac AAC";;
*-filters*) for f in drawtext drawbox overlay scale pad apad fps format color; do echo " T.. $f A->A x"; done;;
*-decoders*) echo " V....D librsvg SVG";;
esac`

// sandbox puts only the fakes on PATH and returns the directory.
func sandbox(t *testing.T) string {
	dir := t.TempDir()
	t.Setenv("PATH", dir)
	t.Setenv("WSL_INTEROP", "")
	return dir
}

func row(r Report, name string) Row {
	for _, x := range r.Rows {
		if x.Name == name {
			return x
		}
	}
	return Row{}
}

func run(t *testing.T, cfg config.Config) Report {
	return Run(context.Background(), cfg)
}

// M2: ffmpeg missing gives exit 1; the optional tools missing give 0.
func TestExitMissingFFmpeg(t *testing.T) {
	sandbox(t)
	r := run(t, config.Defaults())
	if r.ExitCode() != 1 || row(r, "ffmpeg").State != Missing {
		t.Fatalf("exit %d, ffmpeg %v", r.ExitCode(), row(r, "ffmpeg").State)
	}
}

func TestExitZeroWithoutOptionalTools(t *testing.T) {
	dir := sandbox(t)
	fake(t, dir, "ffmpeg", ffmpegFake)
	fake(t, dir, "ffprobe", `echo "ffprobe version 7.1.5-test"`)
	r := run(t, config.Defaults())
	if r.ExitCode() != 0 {
		t.Fatalf("exit %d", r.ExitCode())
	}
	if f := row(r, "ffmpeg"); f.State != OK || f.Version != "7.1.5" {
		t.Fatalf("ffmpeg row %+v", f)
	}
	for _, n := range []string{"git", "dot", "vhs", "ttyd", "browser", "obs", "synthesiser"} {
		if row(r, n).State != Missing {
			t.Errorf("%s: want missing, got %q", n, row(r, n).State)
		}
	}
}

// M2, M3: an ffmpeg without an encoder the cut uses is old, and the exit is 1.
func TestExitFFmpegLacksEncoder(t *testing.T) {
	dir := sandbox(t)
	fake(t, dir, "ffmpeg", strings.Replace(ffmpegFake, "libx264", "libx265", 1))
	r := run(t, config.Defaults())
	f := row(r, "ffmpeg")
	if f.State != Old || !strings.Contains(f.Reason, "encoder libx264") || r.ExitCode() != 1 {
		t.Fatalf("row %+v exit %d", f, r.ExitCode())
	}
}

// M2, M3: VHS below the minimum is old, and the exit stays 0.
func TestVHSOld(t *testing.T) {
	dir := sandbox(t)
	fake(t, dir, "ffmpeg", ffmpegFake)
	fake(t, dir, "vhs", `echo "vhs version v0.11.0 (abc)"`)
	r := run(t, config.Defaults())
	if v := row(r, "vhs"); v.State != Old || v.Version != "0.11.0" {
		t.Fatalf("vhs %+v", v)
	}
	if r.ExitCode() != 0 {
		t.Fatalf("exit %d", r.ExitCode())
	}
	fake(t, dir, "vhs", `echo "vhs version v2.0.0 (dda4e9d)"`)
	if v := row(run(t, config.Defaults()), "vhs"); v.State != OK {
		t.Fatalf("vhs %+v", v)
	}
}

// M5: the synthesiser comes from the template, with its voices.
func TestSynthFromTemplate(t *testing.T) {
	dir := sandbox(t)
	fake(t, dir, "ffmpeg", ffmpegFake)
	fake(t, dir, "mysynth", `echo "mysynth 3.1"`)
	voices := t.TempDir()
	os.WriteFile(filepath.Join(voices, "en_US-a.onnx"), nil, 0o644)
	cfg := config.Defaults()
	cfg.Synth, cfg.VoicesDir = "mysynth -v {voice} -o {out}", voices
	s := row(run(t, cfg), "synthesiser")
	if s.State != OK || s.Version != "mysynth 3.1" || !strings.Contains(s.Reason, "voices: en_US-a") {
		t.Fatalf("synth %+v", s)
	}
}

// D9: the browser key names a file; a missing file gives a reason and leaves the exit 0.
func TestBrowserKey(t *testing.T) {
	dir := sandbox(t)
	fake(t, dir, "ffmpeg", ffmpegFake)
	cfg := config.Defaults()
	cfg.Browser = filepath.Join(dir, "nowhere")
	r := run(t, cfg)
	if b := row(r, "browser"); b.State != Missing || !strings.Contains(b.Reason, "not there") || r.ExitCode() != 0 {
		t.Fatalf("browser %+v", b)
	}
	fake(t, dir, "mybrowser", `echo "Chromium 143.0.1"`)
	cfg.Browser = filepath.Join(dir, "mybrowser")
	if b := row(run(t, cfg), "browser"); b.State != OK || b.Version != "Chromium 143.0.1" {
		t.Fatalf("browser %+v", b)
	}
}

// S6, 043c A5: the media line prints the path and whether it exists.
func TestMediaLine(t *testing.T) {
	dir := sandbox(t)
	fake(t, dir, "ffmpeg", ffmpegFake)
	cfg := config.Defaults()
	cfg.MediaRoot = t.TempDir()
	var b bytes.Buffer
	run(t, cfg).Write(&b)
	if !strings.Contains(b.String(), "Media    "+cfg.MediaRoot+" exists") {
		t.Fatal(b.String())
	}
	cfg.MediaRoot = filepath.Join(cfg.MediaRoot, "absent")
	b.Reset()
	run(t, cfg).Write(&b)
	if !strings.Contains(b.String(), cfg.MediaRoot+" does not exist") {
		t.Fatal(b.String())
	}
}

// M1: one line per tool, with an install command under each tool that is not ok.
func TestReportLayout(t *testing.T) {
	sandbox(t)
	var b bytes.Buffer
	run(t, config.Defaults()).Write(&b)
	out := b.String()
	for _, want := range []string{"missing  ffmpeg", "missing  git", "install: sudo apt install ffmpeg", "Capture tools"} {
		if !strings.Contains(out, want) {
			t.Errorf("no %q in\n%s", want, out)
		}
	}
}

func TestOlder(t *testing.T) {
	for _, c := range []struct {
		v, min string
		want   bool
	}{{"0.11.0", "2.0.0", true}, {"2.0.0", "2.0.0", false}, {"2.0.1", "2.0.0", false}, {"1.9", "2.0.0", true}} {
		if older(c.v, c.min) != c.want {
			t.Errorf("older(%s, %s)", c.v, c.min)
		}
	}
}
