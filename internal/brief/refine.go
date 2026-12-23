package brief

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"math"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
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
const Refine = "refine/3"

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

// ErrCannotRise reports a chosen scene that no brief can raise (D5).
var ErrCannotRise = errors.New("the scene cannot rise")

// sceneError says what is wrong with a scene argument in its own words, and which of the errors above it is.
type sceneError struct {
	msg  string
	kind error
}

func (e sceneError) Error() string { return e.msg }
func (e sceneError) Unwrap() error { return e.kind }

// noFFmpeg is why every scene stays at proxy without ffmpeg (D4).
const noFFmpeg = "ffmpeg and ffprobe are needed for any cut"

// briefScene is a chosen scene's row in the brief's section 2.
type briefScene struct {
	N           int
	ID, Form    string
	Now, Target string
	Need        string
	Why         string   // why the scene stays at proxy on this host; ""
	Directions  []string // each a Markdown quotation
}

type slotRow struct{ Slot, Meaning, Value string }

type colourRow struct{ Name, Value, OnBackground, OnPanel, AgainstText string }

// refineView is what the refinement template reads. Every input reaches it as a value, never as template text.
type refineView struct {
	Piece, Title, PieceFile, Prompt, Tool, Date string
	Total                                       int
	Chosen                                      []briefScene
	Directed                                    bool
	Others                                      []string
	Open                                        []string
	OpenFence                                   string
	Style                                       *Style
	StyleFence                                  string
	Theme                                       string
	Slots                                       []slotRow
	Floor, Margin                               string
	BrandFile                                   string
	Brand                                       []colourRow
	Forms                                       []string
	Builder                                     string
	ShellPiece, ShellLog, ShellCut, StillDir    string // the hand-back's commands (D16)
}

// sectionForms are the forms that the prompt carries a section for, in the order of lang.Forms (D14, D19).
var sectionForms = []string{"text", "terminal-static", "terminal-interactive", "vector", "screen-capture"}

