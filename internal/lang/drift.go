package lang

import (
	"context"
	"fmt"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/nbyoung/tudeo/internal/mirror"
	"github.com/nbyoung/tudeo/internal/yamlx"
	"gopkg.in/yaml.v3"
)

// Mirror is what a check reads of a source's mirror. *mirror.Mirror satisfies it; a test passes a fake.
type Mirror interface {
	Exists() bool
	Fetch(ctx context.Context) error
	Fetched() (time.Time, bool)
	Trunk() (string, bool)
	Tip(ctx context.Context) (string, error)
	Candidates(ctx context.Context, prefix string) ([]string, error)
	RefsNamed(ctx context.Context, name string) ([]string, error)
	Pin(ctx context.Context, commit string) error
	Object(ctx context.Context, commit, path string) (id string, dir, ok bool)
	Changes(ctx context.Context, from, to, path string) (int, mirror.Commit, error)
	IsAncestor(ctx context.Context, a, b string) bool
}

// maxFetches is how many sources one run fetches at a time (D16).
const maxFetches = 4

var (
	commitRe = regexp.MustCompile(`^[0-9a-f]{7,40}$`)
	citeRe   = regexp.MustCompile(`^([a-z0-9][a-z0-9-]*):([^#]+)(#.*)?$`)
)

// citingPiece is a piece that cites sources, with the audit record beside it.
type citingPiece struct {
	file  string // as displayed
	doc   *yamlx.Doc
	audit *yamlx.Doc // nil when the piece has no readable record
	urls  map[string]string
}

// measure resolves the citations of the pieces and measures their drift (D17, D18). It appends the findings and the
// sources' states to r.
func (r *Report) measure(ctx context.Context, o Options, pieces []citingPiece) error {
	now := o.Now
	if now == nil {
		now = time.Now
	}
	open := o.Open
	if open == nil {
		dir := o.Mirrors
		if dir == "" {
			dir = mirror.Dir()
		}
		open = func(url string) Mirror { return mirror.Open(dir, url) }
	}
	// Each source that a piece cites at a commit takes part, once by URL.
	type state struct {
		SourceState
		src Mirror
	}
	var order []string
	states := map[string]*state{}
	urlOf := func(p citingPiece, s *yaml.Node) (id, url string) {
		if n := yamlx.Value(s, "id"); n != nil && n.Kind == yaml.ScalarNode {
			id = n.Value
		}
		if n := yamlx.Value(s, "url"); n != nil && n.Kind == yaml.ScalarNode {
			return id, n.Value
		}
		return id, p.urls[id]
	}
	for _, p := range pieces {
		for _, s := range yamlx.Items(yamlx.Value(p.doc.Root, "sources")) {
			id, url := urlOf(p, s)
			c := yamlx.Value(s, "commit")
			if url == "" || c == nil || c.Kind != yaml.ScalarNode || states[url] != nil {
				continue
			}
			states[url] = &state{SourceState: SourceState{ID: id, URL: url}, src: open(url)}
			order = append(order, url)
		}
	}
	// Fetch each at most four at a time.
	var wg sync.WaitGroup
	sem := make(chan struct{}, maxFetches)
	for _, url := range order {
		st := states[url]
		if o.Offline {
			continue
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			if err := st.src.Fetch(ctx); err != nil {
				st.Err = err
			} else {
				st.Fetched = true
			}
		}()
	}
	wg.Wait()
	if err := ctx.Err(); err != nil {
		return err
	}
	for _, url := range order {
		st := states[url]
		if t, ok := st.src.Fetched(); ok && st.src.Exists() {
			st.Age = t
		}
		st.Trunk, _ = st.src.Trunk()
		r.Sources = append(r.Sources, st.SourceState)
	}
	age := func(src Mirror) string {
		t, _ := src.Fetched()
		return AgeText(now().Sub(t))
	}
	pinned := map[string]bool{}
	for _, p := range pieces {
		r.Findings = append(r.Findings, anchorHints(p)...)
		for i, s := range yamlx.Items(yamlx.Value(p.doc.Root, "sources")) {
			id, url := urlOf(p, s)
			st := states[url]
			cn := yamlx.Value(s, "commit")
			if st == nil || cn == nil || st.Age.IsZero() {
				continue // nothing resolves: the sources line says so
			}
			src, c := st.src, cn.Value
			loc := []string{"sources", itoa(i), "commit"}
			add := func(n *yaml.Node, sev Severity, loc []string, format string, args ...any) {
				r.Findings = append(r.Findings, Finding{File: p.file, Line: n.Line, Col: n.Column, Sev: sev, Loc: loc,
					Msg: fmt.Sprintf("sources[%d].%s: ", i, strings.TrimPrefix(joinPath(loc), "sources["+itoa(i)+"].")) + fmt.Sprintf(format, args...)})
			}
			if !commitRe.MatchString(c) {
				continue // a branch or a tag name: the schema's warning stands, and nothing resolves
			}
			cands, err := src.Candidates(ctx, c)
			if err != nil {
				return ctx.Err()
			}
			switch {
			case len(cands) == 0:
				add(cn, Warning, loc, "commit %s is not in %s's mirror (fetched %s ago); tudeo check measures no drift for it", c, id, age(src))
				continue
			case len(cands) > 1:
				add(cn, Warning, loc, "%s names %d commits in %s's mirror; drift goes unmeasured until the citation lengthens", c, len(cands), id)
				continue
			}
			full := cands[0]
			if key := url + " " + full; !pinned[key] {
				pinned[key] = true
				src.Pin(ctx, full)
			}
			if refs, _ := src.RefsNamed(ctx, c); len(refs) > 0 {
				add(cn, Warning, loc, "%s reads as a commit, but %s has a branch or tag of that name, which Git commands given it would read; cite more digits", c, id)
			}
			var paths []string
			pathNodes := yamlx.Items(yamlx.Value(s, "paths"))
			for _, n := range pathNodes {
				paths = append(paths, n.Value)
			}
			trunk, hasTrunk := src.Trunk()
			tip := ""
			if hasTrunk {
				tip, _ = src.Tip(ctx)
			}
			for j, n := range pathNodes {
				if n.Kind != yaml.ScalarNode || !plainPath(n.Value) {
					continue // the schema's warning stands; globs never expand
				}
				ploc := []string{"sources", itoa(i), "paths", itoa(j)}
				cid, _, ok := src.Object(ctx, full, n.Value)
				if !ok {
					add(n, Warning, ploc, "%s at %s has no path %s; tudeo check measures no drift for it", id, short(full), n.Value)
					continue
				}
				if tip == "" {
					continue
				}
				tid, _, tok := src.Object(ctx, tip, n.Value)
				if tok && tid == cid {
					continue
				}
				msg := driftText(ctx, src, p, id, full, tip, trunk, n.Value, tok)
				r.Findings = append(r.Findings, Finding{File: p.file, Line: n.Line, Col: n.Column, Sev: Drift, Loc: ploc,
					Msg: fmt.Sprintf("sources[%d].paths[%d]: ", i, j) + msg})
			}
		}
	}
	return ctx.Err()
}

