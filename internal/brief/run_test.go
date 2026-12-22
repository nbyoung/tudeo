package brief

import (
	"bytes"
	"context"
	"errors"
	"flag"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/nbyoung/tudeo/internal/lang"
)

// pkgDir is the package's directory, taken before any test changes directory.
var pkgDir = func() string { d, _ := os.Getwd(); return d }()

var update = flag.Bool("update", false, "rewrite the golden files")

// golden compares got with testdata/<name>, or rewrites it under -update.
func golden(t *testing.T, name, got string) {
	t.Helper()
	p := filepath.Join(pkgDir, "testdata", name)
	if *update {
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(got), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	if string(want) != got {
		t.Errorf("%s differs from its golden file; run go test ./internal/brief -update and read the diff\n got: %s", name, firstDiff(string(want), got))
	}
}

func firstDiff(want, got string) string {
	w, g := strings.Split(want, "\n"), strings.Split(got, "\n")
	for i := 0; i < len(w) && i < len(g); i++ {
		if w[i] != g[i] {
			return "line " + itoa(i+1) + ":\n want " + w[i] + "\n got  " + g[i]
		}
	}
	return "lengths " + itoa(len(w)) + " and " + itoa(len(g))
}

// tree lists the files under dir, slash paths in sorted order.
func tree(t *testing.T, dir string) []string {
	t.Helper()
	var out []string
	filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			r, _ := filepath.Rel(dir, p)
			out = append(out, filepath.ToSlash(r))
		}
		return nil
	})
	sort.Strings(out)
	return out
}

// scrub replaces the temporary directories of a run with stable names.
func scrub(s string, root string, srcs map[string]string) string {
	for id, d := range srcs {
		s = strings.ReplaceAll(s, d, "SRC/"+id)
	}
	return strings.ReplaceAll(s, root, "ROOT")
}

// T1: Run over a fixture workspace, three local sources and a stub: the golden brief, the golden report and the
// exported tree.
func TestRunGolden(t *testing.T) {
	root, srcs, commits := fixture(t)
	t.Chdir(root)
	var log bytes.Buffer
	o := opts(t, &log)
	res, err := Run(context.Background(), ".", "pieces/p2.yaml", o)
	if err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile("cuts/extract/p2/brief.md")
	if err != nil || !bytes.Equal(b, res.Brief) {
		t.Fatalf("brief.md differs from the result: %v", err)
	}
	for id, c := range commits {
		if !strings.Contains(string(b), c) {
			t.Errorf("the brief lacks the full commit of %s", id)
		}
	}
	golden(t, "t1.brief.md", scrub(string(b), root, srcs))
	golden(t, "t1.report.txt", scrub(log.String(), root, srcs))
	golden(t, "t1.tree.txt", strings.Join(tree(t, "cuts/extract/p2"), "\n")+"\n")
	if res.Dir != "cuts/extract/p2" || res.Lines != strings.Count(string(b), "\n") || len(res.Pins) != 3 {
		t.Errorf("result %+v", res)
	}
}

// T2: each field of D3's table reaches the brief; a value of the wrong type reads as absent; the stub's keys in order.
func TestInputsReachTheBrief(t *testing.T) {
	root, _, _ := fixture(t)
	t.Chdir(root)
	var log bytes.Buffer
	res, err := Run(context.Background(), ".", "pieces/p2.yaml", opts(t, &log))
	if err != nil {
		t.Fatal(err)
	}
	b := string(res.Brief)
	for _, want := range []string{
		"# Extraction brief: p2, \"Gates\"", "programme `demo`", "prompt `extract/2`", "v0.0.0-test", // header
		"Engineers who know Git.", "One structure a piece.", "The Series", // series
		"Show how one task passes its gates.", "2. A task has {{.Piece}} gates", "a status file", "subprojects", "3m", // goals
		"`tableaux:docs/gates.md#gates`", "`tablo:README.md`", // read
		"Plan in Git", "Show roles.", // other pieces
		"`piece`, `title`, `estimate`, `series`, `goals`", // the keys, in order
		"Say gate, never ladder.",                         // style
	} {
		if !strings.Contains(b, want) {
			t.Errorf("the brief lacks %q", want)
		}
	}
	// Wrong types read as absent.
	put(t, root, "pieces/p2.yaml", "piece: p2\ntitle: [Gates]\nestimate: [3m]\nseries: s\ngoals:\n  aim: [x]\n  takeaways: nope\n  show: {a: b}\n  read: x\n")
	var log2 bytes.Buffer
	res, err = Run(context.Background(), ".", "pieces/p2.yaml", opts(t, &log2))
	if err != nil {
		t.Fatal(err)
	}
	b = string(res.Brief)
	if !strings.HasPrefix(b, "# Extraction brief: p2\n") || !strings.Contains(b, "assumes 3 minutes") || !strings.Contains(b, "states no goals") && !strings.Contains(b, "The piece states no goals") {
		t.Errorf("a wrong-typed field did not read as absent:\n%.600s", b)
	}
}