// RunRefine lists the piece's scenes, or writes the refinement brief of the chosen ones. It reads no audit record
// (M8). It returns an error only for the cases of D20 that leave no listing or no brief. pieceFile is a path in the
// same frame as root, such as "pieces/p.yaml" under root ".".
func RunRefine(ctx context.Context, root, pieceFile string, o RefineOptions) (res RefineResult, err error) {
	if o.Now == nil {
		o.Now = time.Now
	}
	r := &runner{o: Options{Log: o.Log}}
	defer func() { res.Findings = r.res.Findings }()

	// Step 1: check the piece, its series file and the programme, offline (D3).
	st, p, err := r.readPiece(ctx, root, pieceFile, o.Now)
	if err != nil {
		return res, err
	}
	rel := st.rel

	// Step 3: probe as a cut probes, and give each scene its reach and its need (D4, D5).
	ws, err := workspace.Find(mustAbs(pieceFile), mustAbs(root))
	if err != nil {
		return res, err
	}
	env, done, err := probeEnv(ctx, ws, o.Config, p, st.series)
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
		r.warn(lang.Finding{Sev: lang.Warning, Msg: noFFmpeg + "; tudeo doctor names them"})
	}

	// Step 4: list the scenes, or check the choice and its directions (D6, D7).
	if len(o.Scenes) == 0 {
		if len(o.Directs) > 0 {
			return res, errors.New("--direct names a scene to raise; name the scenes")
		}
		res.Listing = listing(p.Name, rel, res.Scenes)
		return res, nil
	}
	chosen, directions, err := choose(rel, res.Scenes, o.Scenes, o.Directs)
	if err != nil {
		return res, err
	}
	dir := Dir(root, "refine", p.Name, o.Out)
	if o.Out != "" {
		if err := Replaceable(mustAbs(dir), refineFirst); err != nil {
			return res, err
		}
	}

	// Step 5: the house style, the theme and the brand's colours (D13).
	series := "no series"
	if st.series.Name != "" {
		series = "series " + st.series.Name
	}
	r.logf("tudeo: piece %s (%s), %s, %s", p.Name, rel, plural(len(res.Scenes), "scene"), series)
	v := &refineView{Piece: p.Name, Title: st.Title, PieceFile: rel, Prompt: Refine, Tool: o.Tool,
		Date: o.Now().Format("2006-01-02"), Total: len(res.Scenes), Open: st.Open, Directed: len(o.Directs) > 0}
	for i := range v.Open {
		v.Open[i] = strings.Join(strings.Fields(v.Open[i]), " ")
	}
	v.OpenFence = Fence(strings.Join(v.Open, "\n"))
	brand := r.house(root, st.series, v)
	style := "no style"
	if v.Style != nil {
		style = "style " + v.Style.File
	}
	r.logf("tudeo: theme %s, %s, %s", v.Theme, brand, style)

	// Step 6: compose the brief, replace its directory with it and report (D10, D17, D18).
	var ids, runs []string
	var warnings []lang.Finding
	forms := map[string]bool{}
	for _, s := range res.Scenes {
		if !chosen[s.ID] {
			v.Others = append(v.Others, s.ID)
			continue
		}
		row := briefScene{N: s.N, ID: s.ID, Form: s.Form, Now: s.Now.String(), Target: "rendered", Need: s.Need,
			Directions: directions[s.ID]}
		switch s.Now {
		case scene.Rendered:
			row.Target = "stays rendered"
		case scene.Final:
			row.Target = "returns to rendered"
			warnings = append(warnings, lang.Finding{Sev: lang.Warning,
				Msg: fmt.Sprintf("scene %q is final; the revision returns it to rendered for review", s.ID)})
		}
		if s.Can == scene.Proxy {
			row.Why = s.Why
			warnings = append(warnings, lang.Finding{Sev: lang.Warning,
				Msg: fmt.Sprintf("scene %q stays at proxy on this host: %s; tudeo doctor names the tool", s.ID, s.Why)})
		}
		if s.Runs {
			runs = append(runs, s.ID)
		}
		forms[s.Form] = true
		ids = append(ids, s.ID)
		v.Chosen = append(v.Chosen, row)
	}
	for _, f := range sectionForms {
		if forms[f] {
			v.Forms = append(v.Forms, f)
		}
	}
	if st, err := os.Stat(filepath.Join(filepath.Dir(p.File), builderName)); err == nil && !st.IsDir() {
		v.Builder = builderName
	}
	r.logf("tudeo: raising %d of %s to rendered: %s", len(ids), plural(len(res.Scenes), "scene"), strings.Join(ids, ", "))
	for _, id := range runs {
		r.logf("tudeo: %s runs commands when it is cut, in a throwaway directory that is no sandbox", id)
	}
	for _, f := range warnings {
		r.warn(f)
	}
	r.logf("tudeo: the brief carries %d of %d form sections: %s", len(v.Forms), len(sectionForms), strings.Join(v.Forms, ", "))
	v.commands(root, dir)
	b, err := composeRefine(v, nil)
	if err != nil {
		return res, err
	}
	if err := Replace(mustAbs(dir), refineFirst, func(tmp string) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		return os.WriteFile(filepath.Join(tmp, "brief.md"), b, 0o644)
	}); err != nil {
		return res, err
	}
	res.Dir, res.Brief, res.Lines = filepath.ToSlash(dir), b, bytes.Count(b, []byte("\n"))
	r.logf("tudeo: brief written to %s: %d lines, prompt %s", filepath.ToSlash(filepath.Join(dir, "brief.md")), res.Lines, Refine)
	return res, nil
}

// refineInput is what the refinement brief reads of its piece beyond what the cut reads.
type refineInput struct {
	rel    string // the piece's path from the workspace's root
	series workspace.Series
	Title  string
	Open   []string
}

