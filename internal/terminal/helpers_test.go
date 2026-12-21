package terminal

import (
	"context"
	"fmt"
	"os/exec"
	"strings"
	"testing"

	"github.com/nbyoung/tudeo/internal/fonts"
	"github.com/nbyoung/tudeo/internal/media"
	_ "github.com/nbyoung/tudeo/internal/proxy"
	"github.com/nbyoung/tudeo/internal/scene"
	"github.com/nbyoung/tudeo/internal/theme"
)

func sc(form string, v map[string]any) scene.Scene {
	return scene.Scene{ID: "s1", Form: form, Visual: v}
}

// fixtureTheme is a neutral theme unlike the default: other colours, another margin.
func fixtureTheme() *theme.Theme {
	t := theme.Default()
	c := func(s string) theme.Colour { x, _ := theme.ParseColour(s); return x }
	t.Terminal.Background, t.Terminal.Text, t.Terminal.Prompt = c("#102030"), c("#e0e0d0"), c("#d08040")
	for i := range t.Terminal.ANSI {
		t.Terminal.ANSI[i] = c([]string{"#000001", "#cc0000", "#00cc00", "#cccc00", "#0000cc", "#cc00cc", "#00cccc", "#cccccc",
			"#111111", "#ff0000", "#00ff00", "#ffff00", "#0000ff", "#ff00ff", "#00ffff", "#ffffff"}[i])
	}
	t.Terminal.Stock = false
	t.Margin = 0.1
	return t
}

// needTools skips a test that runs VHS, naming the missing tool.
func needTools(t *testing.T) *media.FFmpeg {
	t.Helper()
	for _, tool := range []string{"vhs", "ffmpeg", "ffprobe"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skipf("%s is not on PATH", tool)
		}
	}
	ff, err := media.Probe(context.Background())
	if err != nil {
		t.Skip(err)
	}
	_, major, _, _, err := VHSVersion(context.Background(), "vhs")
	if err != nil || major < 2 {
		t.Skip("vhs 2.0 or later is not on PATH")
	}
	return ff
}

// testEnv returns an Env with installed fonts, a work directory and collected warnings.
func testEnv(t *testing.T, th *theme.Theme) (scene.Env, *[]string) {
	t.Helper()
	fs, err := fonts.Install(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	var warns []string
	if th == nil {
		th = theme.Default()
	}
	return scene.Env{Fonts: fs, Work: t.TempDir(), Theme: th, Warn: func(p, m string) { warns = append(warns, p+": "+m) }}, &warns
}

func lines(n, width int) []string {
	out := make([]string, n)
	for i := range out {
		out[i] = strings.Repeat("x", width)
	}
	return out
}

func fmtSscan(s string, n *int) (int, error) { return fmt.Sscan(strings.TrimSpace(s), n) }
