package takes

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/nbyoung/tudeo/internal/media"
	"github.com/nbyoung/tudeo/internal/narrate"
)

// The levelling of M6.
const (
	TargetLUFS  = -16.0 // integrated loudness, ITU-R BS.1770 as ffmpeg's loudnorm measures it
	CeilingDBTP = -1.5  // true peak of the delivered stereo
	Margin      = 0.15  // seconds of silence kept before and after the words
	GateDB      = -45   // the peak level below which an edge counts as silence
	Algorithm   = "trim-gain-v3"
	QuietLU     = 2.0 // a take that the ceiling holds this far under the target warns

	// overshootDB is the excess over CeilingDBTP, in the encoded stereo, that Level leaves uncorrected; maxTrims bounds
	// its corrections.
	overshootDB = 0.1
	maxTrims    = 3

	// MinWords is the length of the words, the trimmed take less its two margins, under which a take holds no words.
	MinWords = 500 * time.Millisecond
)

// ErrNoWords says that a take holds no words: silence, or under half a second once trimmed.
var ErrNoWords = errors.New("the take holds no words")

// Measurement is what levelling learns of a take. It stays in the cache beside the levelled audio (M3).
type Measurement struct {
	Recorded time.Duration // the take as recorded
	Trimmed  time.Duration // after trimming
	Loudness float64       // LUFS of the trimmed take, measured as the cut delivers it
	Peak     float64       // dBTP of the trimmed take, likewise
	Gain     float64       // dB
	Reached  float64       // Loudness + Gain
	Channels int           // as recorded
}

// Quiet reports whether the ceiling holds the take more than QuietLU under the target.
func (m Measurement) Quiet() bool { return m.Reached < TargetLUFS-QuietLU }

// Level writes the take at in to out and returns its measurement. The take stays untouched. It trims the silence at
// both edges to the margin, measures the loudness as the cut delivers it (stereo), and applies one linear gain. Where
// the AAC encode of the cut lifts the true peak over the ceiling, the gain falls by the excess (D8).
func Level(ctx context.Context, ff *media.FFmpeg, in, out string) (Measurement, error) {
	var m Measurement
	var err error
	if m.Recorded, err = ff.AudioDuration(ctx, in); err != nil {
		return m, err
	}
	if m.Channels, err = ff.AudioChannels(ctx, in); err != nil {
		return m, err
	}
	dir, err := os.MkdirTemp(filepath.Dir(out), "level-")
	if err != nil {
		return m, err
	}
	defer os.RemoveAll(dir)
	edge := fmt.Sprintf("silenceremove=start_periods=1:start_silence=%g:start_threshold=%ddB:detection=peak", Margin, GateDB)
	trimmed := filepath.Join(dir, "trimmed.wav")
	// Trimming the start of the reversed audio trims the end, so silence inside the words stays.
	if _, err := ff.Report(ctx, "-i", in, "-map", "0:a:0", "-af", edge+",areverse,"+edge+",areverse", "-ac", "1", "-ar", "48000",
		"-c:a", "pcm_f32le", "-f", "wav", trimmed); err != nil {
		return m, err
	}
	// The words alone, without the two margins, must last half a second (D8; T9's 0.3 s take holds none).
	if m.Trimmed, err = ff.AudioDuration(ctx, trimmed); err != nil || m.Trimmed-2*time.Duration(Margin*float64(time.Second)) < MinWords {
		if ctx.Err() != nil {
			return m, ctx.Err()
		}
		return m, ErrNoWords
	}
	log, err := ff.Report(ctx, "-i", trimmed, "-af",
		fmt.Sprintf("aformat=channel_layouts=stereo,loudnorm=I=%g:TP=%g:print_format=json", TargetLUFS, CeilingDBTP), "-f", "null", "-")
	if err != nil {
		return m, err
	}
	if m.Loudness, m.Peak, err = measured(log); err != nil {
		return m, err
	}
	m.Gain = math.Min(TargetLUFS-m.Loudness, CeilingDBTP-m.Peak)
	encoded := filepath.Join(dir, "encoded.m4a")
	for trims := 0; ; trims++ {
		if _, err := ff.Report(ctx, "-i", trimmed, "-af", "volume="+strconv.FormatFloat(m.Gain, 'f', 3, 64)+"dB",
			"-ac", "1", "-ar", "48000", "-c:a", "pcm_f32le", "-f", "wav", out); err != nil {
			return m, err
		}
		if trims == maxTrims {
			break
		}
		peak, err := encodedPeak(ctx, ff, out, encoded)
		if err != nil {
			return m, err
		}
		if peak <= CeilingDBTP+overshootDB {
			break
		}
		m.Gain -= peak - CeilingDBTP
	}
	m.Reached = m.Loudness + m.Gain
	return m, nil
}