// readPiece checks the piece, its series file and programme.yaml offline, stops on an error or a stub, and reads the
// piece through the cut's own reader (D3).
func (r *runner) readPiece(ctx context.Context, root, pieceFile string, now func() time.Time) (in refineInput, p *piece.Piece, err error) {
	rel, err := filepath.Rel(root, pieceFile)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return in, nil, fmt.Errorf("%s is not a piece of the workspace", pieceFile)
	}
	rel = filepath.ToSlash(rel)
	if k, ok := lang.KindOf(rel); !ok || k != lang.Piece {
		return in, nil, fmt.Errorf("%s is not a piece of the workspace", pieceFile)
	}
	disp := func(rel string) string { return filepath.ToSlash(filepath.Clean(filepath.Join(root, rel))) }
	file := disp(rel)
	data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
	if err != nil {
		return in, nil, err
	}
	st, decoded := readStub(file, rel, data)
	files := []string{file, disp("programme.yaml")}
	var ser workspace.Series
	var seriesWarns []piece.Warning
	if decoded {
		ws := workspace.Workspace{Root: root, Programme: true}
		var sw []piece.Warning
		ser, sw = ws.Series(st.Name, st.Series, workspace.Place{File: file, Pos: st.Pos, SeriesPos: st.SeriesPos})
		for _, w := range sw {
			if strings.Contains(w.Msg, "name the piece") { // the check reports the rest of the series' findings
				seriesWarns = append(seriesWarns, w)
			}
		}
		if ser.File != "" {
			files = append(files, filepath.ToSlash(filepath.Clean(ser.File)))
		}
	}
	rep, err := lang.Check(ctx, root, lang.Options{Files: files, Offline: true, Now: now})
	if err != nil {
		return in, nil, err
	}
	for _, w := range seriesWarns {
		r.warn(lang.Finding{File: w.File, Line: w.Line, Col: w.Col, Sev: lang.Warning, Msg: w.Msg})
	}
	nerr := 0
	for _, f := range rep.Findings {
		if f.Sev == lang.Error || f.Sev == lang.Warning {
			r.warn(f)
		}
		if f.Sev == lang.Error {
			nerr++
		}
	}
	switch {
	case nerr > 0:
		return in, nil, fmt.Errorf("%s: %s; no brief written", file, plural(nerr, "error"))
	case !decoded:
		return in, nil, fmt.Errorf("%s: the file holds no mapping; no brief written", file)
	case st.Scenes == 0: // Step 2
		return in, nil, fmt.Errorf("%s holds no scenes; tudeo brief extract writes them", file)
	}
	p, found := lang.ReadPiece(file, data)
	if p == nil {
		for _, f := range found {
			if f.Sev == lang.Error {
				return in, nil, errors.New(f.String())
			}
		}
		return in, nil, fmt.Errorf("%s is no piece", file)
	}
	return refineInput{rel: rel, series: ser, Title: st.Title, Open: st.Open}, p, nil
}

// choose checks the scene ids and the directions, and returns the chosen ids and each one's quoted directions. An id
// named twice counts once; a scene that no brief can raise stops the run (D5, D6, D7).
func choose(rel string, scenes []Reach, ids []string, directs []Direct) (map[string]bool, map[string][]string, error) {
	chosen := map[string]bool{}
	for _, id := range ids {
		if !slices.ContainsFunc(scenes, func(s Reach) bool { return s.ID == id }) {
			return nil, nil, sceneError{fmt.Sprintf("%s holds no scene %q", rel, id), ErrScene}
		}
		chosen[id] = true
	}
	var refused []string
	for _, s := range scenes {
		if chosen[s.ID] && s.Refused != "" {
			refused = append(refused, fmt.Sprintf("scene %q cannot rise: %s", s.ID, s.Refused))
		}
	}
	if len(refused) > 0 {
		return nil, nil, sceneError{rel + ": " + strings.Join(refused, "; "), ErrCannotRise}
	}
	directions := map[string][]string{}
	for _, d := range directs {
		switch {
		case !chosen[d.Scene]:
			return nil, nil, sceneError{fmt.Sprintf("--direct %s: the scene is not among those to raise", d.Scene), ErrScene}
		case strings.TrimSpace(d.Text) == "":
			return nil, nil, fmt.Errorf("--direct %s: the direction is empty", d.Scene)
		}
		directions[d.Scene] = append(directions[d.Scene], quote(d.Text))
	}
	return chosen, directions, nil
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

// slotNames are the theme's slots that the brief names, those of diagrams and cards and then the terminal's (D13).
var slotNames = []string{"background", "panel", "rule", "text", "terminal.background", "terminal.text", "terminal.prompt"}

// house fills the view's house style, the theme's slots and the brand's colours, from the series and the programme,
// and returns the report's words for the brand.
func (r *runner) house(root string, ser workspace.Series, v *refineView) string {
	seriesStyle := ""
	if ser.File != "" {
		if sf, ok := readSeriesFile(ser.File); ok {
			seriesStyle = sf.Style
		}
	}
	sty, f := HouseStyle(root, seriesStyle, readProgramme(root).Style)
	switch {
	case f != nil:
		r.warn(*f)
	case sty != nil:
		v.Style, v.StyleFence = sty, Fence(sty.Text)
	}
	th, fs := motif.Load(root, ser.Theme, motif.Ref{File: ser.File, Line: ser.ThemePos.Line, Col: ser.ThemePos.Col})
	for _, f := range fs {
		r.warn(lang.Finding{File: f.File, Line: f.Line, Col: f.Col, Sev: lang.Warning, Msg: f.Msg})
	}
	v.Theme = cmp.Or(th.Name, "default")
	v.Floor = strconv.FormatFloat(th.Floor, 'f', -1, 64)
	v.Margin = strconv.FormatFloat(math.Round(th.Margin*10000)/100, 'f', -1, 64)
	v.Slots = slots(th)
	var why string
	v.BrandFile, v.Brand, why = brandColours(root, th)
	if why != "" {
		r.warn(lang.Finding{Sev: lang.Warning, Msg: why + "; the brief asks for no colour of its own"})
	}
	if v.BrandFile == "" {
		return "no brand"
	}
	return fmt.Sprintf("brand %s (%s)", th.Brand, plural(len(v.Brand), "colour"))
}

// slots names each slot with the theme schema's meaning and its resolved colour (D13).
func slots(th *motif.Theme) []slotRow {
	meaning := map[string]string{}
	for _, f := range lang.Describe("theme") {
		meaning[f.Path] = f.Description
	}
	var out []slotRow
	for _, n := range slotNames {
		c, _ := th.Slot(n)
		out = append(out, slotRow{Slot: n, Meaning: meaning[n], Value: c.Hex()})
	}
	return out
}

// brandColours reads every colour of the theme's brand file, each with its contrast against the theme's ground,
// panel and text, marked where it meets the floor (D13). why says why no colour can be read, and is "" otherwise.
func brandColours(root string, th *motif.Theme) (file string, rows []colourRow, why string) {
	if !nameRe.MatchString(th.Brand) {
		return "", nil, "the theme names no brand"
	}
	file = "motifs/" + th.Brand + ".brand.yaml"
	data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(file)))
	if err != nil {
		return file, nil, "no brand file " + file
	}
	doc, _ := yamlx.Decode(file, data)
	if doc == nil {
		return file, nil, "the brand file " + file + " cannot be read"
	}
	mark := func(a, b motif.Colour) string {
		r := motif.Ratio(a, b)
		out := fmt.Sprintf("%.1f:1", r)
		if r >= th.Floor-1e-9 {
			out += " ✓"
		}
		return out
	}
	for _, f := range yamlx.Fields(yamlx.Value(doc.Root, "colours")) {
		val, ok := scalar(f.Value)
		if parsed, good := motif.ParseColour(val); ok && good {
			rows = append(rows, colourRow{Name: cell(f.Key.Value), Value: parsed.Hex(), OnBackground: mark(parsed, th.Background),
				OnPanel: mark(parsed, th.Panel), AgainstText: mark(parsed, th.Text)})
		}
	}
	return file, rows, ""
}

