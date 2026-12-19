package cut

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	_ "github.com/nbyoung/tudeo/internal/theme/swatch"
)

func copyTheme(t *testing.T, to string) {
	t.Helper()
	from := "../../testdata/theme"
	filepath.Walk(from, func(p string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() {
			return err
		}
		rel, _ := filepath.Rel(from, p)
		b, _ := os.ReadFile(p)
		dst := filepath.Join(to, rel)
		os.MkdirAll(filepath.Dir(dst), 0o755)
		return os.WriteFile(dst, b, 0o644)
	})
}

const themed = `piece: p-calm
series: calm
voice: test-voice
pad: 0.3s
scenes:
  - id: plain
    form: text
    visual: { heading: Plain }
    narration: "Proxy scene one."
  - id: swatch
    form: theme-swatch
    fidelity: rendered
    visual: { title: Swatch }
    narration: "Themed scene two."
  - id: swatch2
    form: theme-swatch
    fidelity: rendered
    visual: { title: Another }
    narration: "Themed scene three."
`

// A theme change draws exactly the themed scenes again; a proxy scene stays cached (S5, S13).
func TestThemeChangeRerendersThemedScenes(t *testing.T) {
	e := newEnv(t)
	copyTheme(t, e.dir)
	r := e.must(themed, Options{})
	if r.Rendered != 3 {
		t.Fatalf("cold %+v", r)
	}
	if r = e.must(themed, Options{}); r.Rendered != 0 || r.Cached != 3 {
		t.Errorf("same %+v", r)
	}
	p := filepath.Join(e.dir, "motifs/acme.brand.yaml")
	data, _ := os.ReadFile(p)
	os.WriteFile(p, []byte(strings.Replace(string(data), "#0B3C5D", "#0B3C5E", 1)), 0o644)
	if r = e.must(themed, Options{}); r.Rendered != 2 || r.Cached != 1 {
		t.Errorf("a changed colour: %+v", r)
	}
	// A theme file's change that leaves every resolved value alone still changes the digest: it reads the files.
	// A change to another series' theme costs this piece nothing.
	p = filepath.Join(e.dir, "motifs/murky.theme.yaml")
	data, _ = os.ReadFile(p)
	os.WriteFile(p, []byte(strings.Replace(string(data), "heading: ink", "heading: moss", 1)), 0o644)
	if r = e.must(themed, Options{}); r.Rendered != 0 {
		t.Errorf("another series' theme: %+v", r)
	}
}

func TestSwatchDrawsUnderTheTheme(t *testing.T) {
	e := newEnv(t)
	copyTheme(t, e.dir)
	sixSeconds(e)
	r := e.must(themed, Options{})
	got := grab(t, r.Path, 9, "40:40:10:10")                                                                               // the stage's corner holds the theme's background
	if rr, gg, bb, flat := isFlat(got); !flat || abs(int(rr)-0xf4) > 6 || abs(int(gg)-0xf1) > 6 || abs(int(bb)-0xea) > 6 { // H.264 rounds colours
		t.Errorf("corner is %02x%02x%02x flat=%v, want the calm theme's chalk", rr, gg, bb, flat)
	}
}

func TestContrastWarningInCut(t *testing.T) {
	e := newEnv(t)
	copyTheme(t, e.dir)
	r := e.must(strings.Replace(themed, "series: calm", "series: murky", 1), Options{})
	found := false
	for _, w := range r.Warnings {
		if strings.Contains(w.Msg, "below the high floor") && strings.HasSuffix(w.File, "murky.theme.yaml") {
			found = true
		}
	}
	if !found {
		t.Errorf("no contrast warning: %v", r.Warnings)
	}
	if r.Rendered != 3 {
		t.Errorf("the pair does not draw as chosen: %+v", r)
	}
}
