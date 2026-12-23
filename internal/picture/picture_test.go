package picture

import (
	"bytes"
	"context"
	"encoding/binary"
	"image"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/nbyoung/tudeo/internal/config"
	"github.com/nbyoung/tudeo/internal/cut"
	"github.com/nbyoung/tudeo/internal/media"
	"github.com/nbyoung/tudeo/internal/piece"
	_ "github.com/nbyoung/tudeo/internal/proxy"
	"github.com/nbyoung/tudeo/internal/scene"
	"github.com/nbyoung/tudeo/internal/theme"
	"github.com/nbyoung/tudeo/internal/workspace"
)

// The default theme's background.
var back = [3]int{0x1e, 0x24, 0x30}

func newEnv(t *testing.T, mediaDir string) (scene.Env, *[]string) {
	t.Helper()
	ff, err := media.Probe(context.Background())
	if err != nil {
		t.Skip(err)
	}
	var warns []string
	return scene.Env{FFmpeg: ff, Work: t.TempDir(), Theme: theme.Default(), Media: mediaDir,
		Warn: func(path, msg string) { warns = append(warns, path+": "+msg) }}, &warns
}

// make_ runs ffmpeg to write a placeholder; no test reads a real photograph or footage.
func make_(t *testing.T, args ...string) {
	t.Helper()
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg is not on PATH")
	}
	if out, err := exec.Command("ffmpeg", append([]string{"-v", "error", "-y"}, args...)...).CombinedOutput(); err != nil {
		t.Fatalf("ffmpeg %v: %v: %s", args, err, out)
	}
}

func red(t *testing.T, path, size string) {
	make_(t, "-f", "lavfi", "-i", "color=c=red:s="+size, "-frames:v", "1", "-update", "1", path)
}

func clip(t *testing.T, path string, extra ...string) {
	args := []string{"-f", "lavfi", "-i", "color=c=red:s=640x480:r=25:d=6", "-f", "lavfi", "-i", "sine=d=6"}
	args = append(args, extra...)
	make_(t, append(args, "-shortest", path)...)
}

func load(t *testing.T, path string) image.Image {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	img, err := png.Decode(f)
	if err != nil {
		t.Fatal(err)
	}
	return img
}

func near(img image.Image, x, y int, want [3]int, tol int) bool {
	r, g, b, _ := img.At(x, y).RGBA()
	for i, v := range []uint32{r >> 8, g >> 8, b >> 8} {
		if d := int(v) - want[i]; d > tol || d < -tol {
			return false
		}
	}
	return true
}

// placed checks that the picture fills at, in red, with the background around it.
func placed(t *testing.T, img image.Image, at image.Rectangle, tol int) {
	t.Helper()
	if b := img.Bounds(); b.Dx() != 1920 || b.Dy() != 1080 {
		t.Fatalf("the frame is %v", b)
	}
	inside := []image.Point{{at.Min.X + 4, at.Min.Y + 4}, {at.Max.X - 5, at.Max.Y - 5}}
	outside := []image.Point{{at.Min.X - 4, at.Min.Y + 4}, {at.Max.X + 3, at.Max.Y - 5}, {at.Min.X + 4, at.Min.Y - 4}, {at.Max.X - 5, at.Max.Y + 3}}
	for _, p := range inside {
		if !near(img, p.X, p.Y, [3]int{255, 0, 0}, tol) {
			t.Errorf("at %v: %v, want the picture at %v", p, img.At(p.X, p.Y), at)
		}
	}
	for _, p := range outside {
		if !near(img, p.X, p.Y, back, tol) {
			t.Errorf("at %v: %v, want the background around %v", p, img.At(p.X, p.Y), at)
		}
	}
}

// The default 6% margin leaves the box (115,65)–(1805,1015).
var (
	wide = image.Rect(116, 65, 1804, 1015) // 16:9 in the box
	tall = image.Rect(604, 65, 1317, 1015) // 3:4
	four = image.Rect(326, 65, 1593, 1015) // 4:3
)

func TestRegisteredAtRenderedAlone(t *testing.T) {
	for _, form := range []string{"photograph", "video"} {
		for f, want := range map[scene.Fidelity]scene.Fidelity{scene.Sketch: scene.Proxy, scene.Rendered: scene.Rendered, scene.Final: scene.Rendered} {
			if _, got := scene.Lookup(form, f, nil); got != want {
				t.Errorf("%s at %v delivers %v, want %v", form, f, got, want)
			}
		}
	}
}

