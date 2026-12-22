package audit

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/nbyoung/tudeo/internal/lang"
	"github.com/nbyoung/tudeo/internal/mirror"
	"github.com/nbyoung/tudeo/internal/piece"
)

// Recorded is what Record wrote.
type Recorded struct {
	File     string
	Warnings []lang.Finding
	Report   string // the report of D9 and the citation advice of D11
}

// outcome is a line of the report.
type outcome struct{ id, where, kind, what string }

// RecordFindings validates the findings file against the audit directory's brief and writes pieces/<piece>.audit.yaml. It
// fetches nothing, since the brief's commits are pinned, and never edits the piece. A *Rejected error carries every
// problem of the file, and nothing is written.
func RecordFindings(ctx context.Context, o Options, findingsFile string) (*Recorded, error) {
	pf, err := loadPiece(o.Piece)
	if err != nil {
		return nil, err
	}
	name := pf.p.Name
	dir, err := o.Dir(name)
	if err != nil {
		return nil, err
	}
	noBrief := fmt.Errorf("no brief for %s; run tudeo audit %s", name, o.Piece)
	if _, err := os.Stat(stateFile(dir)); err != nil {
		return nil, noBrief
	}
	unlock, err := lockDir(dir)
	if err != nil {
		return nil, err
	}
	defer unlock()
	st, err := loadState(dir)
	if os.IsNotExist(err) {
		return nil, noBrief
	} else if err != nil {
		return nil, err
	}
	recordFile := RecordPath(o.Piece, name)
	disk, _, err := readRecord(recordFile, name)
	if err != nil {
		return nil, err
	}
	var baseline *Record
	if st.Baseline != "" {
		file := filepath.Join(dir, "baseline.audit.yaml")
		if baseline, _, err = readRecord(file, name); err != nil {
			return nil, err
		} else if baseline == nil {
			return nil, fmt.Errorf("%s is missing; run tudeo audit %s again", file, o.Piece)
		}
	}
	data, err := os.ReadFile(findingsFile)
	if err != nil {
		return nil, err
	}
	now := Hashes(pf.p, filepath.Dir(o.Piece))
	c := &checker{file: findingsFile, dir: relSlash(o.root(), dir), st: st, baseline: baseline, folds: pf.sceneFolds()}
	if baseline != nil {
		c.scenes = compareScenes(baseline.Audit.Scenes, st.Scenes)
	}
	doc, found := c.check(data)
	since := compareScenes(st.Scenes, now)
	var moved []string
	moved = append(moved, sortedNames(since.changed)...)
	moved = append(moved, since.added...)
	moved = append(moved, since.removed...)
	for old, n := range since.renamed {
		moved = append(moved, n+" (was "+old+")")
	}
	if len(moved) > 0 {
		slices.Sort(moved)
		found = append(found, lang.Finding{File: o.Piece, Line: 1, Col: 1, Sev: lang.Warning,
			Msg: "the piece changed since the brief: scenes " + strings.Join(moved, ", ") + "; the record keeps what the audit read, so --status lists them"})
	}
	if slices.ContainsFunc(found, func(f lang.Finding) bool { return f.Sev == lang.Error }) {
		return nil, &Rejected{found}
	}
	rec, lines, err := o.reconcile(ctx, pf, st, disk, baseline, doc, c.scenes, now)
	if err != nil {
		return nil, err
	}
	out, err := rec.encode()
	if err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if err := writeAtomic(ctx, recordFile, out); err != nil {
		return nil, err
	}
	res := &Recorded{File: recordFile, Warnings: found}
	res.Report = o.report(ctx, pf, st, rec, lines)
	return res, nil
}