// T6: a piece with one scene stops the command, names the count and writes nothing; `scenes: []` and a missing
// `scenes` proceed.
func TestScenesStopTheCommand(t *testing.T) {
	root, _, _ := fixture(t)
	t.Chdir(root)
	base := "piece: p2\ntitle: Gates\nseries: s\n"
	put(t, root, "pieces/p2.yaml", base+"scenes:\n  - id: a\n    form: text\n    narration: hi\n")
	var log bytes.Buffer
	_, err := Run(context.Background(), ".", "pieces/p2.yaml", opts(t, &log))
	if !errors.Is(err, ErrHasScenes) || !strings.Contains(err.Error(), "1 scene") || !strings.Contains(err.Error(), "pieces/p2.yaml") {
		t.Fatalf("got %v", err)
	}
	if _, err := os.Stat("cuts"); err == nil {
		t.Error("a piece with scenes wrote something")
	}
	for _, stub := range []string{base + "scenes: []\n", base} {
		put(t, root, "pieces/p2.yaml", stub)
		if _, err := Run(context.Background(), ".", "pieces/p2.yaml", opts(t, &bytes.Buffer{})); err != nil {
			t.Errorf("stub %q: %v", stub, err)
		}
	}
}

// T10: a re-run removes a stale exported file; an interrupt leaves the previous brief whole and no .part- directory;
// --out at a directory holding other files stops the run and leaves them.
func TestReplacement(t *testing.T) {
	root, _, _ := fixture(t)
	t.Chdir(root)
	o := opts(t, &bytes.Buffer{})
	if _, err := Run(context.Background(), ".", "pieces/p2.yaml", o); err != nil {
		t.Fatal(err)
	}
	stale := "cuts/extract/p2/sources/tablo/stale.md"
	os.WriteFile(stale, []byte("x"), 0o644)
	before, _ := os.ReadFile("cuts/extract/p2/brief.md")
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := Run(ctx, ".", "pieces/p2.yaml", o); !errors.Is(err, context.Canceled) {
		t.Fatalf("an interrupt gave %v", err)
	}
	after, _ := os.ReadFile("cuts/extract/p2/brief.md")
	if !bytes.Equal(before, after) {
		t.Error("an interrupt changed the previous brief")
	}
	if _, err := os.Stat(stale); err != nil {
		t.Error("an interrupt removed the previous export")
	}
	if left, _ := filepath.Glob("cuts/extract/p2.part-*"); len(left) > 0 {
		t.Errorf("a .part- directory stays: %v", left)
	}
	if _, err := Run(context.Background(), ".", "pieces/p2.yaml", o); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(stale); err == nil {
		t.Error("a re-run keeps a stale exported file")
	}
	if left, _ := filepath.Glob("cuts/extract/p2.*"); len(left) > 0 {
		t.Errorf("a swap leaves %v", left)
	}
	// A directory that holds no extraction brief stays untouched.
	os.MkdirAll("other", 0o755)
	os.WriteFile("other/keep.txt", []byte("keep"), 0o644)
	o.Out = "other"
	_, err := Run(context.Background(), ".", "pieces/p2.yaml", o)
	if err == nil || !strings.Contains(err.Error(), "holds no extraction brief") {
		t.Fatalf("--out at another directory gave %v", err)
	}
	if b, _ := os.ReadFile("other/keep.txt"); string(b) != "keep" {
		t.Error("the run touched the other directory")
	}
	// An empty directory and one that holds a brief both serve.
	os.MkdirAll("empty", 0o755)
	o.Out = "empty"
	if _, err := Run(context.Background(), ".", "pieces/p2.yaml", o); err != nil {
		t.Errorf("--out at an empty directory: %v", err)
	}
	if _, err := Run(context.Background(), ".", "pieces/p2.yaml", o); err != nil {
		t.Errorf("--out at a directory with a brief: %v", err)
	}
}

