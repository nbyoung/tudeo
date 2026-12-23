// Package picture renders the photograph and video forms (d28b).
//
// Both forms take one file from the piece's media directory and fit it whole inside the theme's margin on the theme's
// background. A photograph becomes one still; a video becomes a muted clip at 30 frames a second, of one trimmed span.
// ffmpeg decodes every input, so a photograph's or a clip's recorded orientation applies.
package picture

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"image"
	"image/png"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/nbyoung/tudeo/internal/media"
	"github.com/nbyoung/tudeo/internal/scene"
	"github.com/nbyoung/tudeo/internal/theme"
)

func init() {
	scene.Register("photograph", scene.Rendered, Photograph{})
	scene.Register("video", scene.Rendered, Video{})
}

// Photograph renders the photograph form at rendered fidelity.
type Photograph struct{}

// Video renders the video form at rendered fidelity.
type Video struct{}

// Name returns "photograph/1".
func (Photograph) Name() string { return "photograph/1" }

// Name returns "video/1".
func (Video) Name() string { return "video/1" }

// Check reports each visual field outside describe and source.
func (Photograph) Check(s scene.Scene) []string { return unknown("", s.Visual, "describe", "source") }

// Check reports each visual field outside describe, source and trim, and each field of trim outside in and out.
func (Video) Check(s scene.Scene) []string {
	out := unknown("", s.Visual, "describe", "source", "trim")
	if t, ok := s.Visual["trim"].(map[string]any); ok {
		out = append(out, unknown("trim.", t, "in", "out")...)
	}
	return out
}

func unknown(prefix string, m map[string]any, known ...string) []string {
	var out []string
	for k := range m {
		found := false
		for _, f := range known {
			found = found || f == k
		}
		if !found {
			out = append(out, prefix+k)
		}
	}
	sort.Strings(out)
	return out
}

// Probe reports whether ffmpeg and ffprobe are present.
func (Photograph) Probe(_ context.Context, env scene.Env) error { return probe(env) }

// Probe reports whether ffmpeg and ffprobe are present.
func (Video) Probe(_ context.Context, env scene.Env) error { return probe(env) }

func probe(env scene.Env) error {
	if env.FFmpeg == nil {
		return errors.New("ffmpeg is not on PATH")
	}
	return nil
}

// file returns the path of the scene's source under the media directory. The errors name what is missing.
func file(s scene.Scene, env scene.Env) (string, error) {
	name, _ := s.Visual["source"].(string)
	if name == "" {
		return "", errors.New("the visual names no `source`")
	}
	if !filepath.IsLocal(name) {
		return "", fmt.Errorf("the source %s does not stay under the media directory", name)
	}
	if env.Media == "" {
		return "", fmt.Errorf("no media directory resolves for %s; state media_root in the configuration", name)
	}
	if st, err := os.Stat(env.Media); err != nil || !st.IsDir() {
		return "", fmt.Errorf("the media directory %s does not exist", env.Media)
	}
	p := filepath.Join(env.Media, name)
	if st, err := os.Stat(p); err != nil || !st.Mode().IsRegular() {
		return "", fmt.Errorf("no file %s under %s", name, env.Media)
	}
	return p, nil
}

// look is the part of the key that the two forms share: the theme's two slots and ffmpeg's version.
func look(env scene.Env) string {
	v := ""
	if env.FFmpeg != nil {
		v = env.FFmpeg.Version
	}
	t := env.Theme
	if t == nil {
		t = theme.Default()
	}
	return fmt.Sprintf("background %s margin %g %s", t.Background.Hex(), t.Margin, v)
}

// Key is the digest of the photograph's bytes, with the theme's background and margin and ffmpeg's version. A file
// that does not resolve keys as missing.
func (Photograph) Key(ctx context.Context, s scene.Scene, env scene.Env) (string, error) {
	digest := "missing"
	if p, err := file(s, env); err == nil {
		if f, err := os.Open(p); err == nil {
			defer f.Close()
			h := sha256.New()
			if _, err := io.Copy(h, f); err == nil {
				digest = hex.EncodeToString(h.Sum(nil))
			}
		}
	}
	return digest + " " + look(env), ctx.Err()
}

