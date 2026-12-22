package takes

import (
	"bytes"
	"context"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/nbyoung/tudeo/internal/media"
	"github.com/nbyoung/tudeo/internal/narrate"
)

var (
	integratedRe = regexp.MustCompile(`I:\s+(-?[0-9.]+) LUFS`)
	truePeakRe   = regexp.MustCompile(`Peak:\s+(-?[0-9.]+) dBFS`)
)

// delivered encodes the levelled take at the cut's format (stereo AAC at 48 kHz) and measures it with ebur128, as the
// trial of D8 does.
func delivered(t *testing.T, ff *media.FFmpeg, levelled string) (lufs, peak float64) {
	t.Helper()
	enc := filepath.Join(t.TempDir(), "seg.m4a")
	if err := ff.Run(context.Background(), "-y", "-i", levelled, "-c:a", "aac", "-ar", "48000", "-ac", "2", enc); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("ffmpeg", "-hide_banner", "-nostats", "-i", enc, "-af", "ebur128=peak=true", "-f", "null", "-")
	var errb bytes.Buffer
	cmd.Stderr = &errb
	if err := cmd.Run(); err != nil {
		t.Fatal(err)
	}
	log := errb.String()
	i := integratedRe.FindAllStringSubmatch(log, -1)
	p := truePeakRe.FindAllStringSubmatch(log, -1)
	if len(i) == 0 || len(p) == 0 {
		t.Fatalf("no summary in %s", log)
	}
	lufs, _ = strconv.ParseFloat(i[len(i)-1][1], 64)
	peak, _ = strconv.ParseFloat(p[len(p)-1][1], 64)
	return lufs, peak
}

// T9: Level on generated takes.
func TestLevel(t *testing.T) {
	ff := needFFmpeg(t)
	ctx := context.Background()
	dir := t.TempDir()
	take := filepath.Join(dir, "take.wav")
	audio(t, take, 3, -12, 1.5, 1)
	before, _ := os.ReadFile(take)
	out := filepath.Join(dir, "out.wav")
	m, err := Level(ctx, ff, take, out)
	if err != nil {
		t.Fatal(err)
	}
	if after, _ := os.ReadFile(take); !bytes.Equal(before, after) {
		t.Error("Level changed the take")
	}
	frame := time.Second / 30
	want := 3*time.Second + 2*time.Duration(Margin*float64(time.Second))
	if d, err := ff.AudioDuration(ctx, out); err != nil || d < want-frame || d > want+frame {
		t.Errorf("trimmed length %v (%v), want %v within one frame", d, err, want)
	}
	if m.Recorded < 5400*time.Millisecond || m.Trimmed < want-frame || m.Channels != 1 {
		t.Errorf("measurement %+v", m)
	}
	lufs, peak := delivered(t, ff, out)
	if math.Abs(lufs-TargetLUFS) > 0.5 || peak > CeilingDBTP+0.3 {
		t.Errorf("delivered %.2f LUFS, %.2f dBTP; want %.1f within 0.5 LU and at most %.1f dBTP", lufs, peak, TargetLUFS, CeilingDBTP+0.3)
	}
	if math.Abs(m.Reached-TargetLUFS) > 0.5 || m.Quiet() {
		t.Errorf("reached %.2f", m.Reached)
	}
	// A peaky take, clicks over speech-level noise, reaches its stated level and warns, whatever the noise: the
	// encode's overshoot varies with the seed.
	for _, seed := range []int{1, 3, 7, 42} {
		t.Run(fmt.Sprintf("peaky seed %d", seed), func(t *testing.T) {
			dir := t.TempDir()
			peaky, out := filepath.Join(dir, "peaky.wav"), filepath.Join(dir, "peaky-out.wav")
			if o, err := exec.Command("ffmpeg", "-hide_banner", "-loglevel", "error", "-y",
				"-f", "lavfi", "-i", fmt.Sprintf("anoisesrc=amplitude=0.01:duration=3:sample_rate=48000:seed=%d", seed),
				"-f", "lavfi", "-i", "aevalsrc=0.95*lt(mod(n\\,24000)\\,3):s=48000:d=3",
				"-filter_complex", "amix=inputs=2:normalize=0", peaky).CombinedOutput(); err != nil {
				t.Fatalf("%v: %s", err, o)
			}
			m, err := Level(ctx, ff, peaky, out)
			if err != nil {
				t.Fatal(err)
			}
			lufs, peak := delivered(t, ff, out)
			if !m.Quiet() || m.Reached >= TargetLUFS-QuietLU || math.Abs(lufs-m.Reached) > 0.7 || peak > CeilingDBTP+0.3 {
				t.Errorf("%+v, delivered %.2f LUFS, %.2f dBTP", m, lufs, peak)
			}
		})
	}
	// Silence and 0.3 s hold no words.
	silent := filepath.Join(dir, "silent.wav")
	exec.Command("ffmpeg", "-hide_banner", "-loglevel", "error", "-y", "-f", "lavfi", "-i", "anullsrc=r=44100:cl=mono", "-t", "2", silent).Run()
	if _, err := Level(ctx, ff, silent, filepath.Join(dir, "s.wav")); err == nil || err != ErrNoWords {
		t.Errorf("silence: %v", err)
	}
	short := filepath.Join(dir, "short.wav")
	audio(t, short, 0.3, -20, 0.5, 0.5)
	if _, err := Level(ctx, ff, short, filepath.Join(dir, "sh.wav")); err != ErrNoWords {
		t.Errorf("0.3 s: %v", err)
	}
	// The key changes with the digest and with each constant.
	base := Take{Digest: "d1"}.Key(narrate.Narration{})
	if base == (Take{Digest: "d2"}).Key(narrate.Narration{}) || base != (Take{Digest: "d1", Path: "elsewhere"}).Key(narrate.Narration{}) {
		t.Error("the key must follow the digest alone")
	}
	for name, v := range map[string]string{
		"target": fmt.Sprintf("take d1 %g %g %g %d %s", TargetLUFS+1, CeilingDBTP, Margin, GateDB, Algorithm),
		"ceil":   fmt.Sprintf("take d1 %g %g %g %d %s", TargetLUFS, CeilingDBTP+1, Margin, GateDB, Algorithm),
		"margin": fmt.Sprintf("take d1 %g %g %g %d %s", TargetLUFS, CeilingDBTP, Margin+0.1, GateDB, Algorithm),
		"gate":   fmt.Sprintf("take d1 %g %g %g %d %s", TargetLUFS, CeilingDBTP, Margin, GateDB+1, Algorithm),
		"algo":   fmt.Sprintf("take d1 %g %g %g %d %s", TargetLUFS, CeilingDBTP, Margin, GateDB, "trim-gain-v4"),
	} {
		if keyOf(v) == base {
			t.Errorf("the key ignores the %s", name)
		}
	}
	if !strings.HasPrefix(Algorithm, "trim-gain") {
		t.Error(Algorithm)
	}
}

