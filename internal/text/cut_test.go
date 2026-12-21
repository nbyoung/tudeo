package text

import (
	"bytes"
	"context"
	"fmt"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nbyoung/tudeo/internal/config"
	"github.com/nbyoung/tudeo/internal/cut"
	"github.com/nbyoung/tudeo/internal/piece"
	"github.com/nbyoung/tudeo/internal/workspace"
)

// A workspace whose series draws the lockup: the brand names it, the theme asks for it (a214 D8).
func lockupWorkspace(t *testing.T) string {
	t.Helper()
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg is absent")
	}
	dir := t.TempDir()
	put := func(rel, body string) {
		p := filepath.Join(dir, rel)
		os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	copyFile := func(from, rel string) {
		b, err := os.ReadFile(from)
		if err != nil {
			t.Fatal(err)
		}
		put(rel, string(b))
	}
	copyFile("../../testdata/theme/programme.yaml", "programme.yaml")
	copyFile("../../testdata/theme/motifs/acme.brand.yaml", "motifs/acme.brand.yaml")
	copyFile("../../testdata/theme/motifs/calm.theme.yaml", "motifs/calm.theme.yaml")
	copyFile("../../testdata/theme/series/calm.yaml", "series/calm.yaml")
	copyFile("testdata/lockup-square.svg", "brand/lockup.svg")
	brand := filepath.Join(dir, "motifs/acme.brand.yaml")
	b, _ := os.ReadFile(brand)
	os.WriteFile(brand, append(b, "logo:\n  lockup: brand/lockup.svg\n"...), 0o644)
	th := filepath.Join(dir, "motifs/calm.theme.yaml")
	b, _ = os.ReadFile(th)
	os.WriteFile(th, []byte(strings.Replace(string(b), "logo: none", "logo: lockup", 1)), 0o644)
	return dir
}

type cutEnv struct {
	t   *testing.T
	dir string
	out string
	cfg config.Config
}

func newCutEnv(t *testing.T) *cutEnv {
	dir := lockupWorkspace(t)
	synth, err := filepath.Abs("../../testdata/fake-synth.sh")
	if err != nil {
		t.Fatal(err)
	}
	return &cutEnv{t, dir, filepath.Join(dir, "out"), config.Config{Synth: synth + " {out}", VoicesDir: "/voices", DefaultVoice: "test-voice"}}
}

// cards writes and cuts a piece of text cards with the given headings, one scene per heading, all narrated alike.
func (e *cutEnv) cards(heads ...string) cut.Result {
	e.t.Helper()
	var b strings.Builder
	b.WriteString("piece: p-calm\nseries: calm\nvoice: test-voice\npad: 0.3s\nscenes:\n")
	for _, h := range heads {
		fmt.Fprintf(&b, "  - id: %s\n    form: text\n    fidelity: rendered\n    visual: { heading: %s, subheading: Sub }\n    narration: \"Same words here.\"\n", h, h)
	}
	path := filepath.Join(e.dir, "piece.yaml")
	if err := os.WriteFile(path, []byte(b.String()), 0o644); err != nil {
		e.t.Fatal(err)
	}
	p, _, err := piece.Load(path)
	if err != nil {
		e.t.Fatal(err)
	}
	var logs bytes.Buffer
	r, err := cut.Run(context.Background(), p, workspace.Workspace{Root: e.dir}, cut.Options{Out: e.out, Config: e.cfg, Log: &logs, Jobs: 2})
	if err != nil {
		e.t.Fatalf("%v\n%s", err, logs.String())
	}
	return r
}

