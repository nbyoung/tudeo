package takes

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/nbyoung/tudeo/internal/media"
)

// The levelling of M6.
const (
	TargetLUFS  = -16.0
	CeilingDBTP = -1.5
	Margin      = 0.15 // seconds of silence kept around the words
	Algorithm   = "trim-gain-v1"
	silenceDB   = -45
)

func ffmpegOut(ctx context.Context, args ...string) (string, error) {
	var errb bytes.Buffer
	cmd := exec.CommandContext(ctx, "ffmpeg", append([]string{"-hide_banner", "-nostats", "-y"}, args...)...)
	cmd.Stderr = &errb
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		return "", fmt.Errorf("ffmpeg: %v: %s", err, media.Tail(errb.String()))
	}
	return errb.String(), nil
}

// Level writes the take at in to out as 48 kHz PCM WAV: trimmed to the words and a margin of silence, then given one
// linear gain that brings its integrated loudness to the target, or as near as the true-peak ceiling allows.
func Level(ctx context.Context, in, out string) error {
	dir, err := os.MkdirTemp(filepath.Dir(out), "level-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	edge := fmt.Sprintf("silenceremove=start_periods=1:start_silence=%g:start_threshold=%ddB:detection=peak", Margin, silenceDB)
	trimmed := filepath.Join(dir, "trimmed.wav")
	// Trimming the start of the reversed audio trims the end, so silence inside the words stays.
	if _, err := ffmpegOut(ctx, "-i", in, "-vn", "-af", edge+",areverse,"+edge+",areverse", "-ar", "48000", "-c:a", "pcm_f32le", trimmed); err != nil {
		return err
	}
	log, err := ffmpegOut(ctx, "-i", trimmed, "-af", fmt.Sprintf("loudnorm=I=%g:TP=%g:print_format=json", TargetLUFS, CeilingDBTP), "-f", "null", "-")
	if err != nil {
		return err
	}
	i, tp, err := measured(log)
	if err != nil {
		return err
	}
	gain := math.Min(TargetLUFS-i, CeilingDBTP-tp)
	_, err = ffmpegOut(ctx, "-i", trimmed, "-af", "volume="+strconv.FormatFloat(gain, 'f', 2, 64)+"dB", "-ar", "48000", "-c:a", "pcm_s16le", "-f", "wav", out)
	return err
}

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
		return 0, 0, fmt.Errorf("the take holds no measurable audio")
	}
	if peak, err = strconv.ParseFloat(m.TP, 64); err != nil {
		return 0, 0, err
	}
	return lufs, peak, nil
}
