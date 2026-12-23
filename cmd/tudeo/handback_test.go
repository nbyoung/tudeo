package main

import (
	"bytes"
	"context"
	"image"
	"image/draw"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"regexp"
	"runtime"
	"slices"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/nbyoung/tudeo/internal/config"
	"github.com/nbyoung/tudeo/internal/cut"
	"github.com/nbyoung/tudeo/internal/doctor"
	"github.com/nbyoung/tudeo/internal/lang"
	"github.com/nbyoung/tudeo/internal/scene"
	"github.com/nbyoung/tudeo/internal/theme"
	"github.com/nbyoung/tudeo/internal/workspace"
	"gopkg.in/yaml.v3"
)

// repoFile reads a file of the repository, by its path from cmd/tudeo, before any test changes directory.
func repoFile(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func needCut(t *testing.T, more ...string) {
	t.Helper()
	for _, tool := range append([]string{"ffmpeg", "ffprobe"}, more...) {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skip(tool + " is absent")
		}
	}
}

// buildTudeo builds the executable into a directory of its own and returns the directory.
func buildTudeo(t *testing.T) string {
	t.Helper()
	bin := t.TempDir()
	if out, err := exec.Command("go", "build", "-o", filepath.Join(bin, "tudeo"), ".").CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}
	return bin
}

// cutConfig names the fake synthesiser in a configuration of the test's own, with the machine's browser where its
// configuration names one.
func cutConfig(t *testing.T) {
	t.Helper()
	synth, err := filepath.Abs("../../testdata/fake-synth.sh")
	if err != nil {
		t.Fatal(err)
	}
	text := "synth: " + synth + " {out}\nvoices_dir: /nonexistent\ndefault_voice: v\n"
	if machine, _, err := config.Load(); err == nil && machine.Browser != "" {
		text += "browser: " + strconv.Quote(machine.Browser) + "\n"
	}
	cfg := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(cfg, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("TUDEO_CONFIG", cfg)
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
}

// tudeoMust runs a command that must succeed and returns its two outputs.
func tudeoMust(t *testing.T, args ...string) (string, string) {
	t.Helper()
	var out, errb bytes.Buffer
	if code := run(args, &out, &errb); code != 0 {
		t.Fatalf("tudeo %v: %d\n%s%s", args, code, out.String(), errb.String())
	}
	return out.String(), errb.String()
}

func pixels(t *testing.T, path string) *image.RGBA {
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
	out := image.NewRGBA(img.Bounds())
	draw.Draw(out, out.Bounds(), img, img.Bounds().Min, draw.Src)
	return out
}

var shBlockRe = regexp.MustCompile("(?ms)^( *)```sh\n(.*?)^ *```$")

// T13 (1caa): the hand-back's commands, taken from a composed brief and run under sh, write one still of the whole
// frame for each raised scene, the frame at the middle of the scene's place in the cut.
func TestHandBackStills(t *testing.T) {
	needCut(t, "go", "awk", "sh", "dd")
	bin := buildTudeo(t)
	cutConfig(t)
	root := t.TempDir()
	bput(t, root, "programme.yaml", "programme: demo\nlanguage: 1\n")
	// Fifteen characters a second: each narration's length and hold are whole tenths, so the report's lengths are exact.
	piece := "piece: t13\nscenes:\n"
	for i, id := range []string{"first", "middle", "last"} {
		piece += "  - { id: " + id + ", form: text, fidelity: rendered, visual: { heading: " + id + " }, narration: \"" +
			strings.Repeat("a", 15*(i+1)) + "\" }\n"
	}
	bput(t, root, "pieces/t13.yaml", piece)
	t.Chdir(root)
	brief, _ := tudeoMust(t, "brief", "refine", "pieces/t13.yaml", "first", "last")
	m := shBlockRe.FindStringSubmatch(brief)
	if m == nil {
		t.Fatal("the brief holds no commands")
	}
	script := strings.ReplaceAll("\n"+m[2], "\n"+m[1], "\n")
	// FFmpeg reads its standard input for keys, and some builds take a byte of it even from a short run, which in the
	// commands' loop is the next scene's id. This ffmpeg takes that byte on every host, unless -nostdin tells it not to.
	real, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Fatal(err)
	}
	greedy := "#!/bin/sh\ncase \" $* \" in *\" -nostdin \"*) ;; *) dd bs=1 count=1 >/dev/null 2>&1 ;; esac\nexec '" + real + "' \"$@\"\n"
	if err := os.WriteFile(filepath.Join(bin, "ffmpeg"), []byte(greedy), 0o755); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("sh", "-c", script)
	cmd.Env = append(os.Environ(), "PATH="+bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s\n%s", err, out, script)
	}
	got, _ := filepath.Glob("cuts/refine/t13/*.png")
	sort.Strings(got)
	if want := []string{"cuts/refine/t13/first.png", "cuts/refine/t13/last.png"}; !slices.Equal(got, want) {
		t.Fatalf("stills %v", got)
	}

	// The placements of the same cut, from its cache.
	cfg, _, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	ws, err := workspace.Find("pieces/t13.yaml", root)
	if err != nil {
		t.Fatal(err)
	}
	p, _ := lang.ReadPiece("pieces/t13.yaml", []byte(piece))
	res, err := cut.Run(context.Background(), p, ws, cut.Options{Config: cfg})
	if err != nil || res.Rendered != 0 {
		t.Fatalf("the cut is not the cache's: %v, %d rendered", err, res.Rendered)
	}
	seen := map[string]*image.RGBA{}
	for _, pl := range res.Scenes {
		if pl.ID == "middle" {
			continue
		}
		if pl.Hold%(100*time.Millisecond) != 0 {
			t.Fatalf("%s holds %v, which the report rounds", pl.ID, pl.Hold)
		}
		want := filepath.Join(t.TempDir(), "want.png")
		at := strconv.FormatFloat((pl.Start + pl.Hold/2).Seconds(), 'f', 3, 64)
		if out, err := exec.Command("ffmpeg", "-v", "error", "-y", "-ss", at, "-i", res.Path, "-frames:v", "1", "-update", "1",
			want).CombinedOutput(); err != nil {
			t.Fatalf("%v\n%s", err, out)
		}
		still := pixels(t, "cuts/refine/t13/"+pl.ID+".png")
		if still.Bounds() != image.Rect(0, 0, 1920, 1080) {
			t.Errorf("%s is %v", pl.ID, still.Bounds())
		}
		if !bytes.Equal(still.Pix, pixels(t, want).Pix) {
			t.Errorf("%s is not the frame at %ss", pl.ID, at)
		}
		seen[pl.ID] = still
	}
	if len(seen) != 2 || bytes.Equal(seen["first"].Pix, seen["last"].Pix) {
		t.Error("the stills do not tell the scenes apart")
	}
}

