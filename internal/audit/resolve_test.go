package audit

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/nbyoung/tudeo/internal/mirror"
)

// T2: resolution over a local source, each case with its commits, ref, pins and warning (D3, M8).
func TestResolve(t *testing.T) {
	ctx := context.Background()
	src := newRepo(t)
	c1 := src.commit("one", map[string]string{"A.md": "one\n"})
	src.git("tag", "v1")
	c2 := src.commit("two", map[string]string{"A.md": "two\n"})
	src.git("checkout", "-q", "-b", "side")
	c3 := src.commit("side", map[string]string{"A.md": "side\n"})
	src.git("checkout", "-q", "main")
	src.git("branch", c1[:8], c2) // a branch named with the digits of a commit
	src.git("tag", "both", c1)
	src.git("branch", "both", c3)
	open := func() *fetched {
		f := &fetched{m: mirror.Open(t.TempDir(), src.url())}
		if err := f.m.Fetch(ctx); err != nil {
			t.Fatal(err)
		}
		return f
	}
	f := open()
	now := time.Now()
	// A prefix of two commits.
	all := strings.Fields(src.git("rev-list", "--all"))
	seen, ambiguous := map[byte]bool{}, ""
	for _, c := range all {
		if seen[c[0]] {
			ambiguous = c[:1]
		}
		seen[c[0]] = true
	}
	for _, x := range []struct {
		name, value, kind, ref, cited, read, warn string
	}{
		{"a unique prefix", c1[:12], citeCommit, "main", c1, c2, ""},
		{"a full commit", c1, citeCommit, "main", c1, c2, ""},
		{"the trunk's tip", c2, citeCommit, "main", "", c2, ""},
		{"a missing commit", "deadbee", citeUnresolved, "main", "", c2, "is not in app's mirror"},
		{"no commit", "", citeUnresolved, "main", "", c2, "names no commit"},
		{"a tag", "v1", citeTag, "main", c1, c2, "names the tag v1"},
		{"a branch", "side", citeBranch, "side", "", c3, "reads side at " + c3[:12]},
		{"a prefix shadowed by a branch", c1[:8], citeCommit, "main", c1, c2, "has a branch or tag of that name"},
		{"a branch and a tag of one name", "both", citeBranch, "both", "", c3, "has no earlier text"},
		{"a commit off the trunk", c3, citeCommit, "main", c3, c2, ""},
	} {
		r, err := resolveCitation(ctx, f, "app", x.value, now)
		if err != nil {
			t.Errorf("%s: %v", x.name, err)
			continue
		}
		warns := strings.Join(r.warns, "; ")
		if r.kind != x.kind || r.ref != x.ref || r.cited != x.cited || r.read != x.read || (x.warn == "") != (warns == "") || !strings.Contains(warns, x.warn) {
			t.Errorf("%s: %+v (%q)", x.name, r, warns)
		}
		if x.name == "a commit off the trunk" && !r.off {
			t.Error("the commit is not marked off the trunk")
		}
	}
	if ambiguous != "" {
		r, err := resolveCitation(ctx, f, "app", ambiguous, now)
		if err != nil || r.kind != citeUnresolved || !strings.Contains(strings.Join(r.warns, ""), "commits in app's mirror") {
			t.Errorf("an ambiguous prefix: %+v %v", r, err)
		}
	} else {
		t.Log("no one-digit prefix names two commits")
	}
	// A source whose HEAD names no branch.
	src.git("checkout", "-q", "--detach", c2)
	g := open()
	r, err := resolveCitation(ctx, g, "app", c1, now)
	if err != nil || r.ref != "" || r.cited != "" || r.read != c1 || !strings.Contains(r.why, "no trunk") {
		t.Errorf("no trunk, a commit: %+v %v", r, err)
	}
	r, err = resolveCitation(ctx, g, "app", "side", now)
	if err != nil || r.ref != "side" || r.read != c3 {
		t.Errorf("no trunk, a branch: %+v %v", r, err)
	}
	if _, err := resolveCitation(ctx, g, "app", "", now); err == nil {
		t.Error("no trunk and no commit resolves")
	}
}

