package brief

import (
	"context"
	_ "embed"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/nbyoung/tudeo/internal/config"
	"github.com/nbyoung/tudeo/internal/media"
	"github.com/nbyoung/tudeo/internal/narrate"
	"github.com/nbyoung/tudeo/internal/piece"
)

//go:embed prompt/pace.txt
var paceText string

// AssumedWPM is the pace the budget assumes where a voice's pace stays unmeasured (D9).
const AssumedWPM = 140

// PerScene is the spoken words a scene holds, as guidance (M5).
const PerScene = 50

// Pace returns the voice's words a minute and whether it was measured, from the cache or one synthesis of the
// embedded passage. cache is the directory that holds the measured paces. Where the voice cannot be measured, Pace
// returns the assumed pace, false and the reason.
func Pace(ctx context.Context, cfg config.Config, voice, cache string) (wpm int, measured bool, err error) {
	passage := piece.Speech(paceText)
	words := len(strings.Fields(passage))
	if voice == "" {
		return AssumedWPM, false, errors.New("no voice resolves")
	}
	n := narrate.Narration{Piece: "pace", Scene: "pace", Text: passage, Voice: voice}
	key := "pace-1-" + narrate.Synth{Template: cfg.Synth, VoicesDir: cfg.VoicesDir}.Key(n)
	file := filepath.Join(cache, key+".txt")
	if b, err := os.ReadFile(file); err == nil {
		if v, err := strconv.Atoi(strings.TrimSpace(string(b))); err == nil && v > 0 {
			return v, true, nil
		}
	}
	ff, err := media.Probe(ctx)
	if err != nil {
		return AssumedWPM, false, err
	}
	dir, err := os.MkdirTemp("", "tudeo-pace-")
	if err != nil {
		return AssumedWPM, false, err
	}
	defer os.RemoveAll(dir)
	wav := filepath.Join(dir, "pace.wav")
	synth := narrate.Synth{Template: cfg.Synth, VoicesDir: cfg.VoicesDir, FFmpeg: ff}
	if err := synth.Audio(ctx, n, wav); err != nil {
		if ctx.Err() != nil {
			return AssumedWPM, false, ctx.Err()
		}
		return AssumedWPM, false, err
	}
	d, err := ff.AudioDuration(ctx, wav)
	if err != nil {
		if ctx.Err() != nil {
			return AssumedWPM, false, ctx.Err()
		}
		return AssumedWPM, false, err
	}
	wpm = int(math.Round(float64(words) / d.Minutes()))
	if wpm <= 0 {
		return AssumedWPM, false, errors.New("the measured pace is not positive")
	}
	if err := os.MkdirAll(cache, 0o755); err == nil {
		tmp := file + ".tmp-" + suffix()
		if os.WriteFile(tmp, []byte(strconv.Itoa(wpm)+"\n"), 0o644) == nil {
			os.Rename(tmp, file)
		}
	}
	return wpm, true, nil
}

// Budget is the guidance the brief states (M5).
type Budget struct {
	MinScenes, MaxScenes int
	Words                int // spoken words for the whole piece, rounded to ten
	PerScene             int // 50
	WPM                  int
	Estimate             time.Duration
	Assumed              bool // the stub states no usable estimate, and 3 minutes stands
}

// BudgetFor derives the budget from the estimate, the piece's pad and the pace. An estimate that is zero or negative
// takes 3 minutes and sets Assumed.
func BudgetFor(estimate, pad time.Duration, wpm int) Budget {
	b := Budget{PerScene: PerScene, WPM: wpm, Estimate: estimate}
	if estimate <= 0 {
		b.Estimate, b.Assumed = 3*time.Minute, true
	}
	m := b.Estimate.Minutes()
	b.MinScenes = max(1, int(math.Round(3*m)))
	b.MaxScenes = max(b.MinScenes, int(math.Round(4*m)))
	n := float64(b.MinScenes+b.MaxScenes) / 2
	spoken := b.Estimate.Seconds() - n*pad.Seconds()
	b.Words = max(0, int(math.Round(spoken*float64(wpm)/60/10))*10)
	return b
}

// reason writes a failure in a warning's words.
func paceWarning(voice string, err error) string {
	return fmt.Sprintf("the pace of %s is not measured (%s); the budget assumes %d words a minute", voice, err, AssumedWPM)
}