// refinement is what differs between a piece and its revision, as D11 permits it.
type refinement struct {
	raised []string
}

// permitted compares a piece with a revision and returns every difference that D11 does not permit.
func permitted(before, after string, r refinement) (bad []string) {
	decode := func(s string) (m map[string]any) {
		if err := yaml.Unmarshal([]byte(s), &m); err != nil {
			bad = append(bad, err.Error())
		}
		return m
	}
	a, b := decode(before), decode(after)
	note := func(s string) { bad = append(bad, s) }
	for k := range b {
		if _, ok := a[k]; !ok {
			note("a new key " + k)
		}
	}
	for k, v := range a {
		if k != "scenes" && k != "open" && !reflect.DeepEqual(v, b[k]) {
			note(k + " changed")
		}
	}
	was, _ := a["open"].([]any)
	is, _ := b["open"].([]any)
	if len(is) < len(was) || !reflect.DeepEqual(was, is[:len(was)]) {
		note("open lost or changed an item")
	} else {
		label := regexp.MustCompile(`^(Staged|Differs|Wanted|Unclear|Not raised)\. `)
		for _, x := range is[len(was):] {
			if s, _ := x.(string); !label.MatchString(s) {
				note("open gained an item without a label")
			}
		}
	}
	for _, line := range strings.Split(before, "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), "#") && !strings.Contains(after, line) {
			note("a comment is gone: " + line)
		}
	}
	old, _ := a["scenes"].([]any)
	neu, _ := b["scenes"].([]any)
	if len(old) != len(neu) {
		return append(bad, "the number of scenes changed")
	}
	for i := range old {
		o, n := old[i].(map[string]any), neu[i].(map[string]any)
		id, _ := o["id"].(string)
		if !slices.Contains(r.raised, id) {
			if !reflect.DeepEqual(o, n) {
				note(id + ": a scene that was not chosen changed")
			}
			continue
		}
		if n["fidelity"] != "rendered" || n["prompt"] != "refine/3" {
			note(id + ": not marked as raised")
		}
		for k := range n {
			if _, ok := o[k]; !ok && k != "fidelity" && k != "prompt" {
				note(id + ": a new key " + k)
			}
		}
		for k, v := range o {
			if k != "fidelity" && k != "prompt" && k != "visual" && !reflect.DeepEqual(v, n[k]) {
				note(id + ": " + k + " changed")
			}
		}
		ov, _ := o["visual"].(map[string]any)
		nv, _ := n["visual"].(map[string]any)
		for k := range nv {
			if _, ok := ov[k]; !ok && !slices.Contains([]string{"session", "source", "serve", "url"}, k) {
				note(id + ": the visual gains " + k)
			}
		}
		for k, v := range ov {
			if k != "steps" {
				if !reflect.DeepEqual(v, nv[k]) {
					note(id + ": visual." + k + " changed")
				}
				continue
			}
			want, _ := v.([]any)
			got, _ := nv[k].([]any)
			j := 0
			for _, s := range got {
				switch {
				case j < len(want) && reflect.DeepEqual(s, want[j]):
					j++
				case s.(map[string]any)["wait"] == nil:
					note(id + ": a step other than a wait is new")
				}
			}
			if j != len(want) {
				note(id + ": a step is gone or changed")
			}
		}
	}
	return bad
}

