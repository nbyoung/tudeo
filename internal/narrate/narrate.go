// Package narrate yields a scene's narration audio.
package narrate

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"time"

	"github.com/nbyoung/tudeo/internal/media"
)

// Narration identifies one scene's narration.
type Narration struct {
	Piece, Scene string
	Text         string // Speech(narration): cue markers removed, whitespace collapsed
	Voice        string
}

// A Source yields narration audio. Synth is the only source here; a recorded take is another (043c).
type Source interface {
	// Key returns what changes the audio.
	Key(n Narration) string
	// Audio writes a WAV to out.
	Audio(ctx context.Context, n Narration, out string) error
	// Synthetic reports a synthetic voice, which a caption in `auto` mode accompanies (D14). Synth returns true.
	Synthetic() bool
}

// Synth runs the command template under `sh -c`. It replaces {voice}, {voices_dir} and {out} with single-quoted
// values and passes every other character, `${HOME}` included, to the shell unchanged. The text goes on stdin.
// FFmpeg checks the result: a WAV must show an audio stream of positive duration.
type Synth struct {
	Template, VoicesDir string
	FFmpeg              *media.FFmpeg
}

// Key hashes the text, the voice, the template and the voices directory. A voice model's content is not hashed.
func (s Synth) Key(n Narration) string {
	b, _ := json.Marshal([]string{n.Text, n.Voice, s.Template, s.VoicesDir})
	return fmt.Sprintf("%x", sha256.Sum256(b))[:16]
}

// Synthetic returns true.
func (Synth) Synthetic() bool { return true }

func shQuote(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }

// Command returns the shell command line for a narration, with its values quoted.
func (s Synth) Command(n Narration, out string) string {
	return strings.NewReplacer(
		"{voice}", shQuote(n.Voice),
		"{voices_dir}", shQuote(s.VoicesDir),
		"{out}", shQuote(out),
	).Replace(s.Template)
}

// Audio writes the narration's WAV to out.
func (s Synth) Audio(ctx context.Context, n Narration, out string) error {
	fail := func(format string, args ...any) error {
		return fmt.Errorf("scene %s: the synthesiser for voice %s (%s) %s", n.Scene, n.Voice, s.Template, fmt.Sprintf(format, args...))
	}
	os.Remove(out)
	cmd := exec.CommandContext(ctx, "sh", "-c", s.Command(n, out))
	cmd.Stdin = strings.NewReader(n.Text)
	var errb bytes.Buffer
	cmd.Stderr = &errb
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
	cmd.WaitDelay = 2 * time.Second
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return fail("failed: %v: %s", err, media.Tail(errb.String()))
	}
	if st, err := os.Stat(out); err != nil || st.Size() == 0 {
		return fail("wrote no file at the given path: %s", media.Tail(errb.String()))
	}
	if _, err := s.FFmpeg.AudioDuration(ctx, out); err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return fail("wrote no audio: %v", err)
	}
	return nil
}