// oriented writes src, a JPEG, with an EXIF segment that states orientation 6: turn a quarter clockwise to view.
func oriented(t *testing.T, src, dst string) {
	t.Helper()
	data, err := os.ReadFile(src)
	if err != nil {
		t.Fatal(err)
	}
	le := binary.LittleEndian
	tiff := []byte("II*\x00")
	tiff = le.AppendUint32(tiff, 8)
	tiff = le.AppendUint16(tiff, 1)      // one entry
	tiff = le.AppendUint16(tiff, 0x0112) // Orientation
	tiff = le.AppendUint16(tiff, 3)
	tiff = le.AppendUint32(tiff, 1)
	tiff = le.AppendUint32(tiff, 6)
	tiff = le.AppendUint32(tiff, 0)
	body := append([]byte("Exif\x00\x00"), tiff...)
	seg := binary.BigEndian.AppendUint16([]byte{0xff, 0xe1}, uint16(len(body)+2))
	out := append(append(append([]byte{}, data[:2]...), append(seg, body...)...), data[2:]...)
	if err := os.WriteFile(dst, out, 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestPhotographFitsWhole(t *testing.T) {
	dir := t.TempDir()
	red(t, filepath.Join(dir, "wide.png"), "1600x900")
	red(t, filepath.Join(dir, "tall.jpg"), "600x800")
	red(t, filepath.Join(dir, "small.png"), "40x30")
	red(t, filepath.Join(dir, "sideways.jpg"), "800x600")
	oriented(t, filepath.Join(dir, "sideways.jpg"), filepath.Join(dir, "turned.jpg"))
	for name, at := range map[string]image.Rectangle{"wide.png": wide, "tall.jpg": tall, "small.png": four, "turned.jpg": tall} {
		env, warns := newEnv(t, dir)
		out, err := Photograph{}.Render(context.Background(), scene.Scene{Visual: map[string]any{"source": name}}, env)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		t.Run(name, func(t *testing.T) { placed(t, load(t, out.Path), at, 6) })
		if len(*warns) != 0 || out.Duration != 0 {
			t.Errorf("%s: duration %v, warnings %v", name, out.Duration, *warns)
		}
	}
}

// A transparent picture shows the theme's background.
func TestPhotographTransparency(t *testing.T) {
	dir := t.TempDir()
	make_(t, "-f", "lavfi", "-i", "color=c=red@0.0:s=1600x900,format=rgba", "-frames:v", "1", "-update", "1", filepath.Join(dir, "clear.png"))
	env, _ := newEnv(t, dir)
	out, err := Photograph{}.Render(context.Background(), scene.Scene{Visual: map[string]any{"source": "clear.png"}}, env)
	if err != nil {
		t.Fatal(err)
	}
	if img := load(t, out.Path); !near(img, 960, 540, back, 1) {
		t.Errorf("the middle is %v", img.At(960, 540))
	}
}

// probeClip returns ffprobe's codec type, size and rate of each stream, and the video's frame count.
func probeClip(t *testing.T, path string) string {
	t.Helper()
	out, err := exec.Command("ffprobe", "-v", "error", "-count_frames", "-show_entries",
		"stream=codec_type,width,height,r_frame_rate,nb_read_frames", "-of", "csv=p=0", path).Output()
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimSpace(string(out))
}

func still(t *testing.T, path string) image.Image {
	t.Helper()
	p := filepath.Join(t.TempDir(), "still.png")
	make_(t, "-ss", "1", "-i", path, "-frames:v", "1", "-update", "1", p)
	return load(t, p)
}

func TestVideoTrimsFitsAndMutes(t *testing.T) {
	dir := t.TempDir()
	clip(t, filepath.Join(dir, "four.mp4"))
	env, warns := newEnv(t, dir)
	s := scene.Scene{Visual: map[string]any{"source": "four.mp4", "trim": map[string]any{"in": "1s", "out": "3.5s"}}}
	out, err := Video{}.Render(context.Background(), s, env)
	if err != nil {
		t.Fatal(err)
	}
	if got := probeClip(t, out.Path); got != "video,1920,1080,30/1,75" {
		t.Errorf("the streams are %q, want one video stream of 75 frames and no sound", got)
	}
	if out.Duration != 2500*time.Millisecond || len(*warns) != 0 {
		t.Errorf("duration %v, warnings %v", out.Duration, *warns)
	}
	placed(t, still(t, out.Path), four, 8)
}

func TestVideoTrimBounds(t *testing.T) {
	dir := t.TempDir()
	clip(t, filepath.Join(dir, "four.mp4"))
	env, warns := newEnv(t, dir)
	render := func(trim any) (scene.Output, error) {
		return Video{}.Render(context.Background(), scene.Scene{Visual: map[string]any{"source": "four.mp4", "trim": trim}}, env)
	}
	out, err := render(map[string]any{"in": "5s", "out": "9s"})
	if err != nil || out.Duration != time.Second || len(*warns) != 1 {
		t.Errorf("an out past the end: %v, %v, warnings %v", out.Duration, err, *warns)
	}
	for _, bad := range []any{map[string]any{"in": "7s"}, map[string]any{"in": "3s", "out": "2s"}, map[string]any{"in": "soon"}, "1s-3s"} {
		if _, err := render(bad); err == nil {
			t.Errorf("trim %v renders", bad)
		}
	}
}

// A 10-bit PQ clip converts to 8 bits without tone mapping, warns, and leaves no HDR tag.
func TestVideoHDRWarns(t *testing.T) {
	if out, _ := exec.Command("ffmpeg", "-hide_banner", "-encoders").Output(); !bytes.Contains(out, []byte("libx265")) {
		t.Skip("ffmpeg with libx265 is absent")
	}
	dir := t.TempDir()
	clip(t, filepath.Join(dir, "hdr.mp4"), "-vf", "setparams=color_primaries=bt2020:color_trc=smpte2084:colorspace=bt2020nc",
		"-pix_fmt", "yuv420p10le", "-c:v", "libx265", "-x265-params", "log-level=error")
	env, warns := newEnv(t, dir)
	out, err := Video{}.Render(context.Background(), scene.Scene{Visual: map[string]any{"source": "hdr.mp4"}}, env)
	if err != nil {
		t.Fatal(err)
	}
	if len(*warns) != 1 || !strings.Contains((*warns)[0], "without tone mapping") {
		t.Errorf("warnings %v", *warns)
	}
	tags, err := exec.Command("ffprobe", "-v", "error", "-show_entries", "stream=pix_fmt,color_transfer", "-of", "csv=p=0", out.Path).Output()
	if err != nil || strings.TrimSpace(string(tags)) != "yuv420p,unknown" && strings.TrimSpace(string(tags)) != "yuv420p" {
		t.Errorf("the output is %q (%v)", tags, err)
	}
}

// The cut renders both forms, freezes a short clip's last frame, gives a missing file and a missing media directory
// the proxy card with a warning that names it, and renders again a source that changes.
func TestCut(t *testing.T) {
	synth, err := filepath.Abs("../../testdata/fake-synth.sh")
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	mediaDir := filepath.Join(root, "media", "demo")
	if err := os.MkdirAll(mediaDir, 0o755); err != nil {
		t.Fatal(err)
	}
	red(t, filepath.Join(mediaDir, "wide.png"), "1600x900")
	clip(t, filepath.Join(mediaDir, "four.mp4"))
	path := filepath.Join(root, "piece.yaml")
	yaml := `piece: pics
voice: test-voice
pad: 0.3s
media: demo
scenes:
  - { id: still, form: photograph, fidelity: rendered, visual: { source: wide.png }, narration: One two three. }
  - { id: clip, form: video, fidelity: rendered, visual: { source: four.mp4, trim: { out: 1s } }, narration: One two three four five six seven eight nine ten. }
  - { id: absent, form: photograph, fidelity: rendered, visual: { source: photos/none.jpg }, narration: One. }
`
	if err := os.WriteFile(path, []byte(yaml), 0o644); err != nil {
		t.Fatal(err)
	}
	run := func(mediaRoot string) (cut.Result, string) {
		p, _, err := piece.Load(path)
		if err != nil {
			t.Fatal(err)
		}
		var logs bytes.Buffer
		res, err := cut.Run(context.Background(), p, workspace.Workspace{Root: root}, cut.Options{
			Out: filepath.Join(root, "out"), Log: &logs,
			Config: config.Config{Synth: synth + " {out}", VoicesDir: "/voices", DefaultVoice: "test-voice", MediaRoot: mediaRoot},
		})
		if err != nil {
			t.Fatal(err)
		}
		var warns strings.Builder
		for _, w := range res.Warnings {
			warns.WriteString(w.Msg + "\n")
		}
		return res, warns.String()
	}
	res, warns := run(filepath.Join(root, "media"))
	if res.Rendered != 3 || !strings.Contains(warns, "no file photos/none.jpg under "+mediaDir) || strings.Count(warns, "\n") != 1 {
		t.Errorf("first cut: rendered %d, warnings %q", res.Rendered, warns)
	}
	// The one-second clip runs under a longer narration: its last frame holds to the scene's end.
	second := res.Scenes[1]
	if second.Hold < second.Narration || second.Hold < 2*time.Second {
		t.Errorf("the short clip holds %v under a narration of %v", second.Hold, second.Narration)
	}
	frame := filepath.Join(t.TempDir(), "frozen.png")
	make_(t, "-ss", seconds(second.Start+second.Hold-200*time.Millisecond), "-i", res.Path, "-frames:v", "1", "-update", "1", frame)
	placed(t, load(t, frame), four, 8)
	// The missing file's scene falls back at each cut, so it alone encodes again.
	if res, _ = run(filepath.Join(root, "media")); res.Cached != 2 {
		t.Errorf("second cut: cached %d", res.Cached)
	}
	red(t, filepath.Join(mediaDir, "wide.png"), "900x900")
	later := time.Now().Add(time.Hour)
	if err := os.Chtimes(filepath.Join(mediaDir, "four.mp4"), later, later); err != nil {
		t.Fatal(err)
	}
	if res, _ = run(filepath.Join(root, "media")); res.Cached != 0 {
		t.Errorf("after a change: cached %d", res.Cached)
	}
	_, warns = run(filepath.Join(root, "elsewhere"))
	if want := "the media directory " + filepath.Join(root, "elsewhere", "demo") + " does not exist"; strings.Count(warns, want) != 3 {
		t.Errorf("no media directory: %q", warns)
	}
}
