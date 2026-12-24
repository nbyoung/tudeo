package terminal

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/nbyoung/tudeo/internal/fonts"
	"github.com/nbyoung/tudeo/internal/media"
	"github.com/nbyoung/tudeo/internal/scene"
	"github.com/nbyoung/tudeo/internal/session"
	"github.com/nbyoung/tudeo/internal/theme"
)

func readPNG(t *testing.T, path string) image.Image {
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

func rgba(img image.Image, x, y int) color.RGBA {
	r, g, b, _ := img.At(x, y).RGBA()
	return color.RGBA{uint8(r >> 8), uint8(g >> 8), uint8(b >> 8), 255}
}

func colourOf(c theme.Colour) color.RGBA { return color.RGBA{c.R, c.G, c.B, 255} }

func renderStatic(t *testing.T, env scene.Env, ff *media.FFmpeg, lines []any) scene.Output {
	t.Helper()
	env.FFmpeg = ff
	out, err := (&Renderer{form: Static}).Render(context.Background(), sc(Static, map[string]any{"lines": lines}), env)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// T14: a static scene renders a 1920×1080 PNG with the margin in the terminal's ground and the colours in place.
func TestT14StaticStill(t *testing.T) {
	ff := needTools(t)
	th := fixtureTheme()
	env, warns := testEnv(t, th)
	out := renderStatic(t, env, ff, []any{"$ ls -l", "alpha  beta", "gamma"})
	if len(*warns) != 0 {
		t.Errorf("warnings %v", *warns)
	}
	img := readPNG(t, out.Path)
	if b := img.Bounds(); b.Dx() != 1920 || b.Dy() != 1080 {
		t.Fatalf("size %v", b)
	}
	in := th.Inset(scene.Stage)
	bg, tx, pr := colourOf(th.Terminal.Background), colourOf(th.Terminal.Text), colourOf(th.Terminal.Prompt)
	px, _ := staticPx([]string{"$ ls -l", "alpha  beta", "gamma"}, in.Dx(), in.Dy())
	fpx := float64(px)
	rowH := int(float64(int(fpx*monoRow)+1) * lineHeight)
	sentinel := in.Min.Y + vhsSlack + 3*rowH + 2
	var promptSeen, textSeen bool
	for y := 0; y < 1080; y++ {
		for x := 0; x < 1920; x++ {
			c := rgba(img, x, y)
			inside := image.Pt(x, y).In(in)
			if !inside || y >= sentinel {
				if c != bg {
					t.Fatalf("pixel (%d,%d) is %v, want the ground %v", x, y, c, bg)
				}
				continue
			}
			cw := int(fpx*monoAdvance) + 1
			if y < in.Min.Y+rowH && x < in.Min.X+cw && c == pr {
				promptSeen = true
			}
			if x >= in.Min.X+2*cw && c == tx {
				textSeen = true
			}
		}
	}
	if !promptSeen || !textSeen {
		t.Errorf("prompt colour seen %v, text colour seen %v", promptSeen, textSeen)
	}
}

// T15: VHS draws the file that the name points at.
func TestT15Face(t *testing.T) {
	ff := needTools(t)
	env1, _ := testEnv(t, nil)
	a := renderStatic(t, env1, ff, []any{"Hamburgefonstiv 0123"})
	env2, _ := testEnv(t, nil)
	mono := env2.Fonts.Path(fonts.Mono)
	prefix := strings.TrimSuffix(filepath.Base(mono), "-mono.ttf")
	dir := filepath.Join(filepath.Dir(mono), prefix+"-terminal")
	sans, err := os.ReadFile(env2.Fonts.Path(fonts.Sans))
	if err != nil {
		t.Fatal(err)
	}
	renamed, err := renameFamily(sans, Family)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	os.WriteFile(filepath.Join(dir, "tudeo-mono.ttf"), renamed, 0o644)
	os.WriteFile(filepath.Join(dir, "LICENSE"), []byte("x"), 0o644)
	faceMu.Lock()
	faceDone[dir] = true
	faceMu.Unlock()
	b := renderStatic(t, env2, ff, []any{"Hamburgefonstiv 0123"})
	x, _ := os.ReadFile(a.Path)
	y, _ := os.ReadFile(b.Path)
	if bytes.Equal(x, y) {
		t.Error("a Sans file under the name Tudeo Mono draws as the mono file does: VHS ignores the private file")
	}
}

// T16: grid never exceeds the grid VHS makes, at every size in three boxes.
func TestT16Grid(t *testing.T) {
	needTools(t)
	set, err := fonts.Install(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	faceDir, err := installFace(set)
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	sem := make(chan struct{}, 4)
	for _, m := range []float64{0, 0.06, 0.2} {
		th := theme.Default()
		th.Margin = m
		in := th.Inset(scene.Stage)
		for px := staticMin; px <= staticMax; px++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				sem <- struct{}{}
				defer func() { <-sem }()
				work := t.TempDir()
				tape := filepath.Join(work, "tape")
				os.MkdirAll(tape, 0o755)
				fc, err := writeFontsConf(tape, faceDir)
				if err != nil {
					t.Error(err)
					return
				}
				sess, err := session.New(work, work, map[string]string{"FONTCONFIG_FILE": fc, "TERM": "xterm-256color"})
				if err != nil {
					t.Error(err)
					return
				}
				hd, err := header(th, in.Dx(), in.Dy(), tape, "discard.mp4", px)
				if err != nil {
					t.Error(err)
					return
				}
				tp := hd + "Hide\nType \"tput cols >cols; tput lines >lines\"\nEnter\nSleep 1s\nShow\nSleep 200ms\n"
				os.WriteFile(filepath.Join(tape, "g.tape"), []byte(tp), 0o644)
				ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
				defer cancel()
				if _, err := record(ctx, sess, "vhs", filepath.Join(tape, "g.tape")); err != nil {
					t.Error(err)
					return
				}
				var cols, rows int
				c, _ := os.ReadFile(filepath.Join(sess.Dir, "cols"))
				l, _ := os.ReadFile(filepath.Join(sess.Dir, "lines"))
				fmt.Sscan(string(c), &cols)
				fmt.Sscan(string(l), &rows)
				gc, gr := grid(px, in.Dx(), in.Dy())
				if cols == 0 || rows == 0 || gc > cols || gr > rows {
					t.Errorf("margin %v, %d px: grid %d×%d, VHS %d×%d", m, px, gc, gr, cols, rows)
				}
			}()
		}
	}
	wg.Wait()
}

// vhsSlack is the space VHS keeps above and left of its first cell, in px, which grid's "W − 20" accounts for.
const vhsSlack = 20

var testdataDir string

func pieceDir(t *testing.T) string {
	t.Helper()
	if testdataDir == "" {
		d, err := filepath.Abs("testdata")
		if err != nil {
			t.Fatal(err)
		}
		testdataDir = d
	}
	return testdataDir
}

// interactive renders an interactive scene of the fixture.
func interactive(t *testing.T, env scene.Env, visual map[string]any) (scene.Output, error) {
	t.Helper()
	s := sc(Interactive, visual)
	s.Dir = pieceDir(t)
	return (&Renderer{form: Interactive}).Render(context.Background(), s, env)
}

// T17: an interactive scene of the fixture.
func TestT17Session(t *testing.T) {
	ff := needTools(t)
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not on PATH")
	}
	th := fixtureTheme()
	env, warns := testEnv(t, th)
	env.FFmpeg = ff
	probe := filepath.Join(t.TempDir(), "probe.txt")
	cwd := t.TempDir()
	pieceDir(t) // resolve the absolute path before the working directory moves
	t.Chdir(cwd)
	out, err := interactive(t, env, map[string]any{
		"session": map[string]any{
			"setup": []any{`sh "$TUDEO_PIECE_DIR/build.sh" demo`, "cd demo"},
			"env":   map[string]any{"GIT_AUTHOR_NAME": "Ada Sample", "TZ": "UTC"},
		},
		"steps": []any{
			map[string]any{"wait": "0.5s"},
			map[string]any{"type": "printf '%s\\n' \"$PWD\" \"$HOME\" \"$TZ\" \"$GIT_AUTHOR_NAME\" >" + probe},
			map[string]any{"type": "git log --format=%an,%ad --date=short >>" + probe},
			map[string]any{"type": "git log --oneline"},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(*warns) != 0 {
		t.Errorf("warnings %v", *warns)
	}
	b, _ := os.ReadFile(probe)
	got := strings.Split(strings.TrimSpace(string(b)), "\n")
	sdir := filepath.Join(env.Work, "session")
	if len(got) < 6 || got[0] != filepath.Join(sdir, "demo") || got[1] != filepath.Join(sdir, "home") || got[2] != "UTC" ||
		got[3] != "Ada Sample" || got[4] != "Ada Sample,2026-01-03" || got[5] != "Ada Sample,2026-01-02" {
		t.Errorf("the session's view: %q", got)
	}
	var doc struct{ Streams []streamInfo }
	o, err := exec.Command("ffprobe", "-v", "error", "-show_entries", "stream=codec_type,codec_name,width,height,r_frame_rate",
		"-of", "json", out.Path).Output()
	if err != nil {
		t.Fatal(err)
	}
	json.Unmarshal(o, &doc)
	if len(doc.Streams) != 1 || doc.Streams[0].CodecName != "h264" || doc.Streams[0].Width != 1920 || doc.Streams[0].Height != 1080 ||
		doc.Streams[0].RFrame != "30/1" {
		t.Errorf("streams %+v", doc.Streams)
	}
	if out.Duration < 2*time.Second || out.Duration > 60*time.Second {
		t.Errorf("duration %v", out.Duration)
	}
	// The first frame shows the prompt alone.
	first := filepath.Join(t.TempDir(), "first.png")
	if err := ff.Run(context.Background(), "-y", "-i", out.Path, "-frames:v", "1", first); err != nil {
		t.Fatal(err)
	}
	img := readPNG(t, first)
	in := th.Inset(scene.Stage)
	bg := colourOf(th.Terminal.Background)
	fpx := float64(interactivePx)
	rowH := int(float64(int(fpx*monoRow)+1) * lineHeight)
	seen := false
	for y := 0; y < 1080; y++ {
		for x := 0; x < 1920; x++ {
			if !near(rgba(img, x, y), bg) {
				seen = true
				if y >= in.Min.Y+vhsSlack+rowH+2 || !image.Pt(x, y).In(in) {
					t.Fatalf("pixel (%d,%d) of the first frame is not the prompt's row", x, y)
				}
			}
		}
	}
	if !seen {
		t.Error("the first frame shows no prompt")
	}
	if ents, _ := os.ReadDir(cwd); len(ents) != 0 {
		t.Errorf("the working directory gained %d files", len(ents))
	}
}

type streamInfo struct {
	CodecName string `json:"codec_name"`
	Width     int    `json:"width"`
	Height    int    `json:"height"`
	RFrame    string `json:"r_frame_rate"`
}

// T18 (render): a failed setup item gives the render error with its number, status and log.
func TestT18SetupFails(t *testing.T) {
	ff := needTools(t)
	env, _ := testEnv(t, nil)
	env.FFmpeg = ff
	_, err := interactive(t, env, map[string]any{
		"session": map[string]any{"setup": []any{"echo first", "nosuchcommand_tudeo", "echo never"}},
		"steps":   []any{map[string]any{"type": "echo hi"}},
	})
	if err == nil || !strings.Contains(err.Error(), "session setup item 2 exits with status 127: ") ||
		!strings.Contains(err.Error(), "nosuchcommand_tudeo") {
		t.Errorf("error %v", err)
	}
}

// T19: the step and setup timeouts, shortened for the test.
func TestT19Timeouts(t *testing.T) {
	ff := needTools(t)
	env, _ := testEnv(t, nil)
	env.FFmpeg = ff
	stepTimeout = "2s"
	t.Cleanup(func() { stepTimeout = "60s"; setupTimeout = "120s" })
	_, err := interactive(t, env, map[string]any{"steps": []any{map[string]any{"type": "sleep 8"}}})
	if err == nil || !strings.Contains(err.Error(), "a typed command does not return to the prompt within 2s; vhs: ") {
		t.Errorf("step: %v", err)
	}
	setupTimeout = "3s"
	env2, _ := testEnv(t, nil)
	env2.FFmpeg = ff
	_, err = interactive(t, env2, map[string]any{
		"session": map[string]any{"setup": []any{"sleep 15"}}, "steps": []any{map[string]any{"type": "echo hi"}},
	})
	if err == nil || !strings.Contains(err.Error(), "the session's setup does not finish within 3s: ") {
		t.Errorf("setup: %v", err)
	}
}

// T20: a typed command with all three quotes writes the expected text.
func TestT20AllQuotes(t *testing.T) {
	ff := needTools(t)
	env, _ := testEnv(t, nil)
	env.FFmpeg = ff
	target := filepath.Join(t.TempDir(), "q.txt")
	cmd := "printf '%s' \"a'b\"'`c' >" + target
	if _, err := interactive(t, env, map[string]any{"steps": []any{map[string]any{"type": cmd}}}); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(target); string(b) != "a'b`c" {
		t.Errorf("wrote %q", b)
	}
	if !strings.ContainsAny(cmd, `"`) || !strings.Contains(cmd, "'") || !strings.Contains(cmd, "`") {
		t.Error("the command lacks a quote")
	}
}

// T21: an emoji draws in colour; without the emoji link the key says none.
func TestT21Emoji(t *testing.T) {
	ff := needTools(t)
	if EmojiFont() == "" {
		t.Skip("Noto Color Emoji is not installed")
	}
	env, _ := testEnv(t, nil)
	out := renderStatic(t, env, ff, []any{"🔴 red"})
	img := readPNG(t, out.Path)
	sat := false
	for y := 65; y < 200 && !sat; y++ {
		for x := 115; x < 260; x++ {
			c := rgba(img, x, y)
			mx, mn := max(c.R, c.G, c.B), min(c.R, c.G, c.B)
			if mx > 180 && int(mx)-int(mn) > 120 {
				sat = true
				break
			}
		}
	}
	if !sat {
		t.Error("no saturated pixel in the emoji's cell")
	}
	t.Setenv("PATH", fakeVHS(t, "echo 'vhs version v2.0.0 (x)'"))
	k, _ := (&Renderer{form: Static}).Key(context.Background(), scene.Scene{}, scene.Env{})
	if !strings.Contains(k, "emoji=") || strings.HasSuffix(k, "emoji=none") {
		t.Errorf("key %q", k)
	}
	// Without the font the key says none.
	saved := emojiPaths
	emojiPaths = nil
	defer func() { emojiPaths = saved }()
	t.Setenv("PATH", fakeVHS(t, "echo 'vhs version v2.0.0 (x)'"))
	if k, _ := (&Renderer{form: Static}).Key(context.Background(), scene.Scene{}, scene.Env{}); !strings.HasSuffix(k, "emoji=none") {
		t.Errorf("key without the font: %q", k)
	}
}

// T22: a prompt pattern trial: a line that ends in `$` while a command runs does not end the wait.
func TestT22PromptPattern(t *testing.T) {
	ff := needTools(t)
	env, _ := testEnv(t, nil)
	env.FFmpeg = ff
	start := time.Now()
	out, err := interactive(t, env, map[string]any{"steps": []any{map[string]any{"type": "printf 'costs 5$'; sleep 2; echo"}}})
	if err != nil {
		t.Fatal(err)
	}
	if out.Duration < 2*time.Second || time.Since(start) < 2*time.Second {
		t.Errorf("the wait ended early: clip %v", out.Duration)
	}
}

// T24: two interactive scenes at once, each in its own directories.
func TestT24Concurrent(t *testing.T) {
	ff := needTools(t)
	var wg sync.WaitGroup
	works := make([]string, 4)
	for i := range works {
		env, _ := testEnv(t, nil)
		env.FFmpeg = ff
		works[i] = env.Work
		wg.Add(1)
		go func() {
			defer wg.Done()
			target := filepath.Join(env.Work, fmt.Sprintf("pwd%d.txt", i))
			if _, err := interactive(t, env, map[string]any{"steps": []any{map[string]any{"type": "pwd >" + target}}}); err != nil {
				t.Error(err)
				return
			}
			if b, _ := os.ReadFile(target); strings.TrimSpace(string(b)) != filepath.Join(env.Work, "session") {
				t.Errorf("scene %d ran in %q", i, b)
			}
		}()
	}
	wg.Wait()
}

// T25: a listing too large for 24 px renders with the warning and nothing outside the inset.
func TestT25Overflow(t *testing.T) {
	ff := needTools(t)
	th := fixtureTheme()
	env, warns := testEnv(t, th)
	var ls []any
	for i := 0; i < 40; i++ {
		ls = append(ls, fmt.Sprintf("%02d %s", i, strings.Repeat("w", 130)))
	}
	out := renderStatic(t, env, ff, ls)
	if len(*warns) != 1 || !strings.HasPrefix((*warns)[0], "lines: the listing needs 133 columns and 41 rows, and 24 px holds ") ||
		!strings.Contains((*warns)[0], "scroll off") {
		t.Errorf("warnings %q", *warns)
	}
	img := readPNG(t, out.Path)
	in := th.Inset(scene.Stage)
	bg := colourOf(th.Terminal.Background)
	for y := 0; y < 1080; y++ {
		for x := 0; x < 1920; x++ {
			if !image.Pt(x, y).In(in) && rgba(img, x, y) != bg {
				t.Fatalf("pixel (%d,%d) lies outside the inset", x, y)
			}
		}
	}
}

// near reports whether two colours differ by under 24 in every channel, for a lossy frame.
func near(a, b color.RGBA) bool {
	d := func(x, y uint8) int {
		if x > y {
			return int(x - y)
		}
		return int(y - x)
	}
	return d(a.R, b.R) < 24 && d(a.G, b.G) < 24 && d(a.B, b.B) < 24
}

// T28: keys drive a program that a start step leaves holding the terminal, and the next typed line waits for the
// prompt (D2 as amended at integrate, 2026-12-24).
func TestT28StartKeys(t *testing.T) {
	ff := needTools(t)
	env, _ := testEnv(t, nil)
	env.FFmpeg = ff
	dir := t.TempDir()
	got, after := filepath.Join(dir, "got.txt"), filepath.Join(dir, "after.txt")
	_, err := interactive(t, env, map[string]any{"steps": []any{
		map[string]any{"start": "read -r x; sleep 1; echo \"$x\" >" + got},
		map[string]any{"keys": []any{"h", "i", "space", "!", "enter"}},
		map[string]any{"type": "test -s " + got + " && echo ok >" + after},
	}})
	if err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(got); string(b) != "hi !\n" {
		t.Errorf("the program read %q", b)
	}
	if b, _ := os.ReadFile(after); string(b) != "ok\n" {
		t.Errorf("the typed line ran before the prompt returned: %q", b)
	}
}
