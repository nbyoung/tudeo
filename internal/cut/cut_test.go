package cut

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/nbyoung/tudeo/internal/config"
	"github.com/nbyoung/tudeo/internal/piece"
)

func testPiece(t *testing.T, narration string) *piece.Piece {
	t.Helper()
	p, _, err := piece.Parse([]byte("piece: k\nscenes:\n  - id: a\n    form: text\n    visual: { heading: H }\n    narration: " + narration + "\n"))
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestCacheKey(t *testing.T) {
	cfg := config.Defaults()
	key := func(narr string) string {
		p := testPiece(t, narr)
		return Key(p.Scenes[0], 1, 1, "v", time.Second, cfg)
	}
	if key("one") != key("one") {
		t.Error("key is unstable")
	}
	if key("one") == key("two") {
		t.Error("key ignores the narration")
	}
	p := testPiece(t, "one")
	base := Key(p.Scenes[0], 1, 1, "v", time.Second, cfg)
	if base == Key(p.Scenes[0], 1, 1, "w", time.Second, cfg) {
		t.Error("key ignores the voice")
	}
	if base == Key(p.Scenes[0], 1, 1, "v", 2*time.Second, cfg) {
		t.Error("key ignores the pad")
	}
	other := cfg
	other.Synth += " --x"
	if base == Key(p.Scenes[0], 1, 1, "v", time.Second, other) {
		t.Error("key ignores the synthesiser template")
	}
}

type probe struct {
	Streams []struct {
		CodecType  string `json:"codec_type"`
		CodecName  string `json:"codec_name"`
		Width      int    `json:"width"`
		Height     int    `json:"height"`
		RFrameRate string `json:"r_frame_rate"`
		PixFmt     string `json:"pix_fmt"`
		SampleRate string `json:"sample_rate"`
		Channels   int    `json:"channels"`
	} `json:"streams"`
	Format struct {
		Duration string `json:"duration"`
	} `json:"format"`
}

func TestEndToEnd(t *testing.T) {
	for _, tool := range []string{"ffmpeg", "ffprobe", "sh"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skipf("%s is absent", tool)
		}
	}
	synth, err := filepath.Abs("../../testdata/fake-synth.sh")
	if err != nil {
		t.Fatal(err)
	}
	cfg := config.Config{Synth: "sh " + shQuote(synth) + " {out}", VoicesDir: "unused", DefaultVoice: "fake"}
	src := `piece: e2e
pad: 0.5s
scenes:
  - id: one
    form: text
    visual: { heading: One, points: [alpha, beta] }
    narration: A short line with a [[cue]] marker in it, long enough to last a while.
  - id: two
    form: terminal-static
    visual: { lines: ["$ echo hi", "hi"] }
    narration: Another line of narration for the second scene of the test piece.
    pad: 1s
  - id: three
    form: vector
    visual: { describe: A diagram of three boxes }
    narration: Third.
`
	p, _, err := piece.Parse([]byte(src))
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	run := func(fresh bool) string {
		var errb bytes.Buffer
		if _, err := Run(p, Options{OutDir: dir, Fresh: fresh, Config: cfg, Stderr: &errb}); err != nil {
			t.Fatalf("cut: %v\n%s", err, errb.String())
		}
		return errb.String()
	}
	count := func(out, word string) int { return strings.Count(out, " "+word+"\n") }

	out := run(false)
	if count(out, "rendered") != 3 || count(out, "cached") != 0 {
		t.Errorf("first cut should render all scenes:\n%s", out)
	}
	mp4 := filepath.Join(dir, "e2e.mp4")
	raw, err := exec.Command("ffprobe", "-v", "error", "-show_streams", "-show_format", "-of", "json", mp4).Output()
	if err != nil {
		t.Fatalf("no MP4: %v", err)
	}
	var pr probe
	if err := json.Unmarshal(raw, &pr); err != nil {
		t.Fatal(err)
	}
	var v, a bool
	for _, s := range pr.Streams {
		switch s.CodecType {
		case "video":
			v = true
			if s.CodecName != "h264" || s.Width != 1920 || s.Height != 1080 || s.RFrameRate != "30/1" || s.PixFmt != "yuv420p" {
				t.Errorf("video stream: %+v", s)
			}
		case "audio":
			a = true
			if s.CodecName != "aac" || s.SampleRate != "48000" || s.Channels != 2 {
				t.Errorf("audio stream: %+v", s)
			}
		}
	}
	if !v || !a {
		t.Errorf("streams: video %v audio %v", v, a)
	}
	// Each hold is the fake narration (chars/15 s) plus the scene's pad.
	hold := func(narr string, pad float64) float64 {
		return math.Max(0.2, float64(len(piece.Speech(narr)))/15) + pad
	}
	want := hold(p.Scenes[0].Narration, 0.5) + hold(p.Scenes[1].Narration, 1) + hold(p.Scenes[2].Narration, 0.5)
	got, _ := strconv.ParseFloat(pr.Format.Duration, 64)
	if math.Abs(got-want) > 0.6 {
		t.Errorf("duration %.2f s, want about %.2f s", got, want)
	}

	out = run(false)
	if count(out, "cached") != 3 || count(out, "rendered") != 0 {
		t.Errorf("second cut should serve every scene from the cache:\n%s", out)
	}
	out = run(true)
	if count(out, "rendered") != 3 || count(out, "cached") != 0 {
		t.Errorf("--fresh should re-render every scene:\n%s", out)
	}

	p.Scenes[1].Raw["narration"] = "Changed."
	p.Scenes[1].Narration = "Changed."
	out = run(false)
	if count(out, "rendered") != 1 || count(out, "cached") != 2 {
		t.Errorf("an edit should re-render one scene:\n%s", out)
	}
	if _, err := os.Stat(filepath.Join(dir, ".cache")); err != nil {
		t.Error("no cache directory")
	}
}