// reconcile builds the new record from the answers and the new findings (D10).
func (o Options) reconcile(ctx context.Context, pf *pieceFile, st *state, disk, baseline *Record, doc *findingsDoc, scenes comparison, nowScenes []SceneHash) (*Record, []outcome, error) {
	rec := &Record{Piece: st.Piece, Next: 1, Notes: strings.TrimSpace(doc.Notes), Findings: []Finding{},
		Audit: Audit{Date: st.Date, Brief: st.Brief, Prompt: st.Prompt, Model: doc.Model, Scenes: st.Scenes}}
	header := map[string][]string{}
	for _, h := range doc.Sources {
		for _, p := range h.Paths {
			header[h.ID] = append(header[h.ID], strings.TrimSuffix(p, "/"))
		}
	}
	for _, s := range st.Sources {
		r := RecordSource{ID: s.ID, URL: s.URL, Ref: s.Ref, Cited: s.Cited, Read: s.Read}
		unread := s.unreadFiles(header[s.ID])
		for _, p := range s.Paths {
			p.Unread = slices.ContainsFunc(unread, func(f string) bool { return covers(p.Path, f) })
			r.Paths = append(r.Paths, p)
		}
		rec.Audit.Sources = append(rec.Audit.Sources, r)
	}
	var lines []outcome
	resolvedOf := o.resolvedNow(ctx, pf, st)
	folds := pf.sceneFolds()
	answers := map[string]answer{}
	for _, a := range doc.Previous {
		answers[a.ID] = a
	}
	replacedBy := map[string]string{}
	if baseline != nil {
		rec.Next = max(baseline.Next, 1)
	}
	next := rec.Next
	for i, f := range doc.Findings {
		for _, x := range f.Replaces {
			if _, dup := replacedBy[x]; !dup {
				replacedBy[x] = fmt.Sprintf("F%d", next+i)
			}
		}
	}
	if baseline != nil {
		for _, old := range baseline.Findings {
			a := answers[old.ID]
			where := scenes.rename(old.Where)
			// The author may have set a disposition after the brief.
			carried := old
			if d := disk.finding(old.ID); d != nil {
				carried = *d
				if d.Disposition == "" && disk.Audit.Brief == st.Brief {
					if p := disk.previous(old.ID); p != nil && p.Disposition == "dismissed" && p.Reason != "" && p.Answer == "stands" {
						carried.Disposition, carried.Reason = "dismissed", p.Reason // the first record dropped it
					}
				}
			}
			if a.Answer == "stands" {
				f := old
				f.Where, f.Claim, f.Evidence = where, strings.TrimSpace(a.Claim), full(st, a.Evidence)
				if a.Note != "" {
					f.Note = a.Note
				}
				if a.Suggestion != "" {
					f.Suggestion = a.Suggestion
				}
				f.Disposition, f.Reason = carried.Disposition, carried.Reason
				p := Previous{ID: f.ID, Answer: "stands", Disposition: carried.Disposition}
				what := "stands, " + disposition(f.Disposition)
				if f.Disposition == "dismissed" {
					why := ""
					switch {
					case piece.Fold(a.Claim) != piece.Fold(old.Claim):
						why = "the claim reads differently"
					case o.anyChanged(ctx, st, old.Evidence):
						why = "the evidence changed"
					}
					if why != "" {
						p.Reason, f.Disposition, f.Reason = f.Reason, "", ""
						what = "stands; dismissal lapses: " + why
					}
				}
				rec.Findings = append(rec.Findings, f)
				rec.Previous = append(rec.Previous, p)
				lines = append(lines, outcome{f.ID, strings.Join(f.Where, ","), f.Kind, what})
				continue
			}
			p := Previous{ID: old.ID, Answer: "gone", Reason: strings.TrimSpace(a.Reason), Disposition: carried.Disposition, By: replacedBy[old.ID]}
			if !reads(folds, where, old.Claim) {
				p.Cause = append(p.Cause, "claim reworded")
			}
			if o.advancedSince(resolvedOf, baseline, old, pf, where) {
				p.Cause = append(p.Cause, "citation advanced")
			}
			if o.anyChanged(ctx, st, old.Evidence) {
				p.Cause = append(p.Cause, "evidence changed")
			}
			rec.Previous = append(rec.Previous, p)
			what := "gone"
			if p.By != "" {
				what += ", replaced by " + p.By
			}
			if len(p.Cause) > 0 {
				what += ": " + strings.Join(p.Cause, ", ")
			} else {
				what += " with no change Tudeo can see"
			}
			lines = append(lines, outcome{old.ID, strings.Join(where, ","), old.Kind, what})
		}
	}
	for _, f := range doc.Findings {
		x := Finding{ID: fmt.Sprintf("F%d", rec.Next), Where: f.where(), Kind: f.Kind, Claim: strings.TrimSpace(f.Claim),
			Evidence: full(st, f.Evidence), Missing: f.Missing, Note: f.Note, Suggestion: f.Suggestion}
		rec.Next++
		rec.Findings = append(rec.Findings, x)
		lines = append(lines, outcome{x.ID, strings.Join(x.Where, ","), x.Kind, "new: " + clip(x.Claim, 60)})
	}
	slices.SortStableFunc(rec.Findings, func(a, b Finding) int { return number(a.ID) - number(b.ID) })
	slices.SortStableFunc(rec.Previous, func(a, b Previous) int { return number(a.ID) - number(b.ID) })
	slices.SortStableFunc(lines, func(a, b outcome) int { return number(a.id) - number(b.id) })
	return rec, lines, ctx.Err()
}

