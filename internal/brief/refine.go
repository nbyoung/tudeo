package brief

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"text/template"
	"time"

	"github.com/nbyoung/tudeo/internal/config"
	"github.com/nbyoung/tudeo/internal/doctor"
	"github.com/nbyoung/tudeo/internal/lang"
	"github.com/nbyoung/tudeo/internal/piece"
	"github.com/nbyoung/tudeo/internal/scene"
	motif "github.com/nbyoung/tudeo/internal/theme"
	"github.com/nbyoung/tudeo/internal/workspace"
	"github.com/nbyoung/tudeo/internal/yamlx"
)

// Refine is the refinement prompt's version, which the brief's header names and each raised scene's `prompt` records
// (1caa M9).
const Refine = "refine/1"

const refineFirst = "# Refinement brief:"

// Direct is one `--direct SCENE=TEXT`: the producer's direction for a scene, stored nowhere but in the brief (M2).
type Direct struct{ Scene, Text string }

// RefineOptions govern one run of `tudeo brief refine`.
type RefineOptions struct {
	Scenes  []string         // the chosen scenes' ids as given; none lists the scenes and writes nothing (M1)
	Directs []Direct         // in the order given
	Out     string           // the brief's directory; "" for <root>/cuts/refine/<piece>
	Config  config.Config    // what a cut would read: media_root among it (D4)
	Tool    string           // tudeo's version, as `tudeo version` prints it
	Now     func() time.Time // the clock for the header's date; nil for time.Now
	Log     io.Writer        // the report (D18)
	// Probe asks one renderer whether it runs on this host; nil calls its Prober. Tests replace it.
	Probe func(ctx context.Context, r scene.Renderer, env scene.Env) error
}

// Reach is one scene's line of the listing, and its row in the brief (1caa M1, D4, D5).
type Reach struct {
	N        int // the scene's place in the piece, from 1
	ID, Form string
	Now      scene.Fidelity // the fidelity the piece requests
	Can      scene.Fidelity // the highest fidelity a renderer that runs on this host delivers
	Why      string         // the failed probe's message when Can is proxy for want of a tool; "" otherwise
	Need     string         // what the agent writes, by D5's table
	Refused  string         // why no brief can raise the scene (D5); "" when one can
	Runs     bool           // a cut at rendered fidelity runs the scene's commands (082b D10, 6ad6 M5)
}

// RefineResult is what one run did.
type RefineResult struct {
	Scenes   []Reach // every scene, in piece order
	Listing  string  // the listing, set when no scene is chosen; nothing is written then
	Dir      string  // the brief's directory, as displayed
	Brief    []byte  // the brief, also <Dir>/brief.md
	Lines    int
	Findings []lang.Finding // every warning the run gave, the piece's check included
}

// ErrScene reports a scene argument that names no scene of the piece.
var ErrScene = errors.New("no such scene")

// noFFmpeg is why every scene stays at proxy without ffmpeg (D4).
const noFFmpeg = "ffmpeg and ffprobe are needed for any cut"

type refScene struct {
	N           int
	ID, Form    string
	Now, Target string
	Task        string
}

type direction struct{ Scene, Quoted string }

type colourRow struct{ Name, Value string }

type refineView struct {
	Piece, Title, PieceFile, Prompt, Tool, Date string
	Total                                       int
	Chosen                                      []refScene
	Others                                      []string
	Directs                                     []direction
	Open                                        []string
	OpenFence                                   string
	Style                                       *Style
	StyleFence                                  string
	Theme, Ground, Panel, Text, BrandFile       string
	Floor, Margin                               string
	Brand                                       []colourRow
	Forms                                       []string
	Builder                                     string
}

// formOrder is the order of the prompt's form sections.
var formOrder = []string{"text", "terminal-static", "terminal-interactive", "vector", "screen-capture", "photograph", "video"}

