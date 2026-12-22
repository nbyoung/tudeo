package lang

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/nbyoung/tudeo/internal/mirror"
)

func gitIn(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	cmd.Env = append(os.Environ(), "GIT_AUTHOR_NAME=T", "GIT_AUTHOR_EMAIL=t@example.org", "GIT_COMMITTER_NAME=T",
		"GIT_COMMITTER_EMAIL=t@example.org")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func needGit(t *testing.T) {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is absent")
	}
}

func put(t *testing.T, dir, rel, text string) {
	t.Helper()
	p := filepath.Join(dir, filepath.FromSlash(rel))
	os.MkdirAll(filepath.Dir(p), 0o755)
	if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func save(t *testing.T, dir, rel, text, msg string) string {
	t.Helper()
	put(t, dir, rel, text)
	gitIn(t, dir, "add", "-A")
	gitIn(t, dir, "commit", "-q", "-m", msg)
	return gitIn(t, dir, "rev-parse", "HEAD")
}

// driftWorld is a source repository with five commits and a workspace that cites its first.
type driftWorld struct {
	origin, ws, mirrors string
	c                   [5]string // c[0] cited; c[1] README; c[2] README and docs/a.md; c[3] gone.md removed; c[4] side branch
}

func newDrift(t *testing.T, paths string, cites ...string) *driftWorld {
	t.Helper()
	needGit(t)
	w := &driftWorld{origin: t.TempDir(), ws: t.TempDir(), mirrors: t.TempDir()}
	gitIn(t, w.origin, "init", "-q", "-b", "trunk")
	put(t, w.origin, "README.md", "one\n")
	put(t, w.origin, "docs/a.md", "a\n")
	put(t, w.origin, "docs/b.md", "b\n")
	put(t, w.origin, "gone.md", "g\n")
	gitIn(t, w.origin, "add", "-A")
	gitIn(t, w.origin, "commit", "-q", "-m", "first")
	w.c[0] = gitIn(t, w.origin, "rev-parse", "HEAD")
	w.c[1] = save(t, w.origin, "README.md", "one\ntwo\n", "readme")
	put(t, w.origin, "docs/a.md", "a2\n")
	w.c[2] = save(t, w.origin, "README.md", "one\ntwo\nthree\n", "readme and a")
	gitIn(t, w.origin, "rm", "-q", "gone.md")
	gitIn(t, w.origin, "commit", "-q", "-m", "remove gone")
	w.c[3] = gitIn(t, w.origin, "rev-parse", "HEAD")
	gitIn(t, w.origin, "checkout", "-q", "-b", "side", w.c[0])
	w.c[4] = save(t, w.origin, "side.md", "s\n", "side")
	gitIn(t, w.origin, "checkout", "-q", "trunk")

	url := "file://" + w.origin
	put(t, w.ws, "programme.yaml", "programme: demo\nlanguage: 1\ntitle: Demo\nbrand: demo\nsources:\n  - { id: app, url: "+url+" }\nseries: [main]\n")
	put(t, w.ws, "series/main.yaml", "series: main\ntitle: Main\npieces: [p]\n")
	scenes := ""
	for i, c := range cites {
		scenes += fmt.Sprintf("  - id: s%d\n    form: text\n    visual: { heading: H }\n    narration: Words.\n    cites: [%s]\n", i+1, c)
	}
	put(t, w.ws, "pieces/p.yaml", "piece: p\nseries: main\nsources:\n  - id: app\n    commit: COMMIT\n    paths: ["+paths+"]\nscenes:\n"+scenes)
	return w
}

// cite sets the cited commit of the piece.
func (w *driftWorld) cite(t *testing.T, commit string) {
	t.Helper()
	// Quote the commit as an author must: an unquoted 350e168 or 1234567 reads as a number.
	if !strings.HasPrefix(commit, "'") {
		commit = "'" + commit + "'"
	}
	p := filepath.Join(w.ws, "pieces/p.yaml")
	b, _ := os.ReadFile(p)
	s := string(b)
	if i := strings.Index(s, "    commit: "); i >= 0 {
		j := strings.Index(s[i:], "\n")
		s = s[:i] + "    commit: " + commit + s[i+j:]
	}
	os.WriteFile(p, []byte(strings.Replace(s, "COMMIT", commit, 1)), 0o644)
}

func (w *driftWorld) check(t *testing.T, o Options) Report {
	t.Helper()
	o.Mirrors = w.mirrors
	t.Chdir(w.ws)
	rep, err := Check(context.Background(), ".", o)
	if err != nil {
		t.Fatal(err)
	}
	return rep
}

func (w *driftWorld) day(t *testing.T, c string) string {
	return gitIn(t, w.origin, "log", "-1", "--format=%cd", "--date=format-local:%Y-%m-%d", c)
}

// linesOf returns the findings of a severity in the piece, which are the ones that citations and drift add.
func linesOf(rep Report, sev Severity) []string {
	var out []string
	for _, f := range rep.Findings {
		if f.Sev == sev && f.File == "pieces/p.yaml" {
			out = append(out, f.String())
		}
	}
	return out
}

func short7(c string) string { return c[:7] }

// T21: an unchanged path under a moved trunk prints nothing; a changed file with its count, last commit and scenes; a
// directory naming only the scenes whose files moved; a removed path; a cited commit off the trunk; a source without
// paths.
func TestDrift(t *testing.T) {
	t.Setenv("TZ", "UTC")
	w := newDrift(t, "README.md, docs, docs/b.md, gone.md, missing.md", "app:README.md", "app:docs/a.md#top", "app:docs/b.md")
	w.cite(t, short7(w.c[0]))
	rep := w.check(t, Options{})
	got := strings.Join(linesOf(rep, Drift), "\n")
	cited := short7(w.c[0])
	want := []string{
		fmt.Sprintf("pieces/p.yaml:6:%d: drift: sources[0].paths[0]: app README.md changed in 2 commits on trunk since %s, the last %s (%s); scene s1 cites it; no audit has read it",
			col(t, w.ws, "README.md"), cited, short7(w.c[2]), w.day(t, w.c[2])),
		fmt.Sprintf("pieces/p.yaml:6:%d: drift: sources[0].paths[1]: app docs changed in 1 commit on trunk since %s, the last %s (%s); scene s2 cites it; no audit has read it",
			col(t, w.ws, "docs,"), cited, short7(w.c[2]), w.day(t, w.c[2])),
		fmt.Sprintf("pieces/p.yaml:6:%d: drift: sources[0].paths[3]: app gone.md is gone from trunk, removed in %s (%s); no scene cites it; no audit has read it",
			col(t, w.ws, "gone.md"), short7(w.c[3]), w.day(t, w.c[3])),
	}
	if got != strings.Join(want, "\n") {
		t.Errorf("drift:\n%s\nwant:\n%s", got, strings.Join(want, "\n"))
	}
	if ws := strings.Join(linesOf(rep, Warning), "\n"); !strings.Contains(ws, fmt.Sprintf("sources[0].paths[4]: app at %s has no path missing.md; tudeo check measures no drift for it", cited)) {
		t.Errorf("warnings:\n%s", ws)
	}
	if ns := strings.Join(linesOf(rep, Note), "\n"); !strings.Contains(ns, `scene s2: cites[0]: nothing resolves the anchor #top`) {
		t.Errorf("notes:\n%s", ns)
	}
	if len(rep.Sources) != 1 || !rep.Sources[0].Fetched || rep.Sources[0].Trunk != "trunk" || rep.Sources[0].ID != "app" {
		t.Errorf("sources %+v", rep.Sources)
	}

	// A cited commit that is no ancestor of the trunk's tip.
	w.cite(t, short7(w.c[4]))
	rep = w.check(t, Options{Offline: true})
	if got := strings.Join(linesOf(rep, Drift), "\n"); !strings.Contains(got, fmt.Sprintf("since %s (%s is not on trunk), the last", short7(w.c[4]), short7(w.c[4]))) {
		t.Errorf("a commit off the trunk:\n%s", got)
	}

	// A source without paths measures nothing.
	w2 := newDrift(t, "", "app:README.md")
	w2.cite(t, short7(w2.c[0]))
	if d := linesOf(w2.check(t, Options{}), Drift); len(d) != 0 {
		t.Errorf("a source without paths drifts: %v", d)
	}

	// An unchanged path under a moved trunk prints nothing.
	w3 := newDrift(t, "docs/b.md", "app:docs/b.md")
	w3.cite(t, short7(w3.c[0]))
	if d := linesOf(w3.check(t, Options{}), Drift); len(d) != 0 {
		t.Errorf("an unchanged path drifts: %v", d)
	}
}

// col returns the column of the first occurrence of text on the piece's paths line.
func col(t *testing.T, ws, text string) int {
	t.Helper()
	b, _ := os.ReadFile(filepath.Join(ws, "pieces/p.yaml"))
	line := strings.Split(string(b), "\n")[5]
	return strings.Index(line, text) + 1
}

// T21: each audit wording of D18.
func TestDriftNamesTheAudit(t *testing.T) {
	w := newDrift(t, "README.md", "app:README.md")
	w.cite(t, short7(w.c[0]))
	record := func(read string) {
		put(t, w.ws, "pieces/p.audit.yaml", fmt.Sprintf(`piece: p
next: 2
audit:
  date: 2026-12-20
  brief: b-000000000000
  prompt: audit/1
  model: m
  sources:
    - id: app
      url: file:///app
      ref: trunk
      paths: [{ path: README.md }]
      read: %s
`, read))
	}
	w.check(t, Options{}) // fetch, so that Offline finds the mirror
	tail := func() string {
		d := linesOf(w.check(t, Options{Offline: true}), Drift)
		if len(d) != 1 {
			t.Fatalf("drift %v", d)
		}
		_, after, _ := strings.Cut(d[0], "cites it; ")
		return after
	}
	if got := tail(); got != "no audit has read it" {
		t.Errorf("no record: %s", got)
	}
	record(w.c[1])
	if got, want := tail(), fmt.Sprintf("the last audit (2026-12-20) read %s", short7(w.c[1])); got != want {
		t.Errorf("an earlier read: %s", got)
	}
	record(w.c[3])
	if got, want := tail(), fmt.Sprintf("the last audit (2026-12-20) read this content at %s; tudeo audit --record printed the citation to paste", short7(w.c[3])); got != want {
		t.Errorf("the tip's content: %s", got)
	}
}

// T20: a unique prefix; a missing commit; a ref that shadows a commit's digits; the age from an injected clock.
func TestCitations(t *testing.T) {
	w := newDrift(t, "README.md", "app:README.md")
	w.cite(t, "deadbee")
	rep := w.check(t, Options{})
	if ws := linesOf(rep, Warning); len(ws) != 1 || !strings.Contains(ws[0], "sources[0].commit: commit deadbee is not in app's mirror (fetched under a minute ago); tudeo check measures no drift for it") {
		t.Errorf("a missing commit: %v", ws)
	}
	// A unique prefix resolves, and the full commit is pinned in the mirror.
	w.cite(t, short7(w.c[0]))
	if ws := linesOf(w.check(t, Options{Offline: true}), Warning); len(ws) != 0 {
		t.Errorf("a unique prefix warns: %v", ws)
	}
	m := mirror.Open(w.mirrors, "file://"+w.origin)
	if got := gitIn(t, m.Dir, "rev-parse", "refs/tudeo/pins/"+w.c[0]); got != w.c[0] {
		t.Errorf("pin %s", got)
	}
	// A branch named with the commit's digits.
	gitIn(t, w.origin, "branch", short7(w.c[0]), w.c[1])
	w.check(t, Options{}) // fetch
	if ws := linesOf(w.check(t, Options{Offline: true}), Warning); len(ws) != 1 || !strings.Contains(ws[0], "has a branch or tag of that name") {
		t.Errorf("a shadowing ref: %v", ws)
	}
	// The age comes from the injected clock, with --offline.
	at, _ := m.Fetched()
	w.cite(t, "deadbee")
	rep = w.check(t, Options{Offline: true, Now: func() time.Time { return at.Add(3 * time.Hour) }})
	if ws := linesOf(rep, Warning); len(ws) != 1 || !strings.Contains(ws[0], "(fetched 3 hours ago)") {
		t.Errorf("age: %v", ws)
	}
	if len(rep.Sources) != 1 || rep.Sources[0].Fetched || !rep.Sources[0].Age.Equal(at) {
		t.Errorf("sources %+v", rep.Sources)
	}
}

// fake is a source that answers from a script.
type fake struct{ cands []string }

func (f fake) Exists() bool                                                { return true }
func (f fake) Fetch(context.Context) error                                 { return nil }
func (f fake) Fetched() (time.Time, bool)                                  { return time.Now(), true }
func (f fake) Trunk() (string, bool)                                       { return "main", true }
func (f fake) Tip(context.Context) (string, error)                         { return strings.Repeat("f", 40), nil }
func (f fake) RefsNamed(context.Context, string) ([]string, error)         { return nil, nil }
func (f fake) Pin(context.Context, string) error                           { return nil }
func (f fake) Candidates(context.Context, string) ([]string, error)        { return f.cands, nil }
func (f fake) Object(context.Context, string, string) (string, bool, bool) { return "x", false, true }
func (f fake) Changes(context.Context, string, string, string) (int, mirror.Commit, error) {
	return 0, mirror.Commit{}, nil
}
func (f fake) IsAncestor(context.Context, string, string) bool { return true }

// T20: several commits start with the prefix.
func TestAmbiguousCommit(t *testing.T) {
	w := newDrift(t, "README.md", "app:README.md")
	w.cite(t, "'1234567'")
	t.Chdir(w.ws)
	f := fake{cands: []string{"1234567" + strings.Repeat("a", 33), "1234567" + strings.Repeat("b", 33)}}
	rep, err := Check(context.Background(), ".", Options{Open: func(string) Mirror { return f }})
	if err != nil {
		t.Fatal(err)
	}
	ws := linesOf(rep, Warning)
	if len(ws) != 1 || !strings.Contains(ws[0], "1234567 names 2 commits in app's mirror; drift goes unmeasured until the citation lengthens") {
		t.Errorf("warnings %v", ws)
	}
	if d := linesOf(rep, Drift); len(d) != 0 {
		t.Errorf("drift %v", d)
	}
}

// T21: a failed fetch, no mirror, and no trunk.
func TestSourceStates(t *testing.T) {
	w := newDrift(t, "README.md", "app:README.md")
	w.cite(t, short7(w.c[0]))
	rep := w.check(t, Options{Offline: true}) // no mirror
	if len(rep.Sources) != 1 || !rep.Sources[0].Age.IsZero() || rep.Sources[0].Err != nil || len(linesOf(rep, Drift)) != 0 {
		t.Errorf("offline without a mirror: %+v", rep.Sources)
	}
	// A failed fetch, with no mirror to fall back on, changes no exit-status finding.
	put(t, w.ws, "programme.yaml", strings.Replace(mustRead(t, w.ws, "programme.yaml"), "file://"+w.origin, "file://"+w.origin+"/nowhere", 1))
	rep = w.check(t, Options{})
	if len(rep.Sources) != 1 || rep.Sources[0].Err == nil || rep.Sources[0].Fetched {
		t.Errorf("a failed fetch: %+v", rep.Sources)
	}
	if len(linesOf(rep, Error))+len(linesOf(rep, Warning)) != 0 {
		t.Errorf("a failed fetch gives findings: %v", rep.Findings)
	}
}

func mustRead(t *testing.T, dir, rel string) string {
	b, err := os.ReadFile(filepath.Join(dir, rel))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}