// carriesLockup reads the frame at the middle of scene i of n, equal scenes, from the cut, and reports a red pixel
// in the lockup's place.
func carriesLockup(t *testing.T, r cut.Result, i, n int) bool {
	t.Helper()
	at := r.Duration.Seconds() * (float64(i) + 0.5) / float64(n)
	out, err := exec.Command("ffmpeg", "-hide_banner", "-loglevel", "error", "-ss", fmt.Sprint(at), "-i", r.Path,
		"-frames:v", "1", "-f", "image2pipe", "-c:v", "png", "-").Output()
	if err != nil || len(out) == 0 {
		t.Fatal(err, len(out))
	}
	img, err := png.Decode(bytes.NewReader(out))
	if err != nil {
		t.Fatal(err)
	}
	for y := 0; y < 1080; y++ {
		for x := 100; x < 600; x++ {
			r, g, b, _ := img.At(x, y).RGBA()
			if r>>8 > 200 && g>>8 < 80 && b>>8 < 80 {
				return true
			}
		}
	}
	return false
}

// T17: the cut plans the bookend; a reordering renders only what the position changes; a theme edit renders all.
func TestCutBookends(t *testing.T) {
	e := newCutEnv(t)
	r := e.cards("alpha", "bravo", "charlie", "delta")
	if r.Rendered != 4 || len(r.Warnings) != 0 {
		t.Fatalf("cold: %+v", r)
	}
	for i, want := range []bool{true, false, false, true} {
		if got := carriesLockup(t, r, i, 4); got != want {
			t.Errorf("scene %d carries the lockup: %v, want %v", i, got, want)
		}
	}
	if r = e.cards("alpha", "charlie", "bravo", "delta"); r.Rendered != 0 || r.Cached != 4 {
		t.Errorf("a middle swap: %+v", r)
	}
	// A middle card first: it and the former first card render again; the last stays.
	if r = e.cards("charlie", "alpha", "bravo", "delta"); r.Rendered != 2 || r.Cached != 2 {
		t.Errorf("a card moved first: %+v", r)
	}
	for i, want := range []bool{true, false, false, true} {
		if got := carriesLockup(t, r, i, 4); got != want {
			t.Errorf("after the move, scene %d carries the lockup: %v, want %v", i, got, want)
		}
	}
	// A theme colour edit renders every scene.
	th := filepath.Join(e.dir, "motifs/calm.theme.yaml")
	b, _ := os.ReadFile(th)
	os.WriteFile(th, []byte(strings.Replace(string(b), "heading: lagoon", "heading: ember", 1)), 0o644)
	if r = e.cards("charlie", "alpha", "bravo", "delta"); r.Rendered != 4 {
		t.Errorf("a theme edit: %+v", r)
	}
	// A one-scene piece's scene is both bookends and draws one lockup.
	if r = e.cards("solo"); !carriesLockup(t, r, 0, 1) {
		t.Error("a one-scene piece draws no lockup")
	}
}

// T18: a cut that reuses a card whose lockup failed repeats the warning at the scene's current position.
func TestCutRepeatsLockupWarning(t *testing.T) {
	e := newCutEnv(t)
	os.Remove(filepath.Join(e.dir, "brand/lockup.svg"))
	count := func(r cut.Result) (lines []int) {
		for _, w := range r.Warnings {
			if strings.Contains(w.Msg, "does not load") {
				lines = append(lines, w.Line)
			}
		}
		return
	}
	r := e.cards("alpha", "bravo", "charlie")
	first := count(r)
	if len(first) != 2 {
		t.Fatalf("cold cut: %v", r.Warnings)
	}
	r = e.cards("alpha", "bravo", "charlie")
	if r.Rendered != 0 || len(count(r)) != 2 {
		t.Errorf("a cached cut: rendered %d, warnings %v", r.Rendered, r.Warnings)
	}
	// Inserting two cards between them moves the last card down; its cached frame repeats the warning at its new line.
	r = e.cards("alpha", "delta", "echo", "bravo", "charlie")
	if r.Rendered != 2 || r.Cached != 3 {
		t.Errorf("inserted: %+v", r)
	}
	// A warning sits at the scene's visual: five lines of header, five lines a scene.
	if got, want := count(r), []int{9, 9 + 5*4}; len(got) != 2 || got[0] != want[0] || got[1] != want[1] {
		t.Errorf("warnings at lines %v, want %v\n%v", got, want, r.Warnings)
	}
}