// plainPath reports whether a path names one file or directory, as D15 requires.
func plainPath(p string) bool {
	if p == "" || strings.HasPrefix(p, "/") || strings.ContainsAny(p, "*?[") {
		return false
	}
	for _, seg := range strings.Split(p, "/") {
		if seg == ".." {
			return false
		}
	}
	return true
}

func short(commit string) string {
	if len(commit) > 7 {
		return commit[:7]
	}
	return commit
}

// driftText words one drift finding after D18.
func driftText(ctx context.Context, src Mirror, p citingPiece, id, cited, tip, trunk, pth string, atTip bool) string {
	n, last, _ := src.Changes(ctx, cited, tip, pth)
	date := last.Date.UTC().Format("2006-01-02")
	var sb strings.Builder
	if atTip {
		sb.WriteString(fmt.Sprintf("%s %s changed in %s on %s since %s", id, pth, counted(n, "commit"), trunk, short(cited)))
		if !src.IsAncestor(ctx, cited, tip) {
			sb.WriteString(fmt.Sprintf(" (%s is not on %s)", short(cited), trunk))
		}
		sb.WriteString(fmt.Sprintf(", the last %s (%s)", short(last.ID), date))
	} else {
		sb.WriteString(fmt.Sprintf("%s %s is gone from %s, removed in %s (%s)", id, pth, trunk, short(last.ID), date))
	}
	scenes := scenesCiting(ctx, src, p, id, cited, tip, pth)
	switch len(scenes) {
	case 0:
		sb.WriteString("; no scene cites it")
	case 1:
		sb.WriteString("; scene " + scenes[0] + " cites it")
	default:
		sb.WriteString("; scenes " + strings.Join(scenes, ", ") + " cite it")
	}
	sb.WriteString("; " + auditText(ctx, src, p, id, tip, pth))
	return sb.String()
}

