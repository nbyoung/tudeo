package audit

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// Standing is the first line's state.
type Standing int

// The standings, tried in this order (D13).
const (
	NoAudit   Standing = iota // no audit has run
	Due                       // an audit may be due
	Current                   // nothing has moved
	NoSources                 // the piece cites no sources
	Unknown                   // a mirror is missing, or a source has no trunk, so Tudeo cannot tell
)

// Report is one piece's status.
type Report struct {
	Piece, File string
	Standing    Standing
	Date        string   // the last audit's date; ""
	Reasons     []string // D12's reasons, or why Tudeo cannot tell, in order
	Lines       []string // the indented lines below the first, in order
	Mirrors     string   // "fetched now", or "as fetched <age> ago" for the oldest mirror read unfetched
	Notes       []string // each fetch that failed
	Stub        bool     // the piece is a stub: nothing to audit, so --status passes over it
}

// String returns the report as --status prints it, or "" for a stub.
func (r *Report) String() string {
	if r.Stub {
		return ""
	}
	var head string
	switch r.Standing {
	case NoSources:
		head = "cites no sources"
	case NoAudit:
		head = "no audit has run"
	case Unknown:
		head = "cannot tell: " + strings.Join(r.Reasons, "; ")
	case Due:
		head = "an audit may be due: " + strings.Join(r.Reasons, "; ")
	default:
		head = "audited " + r.Date + "; nothing has moved"
	}
	var b strings.Builder
	fmt.Fprintf(&b, "%s: %s\n", r.Piece, head)
	for _, l := range r.Lines {
		b.WriteString("  " + l + "\n")
	}
	return b.String()
}

// Shared returns options whose statuses share one fetch of each mirror, for a run over several pieces.
func (o Options) Shared() Options {
	o.fetches = &fetches{}
	return o
}

// Fetching returns o with the fetches that the run `shared` holds.
func (o Options) Fetching(shared Options) Options {
	o.fetches = shared.fetches
	return o
}