// RunRefine lists the piece's scenes, or writes the refinement brief of the chosen ones. It reads no audit record (M8).
func RunRefine(ctx context.Context, root, pieceFile string, o RefineOptions) (RefineResult, error) {
	var res RefineResult
	if o.Now == nil {
		o.Now = time.Now
	}
	logf := func(format string, args ...any) {
		if o.Log != nil {
			fmt.Fprintf(o.Log, format+"\n", args...)
		}
	}
	rel, err := filepath.Rel(root, pieceFile)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return res, fmt.Errorf("%s is not a piece of the workspace", pieceFile)
	}
	rel = filepath.ToSlash(rel)
	p, warns, err := piece.Load(pieceFile)
	if err != nil {
		return res, err
	}
	for _, w := range warns {
		logf("%s", w)
	}
	data, err := os.ReadFile(pieceFile)
	if err != nil {
		return res, err
	}
	doc, _ := yamlx.Decode(pieceFile, data)
	if doc == nil {
		return res, fmt.Errorf("%s: the file holds no mapping", pieceFile)
	}
	pieceDir, err := filepath.Abs(filepath.Dir(pieceFile))
	if err != nil {
		return res, err
	}
	ws, err := workspace.Find(pieceFile, root)
	if err != nil {
		return res, err
	}
	ser, _ := ws.Series(p.Name, p.Series, workspace.Place{File: rel, Pos: p.Pos, SeriesPos: p.SeriesPos})
	env, done, err := probeEnv(ctx, ws, o.Config, p, ser)
	if err != nil {
		return res, err
	}
	defer done()
	probe := o.Probe
	if probe == nil {
		probe = callProber
	}
	res.Scenes = reaches(ctx, p, env, probe)
	if err := ctx.Err(); err != nil {
		return res, err
	}
	if env.FFmpeg == nil {
		f := lang.Finding{Sev: lang.Warning, Msg: noFFmpeg + "; tudeo doctor names them"}
		res.Findings = append(res.Findings, f)
		logf("tudeo: %s: %s", f.Sev, f.Msg)
	}

	if len(o.Scenes) == 0 {
		if len(o.Directs) > 0 {
			return res, fmt.Errorf("--direct names a scene to raise; name the scenes")
		}
		res.Listing = listing(p.Name, rel, res.Scenes)
		return res, nil
	}
	chosen := map[string]bool{}
	for _, id := range o.Scenes {
		if !slices.ContainsFunc(res.Scenes, func(s Reach) bool { return s.ID == id }) {
			return res, fmt.Errorf("%s holds no scene %q: %w", rel, id, ErrScene)
		}
		chosen[id] = true
	}
	v := &refineView{Piece: p.Name, Title: text(doc.Root, "title"), PieceFile: rel, Prompt: Refine, Tool: o.Tool,
		Date: o.Now().Format("2006-01-02"), Total: len(res.Scenes), Open: texts(yamlx.Value(doc.Root, "open"))}
	for _, d := range o.Directs {
		if !chosen[d.Scene] {
			return res, fmt.Errorf("--direct %s: the scene is not among those to raise: %w", d.Scene, ErrScene)
		}
		lines := strings.Split(strings.TrimSpace(d.Text), "\n")
		v.Directs = append(v.Directs, direction{d.Scene, "  > " + strings.Join(lines, "\n  > ")})
	}
	for i := range v.Open {
		v.Open[i] = strings.Join(strings.Fields(v.Open[i]), " ")
	}
	v.OpenFence = Fence(strings.Join(v.Open, "\n"))
	seen := map[string]bool{}
	var ids []string
	for _, r := range res.Scenes {
		if !chosen[r.ID] {
			v.Others = append(v.Others, r.ID)
			continue
		}
		s := refScene{N: r.N, ID: r.ID, Form: r.Form, Now: r.Now.String(), Target: "rendered", Task: r.Need}
		if r.Now > scene.Rendered {
			s.Target = "stays " + s.Now
		}
		if r.Refused != "" {
			s.Task = r.Refused
		}
		if r.Refused == "" && r.Can == scene.Proxy {
			f := lang.Finding{Sev: lang.Warning, Msg: fmt.Sprintf("scene %q stays at proxy on this host: %s; tudeo doctor names the tool", r.ID, r.Why)}
			res.Findings = append(res.Findings, f)
			logf("tudeo: %s: %s", f.Sev, f.Msg)
		}
		if r.Runs {
			logf("tudeo: %s runs commands when it is cut, in a throwaway directory that is no sandbox", r.ID)
		}
		seen[s.Form] = true
		ids = append(ids, s.ID)
		v.Chosen = append(v.Chosen, s)
	}
	for _, f := range formOrder {
		if seen[f] {
			v.Forms = append(v.Forms, f)
		}
	}
	if st, err := os.Stat(filepath.Join(pieceDir, builderName)); err == nil && !st.IsDir() {
		v.Builder = builderName
	}
	if err := house(root, rel, p, v, logf); err != nil {
		return res, err
	}
	b, err := composeRefine(v)
	if err != nil {
		return res, err
	}
	dir := Dir(root, "refine", p.Name, o.Out)
	if err := Replace(mustAbs(dir), refineFirst, func(tmp string) error {
		return os.WriteFile(filepath.Join(tmp, "brief.md"), b, 0o644)
	}); err != nil {
		return res, err
	}
	res.Dir, res.Brief = filepath.ToSlash(dir), b
	logf("tudeo: raising %d of %d scenes to rendered: %s", len(ids), len(res.Scenes), strings.Join(ids, ", "))
	logf("tudeo: the brief carries %d of %d form sections: %s", len(v.Forms), len(formOrder), strings.Join(v.Forms, ", "))
	logf("tudeo: brief written to %s: %d lines, prompt %s", filepath.ToSlash(filepath.Join(dir, "brief.md")),
		bytes.Count(b, []byte("\n")), Refine)
	return res, nil
}

