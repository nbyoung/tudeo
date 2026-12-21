// Package brief composes the agent briefs of Tudeo's workflow: the extraction brief here (8f24), and the machinery
// that the refinement brief shares (1caa).
package brief

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/nbyoung/tudeo/internal/config"
	"github.com/nbyoung/tudeo/internal/lang"
	"github.com/nbyoung/tudeo/internal/mirror"
	"github.com/nbyoung/tudeo/internal/piece"
	"github.com/nbyoung/tudeo/internal/workspace"
)

// Options govern one extraction brief.
type Options struct {
	Out     string           // the brief's directory; "" for <root>/cuts/extract/<piece>
	Offline bool             // fetch nothing: pin from the mirrors as they stand
	Mirrors string           // the mirrors' directory; "" for mirror.Dir()
	Config  config.Config    // the synthesiser, the voices and the default voice, for the pace (D9)
	Tool    string           // tudeo's version, as `tudeo version` prints it (D10)
	Now     func() time.Time // the clock for the header's date and the mirrors' ages; nil for time.Now
	Log     io.Writer        // the report (D15)
}

// Result is what one run wrote.
type Result struct {
	Dir      string // the brief's directory as displayed
	Brief    []byte // the brief, also written to <Dir>/brief.md
	Lines    int
	Pins     []Pin // one per programme source, in programme order
	Budget   Budget
	Findings []lang.Finding // every warning the run gave, the stub's own included
}

// ErrHasScenes reports a piece that already holds scenes (the mockup's ruling "—").
var ErrHasScenes = errors.New("the piece already holds scenes; extraction starts from a stub, and tudeo brief refine revises a piece")

const briefFirst = "# Extraction brief:"

type runner struct {
	o        Options
	res      Result
	stubFile string
}

func (r *runner) logf(format string, args ...any) {
	if r.o.Log != nil {
		fmt.Fprintf(r.o.Log, format+"\n", args...)
	}
}

// warn records a finding and prints it as it arises (D15).
func (r *runner) warn(f lang.Finding) {
	r.res.Findings = append(r.res.Findings, f)
	if f.File == "" {
		r.logf("tudeo: %s: %s", f.Sev, f.Msg)
	} else {
		r.logf("%s", f)
	}
}

func plural(n int, one string) string {
	if n == 1 {
		return "1 " + one
	}
	return fmt.Sprintf("%d %ss", n, one)
}