// briefWarnings are the two fallback warnings in the words the brief quotes, as patterns.
func briefWarnings(t *testing.T, brief string) (failed, unavailable *regexp.Regexp) {
	t.Helper()
	flat := strings.Join(strings.Fields(brief), " ")
	pattern := func(start string) *regexp.Regexp {
		_, rest, ok := strings.Cut(flat, "`"+start)
		quoted, _, ok2 := strings.Cut(rest, "`")
		if !ok || !ok2 {
			t.Fatalf("the brief quotes no warning starting %q", start)
		}
		p := regexp.QuoteMeta(start + quoted)
		for _, hole := range []string{"<id>", "<name>", "<form>", "<f>"} {
			p = strings.ReplaceAll(p, regexp.QuoteMeta(hole), "("+`[^ "]+`+")")
		}
		return regexp.MustCompile(strings.ReplaceAll(p, regexp.QuoteMeta("(…)"), `\((?s:.*?)\)`))
	}
	return pattern(`scene "<id>": renderer`), pattern("renderer <name> is unavailable")
}

// T14 (1caa): a revision written by the brief's rules passes tudeo check with no finding and differs from the piece
// only as D11 permits; its cut delivers rendered fidelity wherever the host can, and the proxy card with the warnings
// that the brief quotes wherever it cannot.
func TestRoundTrip(t *testing.T) {
	needCut(t, "dot", "go")
	tudeo := filepath.Join(buildTudeo(t), "tudeo")
	before := repoFile(t, "../../internal/brief/testdata/t1.piece.yaml")
	after := repoFile(t, "../../internal/brief/testdata/t1.revised.yaml")
	raised := []string{"title", "listing", "record", "gate-row", "front-ends"}
	forms := map[string]string{"title": "text", "listing": "terminal-static", "record": "terminal-interactive",
		"gate-row": "vector", "front-ends": "screen-capture"}
	if bad := permitted(before, after, refinement{raised}); len(bad) > 0 {
		t.Fatal(bad)
	}
	for _, c := range [][2]string{{"narration: A run.", "narration: Another run."}, {"type: tablo status", "type: tablo list"},
		{"heading: Gates, ", "heading: Gate, "}, {"# The run shows", "# The run hides"}, {"  - \"Staged. ", "  - \"Also. "},
		{"form: photograph, ", "form: photograph, fidelity: rendered, "}} {
		if len(permitted(before, strings.Replace(after, c[0], c[1], 1), refinement{raised})) == 0 {
			t.Errorf("the comparison permits %q", c[1])
		}
	}

	cutConfig(t)
	root := t.TempDir()
	bput(t, root, "programme.yaml", "programme: demo\nlanguage: 1\nbrand: demo\n")
	bput(t, root, "motifs/demo.brand.yaml", briefBrand)
	bput(t, root, "motifs/calm.theme.yaml", "theme: calm\nbrand: demo\n")
	bput(t, root, "series/s.yaml", "series: s\ntitle: S\ntheme: calm\npieces: [t1]\n")
	bput(t, root, "pieces/t1.yaml", before)
	t.Chdir(root)
	brief, _ := tudeoMust(t, "brief", "refine", "pieces/t1.yaml", raised[0], raised[1], raised[2], raised[3], raised[4])
	failed, unavailable := briefWarnings(t, brief)
	bput(t, root, "pieces/t1.yaml", after)
	bput(t, root, "pieces/diagrams/gate-row.dot", "digraph { rankdir=LR; mockup -> function }\n")
	out, errb := tudeoMust(t, "check", "--offline", "pieces/t1.yaml")
	for _, s := range []string{": error: ", ": warning: ", ": drift: "} {
		if strings.Contains(out+errb, s) {
			t.Errorf("tudeo check:\n%s%s", out, errb)
		}
	}

	// runs reports whether the form's renderer above proxy passes its probe on this host.
	runs := func(form string) bool {
		env, done, err := doctor.ProbeEnv(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		defer done()
		env.Theme = theme.Default()
		r := scene.Renderers(form)[0]
		pr, ok := r.(scene.Prober)
		return !ok || pr.Probe(context.Background(), env) == nil
	}
	// delivered reads each raised scene's fidelity from the cut's warnings, as D16 tells the agent to.
	delivered := func() (fell map[string]string) {
		// A process of its own, since a renderer keeps what its probe found for as long as its process lives.
		var errb bytes.Buffer
		cmd := exec.Command(tudeo, "cut", "pieces/t1.yaml", "--fresh")
		cmd.Stderr = &errb
		if err := cmd.Run(); err != nil {
			t.Fatalf("tudeo cut: %v\n%s", err, errb.String())
		}
		// A warning's reason may run over several lines, as a browser's stack trace does, so the patterns read the whole
		// output and not one line of it.
		said := errb.String()
		fell = map[string]string{}
		for _, m := range failed.FindAllStringSubmatch(said, -1) {
			fell[m[1]] = "failed"
		}
		for _, m := range unavailable.FindAllStringSubmatch(said, -1) {
			for id, f := range forms {
				if f == m[2] && m[3] == "proxy" {
					fell[id] = "unavailable"
				}
			}
		}
		rest := unavailable.ReplaceAllString(failed.ReplaceAllString(said, ""), "")
		for _, line := range strings.Split(rest, "\n") {
			if strings.Contains(line, "proxy card") || strings.Contains(line, "is unavailable") {
				t.Errorf("a fallback in other words: %s", line)
			}
		}
		t.Logf("fell to proxy: %v", fell)
		return fell
	}
	fell := delivered()
	for _, id := range raised {
		form := forms[id]
		switch {
		case !runs(form):
			if fell[id] != "unavailable" {
				t.Errorf("%s: the probe fails, and the cut says %q", id, fell[id])
			}
		case form == "screen-capture":
			// A browser may answer its probe and still draw nothing, as one without its sandbox does.
			if fell[id] == "unavailable" {
				t.Errorf("%s: the probe passes, and the cut says unavailable", id)
			}
		case form == "terminal-interactive" || form == "terminal-static":
			if fell[id] != "" {
				t.Errorf("%s: the probe passes, and the scene fell back: %s", id, fell[id])
			}
		default: // text and vector render on CI too
			if fell[id] != "" {
				t.Errorf("%s: fell back: %s", id, fell[id])
			}
		}
	}

	bput(t, root, "pieces/diagrams/gate-row.dot", "digraph {\n  a -> \n")
	if fell := delivered(); fell["gate-row"] != "failed" {
		t.Errorf("a DOT syntax error: %v", fell)
	}
	bput(t, root, "pieces/diagrams/gate-row.dot", "digraph { a }\n")
	if runtime.GOOS != "windows" {
		broken := filepath.Join(t.TempDir(), "chromium")
		script := "#!/bin/sh\n[ \"$1\" = --version ] && { echo Chromium 1; exit 0; }\n" +
			"printf 'No usable sandbox! (see the notes)\\n#0 0x1\\n[end of stack trace]\\n' >&2\nexit 1\n"
		if err := os.WriteFile(broken, []byte(script), 0o755); err != nil {
			t.Fatal(err)
		}
		cfg := os.Getenv("TUDEO_CONFIG")
		text := repoFile(t, cfg)
		if i := strings.Index(text, "browser: "); i >= 0 {
			text = text[:i]
		}
		other := filepath.Join(t.TempDir(), "config.yaml")
		if err := os.WriteFile(other, []byte(text+"browser: "+strconv.Quote(broken)+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		t.Setenv("TUDEO_CONFIG", other)
		if fell := delivered(); fell["front-ends"] != "failed" {
			t.Errorf("a browser that draws nothing: %v", fell)
		}
		t.Setenv("TUDEO_CONFIG", cfg)
	}
	path := t.TempDir()
	for _, tool := range []string{"ffmpeg", "ffprobe", "dot", "sh", "wc", "tr", "awk", "python3", "mkdir"} {
		if p, err := exec.LookPath(tool); err == nil {
			if err := os.Symlink(p, filepath.Join(path, tool)); err != nil {
				t.Fatal(err)
			}
		}
	}
	t.Setenv("PATH", path)
	if fell := delivered(); fell["listing"] != "unavailable" || fell["record"] != "unavailable" {
		t.Errorf("without vhs: %v", fell)
	}
}