// probeEnv returns the environment a cut of p would probe with: doctor.ProbeEnv's fonts, installed in a temporary
// directory, and its probed ffmpeg, nil when media.Probe fails (6e8c D15); then the piece's resolved theme, never
// nil (S5, a214 D11), and its media directory, "" when none resolves (S6). done removes the directory.
func probeEnv(ctx context.Context, ws workspace.Workspace, cfg config.Config, p *piece.Piece, s workspace.Series) (env scene.Env, done func(), err error) {
	env, done, err = doctor.ProbeEnv(ctx)
	if err != nil {
		return scene.Env{}, nil, err
	}
	env.Theme, _ = motif.Load(ws.Root, s.Theme, motif.Ref{File: s.File, Line: s.ThemePos.Line, Col: s.ThemePos.Col})
	env.Media, _ = ws.MediaDir(cfg.MediaRoot, p, s)
	return env, done, nil
}

// callProber asks a renderer that implements Prober whether it runs on this host; any other runs.
func callProber(ctx context.Context, r scene.Renderer, env scene.Env) error {
	if pr, ok := r.(scene.Prober); ok {
		return pr.Probe(ctx, env)
	}
	return nil
}

// reaches probes every renderer of the piece's forms once and gives each scene its reach (D4) and its need (D5).
// Without ffmpeg it probes nothing, since a probe may draw through it and no cut runs without it.
func reaches(ctx context.Context, p *piece.Piece, env scene.Env, probe func(context.Context, scene.Renderer, scene.Env) error) []Reach {
	pieceDir := filepath.Dir(p.File)
	probed := map[string]error{}
	if env.FFmpeg != nil {
		for _, sc := range p.Scenes {
			for _, r := range scene.Renderers(sc.Form) {
				if _, done := probed[r.Name()]; !done {
					probed[r.Name()] = probe(ctx, r, env)
				}
			}
		}
	}
	usable := func(r scene.Renderer) bool { return probed[r.Name()] == nil }
	var out []Reach
	for i, sc := range p.Scenes {
		now, _ := scene.ParseFidelity(sc.Fidelity)
		r := Reach{N: i + 1, ID: sc.ID, Form: sc.Form, Now: now}
		r.Need, r.Refused, r.Runs = needs(sc.Form, sc.Visual, pieceDir)
		if env.FFmpeg == nil {
			r.Can, r.Why = scene.Proxy, noFFmpeg
		} else {
			_, r.Can = scene.Lookup(sc.Form, scene.Final, usable)
			if r.Can == scene.Proxy {
				for _, x := range scene.Renderers(sc.Form) {
					if err := probed[x.Name()]; err != nil {
						r.Why = strings.Join(strings.Fields(err.Error()), " ")
						break
					}
				}
			}
		}
		out = append(out, r)
	}
	return out
}

