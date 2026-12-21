package media

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func probe(t *testing.T) *FFmpeg {
	t.Helper()
	f, err := Probe(context.Background())
	if err != nil {
		t.Skip("no ffmpeg: ", err)
	}
	return f
}

func TestProbeWithoutPath(t *testing.T) {
	t.Setenv("PATH", "")
	if _, err := Probe(context.Background()); err == nil || !strings.Contains(err.Error(), "ffmpeg") {
		t.Errorf("err %v", err)
	}
}

func TestFilterEscape(t *testing.T) {
	cases := map[string]string{
		"plain/path.ttf": "plain/path.ttf",
		`a:b`:            `a\\:b`,
		`a'b`:            `a\\\'b`,
		`a,b`:            `a\,b`,
		`a[1]`:           `a\[1\]`,
		`a\b`:            `a\\\\b`,
	}
	for in, want := range cases {
		if got := FilterEscape(in); got != want {
			t.Errorf("FilterEscape(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestDrawText(t *testing.T) {
	got := DrawText(Text{Font: "/f.ttf", File: "/t.txt", Colour: "0xffffff", Size: 30, Spacing: 12, X: "60", Y: "50", Enable: "gte(t,1)*lt(t,2)"})
	want := `drawtext=fontfile=/f.ttf:textfile=/t.txt:expansion=none:fontcolor=0xffffff:fontsize=30:line_spacing=12:x=60:y=50:enable=gte(t\,1)*lt(t\,2)`
	if got != want {
		t.Errorf("got %s", got)
	}
}

func TestConcatList(t *testing.T) {
	if got := ConcatList([]string{"/a b/x.mp4", "/it's/y.mp4"}); got != "file '/a b/x.mp4'\nfile '/it'\\''s/y.mp4'\n" {
		t.Errorf("got %q", got)
	}
}

func TestRunDurationStreams(t *testing.T) {
	ctx := context.Background()
	f := probe(t)
	if !strings.HasPrefix(f.Version, "ffmpeg version") {
		t.Errorf("version %q", f.Version)
	}
	dir := t.TempDir()
	wav := filepath.Join(dir, "a.wav")
	if err := f.Run(ctx, "-y", "-f", "lavfi", "-i", "anullsrc=r=22050:cl=mono", "-t", "1.5", wav); err != nil {
		t.Fatal(err)
	}
	d, err := f.Duration(ctx, wav)
	if err != nil || d < 1490*time.Millisecond || d > 1510*time.Millisecond {
		t.Errorf("duration %v %v", d, err)
	}
	if d, err := f.AudioDuration(ctx, wav); err != nil || d <= 0 {
		t.Errorf("audio %v %v", d, err)
	}
	if s, err := f.Streams(ctx, wav); err != nil || len(s) != 1 || s[0] != "audio" {
		t.Errorf("streams %v %v", s, err)
	}
	// A failure returns the tail of ffmpeg's standard error.
	err = f.Run(ctx, "-y", "-i", filepath.Join(dir, "missing.wav"), filepath.Join(dir, "o.wav"))
	if err == nil || !strings.Contains(err.Error(), "missing.wav") {
		t.Errorf("failure %v", err)
	}
	// A file without audio is no narration.
	txt := filepath.Join(dir, "x.wav")
	os.WriteFile(txt, []byte("not a wav"), 0o644)
	if _, err := f.AudioDuration(ctx, txt); err == nil {
		t.Error("a non-WAV passed")
	}
	// A cancelled context stops the run.
	cctx, cancel := context.WithCancel(ctx)
	cancel()
	if err := f.Run(cctx, "-version"); err == nil {
		t.Error("cancelled run succeeded")
	}
}

func TestConcat(t *testing.T) {
	ctx := context.Background()
	f := probe(t)
	dir := t.TempDir()
	var paths []string
	for _, n := range []string{"a", "b"} {
		p := filepath.Join(dir, n+".mp4")
		if err := f.Run(ctx, "-y", "-f", "lavfi", "-i", "color=c=black:s=64x64:r=30", "-f", "lavfi", "-i", "anullsrc=r=48000:cl=stereo",
			"-t", "1", "-c:v", "libx264", "-pix_fmt", "yuv420p", "-c:a", "aac", p); err != nil {
			t.Fatal(err)
		}
		paths = append(paths, p)
	}
	list := filepath.Join(dir, "l.txt")
	os.WriteFile(list, []byte(ConcatList(paths)), 0o644)
	out := filepath.Join(dir, "o.mp4")
	if err := f.Concat(ctx, list, out); err != nil {
		t.Fatal(err)
	}
	if d, err := f.Duration(ctx, out); err != nil || d < 1900*time.Millisecond || d > 2100*time.Millisecond {
		t.Errorf("joined %v %v", d, err)
	}
}

func TestReport(t *testing.T) {
	f := probe(t)
	log, err := f.Report(context.Background(), "-f", "lavfi", "-i", "sine=duration=0.3", "-af", "loudnorm=print_format=json", "-f", "null", "-")
	if err != nil || !strings.Contains(log, "input_i") {
		t.Errorf("Report = %q, %v", log, err)
	}
	if _, err := f.Report(context.Background(), "-i", filepath.Join(t.TempDir(), "none.wav"), "-f", "null", "-"); err == nil {
		t.Error("Report of a missing file succeeded")
	}
}