// Status measures the piece against its record and the mirrors (D12), fetching each mirror once unless o.Offline.
// It returns an error only when the piece or the record cannot be read, or the context ends.
func Status(ctx context.Context, o Options) (*Report, error) {
	pf, err := loadPiece(o.Piece)
	var stub *StubError
	if errors.As(err, &stub) {
		return &Report{Piece: stub.Piece, File: o.Piece, Standing: NoSources, Stub: true}, nil
	}
	if err != nil {
		return nil, err
	}
	p := pf.p
	r := &Report{Piece: p.Name, File: o.Piece, Standing: NoSources}
	if len(pf.sources) == 0 {
		return r, nil
	}
	recordFile := RecordPath(o.Piece, p.Name)
	record, _, err := readRecord(recordFile, p.Name)
	if err != nil {
		return nil, err
	}
	cited, missing, _ := o.sourcesOf(pf)
	var urls []string
	for _, s := range cited {
		urls = append(urls, s.url)
	}
	ms, err := o.mirrors(ctx, urls)
	if err != nil {
		return nil, err
	}
	now := o.now()
	// The mirrors' age, and the failed fetches.
	var oldest time.Time
	read := false
	for _, s := range cited {
		f := ms[s.url]
		at, ok := f.age()
		if f.err != nil {
			note := fmt.Sprintf("source %s: cannot fetch (%s)", s.cite.ID, firstLine(f.err))
			if ok {
				note += "; reading the mirror as fetched " + ageText(now, at) + " ago"
			}
			r.Notes = append(r.Notes, note)
		}
		if ok {
			read = true
			if !f.now && (oldest.IsZero() || at.Before(oldest)) {
				oldest = at
			}
		}
	}
	switch {
	case !oldest.IsZero():
		r.Mirrors = "as fetched " + ageText(now, oldest) + " ago"
	case read:
		r.Mirrors = "fetched now"
	}
	tail := func() {
		if strings.HasPrefix(r.Mirrors, "as fetched") {
			r.Lines = append(r.Lines, label("mirrors", r.width(cited))+r.Mirrors)
		}
		if r.Standing == NoAudit || r.Standing == Due {
			r.Lines = append(r.Lines, label("run", r.width(cited))+"tudeo audit "+o.Piece)
		}
	}
	if record == nil {
		r.Standing = NoAudit
		r.Reasons = []string{"no audit has run"}
		tail()
		return r, nil
	}
	r.Date = record.Audit.Date
	width := r.width(cited)
	scenes := Hashes(p, filepath.Dir(o.Piece))
	cmp := compareScenes(record.Audit.Scenes, scenes)
	folds := pf.sceneFolds()

	var unknown, movedReasons, unaudited, flags, unread []string
	resolvedBy := map[string]resolved{}
	tips := map[string]string{} // source → the tip measured
	for _, c := range cited {
		id := c.cite.ID
		f := ms[c.url]
		rs := record.source(id)
		paths, _ := pf.sourcePaths(c.cite)
		line := label(id, width)
		if _, ok := f.age(); !ok {
			unknown = append(unknown, id+" has no mirror")
			r.Lines = append(r.Lines, line+"no mirror")
			continue
		}
		res, err := resolveCitation(ctx, f, id, c.cite.Commit, now)
		if err == nil {
			resolvedBy[id] = res
		}
		if rs == nil || rs.URL != c.url {
			for _, x := range paths {
				unaudited = append(unaudited, id+":"+x)
			}
			if len(paths) == 0 {
				unaudited = append(unaudited, id)
			}
			r.Lines = append(r.Lines, line+"not read by the last audit")
			continue
		}
		// Paths that no recorded path equals or contains.
		for _, x := range paths {
			if !slices.ContainsFunc(rs.Paths, func(s PathState) bool { return covers(s.Path, x) }) {
				unaudited = append(unaudited, id+":"+x)
			}
		}
		// The ref the source measures against.
		branch := c.cite.Commit != "" && (c.cite.Commit == rs.Ref && rs.Cited == "" || err == nil && res.kind == citeBranch)
		ref, tip := "", ""
		if branch {
			ref = rs.Ref
			if t, err := f.m.Resolve(ctx, "refs/heads/"+ref); err == nil {
				tip = t
			}
		} else if name, ok := f.m.Trunk(); ok {
			ref = name
			if tip, err = f.m.Tip(ctx); err != nil {
				return nil, err
			}
		} else {
			unknown = append(unknown, id+" has no trunk")
			r.Lines = append(r.Lines, line+"no trunk")
			continue
		}
		tips[id] = tip
		if len(rs.Paths) == 0 {
			r.Lines = append(r.Lines, line+"names no paths; nothing measured")
			continue
		}
		var lost string
		switch {
		case tip == "":
			lost = "branch " + ref + " is gone"
		default:
			if _, err := f.m.Resolve(ctx, rs.Read); err != nil {
				lost = "the commit read is no longer in the mirror"
			} else if !f.m.IsAncestor(ctx, rs.Read, tip) {
				lost = "the commit read is not on " + ref
			}
		}
		var moved, same []string
		for _, ps := range rs.Paths {
			obj := ""
			if tip != "" {
				obj, _, _ = f.m.Object(ctx, tip, ps.Path)
			}
			if lost == "" && obj == ps.Object {
				same = append(same, ps.Path+" unchanged")
				continue
			}
			words := ps.Path + " changed"
			if obj == "" {
				words = ps.Path + " gone"
			}
			if lost == "" {
				if files, err := f.m.ChangedFiles(ctx, rs.Read, tip, ps.Path); err == nil && len(files) > 0 && !(len(files) == 1 && files[0] == ps.Path) {
					words = ps.Path + " changed (" + strings.Join(files, ", ") + ")"
				}
			}
			if ss := scenesCiting(pf, id, ps.Path); len(ss) > 0 {
				word := "scene "
				verb := " cites it"
				if len(ss) > 1 {
					word, verb = "scenes ", " cite it"
				}
				words += " (" + word + strings.Join(ss, ", ") + verb + ")"
			}
			moved = append(moved, words)
		}
		if len(moved) > 0 {
			movedReasons = append(movedReasons, fmt.Sprintf("source %s has moved since the audit of %s", id, record.Audit.Date))
		}
		at := ref + " at " + short(tip)
		if tip == "" {
			at = lost
		}
		text := fmt.Sprintf("read %s, %s: %s", short(rs.Read), at, strings.Join(append(moved, same...), "; "))
		if lost != "" && tip != "" {
			text = fmt.Sprintf("read %s, %s: %s; %s", short(rs.Read), at, lost, strings.Join(moved, "; "))
		}
		r.Lines = append(r.Lines, line+text)
		for _, ps := range rs.Paths {
			if ps.Unread {
				unread = append(unread, id+" "+ps.Path)
			}
		}
	}
	for _, e := range missing { // no URL, so nothing of the source can have been read as it is cited now
		paths, _ := pf.sourcePaths(e.cite)
		for _, x := range paths {
			unaudited = append(unaudited, e.cite.ID+":"+x)
		}
		if len(paths) == 0 {
			unaudited = append(unaudited, e.cite.ID)
		}
	}

	// The scenes.
	fixed := map[string][]string{} // scene → fixed findings naming it
	for _, f := range record.Findings {
		if f.Disposition == "fixed" {
			for _, w := range cmp.rename(f.Where) {
				fixed[w] = append(fixed[w], f.ID)
			}
		}
	}
	var changed, unexplained []string
	for _, id := range sortedNames(cmp.changed) {
		words := strings.Join(cmp.changed[id], ", ")
		if fs := fixed[id]; len(fs) > 0 {
			words += "; " + strings.Join(fs, ", ") + " fixed"
		} else {
			unexplained = append(unexplained, id)
		}
		changed = append(changed, id+" ("+words+")")
	}
	added := slices.Sorted(slices.Values(cmp.added))
	stale := slices.Sorted(slices.Values(append(append([]string(nil), unexplained...), added...)))
	var parts []string
	if len(changed) > 0 {
		parts = append(parts, "changed: "+strings.Join(changed, ", "))
	}
	if len(added) > 0 {
		parts = append(parts, "new: "+strings.Join(added, ", "))
	}
	if len(cmp.removed) > 0 {
		parts = append(parts, "removed: "+strings.Join(slices.Sorted(slices.Values(cmp.removed)), ", "))
	}
	if len(cmp.renamed) > 0 {
		var rs []string
		for _, old := range sortedNames(cmp.renamed) {
			rs = append(rs, cmp.renamed[old]+" (was "+old+")")
		}
		parts = append(parts, "renamed: "+strings.Join(rs, ", "))
	}
	if len(parts) == 0 {
		parts = []string{"none changed"}
	}
	r.Lines = append(r.Lines, label("scenes", width)+strings.Join(parts, "; "))

	// The findings.
	open, fx, dismissed := tally(record.Findings)
	counts := "none"
	if len(record.Findings) > 0 {
		var cs []string
		if len(open) > 0 {
			cs = append(cs, fmt.Sprintf("%d open (%s)", len(open), strings.Join(open, ", ")))
		}
		if len(fx) > 0 {
			cs = append(cs, fmt.Sprintf("%d fixed", len(fx)))
		}
		if len(dismissed) > 0 {
			cs = append(cs, fmt.Sprintf("%d dismissed", len(dismissed)))
		}
		counts = strings.Join(cs, ", ")
	}
	r.Lines = append(r.Lines, label("findings", width)+counts)

	for _, f := range record.Findings {
		where := cmp.rename(f.Where)
		switch f.Disposition {
		case "fixed":
			if prev := record.previous(f.ID); prev != nil && prev.Answer == "stands" && prev.Disposition == "fixed" {
				flags = append(flags, f.ID+" is marked fixed, and the last audit found it still stands")
			}
		case "dismissed":
			if !reads(folds, where, f.Claim) {
				flags = append(flags, f.ID+" is dismissed, and its claim no longer reads as recorded")
			}
			for _, e := range f.Evidence {
				tip, ok := tips[e.Source]
				c := slices.IndexFunc(cited, func(s citedSource) bool { return s.cite.ID == e.Source })
				if ok && tip != "" && c >= 0 && evidenceChanged(ctx, ms[cited[c].url].m, e, tip) {
					flags = append(flags, f.ID+" is dismissed, and its evidence has changed")
					break
				}
			}
		}
		if f.Kind == "tip-only" {
			for _, e := range f.Evidence {
				res, ok := resolvedBy[e.Source]
				c := slices.IndexFunc(cited, func(s citedSource) bool { return s.cite.ID == e.Source })
				if ok && c >= 0 && res.at != "" && (res.kind == citeCommit || res.kind == citeTag) && ms[cited[c].url].m.IsAncestor(ctx, e.Commit, res.at) {
					flags = append(flags, f.ID+": citation now at "+short(res.at))
					break
				}
			}
		}
	}
	for _, x := range flags {
		r.Lines = append(r.Lines, label("flag", width)+x)
	}
	if len(unread) > 0 {
		r.Lines = append(r.Lines, label("unread", width)+strings.Join(unread, ", "))
	}

	// The reasons, in D12's order.
	r.Reasons = movedReasons
	for _, x := range unaudited {
		r.Reasons = append(r.Reasons, "no audit has read "+x)
	}
	if len(stale) > 0 {
		word := "scenes "
		if len(stale) == 1 {
			word = "scene "
		}
		r.Reasons = append(r.Reasons, "no audit has read "+word+strings.Join(stale, ", "))
	}
	switch {
	case len(unknown) > 0:
		r.Standing, r.Reasons = Unknown, unknown
	case len(r.Reasons) > 0:
		r.Standing = Due
	default:
		r.Standing = Current
	}
	tail()
	return r, ctx.Err()
}