// needs is D5's table: what the agent writes for a scene of a form, from the fields its visual block holds; why no
// brief can raise it, if none can; and whether a cut at rendered fidelity runs its commands.
func needs(form string, v map[string]any, pieceDir string) (need, refused string, runs bool) {
	has := func(k string) bool {
		switch x := v[k].(type) {
		case nil:
			return false
		case string:
			return x != ""
		case []any:
			return len(x) > 0
		}
		return true
	}
	switch form {
	case "text":
		switch {
		case has("points"):
			return "the list draws its own words", "", false
		case has("heading") || has("subheading"):
			return "the card draws its own words", "", false
		}
		return "", "the scene holds no words to draw; the producer writes its heading or points", false
	case "terminal-static":
		if has("lines") {
			return "the terminal draws its lines", "", false
		}
		return "", "the scene holds no lines; the producer writes them", false
	case "terminal-interactive":
		sess, _ := v["session"].(map[string]any)
		switch {
		case !has("steps"):
			return "", "the scene holds no steps; the producer writes its commands", true
		case sess["setup"] != nil && sess["setup"] != "":
			return "has a session; revise it only on a direction", "", true
		}
		return "needs a session that stages the run", "", true
	case "vector":
		name, _ := v["source"].(string)
		if name == "" {
			return "needs a diagram source", "", false
		}
		if st, err := os.Stat(filepath.Join(pieceDir, name)); err != nil || st.IsDir() {
			return "needs its diagram source " + name, "", false
		}
		return "draws " + name + "; revise it only on a direction", "", false
	case "screen-capture":
		if has("serve") && has("url") {
			return "has a serve command and a url; revise them only on a direction", "", true
		}
		if s, _ := v["url"].(string); !has("serve") {
			if u, err := url.Parse(s); err == nil && u.IsAbs() {
				return "draws its url", "", true
			}
		}
		return "needs a serve command and a url", "", true
	case "photograph", "video":
		return "", "no renderer of the form in this tudeo; d28b's implementation brings one", false
	}
	return "", "the form is not one of language 1's", false
}

// listing is D6's listing of a piece's scenes.
func listing(name, rel string, scenes []Reach) string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s (%s): %s\n", name, rel, plural(len(scenes), "scene"))
	idw, fw := 0, 0
	for _, s := range scenes {
		idw, fw = max(idw, len(s.ID)), max(fw, len(s.Form))
	}
	for _, s := range scenes {
		var reach, last string
		switch {
		case s.Refused != "":
			reach, last = "cannot rise", s.Refused
		case s.Can == scene.Proxy:
			reach, last = "stays at proxy", s.Why
		case s.Now >= s.Can:
			reach, last = "at "+s.Now.String()+" already", s.Need
		default:
			reach, last = "can reach "+s.Can.String(), s.Need
		}
		if s.Runs && s.Refused == "" && s.Can > scene.Proxy {
			last += "; runs commands"
		}
		fmt.Fprintf(&b, "%4d  %-*s  %-*s  %-8s  %-19s  %s\n", s.N, idw, s.ID, fw, s.Form, s.Now, reach, last)
	}
	fmt.Fprintf(&b, "raise scenes with: tudeo brief refine %s <scene>... [--direct SCENE=TEXT]... [--out DIR]\n", rel)
	return b.String()
}

