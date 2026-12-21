package brief

import (
	"context"
	"fmt"
	"regexp"
	"sync"
	"time"

	"github.com/nbyoung/tudeo/internal/lang"
	"github.com/nbyoung/tudeo/internal/mirror"
)

// Pin is one source's pin.
type Pin struct {
	ID, URL string
	Ref     string    // the programme's ref, or the trunk's name; "" when neither exists
	Commit  string    // 40 hexadecimal digits; "" when the source stays unpinned
	Fetched bool      // fetched by this run
	Err     error     // why the fetch failed, or nil
	Age     time.Time // the mirror's last successful fetch; zero for no mirror
	Why     string    // why the source stays unpinned, for the report and the brief
	Export  Export    // what D6 wrote

	m *mirror.Mirror
}

var commit40 = regexp.MustCompile(`^[0-9a-f]{40}$`)

// pinSource pins one source of the programme (D5). The findings sit at the source's `ref`, or have no position.
func pinSource(ctx context.Context, src progSource, mirrors string, offline bool, now time.Time) (Pin, []lang.Finding, error) {
	p := Pin{ID: src.ID, URL: src.URL}
	var fs []lang.Finding
	warn := func(msg string) { fs = append(fs, lang.Finding{Sev: lang.Warning, Msg: msg}) }
	if mirrors == "" {
		mirrors = mirror.Dir()
	}
	m := mirror.Open(mirrors, src.URL)
	p.m = m
	if !offline {
		if err := m.Fetch(ctx); err != nil {
			if ctx.Err() != nil {
				return p, fs, ctx.Err()
			}
			p.Err = err
		} else {
			p.Fetched = true
		}
	}
	if at, ok := m.Fetched(); ok {
		p.Age = at
	}
	switch {
	case p.Fetched:
	case p.Age.IsZero() && offline:
		p.Why = "no mirror; run tudeo brief extract without --offline once"
		return p, fs, nil
	case p.Age.IsZero():
		p.Why = p.Err.Error()
		return p, fs, nil
	case !offline:
		warn(fmt.Sprintf("%s was not fetched (%s); pinned from its mirror as fetched %s ago", src.ID, p.Err, lang.AgeText(now.Sub(p.Age))))
	}
	var commit string
	var err error
	if src.Ref != "" {
		p.Ref = src.Ref
		refs, rerr := m.RefsNamed(ctx, src.Ref)
		if ctx.Err() != nil {
			return p, fs, ctx.Err()
		}
		full := src.Ref
		switch {
		case rerr != nil:
		case len(refs) == 2:
			full = "refs/tags/" + src.Ref
			f := lang.Finding{Sev: lang.Warning, Line: src.RefPos.Line, Col: src.RefPos.Col, Loc: []string{"sources", itoa(src.Index), "ref"},
				Msg: fmt.Sprintf("sources[%d].ref: %q names a branch and a tag of %s; the tag applies", src.Index, src.Ref, src.ID)}
			fs = append(fs, f)
		case len(refs) == 1:
			full = refs[0]
		}
		if commit, err = m.Resolve(ctx, full); err != nil {
			if ctx.Err() != nil {
				return p, fs, ctx.Err()
			}
			p.Why = fmt.Sprintf("ref %s resolves to nothing", src.Ref)
			fs = append(fs, lang.Finding{Sev: lang.Warning, Line: src.RefPos.Line, Col: src.RefPos.Col, Loc: []string{"sources", itoa(src.Index), "ref"},
				Msg: fmt.Sprintf("sources[%d].ref: %q resolves to no commit of %s; the source stays unpinned", src.Index, src.Ref, src.ID)})
			return p, fs, nil
		}
	} else {
		trunk, ok := m.Trunk()
		if !ok {
			p.Why = src.ID + " has no trunk; name a ref in programme.yaml"
			return p, fs, nil
		}
		p.Ref = trunk
		if commit, err = m.Tip(ctx); err != nil {
			if ctx.Err() != nil {
				return p, fs, ctx.Err()
			}
			p.Why = err.Error()
			return p, fs, nil
		}
	}
	if !commit40.MatchString(commit) {
		p.Why = "language 1 cites commits of 7 to 40 digits; the source's commits are longer"
		return p, fs, nil
	}
	if err := m.Pin(ctx, commit); err != nil {
		if ctx.Err() != nil {
			return p, fs, ctx.Err()
		}
		p.Why = err.Error()
		return p, fs, nil
	}
	p.Commit = commit
	return p, fs, nil
}

// pinAll pins every source, in programme order and at most four at a time.
func pinAll(ctx context.Context, srcs []progSource, mirrors string, offline bool, now time.Time) ([]Pin, []lang.Finding, error) {
	pins := make([]Pin, len(srcs))
	finds := make([][]lang.Finding, len(srcs))
	errs := make([]error, len(srcs))
	sem := make(chan struct{}, 4)
	var wg sync.WaitGroup
	for i, s := range srcs {
		wg.Add(1)
		sem <- struct{}{}
		go func() {
			defer wg.Done()
			defer func() { <-sem }()
			pins[i], finds[i], errs[i] = pinSource(ctx, s, mirrors, offline, now)
		}()
	}
	wg.Wait()
	var all []lang.Finding
	for i := range srcs {
		if errs[i] != nil {
			return pins, all, errs[i]
		}
		all = append(all, finds[i]...)
	}
	return pins, all, nil
}

func itoa(i int) string { return fmt.Sprint(i) }
