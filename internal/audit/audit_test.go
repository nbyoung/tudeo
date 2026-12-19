package audit

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func git(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	cmd.Env = append(os.Environ(), "GIT_AUTHOR_NAME=T", "GIT_AUTHOR_EMAIL=t@example.org",
		"GIT_COMMITTER_NAME=T", "GIT_COMMITTER_EMAIL=t@example.org")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func write(t *testing.T, file, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

// fixture builds a source with two commits and a workspace whose piece cites the first.
type fixture struct {
	origin, c1, c2 string
	opts           Options
}

func newFixture(t *testing.T, cite string) *fixture {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is absent")
	}
	f := &fixture{origin: t.TempDir()}
	git(t, f.origin, "init", "-q", "-b", "main")
	write(t, filepath.Join(f.origin, "A.md"), "one\ntwo\nthree\n")
	write(t, filepath.Join(f.origin, "B.md"), "stays\n")
	git(t, f.origin, "add", ".")
	git(t, f.origin, "commit", "-q", "-m", "first")
	f.c1 = git(t, f.origin, "rev-parse", "HEAD")
	write(t, filepath.Join(f.origin, "A.md"), "one\ntwo changed\nthree\nfour\n")
	git(t, f.origin, "commit", "-q", "-am", "second")
	f.c2 = git(t, f.origin, "rev-parse", "HEAD")
	if cite == "c1" {
		cite = f.c1
	}
	ws := t.TempDir()
	write(t, filepath.Join(ws, "programme.yaml"), "programme: demo\n")
	write(t, filepath.Join(ws, "pieces", "p.yaml"), `piece: p
sources:
  - { id: src, url: file://`+f.origin+`, commit: "`+cite+`", paths: [A.md] }
scenes:
  - id: one
    form: text
    cites: [src:B.md#top]
    visual: { heading: Hello }
    narration: Claim one. [[cue]]
  - id: two
    form: text
    visual: { heading: Bye }
    narration: Claim two.
`)
	f.opts = Options{Root: ws, PieceRel: "pieces/p.yaml", Cache: t.TempDir()}
	return f
}

func findings(brief, extra string) string {
	return `piece: p
brief: ` + brief + `
model: test-model
sources:
  - { id: src, cited: CITED, read: READ, paths: [A.md, B.md] }
findings:
` + extra
}

func (f *fixture) findingsFile(t *testing.T, body string) string {
	t.Helper()
	st, err := loadState(f.opts.Dir())
	if err != nil {
		t.Fatal(err)
	}
	s := strings.NewReplacer("CITED", st.Sources[0].Cited[:12], "READ", st.Sources[0].Read[:12], "BRIEFID", st.Brief).Replace(body)
	file := filepath.Join(f.opts.Dir(), "findings.yaml")
	write(t, file, s)
	return file
}

func TestPrepareExportsBothCommitsAndTheBrief(t *testing.T) {
	f := newFixture(t, "c1")
	b, err := Prepare(context.Background(), f.opts)
	if err != nil {
		t.Fatal(err)
	}
	dir := f.opts.Dir()
	for _, p := range []string{"sources/src/cited-" + f.c1[:7] + "/A.md", "sources/src/tip-" + f.c2[:7] + "/A.md",
		"sources/src/tip-" + f.c2[:7] + "/B.md", "brief.md", "findings.template.yaml", "state.yaml"} {
		if _, err := os.Stat(filepath.Join(dir, p)); err != nil {
			t.Errorf("missing %s", p)
		}
	}
	got, _ := os.ReadFile(filepath.Join(dir, "sources/src/cited-"+f.c1[:7]+"/A.md"))
	if string(got) != "one\ntwo\nthree\n" {
		t.Errorf("cited export is %q", got)
	}
	for _, want := range []string{"+four", "-two", "| `A.md` | 3 | 4 | changed |", "| `B.md` | 1 | 1 | unchanged |",
		"Claim one. [[cue]]", "Cites: src:B.md#top", "heading: Hello", "tudeo audit pieces/p.yaml --record"} {
		if !strings.Contains(string(b), want) {
			t.Errorf("the brief lacks %q", want)
		}
	}
}

func TestPrepareNamesABranchCitationAndWarns(t *testing.T) {
	f := newFixture(t, "main")
	var warns []string
	f.opts.Warn = func(s string) { warns = append(warns, s) }
	if _, err := Prepare(context.Background(), f.opts); err != nil {
		t.Fatal(err)
	}
	if len(warns) != 1 || !strings.Contains(warns[0], "cites the branch main") {
		t.Fatalf("warnings %q", warns)
	}
	st, _ := loadState(f.opts.Dir())
	if !st.Sources[0].Branch || st.Sources[0].Cited != f.c2 {
		t.Fatalf("state %+v", st.Sources[0])
	}
}

func TestRecordRejectsMalformedFindingsAtTheirLines(t *testing.T) {
	f := newFixture(t, "c1")
	if _, err := Prepare(context.Background(), f.opts); err != nil {
		t.Fatal(err)
	}
	other := f.findingsFile(t, findings("2000-01-01T00:00:00Z", "  []\n"))
	_, err := RecordFindings(f.opts, other)
	if err == nil || !strings.Contains(err.Error(), "findings.yaml:2:8: the findings are for the brief 2000-01-01T00:00:00Z") {
		t.Fatalf("another brief: %v", err)
	}
	bad := f.findingsFile(t, findings("BRIEFID", `  - where: nowhere
    kind: guess
    claim: x
  - where: one
    kind: changed
    claim: x
    evidence:
      - { source: src, commit: CITED, path: A.md, lines: 2-9 }
      - { source: src, commit: deadbeef0, path: A.md, lines: 1-2 }
      - { source: src, commit: CITED, path: A.md, lines: two }
  - where: [one, two]
    kind: tip-only
    claim: x
`))
	_, err = RecordFindings(f.opts, bad)
	if err == nil {
		t.Fatal("malformed findings recorded")
	}
	for _, want := range []string{
		`findings.yaml:7:12: where names the scene "nowhere"`,
		`findings.yaml:8:11: kind "guess"`,
		`findings.yaml:14:65: lines 2-9 lie outside A.md at ` + f.c1[:12] + `, which has 3 lines`,
		`findings.yaml:15:32: commit deadbeef0 is neither the cited commit`,
		`findings.yaml:16:65: lines "two" is not a range`,
		`findings.yaml:17:5: a tip-only finding needs evidence`,
	} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("no error %q in:\n%s", want, err)
		}
	}
	if _, err := os.Stat(f.opts.RecordFile()); err == nil {
		t.Error("a rejected file wrote a record")
	}
}