// builderName is the builder of a series' demonstration repository, beside its pieces.
const builderName = "build-demo.sh"

// house fills the view's house style (M6) and the brand's colours, from the series and the programme.
func house(root, rel string, p *piece.Piece, v *refineView, logf func(string, ...any)) error {
	ws := workspace.Workspace{Root: root, Programme: true}
	ser, _ := ws.Series(p.Name, p.Series, workspace.Place{File: rel, Pos: p.Pos, SeriesPos: p.SeriesPos})
	seriesStyle := ""
	if ser.File != "" {
		if sf, ok := readSeriesFile(ser.File); ok {
			seriesStyle = sf.Style
		}
	}
	prog := readProgramme(root)
	sty, f := HouseStyle(root, seriesStyle, prog.Style)
	switch {
	case f != nil:
		logf("tudeo: %s: %s", f.Sev, f.Msg)
	case sty != nil:
		v.Style, v.StyleFence = sty, Fence(sty.Text)
	}
	th, fs := motif.Load(root, ser.Theme, motif.Ref{File: ser.File, Line: ser.ThemePos.Line, Col: ser.ThemePos.Col})
	for _, f := range fs {
		logf("tudeo: %s: %s: %s", lang.Warning, f.File, f.Msg)
	}
	v.Theme = th.Name
	if v.Theme == "" {
		v.Theme = "default"
	}
	v.Ground, v.Panel, v.Text = th.Background.Hex(), th.Panel.Hex(), th.Text.Hex()
	v.Floor = fmt.Sprintf("%g", th.Floor)
	v.Margin = fmt.Sprintf("%g", th.Margin*100)
	brand := th.Brand
	if brand == "" {
		if data, err := os.ReadFile(filepath.Join(root, "programme.yaml")); err == nil {
			if doc, _ := yamlx.Decode("programme.yaml", data); doc != nil {
				brand = text(doc.Root, "brand")
			}
		}
	}
	if !nameRe.MatchString(brand) {
		return nil
	}
	v.BrandFile = "motifs/" + brand + ".brand.yaml"
	data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(v.BrandFile)))
	if err != nil {
		logf("tudeo: %s: no brand file %s; the brief carries no brand colours", lang.Warning, v.BrandFile)
		return nil
	}
	if doc, _ := yamlx.Decode(v.BrandFile, data); doc != nil {
		if c := yamlx.Value(doc.Root, "colours"); c != nil {
			for _, f := range yamlx.Fields(c) {
				val, ok := scalar(f.Value)
				if parsed, good := motif.ParseColour(val); ok && good {
					v.Brand = append(v.Brand, colourRow{cell(f.Key.Value), parsed.Hex()})
				}
			}
		}
	}
	return nil
}

// composeRefine renders the refinement brief from refine-1.md and the partials of common.md.
func composeRefine(v *refineView) ([]byte, error) {
	funcs := template.FuncMap{
		"inc":  func(i int) int { return i + 1 },
		"cell": cell,
		"field": func(schema, path, guide string) (string, error) {
			return fieldRow(schema, path, guide)
		},
	}
	name := "refine-" + strings.TrimPrefix(Refine, "refine/") + ".md"
	t := template.New("brief").Funcs(funcs)
	for _, f := range []string{"common.md", name} {
		b, err := promptFS.ReadFile("prompt/" + f)
		if err != nil {
			return nil, err
		}
		if _, err := t.New(f).Parse(string(b)); err != nil {
			return nil, fmt.Errorf("%s: %w", f, err)
		}
	}
	var b bytes.Buffer
	if err := t.ExecuteTemplate(&b, name, v); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}