// label pads a line's label to the report's width.
func label(s string, width int) string { return fmt.Sprintf("%-*s", width, s) }

func (r *Report) width(cited []citedSource) int {
	w := 8
	for _, c := range cited {
		w = max(w, len(c.cite.ID))
	}
	return w + 2
}

// scenesCiting returns the scenes whose cites reach a path of source id: the path, or a path it holds or lies in.
func scenesCiting(pf *pieceFile, id, path string) []string {
	var out []string
	for _, s := range pf.p.Scenes {
		for _, c := range pf.scenes[s.ID].cites {
			x := strings.TrimSuffix(c.path, "/")
			if c.id == id && (covers(path, x) || covers(x, path)) {
				out = append(out, s.ID)
				break
			}
		}
	}
	return out
}

// Suggestion is what tudeo voice and tudeo publish print (043c D10, D12).
type Suggestion struct {
	Due     bool     // the standing is NoAudit or Due
	Reasons []string // D12's reasons, or, for a standing that cannot tell, why
	Command string   // tudeo audit <piece file>
	Mirrors string   // as Report.Mirrors
	Notes   []string // each fetch that failed
}

// Suggest returns the piece's suggestion. fetch overrides o.Offline: tudeo publish passes true, and tudeo voice
// false, so voice runs no fetch and reads the mirrors as they stand (6d63 D16).
func Suggest(ctx context.Context, o Options, fetch bool) (Suggestion, error) {
	o.Offline = !fetch
	r, err := Status(ctx, o)
	if err != nil {
		return Suggestion{}, err
	}
	s := Suggestion{Command: "tudeo audit " + o.Piece, Mirrors: r.Mirrors, Notes: r.Notes}
	switch r.Standing {
	case NoAudit, Due:
		s.Due, s.Reasons = true, r.Reasons
	case Unknown:
		s.Reasons = r.Reasons
	}
	return s, nil
}

// String returns `an audit may be due: <reasons>; run <command> (mirrors <age>)`, the line the callers print.
func (s Suggestion) String() string {
	line := "an audit may be due: " + strings.Join(s.Reasons, "; ") + "; run " + s.Command
	if s.Mirrors != "" {
		line += " (mirrors " + s.Mirrors + ")"
	}
	return line
}