func TestRecordWritesTheRecordAndStatusReportsMoves(t *testing.T) {
	f := newFixture(t, "c1")
	ctx := context.Background()
	if s, err := Status(ctx, f.opts); err != nil || !strings.Contains(s, "no audit recorded") {
		t.Fatalf("status before any audit: %q %v", s, err)
	}
	if _, err := Prepare(ctx, f.opts); err != nil {
		t.Fatal(err)
	}
	file := f.findingsFile(t, findings("BRIEFID", `  - where: [one, two]
    kind: changed
    claim: "Claim one"
    evidence:
      - { source: src, commit: CITED, path: A.md, lines: 2 }
      - { source: src, commit: READ, path: A.md, lines: 2-4 }
    note: a note
  - where: two
    kind: unsupported
    claim: "Claim two"
`))
	res, err := RecordFindings(f.opts, file)
	if err != nil {
		t.Fatal(err)
	}
	if res.Count != 2 || len(res.Citations) != 1 || !strings.Contains(res.Citations[0], "commit: "+f.c2) {
		t.Fatalf("result %+v", res)
	}
	rec, err := LoadRecord(res.File)
	if err != nil {
		t.Fatal(err)
	}
	if rec.Next != 3 || rec.Findings[0].ID != "F1" || rec.Findings[1].Disposition != "open" ||
		rec.Findings[0].Evidence[1] != "src "+f.c2[:12]+" A.md:2-4" || rec.Audit.Sources[0].Read != f.c2 ||
		rec.Audit.Model != "test-model" || len(rec.Scenes) != 2 {
		t.Fatalf("record %+v", rec)
	}
	// The piece is untouched, and a second audit continues the ids.
	if b, _ := os.ReadFile(filepath.Join(f.opts.Root, f.opts.PieceRel)); !strings.Contains(string(b), f.c1) {
		t.Fatal("the piece changed")
	}
	s, err := Status(ctx, f.opts)
	if err != nil || !strings.Contains(s, "no audit suggested") || !strings.Contains(s, "unchanged: A.md, B.md") {
		t.Fatalf("status at rest: %q %v", s, err)
	}
	// The source moves A.md; a scene's text changes.
	write(t, filepath.Join(f.origin, "A.md"), "rewritten\n")
	git(t, f.origin, "commit", "-q", "-am", "third")
	p := filepath.Join(f.opts.Root, f.opts.PieceRel)
	b, _ := os.ReadFile(p)
	write(t, p, strings.Replace(string(b), "Claim two.", "Claim two, reworded.", 1)+"  - id: three\n    form: text\n    narration: New.\n")
	s, err = Status(ctx, f.opts)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"moved: A.md", "unchanged: B.md", "unaudited scenes: two (text changed), three (new)", "suggest: tudeo audit pieces/p.yaml"} {
		if !strings.Contains(s, want) {
			t.Errorf("status lacks %q:\n%s", want, s)
		}
	}
	// Without the network the mirror serves as last fetched, and says when.
	f.opts.NoFetch = true
	if _, err := Status(ctx, f.opts); err != nil {
		t.Fatal(err)
	}
}