// quote sets a direction as a Markdown quotation, every line of it (D7).
func quote(text string) string {
	return "> " + strings.ReplaceAll(strings.TrimSpace(text), "\n", "\n> ")
}

var plainRe = regexp.MustCompile(`^[A-Za-z0-9_./-]+$`)

// shellWord writes a path as one word of a shell command: as it stands where it needs no quoting.
func shellWord(s string) string {
	if plainRe.MatchString(s) {
		return s
	}
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// commands fills the paths that the hand-back's commands name, each from the workspace's root (D16). dir is the
// brief's directory, which the commands name relative to the root where it lies inside it.
func (v *refineView) commands(root, dir string) {
	named := mustAbs(dir)
	if r, err := filepath.Rel(mustAbs(root), named); err == nil && r != ".." && !strings.HasPrefix(r, ".."+string(filepath.Separator)) {
		named = r
	}
	named = filepath.ToSlash(named)
	v.ShellPiece = shellWord(v.PieceFile)
	v.ShellLog = shellWord(named + "/cut.log")
	v.ShellCut = shellWord("cuts/" + v.Piece + ".mp4")
	v.StillDir = strings.NewReplacer(`\`, `\\`, `"`, `\"`, "$", `\$`, "`", "\\`").Replace(named)
}

// composeRefine renders the refinement brief from its prompt and the partials of common.md. rec, when set, collects
// the fields that the prompt names.
func composeRefine(v *refineView, rec *[]named) ([]byte, error) {
	funcs := template.FuncMap{
		"inc":  func(i int) int { return i + 1 },
		"cell": cell,
		"field": func(schema, path, guide string) (string, error) {
			if rec != nil {
				*rec = append(*rec, named{schema, path, guide})
			}
			return fieldRow(schema, path, guide)
		},
	}
	name := refineFile(Refine)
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

// refineFile returns the name of the file that holds the prompt of a refinement version, such as refine-3.md.
func refineFile(version string) string {
	return "refine-" + strings.TrimPrefix(version, "refine/") + ".md"
}