// full writes each evidence item's commit in full and its lines as a range.
func full(st *state, ev []Evidence) []Evidence {
	var out []Evidence
	for _, e := range ev {
		if s := st.source(e.Source); s != nil {
			for _, c := range s.commits() {
				if prefixOf(c, e.Commit) {
					e.Commit = c
				}
			}
		}
		if a, b, ok := parseLines(e.Lines); ok {
			e.Lines = fmt.Sprintf("%d-%d", a, b)
		}
		out = append(out, e)
	}
	return out
}

func (o Options) anyChanged(ctx context.Context, st *state, ev []Evidence) bool {
	for _, e := range ev {
		if s := st.source(e.Source); s != nil && evidenceChanged(ctx, mirror.Open(o.mirrorDir(), s.URL), e, s.Read) {
			return true
		}
	}
	return false
}

// resolvedNow resolves the piece's citations, as it stands now, against the mirrors as they stand.
func (o Options) resolvedNow(ctx context.Context, pf *pieceFile, st *state) map[string]resolved {
	out := map[string]resolved{}
	for _, c := range pf.sources {
		s := st.source(c.ID)
		if s == nil {
			continue
		}
		if _, done := out[c.ID]; done {
			continue
		}
		r, err := resolveCitation(ctx, &fetched{m: mirror.Open(o.mirrorDir(), s.URL)}, c.ID, c.Commit, o.now())
		if err == nil {
			out[c.ID] = r
		}
	}
	return out
}

// advancedSince reports whether the citation of a source that the finding's evidence or scenes cite has advanced.
func (o Options) advancedSince(now map[string]resolved, baseline *Record, f Finding, pf *pieceFile, where []string) bool {
	ids := map[string]bool{}
	for _, e := range f.Evidence {
		ids[e.Source] = true
	}
	for _, w := range where {
		for _, c := range pf.scenes[w].cites {
			ids[c.id] = true
		}
	}
	for id := range ids {
		if r, ok := now[id]; ok && advanced(r, baseline.source(id)) {
			return true
		}
	}
	return false
}

func disposition(d string) string {
	if d == "" {
		return "open"
	}
	return d
}

func clip(s string, n int) string {
	s = collapse(s)
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	return string([]rune(s)[:n]) + "…"
}