// encodedPeak encodes the levelled take as a segment's audio and returns the true peak of the result. It writes the
// encode to scratch.
func encodedPeak(ctx context.Context, ff *media.FFmpeg, levelled, scratch string) (float64, error) {
	if _, err := ff.Report(ctx, "-i", levelled, "-c:a", "aac", "-ar", "48000", "-ac", "2", scratch); err != nil {
		return 0, err
	}
	// ebur128 costs a fifth of what loudnorm costs, and only the peak matters here.
	log, err := ff.Report(ctx, "-i", scratch, "-af", "ebur128=peak=true", "-f", "null", "-")
	if err != nil {
		return 0, err
	}
	found := truePeak.FindAllStringSubmatch(log, -1)
	if len(found) == 0 {
		return 0, fmt.Errorf("ebur128 reported no true peak")
	}
	return strconv.ParseFloat(found[len(found)-1][1], 64)
}

// truePeak matches the true peak in ebur128's summary.
var truePeak = regexp.MustCompile(`Peak:\s+(-?[0-9.]+|-inf) dBFS`)

// measured reads the integrated loudness and true peak from loudnorm's JSON report.
func measured(log string) (lufs, peak float64, err error) {
	a, b := strings.LastIndex(log, "{"), strings.LastIndex(log, "}")
	if a < 0 || b < a {
		return 0, 0, fmt.Errorf("loudnorm reported no measurement")
	}
	var m struct {
		I  string `json:"input_i"`
		TP string `json:"input_tp"`
	}
	if err := json.Unmarshal([]byte(log[a:b+1]), &m); err != nil {
		return 0, 0, err
	}
	if lufs, err = strconv.ParseFloat(m.I, 64); err != nil || math.IsInf(lufs, 0) || math.IsNaN(lufs) {
		return 0, 0, ErrNoWords
	}
	if peak, err = strconv.ParseFloat(m.TP, 64); err != nil || math.IsNaN(peak) {
		return 0, 0, ErrNoWords
	}
	return lufs, peak, nil
}

// Take is a narrate.Source for one recorded take (fcb6 A5).
type Take struct {
	Path   string
	Digest string // the first 16 hexadecimal digits of the SHA-256 of the file's content
	Cache  string // the narration cache, where Audio writes the measurement as <key>.json
	FFmpeg *media.FFmpeg
}

// Key hashes "take", Digest, TargetLUFS, CeilingDBTP, Margin, GateDB and Algorithm.
func (t Take) Key(narrate.Narration) string {
	return t.keyOfString(fmt.Sprintf("take %s %g %g %g %d %s", t.Digest, TargetLUFS, CeilingDBTP, Margin, GateDB, Algorithm))
}

func (Take) keyOfString(s string) string { return fmt.Sprintf("%x", sha256.Sum256([]byte(s)))[:16] }

// Synthetic returns false.
func (Take) Synthetic() bool { return false }

// Audio levels the take into out and writes its measurement beside the cache entry.
func (t Take) Audio(ctx context.Context, n narrate.Narration, out string) error {
	m, err := Level(ctx, t.FFmpeg, t.Path, out)
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return fmt.Errorf("scene %s: the take %s cannot be levelled (%w); run `tudeo voice` to check it", n.Scene, filepath.Base(t.Path), err)
	}
	return saveMeasurement(t.Cache, t.Key(n), m)
}

type measurementFile struct {
	Recorded float64 `json:"recorded_s"`
	Trimmed  float64 `json:"trimmed_s"`
	Loudness float64 `json:"loudness_lufs"`
	Peak     float64 `json:"peak_dbtp"`
	Gain     float64 `json:"gain_db"`
	Reached  float64 `json:"reached_lufs"`
	Channels int     `json:"channels"`
}

func saveMeasurement(cache, key string, m Measurement) error {
	data, err := json.Marshal(measurementFile{m.Recorded.Seconds(), m.Trimmed.Seconds(), m.Loudness, m.Peak, m.Gain, m.Reached, m.Channels})
	if err != nil {
		return err
	}
	return writeAtomic(filepath.Join(cache, key+".json"), data)
}

// LoadMeasurement reads the measurement beside the levelled take of a key, if the cache holds it.
func LoadMeasurement(cache, key string) (Measurement, bool) {
	data, err := os.ReadFile(filepath.Join(cache, key+".json"))
	if err != nil {
		return Measurement{}, false
	}
	var f measurementFile
	if json.Unmarshal(data, &f) != nil {
		return Measurement{}, false
	}
	sec := func(s float64) time.Duration { return time.Duration(s * float64(time.Second)) }
	return Measurement{sec(f.Recorded), sec(f.Trimmed), f.Loudness, f.Peak, f.Gain, f.Reached, f.Channels}, true
}

// Digest returns the first 16 hexadecimal digits of the SHA-256 of a file's content.
func Digest(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return fmt.Sprintf("%x", h.Sum(nil))[:16], nil
}