// Key is the clip's path, size and modification time, not its bytes, since a clip may be large; with them the theme's
// background and margin and ffmpeg's version. The trim span is part of the visual block, which the cut keys.
func (Video) Key(ctx context.Context, s scene.Scene, env scene.Env) (string, error) {
	stat := "missing"
	if p, err := file(s, env); err == nil {
		if st, err := os.Stat(p); err == nil {
			stat = fmt.Sprintf("%s %d %d", p, st.Size(), st.ModTime().UnixNano())
		}
	}
	return stat + " " + look(env), ctx.Err()
}

// hdr reports the source's transfer when it is one of the two HDR transfers, else "".
func hdr(ctx context.Context, path string) (string, error) {
	out, err := exec.CommandContext(ctx, "ffprobe", "-v", "error", "-select_streams", "v:0",
		"-show_entries", "stream=color_transfer", "-of", "csv=p=0", path).Output()
	if err != nil {
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		var e *exec.ExitError
		if errors.As(err, &e) {
			return "", fmt.Errorf("ffprobe cannot read the source: %s", media.Tail(string(e.Stderr)))
		}
		return "", err
	}
	switch t := strings.Trim(strings.TrimSpace(string(out)), ","); t {
	case "smpte2084", "arib-std-b67":
		return t, nil
	}
	return "", nil
}

// place decodes one frame of the source, at from, and returns where the picture lands inside the theme's margin. The
// frame has the source's recorded orientation and square pixels.
func place(ctx context.Context, env scene.Env, path string, from time.Duration) (image.Rectangle, error) {
	var none image.Rectangle
	frame := filepath.Join(env.Work, "frame.png")
	args := []string{"-y"}
	if from > 0 {
		args = append(args, "-ss", seconds(from))
	}
	args = append(args, "-i", path, "-map", "0:v:0", "-frames:v", "1",
		"-vf", "scale='trunc(iw*if(gt(sar,0),sar,1))':ih,setsar=1", "-update", "1", frame)
	if err := env.FFmpeg.Run(ctx, args...); err != nil {
		return none, err
	}
	f, err := os.Open(frame)
	if err != nil {
		return none, errors.New("the source holds no picture")
	}
	defer f.Close()
	c, err := png.DecodeConfig(f)
	if err != nil {
		return none, err
	}
	at, _ := scene.Fit(float64(c.Width), float64(c.Height), env.Theme.Inset(scene.Stage))
	return at, nil
}

// ground returns the theme's background as ffmpeg spells a colour.
func ground(env scene.Env) string { return "0x" + strings.TrimPrefix(env.Theme.Background.Hex(), "#") }

func seconds(d time.Duration) string { return fmt.Sprintf("%.6f", d.Seconds()) }

func warnHDR(env scene.Env, transfer string) {
	if transfer != "" {
		env.Warnf("source", "the source is HDR (transfer %s); it converts without tone mapping, so its colours may look wrong", transfer)
	}
}

// Render writes env.Work/photograph.png, 1920×1080: the photograph whole, centred inside the margin.
func (Photograph) Render(ctx context.Context, s scene.Scene, env scene.Env) (scene.Output, error) {
	var none scene.Output
	path, err := file(s, env)
	if err != nil {
		return none, err
	}
	transfer, err := hdr(ctx, path)
	if err != nil {
		return none, err
	}
	at, err := place(ctx, env, path, 0)
	if err != nil {
		return none, err
	}
	// The overlay, unlike a pad, shows the background through a transparent picture.
	graph := fmt.Sprintf("color=c=%s:s=%dx%d,format=rgb24[bg];[0:v]scale=%d:%d:flags=lanczos,setsar=1,format=rgba[fg];"+
		"[bg][fg]overlay=%d:%d:format=rgb,format=rgb24",
		ground(env), scene.Stage.Dx(), scene.Stage.Dy(), at.Dx(), at.Dy(), at.Min.X, at.Min.Y)
	out := filepath.Join(env.Work, "photograph.png")
	err = env.FFmpeg.Run(ctx, "-y", "-i", path, "-filter_complex", graph, "-map_metadata", "-1",
		"-frames:v", "1", "-update", "1", out)
	if err != nil {
		return none, err
	}
	warnHDR(env, transfer)
	return scene.Output{Path: out}, nil
}