// report words the report of D9 and the citation advice of D11.
func (o Options) report(ctx context.Context, pf *pieceFile, st *state, rec *Record, lines []outcome) string {
	var b strings.Builder
	w := func(format string, args ...any) { fmt.Fprintf(&b, format, args...) }
	w("%s: the audit of %s, brief %s, %s\n", relSlash(o.root(), RecordPath(o.Piece, rec.Piece)), rec.Audit.Date, rec.Audit.Brief,
		plural(len(rec.Findings), "finding"))
	var ww, kw, iw int
	for _, l := range lines {
		iw, ww, kw = max(iw, len(l.id)), max(ww, len(l.where)), max(kw, len(l.kind))
	}
	for _, l := range lines {
		w("  %-*s  %-*s  %-*s  %s\n", iw, l.id, ww, l.where, kw, l.kind, l.what)
	}
	nNew, nStand, nGone := 0, 0, 0
	for _, l := range lines {
		switch {
		case strings.HasPrefix(l.what, "new:"):
			nNew++
		case strings.HasPrefix(l.what, "stands"):
			nStand++
		default:
			nGone++
		}
	}
	open, fixed, dismissed := tally(rec.Findings)
	w("findings: %d new, %d stand, %d gone; %d open, %d fixed, %d dismissed\n", nNew, nStand, nGone, len(open), len(fixed), len(dismissed))
	b.WriteString(o.advice(ctx, pf, st, rec))
	w("The audit binds nothing: the piece still cuts and releases. Commit the record beside the piece to keep it.\n")
	return b.String()
}

func tally(fs []Finding) (open, fixed, dismissed []string) {
	for _, f := range fs {
		switch f.Disposition {
		case "fixed":
			fixed = append(fixed, f.ID)
		case "dismissed":
			dismissed = append(dismissed, f.ID)
		default:
			open = append(open, f.ID)
		}
	}
	return
}

// advice words the citation lines to paste (D11).
func (o Options) advice(ctx context.Context, pf *pieceFile, st *state, rec *Record) string {
	var b strings.Builder
	w := func(format string, args ...any) { fmt.Fprintf(&b, format, args...) }
	now := o.resolvedNow(ctx, pf, st)
	seen := map[string]bool{}
	for _, c := range pf.sources {
		s := st.source(c.ID)
		if s == nil || seen[c.ID] {
			continue
		}
		seen[c.ID] = true
		r, ok := now[c.ID]
		// A source whose citation already names the read commit prints nothing.
		if ok && r.kind == citeCommit && r.at == s.Read {
			continue
		}
		w("  line %d, source %s:  commit: \"%s\"\n", c.CommitPos.Line, c.ID, s.Read)
		switch {
		case ok && r.kind == citeBranch:
			w("    pins the branch %s at the commit the audit read\n", r.ref)
		case ok && r.kind == citeCommit:
			var tip, changed []string
			for _, f := range rec.Findings {
				if !slices.ContainsFunc(f.Evidence, func(e Evidence) bool { return e.Source == c.ID }) {
					continue
				}
				switch f.Kind {
				case "tip-only":
					tip = append(tip, f.ID)
				case "changed":
					changed = append(changed, f.ID)
				}
			}
			for _, id := range tip {
				w("    advancing settles %s (tip-only)\n", id)
			}
			for _, id := range changed {
				w("    first fix %s (changed): the read commit no longer supports it\n", id)
			}
			if len(tip)+len(changed) == 0 {
				w("    nothing in this audit depends on it; it records that the audit read %s's tip\n", s.Ref)
			}
		default:
			w("    the commit the audit read\n")
		}
		if paths, renamed := renamedPaths(ctx, mirror.Open(o.mirrorDir(), s.URL), s, c.Paths); renamed {
			w("    paths: [%s]\n", strings.Join(paths, ", "))
		}
	}
	if b.Len() == 0 {
		return "each citation names the commit the audit read\n"
	}
	return "To cite the commits this audit read, set in " + relSlash(o.root(), o.Piece) + ":\n" + b.String()
}

// renamedPaths returns the source's `paths` with each path that the read commit renamed under its new name.
func renamedPaths(ctx context.Context, m *mirror.Mirror, s *stateSource, paths []string) ([]string, bool) {
	if s.Cited == "" {
		return nil, false
	}
	out, renamed := append([]string(nil), paths...), false
	for i, p := range out {
		if to, ok := m.Renamed(ctx, s.Cited, s.Read, strings.TrimSuffix(p, "/")); ok {
			out[i], renamed = to, true
		}
	}
	return out, renamed
}