func counted(n int, w string) string {
	if n == 1 {
		return "1 " + w
	}
	return fmt.Sprintf("%d %ss", n, w)
}

// scenesCiting returns the ids of the scenes whose cites name the path, or a path inside it whose own object changed.
func scenesCiting(ctx context.Context, src Mirror, p citingPiece, id, cited, tip, pth string) []string {
	var out []string
	for _, s := range yamlx.Items(yamlx.Value(p.doc.Root, "scenes")) {
		sid := yamlx.Value(s, "id")
		if sid == nil {
			continue
		}
	cites:
		for _, c := range yamlx.Items(yamlx.Value(s, "cites")) {
			m := citeRe.FindStringSubmatch(c.Value)
			if m == nil || m[1] != id {
				continue
			}
			cp := strings.TrimSuffix(path.Clean(m[2]), "/")
			if cp != pth && !strings.HasPrefix(cp, strings.TrimSuffix(pth, "/")+"/") {
				continue
			}
			if cp != pth {
				a, _, aok := src.Object(ctx, cited, cp)
				b, _, bok := src.Object(ctx, tip, cp)
				if aok == bok && a == b {
					continue
				}
			}
			out = append(out, sid.Value)
			break cites
		}
	}
	return out
}

// auditText words the last part of a drift finding from the record beside the piece.
func auditText(ctx context.Context, src Mirror, p citingPiece, id, tip, pth string) string {
	none := "no audit has read it"
	if p.audit == nil {
		return none
	}
	a := yamlx.Value(p.audit.Root, "audit")
	if a == nil || a.Kind != yaml.MappingNode {
		return none
	}
	date := ""
	if d := yamlx.Value(a, "date"); d != nil {
		date = d.Value
	}
	for _, s := range yamlx.Items(yamlx.Value(a, "sources")) {
		if sid := yamlx.Value(s, "id"); sid == nil || sid.Value != id {
			continue
		}
		read := yamlx.Value(s, "read")
		if read == nil || read.Value == "" {
			continue
		}
		covered := false
		for _, e := range yamlx.Items(yamlx.Value(s, "paths")) {
			n := yamlx.Value(e, "path") // the record's paths are { path, object, unread } (3fac D9)
			if n != nil && (n.Value == pth || strings.HasPrefix(pth, strings.TrimSuffix(n.Value, "/")+"/")) {
				covered = true
			}
		}
		if !covered {
			continue
		}
		a1, _, ok1 := src.Object(ctx, read.Value, pth)
		a2, _, ok2 := src.Object(ctx, tip, pth)
		if ok1 && ok2 && a1 == a2 {
			return fmt.Sprintf("the last audit (%s) read this content at %s; tudeo audit --record printed the citation to paste", date, short(read.Value))
		}
		return fmt.Sprintf("the last audit (%s) read %s", date, short(read.Value))
	}
	return none
}

// anchorHints returns the hint for each cites and goals.read entry that carries a #anchor: nothing resolves it.
func anchorHints(p citingPiece) []Finding {
	var out []Finding
	hint := func(loc []string, n *yaml.Node) {
		if n.Kind != yaml.ScalarNode || !strings.Contains(n.Value, "#") {
			return
		}
		_, anchor, _ := strings.Cut(n.Value, "#")
		out = append(out, Finding{File: p.file, Line: n.Line, Col: n.Column, Sev: Note, Loc: loc,
			Msg: where(p.doc.Root, loc) + fmt.Sprintf("nothing resolves the anchor #%s; tudeo check reads the path alone", anchor)})
	}
	for i, s := range yamlx.Items(yamlx.Value(p.doc.Root, "scenes")) {
		for j, c := range yamlx.Items(yamlx.Value(s, "cites")) {
			hint([]string{"scenes", itoa(i), "cites", itoa(j)}, c)
		}
	}
	if g := yamlx.Value(p.doc.Root, "goals"); g != nil {
		for j, c := range yamlx.Items(yamlx.Value(g, "read")) {
			hint([]string{"goals", "read", itoa(j)}, c)
		}
	}
	return out
}

// AgeText renders an age in minutes, hours or days.
func AgeText(d time.Duration) string {
	switch {
	case d < time.Minute:
		return "under a minute"
	case d < time.Hour:
		return counted(int(d/time.Minute), "minute")
	case d < 48*time.Hour:
		return counted(int(d/time.Hour), "hour")
	}
	return counted(int(d/(24*time.Hour)), "day")
}

var _ = filepath.Base