func keyOf(s string) string { return Take{}.keyOfString(s) }

// T10: formats and a stereo take with one dead channel.
func TestFormats(t *testing.T) {
	ff := needFFmpeg(t)
	ctx := context.Background()
	dir := t.TempDir()
	src := filepath.Join(dir, "src.wav")
	audio(t, src, 2.5, -12, 1, 0.8)
	for _, c := range []struct {
		name string
		args []string
	}{
		{"w16.wav", []string{"-c:a", "pcm_s16le"}},
		{"w24.wav", []string{"-c:a", "pcm_s24le"}},
		{"t.flac", []string{"-c:a", "flac"}},
		{"t.mp3", []string{"-c:a", "libmp3lame"}},
		{"t.m4a", []string{"-c:a", "aac"}},
		{"t.opus", []string{"-c:a", "libopus"}},
		{"t.ogg", []string{"-c:a", "libvorbis"}},
	} {
		in := filepath.Join(dir, c.name)
		if o, err := exec.Command("ffmpeg", append([]string{"-hide_banner", "-loglevel", "error", "-y", "-i", src}, append(c.args, in)...)...).CombinedOutput(); err != nil {
			t.Logf("%s: the encoder is absent: %s", c.name, strings.TrimSpace(string(o)))
			continue
		}
		checkLevel(t, ff, in, c.name)
	}
	mkv := filepath.Join(dir, "video.mkv")
	if o, err := exec.Command("ffmpeg", "-hide_banner", "-loglevel", "error", "-y", "-f", "lavfi", "-i", "color=c=black:s=64x64:d=4", "-i", src,
		"-c:v", "mpeg4", "-c:a", "pcm_s16le", mkv).CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, o)
	}
	checkLevel(t, ff, mkv, "mkv with a video stream")
	// A stereo take with one silent channel levels to the target.
	stereo := filepath.Join(dir, "dead.wav")
	if o, err := exec.Command("ffmpeg", "-hide_banner", "-loglevel", "error", "-y", "-i", src, "-af", "pan=stereo|c0=c0|c1=0*c0", stereo).CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, o)
	}
	checkLevel(t, ff, stereo, "stereo with a dead channel")
	// A file without audio never binds.
	noaudio := filepath.Join(dir, "none.mkv")
	exec.Command("ffmpeg", "-hide_banner", "-loglevel", "error", "-y", "-f", "lavfi", "-i", "color=c=black:s=64x64:d=1", "-c:v", "mpeg4", noaudio).Run()
	if _, err := Level(ctx, ff, noaudio, filepath.Join(dir, "n.wav")); err == nil {
		t.Error("a file without audio levelled")
	}
	p := testPiece(t)
	l := listing(nil)
	l.Takes["title"] = []File{{Scene: "title", N: 1, Name: "none.mkv"}, {Scene: "title", N: 2, Name: "w16.wav"}}
	os.Rename(noaudio, filepath.Join(dir, "none.mkv"))
	got, err := Audible(ctx, ff, dir, l)
	if err != nil || len(got.Takes["title"]) != 1 || got.Takes["title"][0].Name != "w16.wav" || len(got.Strays) != 1 {
		t.Errorf("Audible: %+v %v", got, err)
	}
	_ = p
}

func checkLevel(t *testing.T, ff *media.FFmpeg, in, what string) {
	t.Helper()
	out := filepath.Join(t.TempDir(), "out.wav")
	m, err := Level(context.Background(), ff, in, out)
	if err != nil {
		t.Errorf("%s: %v", what, err)
		return
	}
	lufs, peak := delivered(t, ff, out)
	if math.Abs(lufs-TargetLUFS) > 0.7 || peak > CeilingDBTP+0.3 || m.Trimmed < 2*time.Second {
		t.Errorf("%s: delivered %.2f LUFS, %.2f dBTP, trimmed %v", what, lufs, peak, m.Trimmed)
	}
}
