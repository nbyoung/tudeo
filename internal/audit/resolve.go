package audit

import (
	"context"
	"fmt"
	"path"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/nbyoung/tudeo/internal/lang"
	"github.com/nbyoung/tudeo/internal/mirror"
)

// The kinds of citation (D3).
const (
	citeCommit     = "commit"
	citeTag        = "tag"
	citeBranch     = "branch"
	citeUnresolved = "unresolved"
)

// fetched is one mirror as this run holds it.
type fetched struct {
	m   *mirror.Mirror
	now bool  // this run fetched it
	err error // why the fetch failed
}

// age returns when the mirror was last fetched, and false when it never was.
func (f *fetched) age() (time.Time, bool) { return f.m.Fetched() }

type fetches struct {
	mu    sync.Mutex
	byURL map[string]*fetched
}

// mirrors opens the mirror of each URL and, unless offline, fetches it once a run, at most four at a time (D3).
func (o Options) mirrors(ctx context.Context, urls []string) (map[string]*fetched, error) {
	cache := o.fetches
	if cache == nil {
		cache = &fetches{}
	}
	if cache.byURL == nil {
		cache.byURL = map[string]*fetched{}
	}
	var wg sync.WaitGroup
	sem := make(chan struct{}, 4)
	out := map[string]*fetched{}
	for _, url := range urls {
		if f := cache.byURL[url]; f != nil {
			out[url] = f
			continue
		}
		f := &fetched{m: mirror.Open(o.mirrorDir(), url)}
		cache.byURL[url], out[url] = f, f
		if o.Offline {
			continue
		}
		wg.Add(1)
		sem <- struct{}{}
		go func() {
			defer wg.Done()
			defer func() { <-sem }()
			if err := f.m.Fetch(ctx); err != nil {
				f.err = err
			} else {
				f.now = true
			}
		}()
	}
	wg.Wait()
	return out, ctx.Err()
}

// resolved is a citation resolved against its mirror (D3).
type resolved struct {
	kind  string
	ref   string // the ref measured against: the trunk, or the branch the citation names; "" without a trunk
	cited string // the citation's commit when the brief gives two commits; ""
	read  string // the tip of ref, or the cited commit of a source with no trunk
	at    string // the commit the citation resolves to; "" when it names none
	off   bool   // the cited commit is no ancestor of the read commit
	why   string // why the brief gives one commit
	warns []string
}

var hexAny = regexp.MustCompile(`^[0-9a-fA-F]+$`)

// resolveCitation applies D3's table to the citation value against the mirror of source id.
func resolveCitation(ctx context.Context, f *fetched, id, value string, now time.Time) (resolved, error) {
	m := f.m
	r := resolved{kind: citeUnresolved}
	trunk, hasTrunk := m.Trunk()
	tip := ""
	if hasTrunk {
		t, err := m.Tip(ctx)
		if err != nil {
			return r, err
		}
		tip = t
	}
	warn := func(format string, args ...any) { r.warns = append(r.warns, fmt.Sprintf(format, args...)) }
	age := func() string {
		if t, ok := f.age(); ok {
			return lang.AgeText(now.Sub(t))
		}
		return "never"
	}
	var cands []string
	branch, tag := false, false
	if value != "" {
		if hexAny.MatchString(value) {
			c, err := m.Candidates(ctx, value)
			if err != nil {
				return r, err
			}
			cands = c
		}
		refs, err := m.RefsNamed(ctx, value)
		if err != nil {
			return r, err
		}
		for _, x := range refs {
			branch = branch || x == "refs/heads/"+value
			tag = tag || x == "refs/tags/"+value
		}
	}
	var err error
	switch {
	case len(cands) == 1:
		r.kind, r.at = citeCommit, cands[0]
		if branch || tag {
			warn("%s reads as a commit, but %s has a branch or tag of that name, which Git commands given it would read; cite more digits", value, id)
		}
	case branch:
		r.kind, r.ref = citeBranch, value
		if r.at, err = m.Resolve(ctx, "refs/heads/"+value); err != nil {
			return r, err
		}
		r.read = r.at
		r.why = "the citation names the branch " + value
		warn("the audit reads %s at %s and has no earlier text to compare", value, short(r.at))
		return r, nil
	case tag:
		r.kind = citeTag
		if r.at, err = m.Resolve(ctx, "refs/tags/"+value); err != nil {
			return r, err
		}
		warn("the citation names the tag %s; tudeo audit --record prints its commit", value)
	default:
		switch {
		case value == "":
			r.why = "the citation names no commit"
		case len(cands) > 1:
			r.why = fmt.Sprintf("%s names %d commits in %s's mirror", value, len(cands), id)
		default:
			r.why = fmt.Sprintf("commit %s is not in %s's mirror (fetched %s ago)", value, id, age())
		}
		if !hasTrunk {
			return r, fmt.Errorf("source %s: %s, and the source has no trunk to read", id, r.why)
		}
		warn("%s; the audit reads the tip of %s", r.why, trunk)
		r.ref, r.read = trunk, tip
		return r, nil
	}
	if !hasTrunk {
		r.read = r.at
		r.why = "the source has no trunk, so nothing later exists to compare"
		return r, nil
	}
	r.ref, r.read = trunk, tip
	if r.at != tip {
		r.cited = r.at
		r.off = !m.IsAncestor(ctx, r.cited, tip)
	} else {
		r.why = "the citation names the tip of " + trunk
	}
	return r, nil
}

// sourcePaths returns the paths of source id: its own `paths` and the paths its scenes' cites name, anchors removed.
// A cited path that a listed path covers adds nothing; a path that leaves the source, or holds a wildcard, warns and
// is left out (D4).
func (pf *pieceFile) sourcePaths(c Citation) (paths []string, warns []string) {
	seen := map[string]bool{}
	add := func(raw string, line, col int, listed []string) {
		p := path.Clean(strings.TrimSuffix(raw, "/"))
		if !plainPath(raw) || !plainPath(p) {
			warns = append(warns, warning(pf.file, line, col, "source %s: the path %q holds a wildcard or leaves the source; it is left out", c.ID, raw))
			return
		}
		for _, d := range listed {
			if covers(d, p) {
				return
			}
		}
		if !seen[p] {
			seen[p] = true
			paths = append(paths, p)
		}
	}
	for _, p := range c.Paths {
		add(p, c.Pos.Line, c.Pos.Col, nil)
	}
	listed := append([]string(nil), paths...)
	for _, s := range pf.p.Scenes {
		for _, x := range pf.scenes[s.ID].cites {
			if x.id == c.ID {
				add(x.path, x.line, x.column, listed)
			}
		}
	}
	return paths, warns
}