// Run writes the extraction brief of the stub at pieceFile in the workspace at root. It returns an error only for
// the cases of D16 that leave no brief; every other problem is a finding in Result. pieceFile is a path in the same
// frame as root, such as "pieces/p.yaml" under root ".".
func Run(ctx context.Context, root, pieceFile string, o Options) (Result, error) {
	if o.Now == nil {
		o.Now = time.Now
	}
	r := &runner{o: o}
	now := o.Now()
	rel, err := filepath.Rel(root, pieceFile)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return r.res, fmt.Errorf("%s is not a piece of the workspace", pieceFile)
	}
	rel = filepath.ToSlash(rel)
	if k, ok := lang.KindOf(rel); !ok || k != lang.Piece {
		return r.res, fmt.Errorf("%s is not a piece of the workspace", pieceFile)
	}
	disp := func(rel string) string { return filepath.ToSlash(filepath.Clean(filepath.Join(root, rel))) }
	r.stubFile = disp(rel)
	data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
	if err != nil {
		return r.res, err
	}

	// Step 1: check the stub, its series file and the programme, offline (D3).
	st, decoded := readStub(r.stubFile, rel, data)
	files := []string{r.stubFile, disp("programme.yaml")}
	var ser workspace.Series
	var seriesWarns []lang.Finding
	ws := workspace.Workspace{Root: root, Programme: true}
	if decoded {
		var sw []piece.Warning
		ser, sw = ws.Series(st.Name, st.Series, workspace.Place{File: r.stubFile, Pos: st.Pos, SeriesPos: st.SeriesPos})
		for _, w := range sw {
			if strings.Contains(w.Msg, "name the piece") { // the check reports the rest of the series' findings
				seriesWarns = append(seriesWarns, lang.Finding{File: w.File, Line: w.Line, Col: w.Col, Sev: lang.Warning, Msg: w.Msg})
			}
		}
		if ser.File != "" {
			files = append(files, filepath.ToSlash(filepath.Clean(ser.File)))
		}
	}
	rep, err := lang.Check(ctx, root, lang.Options{Files: files, Offline: true, Mirrors: o.Mirrors, Now: o.Now})
	if err != nil {
		return r.res, err
	}
	nerr := 0
	for _, f := range seriesWarns {
		r.warn(f)
	}
	for _, f := range rep.Findings {
		if f.Sev == lang.Error || f.Sev == lang.Warning {
			r.warn(f)
		}
		if f.Sev == lang.Error {
			nerr++
		}
	}
	if nerr > 0 {
		return r.res, fmt.Errorf("%s: %s; no brief written", r.stubFile, plural(nerr, "error"))
	}
	if !decoded {
		return r.res, fmt.Errorf("%s: the file holds no mapping; no brief written", r.stubFile)
	}

	// Step 2: a stub holds no scenes (D4).
	if st.Scenes > 0 {
		return r.res, fmt.Errorf("%s holds %s: %w", r.stubFile, plural(st.Scenes, "scene"), ErrHasScenes)
	}
	if st.SourcesPos != nil {
		r.warn(lang.Finding{File: r.stubFile, Line: st.SourcesPos.Line, Col: st.SourcesPos.Col, Sev: lang.Warning,
			Msg: "the stub's sources are replaced; the agent cites the pinned commits"})
	}
	if !st.HasGoals {
		r.warn(lang.Finding{File: r.stubFile, Line: st.Pos.Line, Col: st.Pos.Col, Sev: lang.Warning,
			Msg: "the piece states no goals; the brief asks the agent to infer the aim from the title and the series"})
	}
	dir := Dir(root, "extract", st.Name, o.Out)
	if err := Replaceable(mustAbs(dir), briefFirst); err != nil {
		return r.res, err
	}

	// Step 3: the programme, the series, the previous piece and the house style (D7, D8).
	prog := readProgramme(root)
	v := &view{Piece: st.Name, Title: st.Title, StubFile: rel, Programme: prog.Name,
		Prompt: Extract, Tool: o.Tool, Date: now.Format("2006-01-02"), Keys: st.Keys, Goals: st.Goals, HasGoals: st.HasGoals,
		Estimate: st.Estimate}
	for _, k := range st.Keys {
		switch k {
		case "open":
			v.HasOpen = true
		case "prompt":
			v.HasPrompt = true
		}
	}
	v.StubSources = st.SourcesPos != nil
	r.logf("tudeo: workspace %s (programme %s)", root, prog.Name)
	var sf seriesFile
	var haveSeries bool
	if ser.File != "" {
		sf, haveSeries = readSeriesFile(ser.File)
	}
	seriesStyle := ""
	if haveSeries {
		seriesStyle = sf.Style
		sv := &seriesView{Name: ser.Name, Title: sf.Title, Audience: sf.Audience, Thread: sf.Thread, Count: len(sf.Pieces)}
		if sv.Title == "" {
			sv.Title = ser.Name
		}
		index := lang.Pieces(root)
		for i, name := range sf.Pieces {
			if name == st.Name {
				sv.Listed, sv.Index = true, i+1
				sv.Rows = append(sv.Rows, Row{N: i + 1, Name: name, Title: st.Title, This: true})
				continue
			}
			row, _ := readRow(root, i+1, name, index)
			sv.Rows = append(sv.Rows, row)
		}
		if sv.Listed && sv.Index > 1 {
			prevName := sf.Pieces[sv.Index-2]
			prevRel := index[prevName]
			if prevRel == "" {
				sv.Previous = &Previous{Name: prevName, Note: "It has no file yet"}
			} else {
				pv, fs := readPrevious(root, prevName, prevRel)
				sv.Previous = pv
				for _, f := range fs {
					r.warn(f)
				}
				if pv.Terminal != "" {
					sv.PrevFence = Fence(pv.Terminal)
				}
			}
		}
		v.Series = sv
	}
	if sty, f := HouseStyle(root, seriesStyle, prog.Style); f != nil {
		r.warn(*f)
	} else if sty != nil {
		v.Style, v.StyleFence = sty, Fence(sty.Text)
	}
	r.logf("tudeo: %s", r.pieceLine(st, rel, v.Series))
	r.logf("tudeo: %s", goalsLine(st.Goals))
	r.logf("tudeo: %s", seriesLine(v, haveSeries))

	// Step 4: pin every source (D5).
	pins, fs, err := pinAll(ctx, prog.Sources, o.Mirrors, o.Offline, now)
	for _, f := range fs {
		if f.Line > 0 {
			f.File = disp("programme.yaml")
		}
		r.warn(f)
	}
	if err != nil {
		return r.res, err
	}
	r.res.Pins = pins

	// Step 5: the pace and the budget (D9).
	voice := st.Voice
	if voice == "" {
		voice = ser.Voice
	}
	if voice == "" {
		voice = o.Config.DefaultVoice
	}
	wpm, measured, perr := Pace(ctx, o.Config, voice, filepath.Join(root, "cuts", ".cache", "pace"))
	if perr != nil {
		if ctx.Err() != nil {
			return r.res, ctx.Err()
		}
		r.warn(lang.Finding{Sev: lang.Warning, Msg: paceWarning(voice, perr)})
	}
	est, _ := time.ParseDuration(st.Estimate)
	pad := piece.DefaultPad
	if d, err := time.ParseDuration(st.Pad); err == nil && d >= 0 && st.Pad != "" {
		pad = d
	}
	v.Budget = BudgetFor(est, pad, wpm)
	v.Voice, v.Measured = voice, measured
	v.EstimateText = st.Estimate
	basis := "measured"
	if !measured {
		basis = "assumed"
	}
	r.logf("tudeo: budget: %d to %d scenes, about %d words at %d words a minute (%s, %s)", v.Budget.MinScenes, v.Budget.MaxScenes,
		v.Budget.Words, wpm, voice, basis)
	r.res.Budget = v.Budget

	// Step 6 and 7: export into a fresh directory, compose there, and swap it into place (D6, D12).
	abs := mustAbs(dir)
	named := dir
	if rel, err := filepath.Rel(mustAbs(root), abs); err == nil && !strings.HasPrefix(rel, "..") {
		named = rel
	}
	v.SourcesDir = filepath.ToSlash(filepath.Join(named, "sources"))
	var briefText []byte
	bad := map[string]bool{}
	err = Replace(abs, briefFirst, func(tmp string) error {
		for i := range pins {
			p := &pins[i]
			if p.Commit == "" {
				continue
			}
			var read []string
			for _, rr := range st.Goals.Read {
				if rr.ID == p.ID && rr.Path != "" {
					read = append(read, rr.Path)
				}
			}
			ex, efs, err := ExportSource(ctx, p.m, p.Commit, filepath.Join(tmp, "sources", p.ID), read)
			if err != nil {
				return err
			}
			p.Export = ex
			for _, f := range efs {
				path := f.Loc[0]
				bad[p.ID+"\x00"+path] = true
				for _, rr := range st.Goals.Read {
					if rr.ID == p.ID && rr.Path == path {
						f.File, f.Line, f.Col = r.stubFile, rr.Line, rr.Col
						break
					}
				}
				f.Loc = nil
				r.warn(f)
			}
		}
		pinned := map[string]*Pin{}
		for i := range pins {
			pinned[pins[i].ID] = &pins[i]
		}
		for _, rr := range st.Goals.Read {
			p := pinned[rr.ID]
			switch {
			case p == nil || rr.Path == "": // the check warns of a source that the programme lacks
			case p.Commit == "":
				r.warn(lang.Finding{File: r.stubFile, Line: rr.Line, Col: rr.Col, Sev: lang.Warning,
					Msg: fmt.Sprintf("goals.read[%d]: %s is not pinned; %s is not exported", rr.Index, rr.ID, rr.Path)})
			case !bad[rr.ID+"\x00"+rr.Path]:
				v.Reads = append(v.Reads, rr)
			}
		}
		for _, p := range pins {
			sv := srcView{ID: p.ID, URL: mirror.Redact(p.URL), Ref: p.Ref, Commit: p.Commit, Why: p.Why,
				Dir: filepath.ToSlash(filepath.Join(named, "sources", p.ID)), Files: len(p.Export.Files), LeftOut: p.Export.Skipped,
				Mirror: ageNote(p.Fetched, p.Age, now, lang.AgeText)}
			if p.Commit != "" {
				v.AnyPinned = true
			}
			v.Sources = append(v.Sources, sv)
		}
		b, err := compose(v, nil)
		if err != nil {
			return err
		}
		briefText = b
		return os.WriteFile(filepath.Join(tmp, "brief.md"), b, 0o644)
	})
	if err != nil {
		return r.res, err
	}
	r.res.Brief = briefText
	r.res.Lines = strings.Count(string(briefText), "\n")
	r.res.Dir = filepath.ToSlash(dir)
	r.logf("%s", sourcesBlock(pins, o.Offline, now))
	r.logf("tudeo: brief written to %s: %d lines, prompt %s", filepath.ToSlash(filepath.Join(dir, "brief.md")), r.res.Lines, Extract)
	return r.res, nil
}

func mustAbs(p string) string {
	a, err := filepath.Abs(p)
	if err != nil {
		return p
	}
	return a
}
