package brief

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"text/template"
	"time"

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
	Scenes  []string // the chosen scenes' ids; none lists every scene and stops (M1)
	Directs []Direct
	Out     string // the brief's directory; "" for <root>/cuts/refine/<piece>
	Tool    string
	Now     func() time.Time
	Log     io.Writer
	Usable  func(scene.Renderer) bool // whether a renderer runs on this host; nil probes it
}

// RefineResult is what one run wrote: a listing, or a brief.
type RefineResult struct {
	Listing string // set when no scene is chosen
	Dir     string
	Brief   []byte
}

// ErrScene reports a scene argument that the piece cannot serve.
var ErrScene = errors.New("no such scene")

type refScene struct {
	N                int
	ID, Form         string
	Now, Target      string
	Reach, Need      string
	Task             string
	reach, fidelity  scene.Fidelity
	visual           map[string]any
	unavailableCause error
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
	scenes := reaches(ctx, p, pieceDir, o.Usable)

	if len(o.Scenes) == 0 {
		if len(o.Directs) > 0 {
			return res, fmt.Errorf("--direct names a scene to raise; name the scenes")
		}
		res.Listing = listing(rel, scenes)
		return res, nil
	}
	chosen := map[string]bool{}
	for _, id := range o.Scenes {
		if !slices.ContainsFunc(scenes, func(s refScene) bool { return s.ID == id }) {
			return res, fmt.Errorf("%s holds no scene %q: %w", rel, id, ErrScene)
		}
		chosen[id] = true
	}
	v := &refineView{Piece: p.Name, Title: text(doc.Root, "title"), PieceFile: rel, Prompt: Refine, Tool: o.Tool,
		Date: o.Now().Format("2006-01-02"), Total: len(scenes), Open: texts(yamlx.Value(doc.Root, "open"))}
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
	for _, s := range scenes {
		if !chosen[s.ID] {
			v.Others = append(v.Others, s.ID)
			continue
		}
		s.Target = "rendered"
		if s.fidelity > scene.Rendered {
			s.Target = "stays " + s.Now
		}
		if s.reach == scene.Proxy {
			logf("tudeo: warning: scene %q cannot rise on this host: %s", s.ID, s.Need)
		}
		if s.Form == "terminal-interactive" || s.Form == "screen-capture" {
			logf("tudeo: %s runs commands when it is cut, in a throwaway directory that is no sandbox", s.ID)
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
	logf("tudeo: raising %d of %d scenes to rendered: %s", len(ids), len(scenes), strings.Join(ids, ", "))
	logf("tudeo: the brief carries %d of %d form sections: %s", len(v.Forms), len(formOrder), strings.Join(v.Forms, ", "))
	logf("tudeo: brief written to %s: %d lines, prompt %s", filepath.ToSlash(filepath.Join(dir, "brief.md")),
		bytes.Count(b, []byte("\n")), Refine)
	return res, nil
}

// builderName is the builder of a series' demonstration repository, beside its pieces.
const builderName = "build-demo.sh"

// reaches gives each scene the fidelity it can reach on this host and what the agent must write for it (M1).
func reaches(ctx context.Context, p *piece.Piece, pieceDir string, usable func(scene.Renderer) bool) []refScene {
	probed := map[string]error{}
	probe := func(r scene.Renderer) error {
		err, done := probed[r.Name()]
		if !done {
			if pr, ok := r.(scene.Prober); ok {
				err = pr.Probe(ctx, scene.Env{})
			}
			probed[r.Name()] = err
		}
		return err
	}
	if usable == nil {
		usable = func(r scene.Renderer) bool { return probe(r) == nil }
	}
	var out []refScene
	for i, sc := range p.Scenes {
		f, _ := scene.ParseFidelity(sc.Fidelity)
		s := refScene{N: i + 1, ID: sc.ID, Form: sc.Form, Now: f.String(), fidelity: f, visual: sc.Visual}
		_, s.reach = scene.Lookup(sc.Form, scene.Final, usable)
		s.Task = needs(sc.Form, sc.Visual, pieceDir)
		switch {
		case s.reach == scene.Proxy:
			why := "no renderer of the form runs"
			for _, r := range scene.Renderers(sc.Form) {
				if err := probed[r.Name()]; err != nil {
					why = strings.Join(strings.Fields(err.Error()), " ")
				}
			}
			s.Reach, s.Need = "stays at proxy", why
		case f >= s.reach:
			s.Reach, s.Need = "at "+f.String()+" already", s.Task
		default:
			s.Reach, s.Need = "can reach "+s.reach.String(), s.Task
		}
		out = append(out, s)
	}
	return out
}

// needs says what the agent writes for a scene of a form, from the fields its visual block holds.
func needs(form string, v map[string]any, pieceDir string) string {
	has := func(k string) bool { x, ok := v[k]; return ok && x != nil && x != "" }
	switch form {
	case "text":
		switch {
		case has("points"):
			return "the list draws its own fields"
		case has("heading") || has("subheading"):
			return "the card draws its own fields"
		}
		return "needs a heading or points"
	case "terminal-static":
		if has("lines") {
			return "the terminal draws its lines"
		}
		return "needs lines"
	case "terminal-interactive":
		sess, _ := v["session"].(map[string]any)
		switch {
		case !has("steps"):
			return "needs steps and a session; runs commands"
		case sess["setup"] == nil:
			return "needs a session; runs commands"
		}
		return "has a session; runs commands"
	case "vector":
		name, _ := v["source"].(string)
		if name == "" {
			return "needs a diagram source"
		}
		if _, err := os.Stat(filepath.Join(pieceDir, name)); err != nil {
			return "needs its diagram source " + name + ", which does not exist"
		}
		return "draws its diagram source " + name
	case "screen-capture":
		if has("serve") && has("url") {
			return "has a serve command and a url; runs commands"
		}
		if has("url") {
			return "draws its url"
		}
		return "needs a serve command and a url; runs commands"
	case "photograph", "video":
		return "needs a file the producer supplies under the media directory"
	}
	return "an unknown form"
}

func listing(rel string, scenes []refScene) string {
	var b strings.Builder
	fmt.Fprintf(&b, "tudeo: name the scenes to raise; %s holds %s:\n", rel, plural(len(scenes), "scene"))
	idw, fw := 0, 0
	for _, s := range scenes {
		idw, fw = max(idw, len(s.ID)), max(fw, len(s.Form))
	}
	for _, s := range scenes {
		fmt.Fprintf(&b, "  %2d  %-*s  %-*s  %-8s  %s: %s\n", s.N, idw, s.ID, fw, s.Form, s.Now, s.Reach, s.Need)
	}
	b.WriteString("usage: tudeo brief refine <piece.yaml> <scene>... [--direct SCENE=TEXT ...] [--out DIR]\n")
	return b.String()
}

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
