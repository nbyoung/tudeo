package brief

import (
	"bytes"
	"context"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nbyoung/tudeo/internal/config"
	"github.com/nbyoung/tudeo/internal/media"
	"github.com/nbyoung/tudeo/internal/piece"
)

// T14: fake-synth.sh writes a second of silence per 15 characters, so Pace gives the passage's words over that
// length; a second run reads the cache and runs no synthesiser; a new voice measures afresh; a missing synthesiser
// gives 140 and the warning.
func TestPace(t *testing.T) {
	if _, err := media.Probe(context.Background()); err != nil {
		t.Skip("no ffmpeg or ffprobe")
	}
	ctx := context.Background()
	passage := piece.Speech(paceText)
	words := float64(len(strings.Fields(passage)))
	want := int(math.Round(words / (float64(len(passage)) / 15 / 60)))
	if words < 100 || words > 140 {
		t.Errorf("the passage holds %v words, not about 120", words)
	}
	calls := filepath.Join(t.TempDir(), "calls")
	cfg := config.Config{Synth: "echo run >> '" + calls + "'; " + fakeSynth + " {out}", VoicesDir: t.TempDir()}
	cache := filepath.Join(t.TempDir(), "pace")
	wpm, measured, err := Pace(ctx, cfg, "v1", cache)
	if err != nil || !measured || wpm < want-1 || wpm > want+1 {
		t.Fatalf("got %d %v %v, want about %d", wpm, measured, err, want)
	}
	again, measured, err := Pace(ctx, cfg, "v1", cache)
	if err != nil || !measured || again != wpm {
		t.Errorf("cache: %d %v %v", again, measured, err)
	}
	if n := strings.Count(read(t, calls), "run"); n != 1 {
		t.Errorf("the synthesiser ran %d times for 2 paces", n)
	}
	if _, _, err := Pace(ctx, cfg, "v2", cache); err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(read(t, calls), "run"); n != 2 {
		t.Errorf("a new voice ran the synthesiser %d times in all", n)
	}
	other := cfg
	other.Synth = "echo run >> '" + calls + "'; " + fakeSynth + " {out} # another template"
	if _, _, err := Pace(ctx, other, "v1", cache); err != nil || strings.Count(read(t, calls), "run") != 3 {
		t.Errorf("a new template does not measure afresh: %v", err)
	}
	if files, _ := filepath.Glob(filepath.Join(cache, "*.txt")); len(files) != 3 {
		t.Errorf("cache files %v", files)
	}
	// A missing synthesiser, a failing one and a missing voice give 140.
	for name, c := range map[string]config.Config{"missing": {Synth: "/nonexistent/synth {out}"}, "failing": {Synth: "exit 3"}} {
		wpm, measured, err := Pace(ctx, c, "v1", t.TempDir())
		if wpm != 140 || measured || err == nil {
			t.Errorf("%s: %d %v %v", name, wpm, measured, err)
		}
	}
	if wpm, measured, err := Pace(ctx, cfg, "", t.TempDir()); wpm != 140 || measured || err == nil {
		t.Errorf("no voice: %d %v %v", wpm, measured, err)
	}
	// A missing ffprobe.
	t.Run("no ffprobe", func(t *testing.T) {
		t.Setenv("PATH", t.TempDir())
		if wpm, measured, err := Pace(ctx, cfg, "v9", t.TempDir()); wpm != 140 || measured || err == nil {
			t.Errorf("no ffprobe: %d %v %v", wpm, measured, err)
		}
	})
	// In a brief, the warning names the voice and the assumed pace.
	root, _, _ := fixture(t)
	t.Chdir(root)
	o := opts(t, &bytes.Buffer{})
	var log bytes.Buffer
	o.Log = &log
	o.Config.Synth = "/nonexistent/synth {out}"
	res, err := Run(context.Background(), ".", "pieces/p2.yaml", o)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(log.String(), "the pace of test-voice is not measured (") || !strings.Contains(log.String(), "the budget assumes 140 words a minute") ||
		res.Budget.WPM != 140 || !strings.Contains(string(res.Brief), "an assumed pace") {
		t.Errorf("warning: %s", log.String())
	}
}

func read(t *testing.T, p string) string {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}