// T10: an interrupt during the export, after the run has made the fresh directory, leaves the previous brief and its
// export whole and no .part- directory.
func TestInterruptDuringExport(t *testing.T) {
	root, _, _ := fixture(t)
	t.Chdir(root)
	o := opts(t, &bytes.Buffer{})
	if _, err := Run(context.Background(), ".", "pieces/p2.yaml", o); err != nil {
		t.Fatal(err)
	}
	stale := "cuts/extract/p2/sources/tablo/stale.md"
	put(t, root, stale, "x")
	before, _ := os.ReadFile("cuts/extract/p2/brief.md")
	// A `git` that hangs on the first blob that the export reads.
	real, err := exec.LookPath("git")
	if err != nil {
		t.Skip("git is absent")
	}
	dir := t.TempDir()
	reached := filepath.Join(dir, "reached")
	script := "#!/bin/sh\ncase \"$*\" in *'cat-file blob'*) : > '" + reached + "'; sleep 30;; esac\nexec '" + real + "' \"$@\"\n"
	if err := os.WriteFile(filepath.Join(dir, "git"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	parts := make(chan int, 1)
	go func() {
		for ctx.Err() == nil {
			if _, err := os.Stat(reached); err == nil {
				left, _ := filepath.Glob("cuts/extract/p2.part-*")
				parts <- len(left)
				cancel()
				return
			}
			time.Sleep(10 * time.Millisecond)
		}
	}()
	start := time.Now()
	if _, err := Run(ctx, ".", "pieces/p2.yaml", o); !errors.Is(err, context.Canceled) {
		t.Fatalf("an interrupt gave %v", err)
	}
	if time.Since(start) > 10*time.Second {
		t.Error("the interrupt waited for git")
	}
	if n := <-parts; n != 1 {
		t.Errorf("%d .part- directories during the export, want 1", n)
	}
	if after, _ := os.ReadFile("cuts/extract/p2/brief.md"); !bytes.Equal(before, after) {
		t.Error("the previous brief changed")
	}
	if _, err := os.Stat(stale); err != nil {
		t.Error("an interrupt removed the previous export")
	}
	if left, _ := filepath.Glob("cuts/extract/p2.*"); len(left) > 0 {
		t.Errorf("left over: %v", left)
	}
}

// T8: a source that fetches and does not pin shows under fetched and as unpinned, with the reason (D15).
func TestReportNamesAFetchedUnpinnedSource(t *testing.T) {
	root, srcs, _ := fixture(t)
	t.Chdir(root)
	git(t, srcs["tablo"], "checkout", "-q", "--detach")
	put(t, root, "programme.yaml", "programme: demo\nlanguage: 1\ntitle: Demo\nbrand: demo\nsources:\n  - { id: tableaux, url: "+
		srcs["tableaux"]+" }\n  - { id: tablo, url: "+srcs["tablo"]+" }\nseries: [s]\n")
	var log bytes.Buffer
	if _, err := Run(context.Background(), ".", "pieces/p2.yaml", opts(t, &log)); err != nil {
		t.Fatal(err)
	}
	want := "tudeo: sources: fetched tableaux, tablo; tablo unpinned (tablo has no trunk; name a ref in programme.yaml)\n"
	if !strings.Contains(log.String(), want) {
		t.Errorf("the report lacks %q:\n%s", want, log.String())
	}
}

// T12: the series' parts.
func TestSeries(t *testing.T) {
	root, _, _ := fixture(t)
	t.Chdir(root)
	brief := func() (string, *bytes.Buffer) {
		var log bytes.Buffer
		res, err := Run(context.Background(), ".", "pieces/p2.yaml", opts(t, &log))
		if err != nil {
			t.Fatal(err)
		}
		return string(res.Brief), &log
	}
	b, _ := brief()
	for _, want := range []string{
		"> **a.** The first narration spans two lines.", // no cue marker
		"$ tablo list", "1 task", "$ tablo status", // terminal text
		"| 1 | `p1` | Plan in Git | Show the plan. 1. Plans are files |", "| 3 | `p3` | Roles | Show roles. |",
		"A task has {{.Piece}} gates", // a goal holding template syntax, as written
	} {
		if !strings.Contains(b, want) {
			t.Errorf("the brief lacks %q", want)
		}
	}
	if strings.Contains(b, "[[x]]") || strings.Contains(b, "echo hidden") {
		t.Error("the brief quotes a cue marker or a session's setup")
	}
	// A listed piece without a file; a previous stub.
	os.Remove("pieces/p3.yaml")
	os.WriteFile("pieces/p1.yaml", []byte("piece: p1\ntitle: Plan\n"), 0o644)
	b, _ = brief()
	if !strings.Contains(b, "(no file yet)") || !strings.Contains(b, "`p1`. The previous piece has no scenes yet.") {
		t.Errorf("missing file or previous stub:\n%s", b)
	}
	// A previous piece that ReadPiece refuses warns.
	os.WriteFile("pieces/p1.yaml", []byte("piece: p1\ntitle: Plan\nscenes:\n  - id: a\n   form: text\n"), 0o644)
	b, log := brief()
	if !strings.Contains(log.String(), "previous piece p1 is refused") || strings.Contains(b, "**a.**") {
		t.Errorf("a refused previous piece:\n%s", log)
	}
	// A piece missing from the list.
	put(t, root, "series/s.yaml", "series: s\ntitle: The Series\npieces: [p1, p3]\n")
	b, _ = brief()
	if !strings.Contains(b, "not yet in the list") || strings.Contains(b, "The previous piece is") {
		t.Errorf("a piece outside the list:\n%s", b)
	}
	// No series.
	put(t, root, "series/s.yaml", "series: s\npieces: [p1]\n")
	put(t, root, "pieces/p2.yaml", "piece: p2\ntitle: Gates\n")
	b, _ = brief()
	if !strings.Contains(b, "belongs to no series") {
		t.Errorf("no series:\n%s", b)
	}
}

// T11: the series' style over the programme's; the programme's alone; a missing file warns and leaves no section; a
// file holding ~~~ and ~~~~ gets a fence of five.
func TestHouseStyle(t *testing.T) {
	root := t.TempDir()
	put(t, root, "S.md", "series style\n")
	put(t, root, "P.md", "programme style\n~~~\nx\n~~~~\n")
	if s, f := HouseStyle(root, "S.md", "P.md"); f != nil || s == nil || s.From != "series" || s.Text != "series style" {
		t.Errorf("series wins: %+v %v", s, f)
	}
	s, f := HouseStyle(root, "", "P.md")
	if f != nil || s == nil || s.From != "programme" || s.File != "P.md" {
		t.Fatalf("programme alone: %+v %v", s, f)
	}
	if got := Fence(s.Text); got != "~~~~~" {
		t.Errorf("fence %q", got)
	}
	if got := Fence("plain"); got != "~~~" {
		t.Errorf("plain fence %q", got)
	}
	if s, f := HouseStyle(root, "", ""); s != nil || f != nil {
		t.Errorf("no style: %v %v", s, f)
	}
	if s, f := HouseStyle(root, "missing.md", "P.md"); s != nil || f == nil || !strings.Contains(f.Msg, "missing.md") {
		t.Errorf("missing: %v %v", s, f)
	}
	if s, f := HouseStyle(root, "../x.md", ""); s != nil || f == nil {
		t.Errorf("outside: %v %v", s, f)
	}
	// In a brief: a missing file leaves no section and warns; a fenced file gets the longer fence.
	r2, _, _ := fixture(t)
	t.Chdir(r2)
	put(t, r2, "STYLE.md", "A style.\n~~~\ninner\n~~~~\n")
	var log bytes.Buffer
	res, err := Run(context.Background(), ".", "pieces/p2.yaml", opts(t, &log))
	if err != nil || !strings.Contains(string(res.Brief), "~~~~~markdown\nA style.\n~~~\ninner\n~~~~\n~~~~~\n") {
		t.Fatalf("fence: %v\n%s", err, res.Brief)
	}
	os.Remove("STYLE.md")
	log.Reset()
	res, err = Run(context.Background(), ".", "pieces/p2.yaml", opts(t, &log))
	if err != nil || strings.Contains(string(res.Brief), "## House style") || !strings.Contains(log.String(), "STYLE.md") {
		t.Errorf("missing style: %v\n%s", err, log.String())
	}
}

// T13: the budget against golden counts and words.
func TestBudget(t *testing.T) {
	cases := []struct {
		est, pad       time.Duration
		wpm            int
		min, max, wrds int
		assumed        bool
	}{
		{3 * time.Minute, 600 * time.Millisecond, 140, 9, 12, 410, false},
		{3 * time.Minute, 600 * time.Millisecond, 149, 9, 12, 430, false},
		{90 * time.Second, 600 * time.Millisecond, 140, 5, 6, 200, false},
		{10 * time.Minute, 600 * time.Millisecond, 140, 30, 40, 1350, false},
		{3 * time.Minute, 2 * time.Second, 140, 9, 12, 370, false},
		{0, 600 * time.Millisecond, 140, 9, 12, 410, true},
		{-time.Second, 600 * time.Millisecond, 140, 9, 12, 410, true},
	}
	for _, c := range cases {
		b := BudgetFor(c.est, c.pad, c.wpm)
		if b.MinScenes != c.min || b.MaxScenes != c.max || b.Words != c.wrds || b.Assumed != c.assumed || b.PerScene != 50 || b.WPM != c.wpm {
			t.Errorf("%v, pad %v, %d wpm: %+v, want %d to %d scenes, %d words, assumed %v", c.est, c.pad, c.wpm, b, c.min, c.max, c.wrds, c.assumed)
		}
	}
	// An unparseable estimate in a stub takes 3 minutes and says so.
	root, _, _ := fixture(t)
	t.Chdir(root)
	put(t, root, "pieces/p2.yaml", "piece: p2\ntitle: Gates\nestimate: soon\nseries: s\n")
	res, err := Run(context.Background(), ".", "pieces/p2.yaml", opts(t, &bytes.Buffer{}))
	if err != nil || !res.Budget.Assumed || !strings.Contains(string(res.Brief), "assumes 3 minutes") {
		t.Errorf("unparseable estimate: %v %+v", err, res.Budget)
	}
}

var _ = lang.Error