// T2: composing pins what the brief gives, warns of a source cited twice and of paths it cannot read, and keeps
// one source.
func TestComposeSources(t *testing.T) {
	src := newRepo(t)
	c1 := src.commit("one", map[string]string{"A.md": "one\n", "d/x.md": "x\n"})
	c2 := src.commit("two", map[string]string{"A.md": "two\n"})
	b := newBench(t, map[string]string{"app": src.url()}, "piece: p\nsources:\n"+
		"  - { id: app, commit: "+c1+", paths: [A.md, d, '../out', 'g*'] }\n"+
		"  - { id: app, commit: "+c2+" }\n"+
		"scenes:\n  - { id: a, form: text, cites: ['app:d/x.md', 'nope:A.md', 'app:gone.md'], narration: Hi. }\n")
	c := b.compose()
	all := strings.Join(c.Warnings, "\n")
	for _, want := range []string{"cited twice", `"../out"`, `"g*"`, `has no source nope`, "gone.md is absent"} {
		if !strings.Contains(all, want) {
			t.Errorf("no warning %q in\n%s", want, all)
		}
	}
	st := b.state()
	if len(st.Sources) != 1 || st.Sources[0].Cited != c1 {
		t.Fatalf("%+v", st.Sources)
	}
	var paths []string
	for _, p := range st.Sources[0].Paths {
		paths = append(paths, p.Path)
	}
	if got := strings.Join(paths, " "); got != "A.md d gone.md" {
		t.Errorf("paths %q: a cite that a listed directory covers adds nothing", got)
	}
	m := mirror.Open(b.o.Mirrors, src.url())
	for _, x := range []string{c1, c2} {
		if _, err := m.Resolve(context.Background(), "refs/tudeo/pins/"+x); err != nil {
			t.Errorf("no pin of %s", x)
		}
	}
	// The programme's URL serves, and a source it lacks is an error.
	b.edit("{ id: app, commit: "+c1, "{ id: app, url: 'file:///nowhere', commit: "+c1)
	if c := b.compose(); !strings.Contains(strings.Join(c.Warnings, "\n"), "differs from programme.yaml's") {
		t.Errorf("warnings %v", c.Warnings)
	}
	b.edit("{ id: app, url", "{ id: other, url")
	if _, err := Compose(context.Background(), b.o); err == nil || !strings.Contains(err.Error(), "source other: programme.yaml declares no such source") {
		t.Errorf("an unknown source: %v", err)
	}
	// Outside a workspace, the piece's own URL serves.
	outside := t.TempDir()
	put(t, filepath.Join(outside, "p.yaml"), "piece: p\nsources:\n  - { id: app, commit: "+c1+", url: '"+src.url()+"', paths: [A.md] }\nscenes:\n  - { id: a, form: text, narration: Hi. }\n")
	t.Chdir(outside)
	o := Options{Piece: "p.yaml", Mirrors: b.o.Mirrors}
	if _, err := Compose(context.Background(), o); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(outside, "cuts", "audit", "p", "brief.md")); err != nil {
		t.Error(err)
	}
	put(t, filepath.Join(outside, "p.yaml"), "piece: p\nsources:\n  - { id: app, commit: "+c1+" }\nscenes:\n  - { id: a, form: text, narration: Hi. }\n")
	if _, err := Compose(context.Background(), o); err == nil || !strings.Contains(err.Error(), "has no url") {
		t.Errorf("a source with no URL: %v", err)
	}
}

// T2: on a fresh mirror, with the file unchanged, composing pins the commit that the previous record's evidence names
// (D3).
func TestEvidenceCommitPinned(t *testing.T) {
	src := newRepo(t)
	c1 := src.commit("one", map[string]string{"A.md": "keep\n"})
	b := newBench(t, map[string]string{"app": src.url()}, "piece: p\nsources:\n  - { id: app, commit: "+c1+", paths: [A.md] }\n"+
		"scenes:\n  - { id: one, form: text, narration: Keep. }\n")
	b.compose()
	b.record("piece: p\nbrief: BRIEF\nmodel: m\nsources:\n  - { id: app, read: READ:app, paths: [A.md] }\n" +
		"findings:\n  - { where: one, kind: imprecise, claim: Keep, evidence: [{ source: app, commit: READ:app, path: A.md, lines: 1 }] }\n")
	src.commit("two", map[string]string{"B.md": "b\n"})
	tip := src.commit("three", map[string]string{"B.md": "c\n"})
	b.edit(c1, tip)           // the brief no longer gives the evidence commit
	b.o.Mirrors = t.TempDir() // the cache is gone, or another host records
	b.compose()
	mirrored := &repo{t: t, dir: mirror.Open(b.o.Mirrors, src.url()).Dir}
	if pins := mirrored.git("for-each-ref", "--format=%(objectname)", "refs/tudeo/pins"); !strings.Contains(pins, c1) {
		t.Errorf("the evidence commit %s is not pinned:\n%s", c1, pins)
	}
}
