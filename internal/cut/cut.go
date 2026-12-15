// Package cut renders a piece's scenes and assembles them into a scratch cut.
package cut

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/nbyoung/tudeo/internal/config"
	"github.com/nbyoung/tudeo/internal/piece"
)

// CacheVersion changes when the segment's rendering changes, so old cache entries miss.
const CacheVersion = 1

// Output format (M5).
const (
	width  = 1920
	height = 1080
	fps    = 30
	// Format is part of the cache key.
	Format = "1920x1080@30 h264/yuv420p aac/48000/2 mp4"
	strip  = 260 // caption strip height in pixels
)

// Options control one cut.
type Options struct {
	OutDir string
	Fresh  bool
	Config config.Config
	Stderr io.Writer
}

// Key returns the cache key of a scene's segment: everything that changes its output (M4).
func Key(s piece.Scene, n, total int, voice string, pad time.Duration, cfg config.Config) string {
	b, _ := json.Marshal(map[string]any{
		"version":   CacheVersion,
		"scene":     s.Raw, // json sorts map keys, so the key is stable
		"position":  []int{n, total},
		"voice":     voice,
		"pad":       pad.String(),
		"format":    Format,
		"synth":     cfg.Synth,
		"voicesDir": cfg.VoicesDir,
	})
	return fmt.Sprintf("%x", sha256.Sum256(b))[:16]
}

// Run cuts a piece and returns the path of the MP4.
func Run(p *piece.Piece, o Options) (string, error) {
	cacheDir := filepath.Join(o.OutDir, ".cache")
	if err := os.MkdirAll(cacheDir, 0o755); err != nil {
		return "", err
	}
	start := time.Now()
	var segs []string
	for i, s := range p.Scenes {
		n, total := i+1, len(p.Scenes)
		voice := p.ResolveVoice(s, o.Config.DefaultVoice)
		pad, err := p.ResolvePad(s)
		if err != nil {
			return "", err
		}
		seg := filepath.Join(cacheDir, Key(s, n, total, voice, pad, o.Config)+".mp4")
		state := "cached"
		if _, err := os.Stat(seg); err != nil || o.Fresh {
			state = "rendered"
			if err := renderScene(s, n, total, voice, pad, seg, o.Config); err != nil {
				return "", fmt.Errorf("scene %s: %w", s.ID, err)
			}
		}
		d, _ := duration(seg)
		fmt.Fprintf(o.Stderr, "%2d/%d %-14s %6.1fs %s\n", n, total, s.ID, d, state)
		segs = append(segs, seg)
	}
	var list strings.Builder
	for _, s := range segs {
		abs, _ := filepath.Abs(s)
		fmt.Fprintf(&list, "file '%s'\n", strings.ReplaceAll(abs, "'", `'\''`))
	}
	listPath := filepath.Join(cacheDir, "concat-"+p.Name+".txt")
	if err := os.WriteFile(listPath, []byte(list.String()), 0o644); err != nil {
		return "", err
	}
	out := filepath.Join(o.OutDir, p.Name+".mp4")
	tmp := out + ".part.mp4"
	if err := ffmpeg("-y", "-f", "concat", "-safe", "0", "-i", listPath, "-c", "copy", tmp); err != nil {
		return "", err
	}
	if err := os.Rename(tmp, out); err != nil {
		return "", err
	}
	d, _ := duration(out)
	fmt.Fprintf(o.Stderr, "%s: %.1fs in %.1fs\n", out, d, time.Since(start).Seconds())
	return out, nil
}

func renderScene(s piece.Scene, n, total int, voice string, pad time.Duration, seg string, cfg config.Config) error {
	tmp, err := os.MkdirTemp("", "tudeo-scene-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)

	wav := filepath.Join(tmp, "n.wav")
	if err := synthesise(cfg, voice, piece.Speech(s.Narration), wav); err != nil {
		return err
	}
	nd, err := duration(wav)
	if err != nil {
		return err
	}
	hold := nd + pad.Seconds() // M2

	body, font, size := card(s)
	bodyF, headF, capF := filepath.Join(tmp, "body.txt"), filepath.Join(tmp, "head.txt"), filepath.Join(tmp, "cap.txt")
	head := fmt.Sprintf("%d/%d  ·  %s  ·  %s  ·  proxy", n, total, s.ID, s.Form)
	caption := strings.Join(wrap(piece.Caption(s.Narration), 88), "\n")
	for f, t := range map[string]string{bodyF: body, headF: head, capF: caption} {
		if err := os.WriteFile(f, []byte(t), 0o644); err != nil {
			return err
		}
	}
	text := func(file, font string, colour string, size int, x, y string) string {
		return fmt.Sprintf("drawtext=fontfile=%s:textfile=%s:expansion=none:fontcolor=%s:fontsize=%d:line_spacing=12:x=%s:y=%s",
			font, file, colour, size, x, y)
	}
	vf := strings.Join([]string{
		fmt.Sprintf("drawbox=x=0:y=%d:w=iw:h=%d:color=0x11151d:t=fill", height-strip, strip),
		text(headF, fontSans, "0x8a93a6", 30, "60", "50"),
		text(bodyF, font, "0xf2f2f2", size, "(w-text_w)/2", fmt.Sprintf("(%d-text_h)/2", height-strip)),
		text(capF, fontSans, "0xc9d1e0", 34, "60", fmt.Sprintf("%d", height-strip+30)),
	}, ",")
	part := seg + ".part.mp4"
	err = ffmpeg("-y", "-f", "lavfi", "-i", fmt.Sprintf("color=c=0x1e2430:s=%dx%d:r=%d", width, height, fps),
		"-i", wav, "-af", fmt.Sprintf("apad=pad_dur=%.3f", pad.Seconds()), "-vf", vf,
		"-t", fmt.Sprintf("%.3f", hold),
		"-c:v", "libx264", "-preset", "veryfast", "-pix_fmt", "yuv420p",
		"-c:a", "aac", "-ar", "48000", "-ac", "2", part)
	if err != nil {
		return err
	}
	return os.Rename(part, seg)
}

// synthesise runs the configured command template: text on stdin, WAV at {out}.
func synthesise(cfg config.Config, voice, text, out string) error {
	cmdline := strings.NewReplacer(
		"{voice}", shQuote(voice),
		"{voices_dir}", shQuote(cfg.VoicesDir),
		"{out}", shQuote(out),
	).Replace(cfg.Synth)
	cmd := exec.Command("sh", "-c", cmdline)
	cmd.Stdin = strings.NewReader(text)
	var errb bytes.Buffer
	cmd.Stderr = &errb
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("synthesiser failed (%s): %v: %s", cfg.Synth, err, tail(errb.String()))
	}
	if _, err := os.Stat(out); err != nil {
		return fmt.Errorf("synthesiser wrote no WAV at the given path")
	}
	return nil
}

func shQuote(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }

func tail(s string) string {
	s = strings.TrimSpace(s)
	if len(s) > 400 {
		s = s[len(s)-400:]
	}
	return s
}

func ffmpeg(args ...string) error {
	var errb bytes.Buffer
	cmd := exec.Command("ffmpeg", append([]string{"-hide_banner", "-loglevel", "error"}, args...)...)
	cmd.Stderr = &errb
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("ffmpeg: %v: %s", err, tail(errb.String()))
	}
	return nil
}

func duration(path string) (float64, error) {
	out, err := exec.Command("ffprobe", "-v", "error", "-show_entries", "format=duration", "-of", "csv=p=0", path).Output()
	if err != nil {
		return 0, err
	}
	return strconv.ParseFloat(strings.TrimSpace(string(out)), 64)
}