// span is one stretch of a clip: from in up to out, where 0 stands for the clip's end.
type span struct{ in, out time.Duration }

// trim reads the visual's trim. A wrong shape fails, since a clip that shows what its author cut is worse than a card.
func trim(v map[string]any) (span, error) {
	var sp span
	x, ok := v["trim"]
	if !ok || x == nil {
		return sp, nil
	}
	m, ok := x.(map[string]any)
	if !ok {
		return sp, errors.New("`trim` is not a mapping of `in` and `out`")
	}
	for _, f := range []struct {
		key string
		to  *time.Duration
	}{{"in", &sp.in}, {"out", &sp.out}} {
		y, ok := m[f.key]
		if !ok || y == nil {
			continue
		}
		text, _ := y.(string)
		d, err := time.ParseDuration(text)
		if err != nil || d < 0 {
			return sp, fmt.Errorf("`trim.%s` is not a duration such as 4s", f.key)
		}
		if f.key == "out" && d == 0 {
			return sp, errors.New("`trim.out` is not after `trim.in`")
		}
		*f.to = d
	}
	if sp.out > 0 && sp.out <= sp.in {
		return sp, errors.New("`trim.out` is not after `trim.in`")
	}
	return sp, nil
}

// Render writes env.Work/video.mp4: the trimmed span at 1920×1080 and 30 frames a second, with no sound, each frame
// whole inside the margin.
func (Video) Render(ctx context.Context, s scene.Scene, env scene.Env) (scene.Output, error) {
	var none scene.Output
	path, err := file(s, env)
	if err != nil {
		return none, err
	}
	sp, err := trim(s.Visual)
	if err != nil {
		return none, err
	}
	transfer, err := hdr(ctx, path)
	if err != nil {
		return none, err
	}
	length, err := env.FFmpeg.Duration(ctx, path)
	if err != nil {
		return none, err
	}
	if sp.in >= length {
		return none, fmt.Errorf("`trim.in` %s is past the clip's end, %.1fs", sp.in, length.Seconds())
	}
	if sp.out > length {
		env.Warnf("trim.out", "`trim.out` %s is past the clip's end, %.1fs; the clip runs to its end", sp.out, length.Seconds())
		sp.out = 0
	}
	at, err := place(ctx, env, path, sp.in)
	if err != nil {
		return none, err
	}
	// The frames leave as the cut's cards do, BT.601 and untagged, so no source's colour tags reach the segment.
	chain := fmt.Sprintf("fps=30,scale=%d:%d:flags=lanczos,setsar=1,format=rgb24,pad=%d:%d:%d:%d:color=%s,"+
		"scale=out_color_matrix=bt601:out_range=tv,format=yuv420p,"+
		"setparams=range=tv:color_primaries=unknown:color_trc=unknown:colorspace=unknown",
		at.Dx(), at.Dy(), scene.Stage.Dx(), scene.Stage.Dy(), at.Min.X, at.Min.Y, ground(env))
	args := []string{"-y"}
	if sp.in > 0 {
		args = append(args, "-ss", seconds(sp.in))
	}
	out := filepath.Join(env.Work, "video.mp4")
	args = append(args, "-i", path)
	if sp.out > 0 { // after -i, so the limit counts the output's frames
		args = append(args, "-t", seconds(sp.out-sp.in))
	}
	args = append(args, "-map", "0:v:0", "-an", "-sn", "-dn", "-map_metadata", "-1", "-vf", chain,
		"-c:v", "libx264", "-preset", "veryfast", "-crf", "18", "-pix_fmt", "yuv420p", out)
	if err := env.FFmpeg.Run(ctx, args...); err != nil {
		return none, err
	}
	d, err := env.FFmpeg.Duration(ctx, out)
	if err != nil {
		return none, err
	}
	warnHDR(env, transfer)
	return scene.Output{Path: out, Duration: d}, nil
}
