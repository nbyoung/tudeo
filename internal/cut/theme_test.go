package cut

import (
	"context"
	"errors"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"testing"

	"github.com/nbyoung/tudeo/internal/lang"
	"github.com/nbyoung/tudeo/internal/scene"
	"github.com/nbyoung/tudeo/internal/workspace"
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

// themeRenderer is the test renderer of a test form (D16). It reads env.Theme and draws Background on the left half of
// the frame and Text on the right.
type themeRenderer struct {
	fail bool

	mu       sync.Mutex
	nilSeen  int // calls that saw no theme
	calls    int
	digests  map[string]bool
	renders  int
	fallback bool
}

func (r *themeRenderer) Name() string { return "zz-theme/1" }

func (r *themeRenderer) Check(s scene.Scene) []string {
	var out []string
	for k := range s.Visual {
		if k != "n" {
			out = append(out, k)
		}
	}
	return out
}

func (r *themeRenderer) saw(env scene.Env) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.calls++
	if env.Theme == nil {
		r.nilSeen++
		return
	}
	if r.digests == nil {
		r.digests = map[string]bool{}
	}
	r.digests[env.Theme.Digest] = true
}

func (r *themeRenderer) Probe(_ context.Context, env scene.Env) error { r.saw(env); return nil }

func (r *themeRenderer) Key(_ context.Context, _ scene.Scene, env scene.Env) (string, error) {
	r.saw(env)
	return "k", nil
}

