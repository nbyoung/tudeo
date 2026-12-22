package audit

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
)

// previousAudit is the brief's last section.
type previousAudit struct {
	record   *Record
	sources  []RecordSource
	findings []previousFinding
}

type previousFinding struct {
	Finding
	was       []string // the scene names the record holds, where renamed
	locations []string // per evidence item
	facts     fact
}

// previousAudit computes the facts of each finding of the record, exports the evidence that the new brief does not
// hold, and words them (D4, D10).
func (o Options) previousAudit(ctx context.Context, ms map[string]*fetched, pf *pieceFile, st *state, sources []*briefSource, record *Record, dir string) (*previousAudit, error) {
	prev := &previousAudit{record: record, sources: record.Audit.Sources}
	scenes := compareScenes(record.Audit.Scenes, st.Scenes)
	folds := pf.sceneFolds()
	for _, f := range record.Findings {
		p := previousFinding{Finding: f}
		p.was = f.Where
		p.Where = scenes.rename(f.Where)
		p.facts = fact{ID: f.ID, Reads: reads(folds, p.Where, f.Claim)}
		cited := map[string]bool{}
		for _, e := range f.Evidence {
			cited[e.Source] = true
		}
		for _, w := range p.Where {
			for _, c := range pf.scenes[w].cites {
				cited[c.id] = true
			}
		}
		for _, s := range sources {
			if cited[s.cite.ID] && advanced(s.res, record.source(s.cite.ID)) {
				p.facts.Advanced = true
			}
		}
		for _, e := range f.Evidence {
			var s *briefSource
			for _, x := range sources {
				if x.cite.ID == e.Source {
					s = x
				}
			}
			if s == nil {
				p.locations = append(p.locations, "the piece no longer cites "+e.Source)
				p.facts.Changed = append(p.facts.Changed, false)
				continue
			}
			m := ms[s.url].m
			p.facts.Changed = append(p.facts.Changed, evidenceChanged(ctx, m, e, s.res.read))
			obj, _, ok := m.Object(ctx, e.Commit, e.Path)
			if !ok {
				p.locations = append(p.locations, "no longer in the mirror")
				continue
			}
			loc := ""
			for _, c := range s.commitsOf() {
				if o2, _, ok := m.Object(ctx, c, e.Path); ok && o2 == obj {
					loc = location(e.Source, c, e.Path)
				}
			}
			if loc == "" {
				if err := m.Pin(ctx, e.Commit); err != nil {
					return nil, err
				}
				if _, _, err := export(ctx, m, e.Commit, e.Path, filepath.Join(dir, "sources", e.Source, short(e.Commit))); err != nil {
					return nil, err
				}
				loc = location(e.Source, e.Commit, e.Path)
			}
			p.locations = append(p.locations, "`"+loc+"`")
		}
		st.Facts = append(st.Facts, p.facts)
		prev.findings = append(prev.findings, p)
	}
	return prev, ctx.Err()
}

// reads reports whether the claim's folded words occur in the text of a scene it names.
func reads(folds map[string]string, where []string, claim string) bool {
	for _, w := range where {
		if quotes(folds[w], claim) {
			return true
		}
	}
	return false
}

func (p *previousAudit) write(b *strings.Builder) {
	w := func(format string, args ...any) { fmt.Fprintf(b, format, args...) }
	a := p.record.Audit
	w("## The previous audit\n\n")
	w("%s\n", render("previous", nil))
	w("The audit of %s, brief `%s`, by the model `%s`, read:\n\n", a.Date, a.Brief, a.Model)
	for _, s := range p.sources {
		line := fmt.Sprintf("- `%s` at `%s`", s.ID, short(s.Read))
		if s.Cited != "" {
			line += fmt.Sprintf(", cited `%s`", short(s.Cited))
		}
		w("%s\n", line)
	}
	w("\n")
	if len(p.findings) == 0 {
		w("It found nothing: `previous` needs no answer.\n")
		return
	}
	for _, f := range p.findings {
		where := make([]string, len(f.Where))
		for i, s := range f.Where {
			where[i] = "`" + s + "`"
			if s != f.was[i] {
				where[i] += " (was `" + f.was[i] + "`)"
			}
		}
		w("### %s: %s in %s\n\n", f.ID, f.Kind, strings.Join(where, ", "))
		w("Claim:\n\n%s\n", fenced("", f.Claim))
		if len(f.Evidence) > 0 {
			w("Evidence:\n\n")
			for i, e := range f.Evidence {
				w("- `%s` `%s` `%s` lines %s: %s\n", e.Source, short(e.Commit), e.Path, e.Lines, f.locations[i])
			}
			w("\n")
		}
		if f.Missing != "" {
			w("Missing source:\n\n%s\n", fenced("", f.Missing))
		}
		if f.Note != "" {
			w("Note:\n\n%s\n", fenced("", f.Note))
		}
		if f.Suggestion != "" {
			w("Suggestion:\n\n%s\n", fenced("", f.Suggestion))
		}
		disposition := f.Disposition
		if disposition == "" {
			disposition = "open"
		}
		w("- Disposition: %s\n", disposition)
		if f.Reason != "" {
			w("\nThe author's reason:\n\n%s\n", fenced("", f.Reason))
		}
		claim := "reads as recorded"
		if !f.facts.Reads {
			claim = "reworded or removed"
		}
		w("- The claim: %s\n", claim)
		if f.facts.Advanced {
			w("- The citation advanced: yes\n")
		} else {
			w("- The citation advanced: no\n")
		}
		for i, c := range f.facts.Changed {
			state := "unchanged"
			if c {
				state = "changed"
			}
			w("- Evidence item %d: %s\n", i+1, state)
		}
		w("\n")
	}
}
