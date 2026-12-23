// Package media runs ffmpeg and ffprobe.
package media

import (
	"bytes"
	"context"
	"fmt"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// FFmpeg is a discovered pair of ffmpeg and ffprobe executables.
type FFmpeg struct {
	ffmpeg, ffprobe string
	// Version is the first line of `ffmpeg -version`, for the segment key.
	Version string
}

// Probe finds ffmpeg and ffprobe on PATH and reads ffmpeg's version.
func Probe(ctx context.Context) (*FFmpeg, error) {
	f := &FFmpeg{}
	var err error
	if f.ffmpeg, err = exec.LookPath("ffmpeg"); err != nil {
		return nil, fmt.Errorf("ffmpeg is not on PATH")
	}
	if f.ffprobe, err = exec.LookPath("ffprobe"); err != nil {
		return nil, fmt.Errorf("ffprobe is not on PATH")
	}
	trace(f.ffmpeg, []string{"-version"})
	out, err := exec.CommandContext(ctx, f.ffmpeg, "-version").Output()
	if err != nil {
		return nil, fmt.Errorf("ffmpeg -version: %w", err)
	}
	f.Version, _, _ = strings.Cut(string(out), "\n")
	return f, nil
}

// Tail returns the last 400 bytes of s, trimmed.
func Tail(s string) string {
	s = strings.TrimSpace(s)
	if len(s) > 400 {
		s = s[len(s)-400:]
	}
	return s
}

func run(ctx context.Context, bin string, args ...string) ([]byte, error) {
	var out, errb bytes.Buffer
	trace(bin, args)
	cmd := exec.CommandContext(ctx, bin, args...)
	cmd.Stdout, cmd.Stderr = &out, &errb
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, fmt.Errorf("%s: %v: %s", filepath.Base(bin), err, Tail(errb.String()))
	}
	return out.Bytes(), nil
}

// Run runs ffmpeg with the arguments, after `-hide_banner -loglevel error`. A failure returns the tail of its
// standard error.
func (f *FFmpeg) Run(ctx context.Context, args ...string) error {
	_, err := run(ctx, f.ffmpeg, append([]string{"-hide_banner", "-loglevel", "error"}, args...)...)
	return err
}

// Report runs ffmpeg with the arguments, after `-hide_banner -nostats`, and returns its standard error, where a
// filter such as loudnorm prints its measurement. A failure returns the tail of the standard error (043c D8).
func (f *FFmpeg) Report(ctx context.Context, args ...string) (string, error) {
	var errb bytes.Buffer
	args = append([]string{"-hide_banner", "-nostats", "-y"}, args...)
	trace(f.ffmpeg, args)
	cmd := exec.CommandContext(ctx, f.ffmpeg, args...)
	cmd.Stderr = &errb
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		return "", fmt.Errorf("ffmpeg: %v: %s", err, Tail(errb.String()))
	}
	return errb.String(), nil
}

// Duration returns a file's duration, from ffprobe's format section.
func (f *FFmpeg) Duration(ctx context.Context, path string) (time.Duration, error) {
	out, err := run(ctx, f.ffprobe, "-v", "error", "-show_entries", "format=duration", "-of", "csv=p=0", path)
	if err != nil {
		return 0, err
	}
	s, err := strconv.ParseFloat(strings.TrimSpace(string(out)), 64)
	if err != nil {
		return 0, fmt.Errorf("ffprobe reports no duration for %s", path)
	}
	return time.Duration(s * float64(time.Second)), nil
}

// Streams returns the codec type of each stream in the file, such as "video" and "audio".
func (f *FFmpeg) Streams(ctx context.Context, path string) ([]string, error) {
	out, err := run(ctx, f.ffprobe, "-v", "error", "-show_entries", "stream=codec_type", "-of", "csv=p=0", path)
	if err != nil {
		return nil, err
	}
	return strings.Fields(string(out)), nil
}

// AudioChannels returns the channel count of a file's first audio stream.
func (f *FFmpeg) AudioChannels(ctx context.Context, path string) (int, error) {
	out, err := run(ctx, f.ffprobe, "-v", "error", "-select_streams", "a:0", "-show_entries", "stream=channels", "-of", "csv=p=0", path)
	if err != nil {
		return 0, err
	}
	n, err := strconv.Atoi(strings.TrimSpace(string(out)))
	if err != nil {
		return 0, fmt.Errorf("ffprobe reports no channels for %s", path)
	}
	return n, nil
}

// AudioDuration returns the duration of a file that holds an audio stream of positive length, else an error.
func (f *FFmpeg) AudioDuration(ctx context.Context, path string) (time.Duration, error) {
	streams, err := f.Streams(ctx, path)
	if err != nil {
		return 0, err
	}
	hasAudio := false
	for _, s := range streams {
		hasAudio = hasAudio || s == "audio"
	}
	if !hasAudio {
		return 0, fmt.Errorf("%s holds no audio stream", path)
	}
	d, err := f.Duration(ctx, path)
	if err != nil {
		return 0, err
	}
	if d <= 0 {
		return 0, fmt.Errorf("%s holds no audio", path)
	}
	return d, nil
}

// Concat joins the files named by a concat-demuxer list into out, copying streams.
func (f *FFmpeg) Concat(ctx context.Context, list, out string) error {
	return f.Run(ctx, "-y", "-f", "concat", "-safe", "0", "-i", list, "-c", "copy", "-f", "mp4", out)
}

// ConcatList renders a concat-demuxer list of absolute paths.
func ConcatList(paths []string) string {
	var b strings.Builder
	for _, p := range paths {
		fmt.Fprintf(&b, "file '%s'\n", strings.ReplaceAll(p, "'", `'\''`))
	}
	return b.String()
}

// Text describes one drawtext filter. Every string reaches ffmpeg escaped, and the text comes from a file with
// expansion off, so no content needs escaping by the caller.
type Text struct {
	Font    string // the font file
	File    string // the text file
	Colour  string // such as 0xf2f2f2
	Size    int
	Spacing int    // line spacing in pixels
	X, Y    string // expressions
	Enable  string // an expression, or ""
}

// FilterEscape escapes a value for a filter option inside a filtergraph description.
func FilterEscape(s string) string {
	var b strings.Builder
	for _, r := range s { // the option level, then the graph level
		if strings.ContainsRune(`\':`, r) {
			b.WriteByte('\\')
		}
		b.WriteRune(r)
	}
	s, b = b.String(), strings.Builder{}
	for _, r := range s {
		if strings.ContainsRune(`\'[],;`, r) {
			b.WriteByte('\\')
		}
		b.WriteRune(r)
	}
	return b.String()
}

// DrawText returns the filter text of t.
func DrawText(t Text) string {
	e := FilterEscape
	s := fmt.Sprintf("drawtext=fontfile=%s:textfile=%s:expansion=none:fontcolor=%s:fontsize=%d:line_spacing=%d:x=%s:y=%s",
		e(t.Font), e(t.File), t.Colour, t.Size, t.Spacing, e(t.X), e(t.Y))
	if t.Enable != "" {
		s += ":enable=" + e(t.Enable)
	}
	return s
}