func (r *themeRenderer) Render(_ context.Context, _ scene.Scene, env scene.Env) (scene.Output, error) {
	r.saw(env)
	r.mu.Lock()
	r.renders++
	r.mu.Unlock()
	if r.fail {
		return scene.Output{}, errors.New("the tool is missing")
	}
	img := image.NewRGBA(image.Rect(0, 0, 1920, 1080))
	bg, tx := env.Theme.Background.RGBA(), env.Theme.Text.RGBA()
	for y := 0; y < 1080; y++ {
		for x := 0; x < 1920; x++ {
			var c color.RGBA = bg
			if x >= 960 {
				c = tx
			}
			img.SetRGBA(x, y, c)
		}
	}
	path := filepath.Join(env.Work, "card.png")
	f, err := os.Create(path)
	if err != nil {
		return scene.Output{}, err
	}
	defer f.Close()
	return scene.Output{Path: path}, png.Encode(f, img)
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
  - id: styled
    form: zz-theme
    fidelity: rendered
    visual: { n: 1 }
    narration: "Themed scene two."
  - id: styled2
    form: zz-theme
    fidelity: rendered
    visual: { n: 2 }
    narration: "Themed scene three."
`

func themeEnv(t *testing.T) (*env, *themeRenderer) {
	e := newEnv(t)
	copyTheme(t, e.dir)
	tr := &themeRenderer{}
	register(t, "zz-theme", scene.Rendered, tr)
	return e, tr
}

func edit(t *testing.T, path, old, new string) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil || !strings.Contains(string(data), old) {
		t.Fatalf("%s lacks %q (%v)", path, old, err)
	}
	if err := os.WriteFile(path, []byte(strings.Replace(string(data), old, new, 1)), 0o644); err != nil {
		t.Fatal(err)
	}
}

// T17: for each fixture theme, the theme lines the cut prints before it stops on an empty PATH equal the lines tudeo
// check prints for the theme file, less the schema's.
func TestT17CutAndCheckAgree(t *testing.T) {
	dir := t.TempDir()
	copyTheme(t, dir)
	for _, p := range []string{"p-calm", "p-murky"} {
		os.MkdirAll(filepath.Join(dir, "pieces"), 0o755)
		os.WriteFile(filepath.Join(dir, "pieces", p+".yaml"), []byte("piece: "+p+"\nscenes:\n  - {id: a, form: text, narration: Hi.}\n"), 0o644)
	}
	rep, err := lang.Check(context.Background(), dir, lang.Options{Offline: true})
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"calm", "murky"} {
		file := filepath.ToSlash(filepath.Join(dir, "motifs", name+".theme.yaml"))
		var want []string
		for _, f := range rep.Findings {
			if f.File == file && !strings.Contains(f.Msg, "unknown field") { // the schema's
				want = append(want, f.String())
			}
		}
		t.Setenv("PATH", "")
		e := &env{t: t, dir: dir, out: filepath.Join(t.TempDir(), "out"), cfg: testConfig(t), ws: workspace.Workspace{Root: dir}}
		r, err := e.cut("piece: p-"+name+"\nseries: "+name+"\nvoice: v\nscenes:\n  - {id: a, form: text, narration: Hi.}\n", Options{})
		if err == nil {
			t.Fatalf("%s: the cut did not stop", name)
		}
		var got []string
		for _, w := range r.Warnings {
			if filepath.ToSlash(w.File) == file {
				got = append(got, lang.Finding{File: filepath.ToSlash(w.File), Line: w.Line, Col: w.Col, Sev: lang.Warning, Msg: w.Msg}.String())
			}
		}
		sort.Strings(want)
		sort.Strings(got)
		if strings.Join(got, "\n") != strings.Join(want, "\n") {
			t.Errorf("%s: the cut prints\n%s\nthe check prints\n%s", name, strings.Join(got, "\n"), strings.Join(want, "\n"))
		}
		if name == "murky" && len(got) == 0 {
			t.Error("murky draws no finding")
		}
	}
}

// T20: Env.Theme is never nil in Probe, Key and Render, for a piece in no series, a series without a theme and a missing
// theme file.
func TestT20ThemeNeverNil(t *testing.T) {
	e, tr := themeEnv(t)
	write := func(rel, body string) { os.WriteFile(filepath.Join(e.dir, rel), []byte(body), 0o644) }
	write("series/bare.yaml", "series: bare\npieces: []\n")
	write("series/lost.yaml", "series: lost\ntheme: gone\npieces: []\n")
	for _, series := range []string{"", "series: bare\n", "series: lost\n"} {
		yaml := "piece: nil-" + strings.TrimSpace(strings.NewReplacer("series: ", "", "\n", "").Replace(series)) + "\nvoice: test-voice\n" + series +
			"scenes:\n  - id: a\n    form: zz-theme\n    fidelity: rendered\n    visual: { n: 1 }\n    narration: Hello there.\n"
		e.must(yaml, Options{})
	}
	if tr.calls == 0 || tr.nilSeen != 0 {
		t.Errorf("%d calls, %d without a theme", tr.calls, tr.nilSeen)
	}
	if len(tr.digests) != 1 { // all three cuts took the default theme
		t.Errorf("digests %v", tr.digests)
	}
}

func rendered(t *testing.T, e *env, y string) Result {
	t.Helper()
	return e.must(y, Options{})
}

// T21: a theme edit re-renders exactly the styled scenes.
func TestT21ThemeEditRerendersStyledScenes(t *testing.T) {
	e, _ := themeEnv(t)
	brand := filepath.Join(e.dir, "motifs/acme.brand.yaml")
	edit(t, brand, "haze:   '#9AA0A8'", "haze:   '#9AA0A8'\n  deep:   '#0B3C5D'")
	os.WriteFile(filepath.Join(e.dir, "motifs/calm2.theme.yaml"), []byte(strings.Replace(mustRead(t, filepath.Join(e.dir, "motifs/calm.theme.yaml")),
		"theme: calm\n", "theme: calm2\n", 1)), 0o644)
	edit(t, filepath.Join(e.dir, "motifs/calm2.theme.yaml"), "heading: lagoon", "heading: deep")
	os.WriteFile(filepath.Join(e.dir, "series/calm2.yaml"), []byte("series: calm2\ntheme: calm2\npieces: []\n"), 0o644)
	if r := rendered(t, e, themed); r.Rendered != 3 {
		t.Fatalf("cold %+v", r)
	}
	if r := rendered(t, e, themed); r.Rendered != 0 || r.Cached != 3 {
		t.Errorf("same %+v", r)
	}
	// A brand colour that a slot names.
	edit(t, brand, "#E8743B", "#E8743C")
	if r := rendered(t, e, themed); r.Rendered != 2 || r.Cached != 1 {
		t.Errorf("a changed colour: %+v", r)
	}
	// An unused brand colour, a comment, a slot's other name for the same colour.
	edit(t, brand, "#3B6E4F", "#3B6E50")
	edit(t, brand, "ink:    '#101114'", "ink:    '#101114' # edited")
	if r := rendered(t, e, themed); r.Rendered != 0 {
		t.Errorf("an unused colour or a comment: %+v", r)
	}
	if r := rendered(t, e, themed); r.Rendered != 0 {
		t.Errorf("again: %+v", r)
	}
	// A second series whose theme resolves alike.
	if r := rendered(t, e, strings.Replace(themed, "series: calm", "series: calm2", 1)); r.Rendered != 0 || r.Cached != 3 {
		t.Errorf("a second series: %+v", r)
	}
}

func mustRead(t *testing.T, p string) string {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// T22: the theme's findings print once per cut, at their positions, and a pair below the floor draws as chosen.
func TestT22FindingsOncePerCut(t *testing.T) {
	e, _ := themeEnv(t)
	sixSeconds(e)
	murky := strings.Replace(themed, "series: calm", "series: murky", 1)
	count := func(r Result) (n int) {
		for _, w := range r.Warnings {
			if strings.HasSuffix(w.File, "murky.theme.yaml") && strings.Contains(w.Msg, "below the high floor") {
				if w.Line == 5 && w.Col == 7 {
					n++
				}
			}
		}
		return n
	}
	r := rendered(t, e, murky)
	if n := count(r); n != 2 {
		t.Errorf("three scenes: %d findings at 5:7\n%v", n, r.Warnings)
	}
	total := 0
	for _, w := range r.Warnings {
		if strings.HasSuffix(w.File, "murky.theme.yaml") {
			total++
		}
	}
	if total != 8 {
		t.Errorf("%d findings of the theme file, want 8", total)
	}
	// The frame holds Background on the left and Text on the right, as chosen.
	near := func(got []byte, hex string) {
		t.Helper()
		var w [3]int
		for i := range w {
			w[i] = int(hex2(hex[2*i : 2*i+2]))
		}
		rr, gg, bb, flat := isFlat(got)
		if !flat || abs(int(rr)-w[0]) > 6 || abs(int(gg)-w[1]) > 6 || abs(int(bb)-w[2]) > 6 {
			t.Errorf("%02x%02x%02x flat=%v, want %s", rr, gg, bb, flat, hex)
		}
	}
	near(grab(t, r.Path, 9, "40:40:10:10"), "9aa0a8")
	near(grab(t, r.Path, 9, "40:40:1860:10"), "8a9099")
	// A piece of proxy scenes alone prints them once as well.
	proxyOnly := "piece: p-proxy\nseries: murky\nvoice: test-voice\npad: 0.3s\nscenes:\n  - id: a\n    form: text\n    visual: { heading: A }\n    narration: Hi there.\n"
	if n := count(rendered(t, e, proxyOnly)); n != 2 {
		t.Errorf("proxy scenes alone: %d", n)
	}
}

func hex2(s string) byte {
	var v byte
	for _, c := range s {
		v <<= 4
		switch {
		case c >= 'a':
			v |= byte(c-'a') + 10
		default:
			v |= byte(c - '0')
		}
	}
	return v
}

// T23: the visual key holds the digest above proxy, none at proxy, and none for a scene that falls back to the proxy card.
func TestT23VisualKey(t *testing.T) {
	base := visualInput{ID: "a", Fidelity: "rendered", Form: "text", Renderer: "r/1", Delivers: "rendered", Fonts: "f"}
	with, without := base, base
	with.Theme = "0123456789abcdef"
	if visualKey(with) == visualKey(without) {
		t.Error("the digest leaves the key above proxy")
	}
	other := with
	other.Theme = "fedcba9876543210"
	if visualKey(with) == visualKey(other) {
		t.Error("a new digest leaves the key")
	}
	prox := without
	prox.Renderer, prox.Delivers = "proxy/1", "proxy"
	if visualKey(prox) != visualKey(prox) {
		t.Error("unstable")
	}
	// A scene whose renderer fails falls back to the proxy card, cached under the proxy's key: a theme edit leaves the
	// proxy visual where it is.
	e, tr := themeEnv(t)
	tr.fail = true
	yaml := "piece: fb\nseries: calm\nvoice: test-voice\npad: 0.3s\nscenes:\n  - id: a\n    form: zz-theme\n    fidelity: rendered\n    visual: { n: 1 }\n    narration: Hi there.\n"
	rendered(t, e, yaml)
	before := visuals(t, e)
	edit(t, filepath.Join(e.dir, "motifs/acme.brand.yaml"), "#E8743B", "#E8743C")
	rendered(t, e, yaml)
	after := visuals(t, e)
	if strings.Join(before, ",") != strings.Join(after, ",") {
		t.Errorf("the fallback card's visual changed with the theme:\n%v\n%v", before, after)
	}
}

func visuals(t *testing.T, e *env) []string {
	t.Helper()
	ents, err := os.ReadDir(filepath.Join(e.out, ".cache", "visuals"))
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, x := range ents {
		out = append(out, x.Name())
	}
	sort.Strings(out)
	return out
}
