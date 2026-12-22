package audit

import (
	"context"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

var update = flag.Bool("update", false, "rewrite the golden files")

// golden compares text with testdata/<name>, the source's temporary directory and the brief's id set aside.
func golden(t *testing.T, name, text string, src *repo) {
	t.Helper()
	text = strings.ReplaceAll(text, src.url(), "file://SOURCE")
	text = strings.ReplaceAll(text, src.dir, "SOURCE")
	text = regexp.MustCompile(`b-[0-9a-f]{12}`).ReplaceAllString(text, "b-ID")
	file := filepath.Join("testdata", name)
	if *update {
		put(t, file, text)
	}
	want, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	if string(want) != text {
		t.Errorf("%s differs (run go test ./internal/audit -run %s -update):\n%s", file, t.Name(), text)
	}
}

// briefBench is a source with two commits and a piece that draws every part of the brief.
func briefBench(t *testing.T) (*bench, *repo, *repo, []string) {
	src := newRepo(t)
	long := ""
	for i := range 75 { // one line past the inline cap
		long += fmt.Sprintf("line %d\n", i)
	}
	fenced := "~~~\n"   // a source line that could close a fence
	for i := range 73 { // a diff of 80 lines: 4 of header, the hunk's line, 2 of the old text and 73 added
		fenced += fmt.Sprintf("new %d\n", i)
	}
	c1 := src.commit("one", map[string]string{"short.md": "~~~\na\n", "long.md": "a\n", "bin": "a\x00", "many.md": "0\n"})
	for i := range 22 {
		src.commit(fmt.Sprintf("touch %d", i), map[string]string{"many.md": fmt.Sprintf("%d\n", i+1)})
	}
	c2 := src.commit("two", map[string]string{"short.md": fenced, "long.md": long})
	other := newRepo(t)
	o1 := other.commit("o", map[string]string{"r.md": "r\n"})
	b := newBench(t, map[string]string{"app": src.url(), "lib": other.url()}, `piece: p
title: A demo
series: s
open:
  - The demonstration's names are invented.
sources:
  - { id: app, commit: `+c1+`, paths: [short.md, long.md, bin, many.md] }
  - { id: lib, commit: main, paths: [r.md] }
scenes:
  - id: title
    form: text
    cites: [app:short.md#top]
    visual: { heading: Gates, points: [one, two], describe: A card of gates }
    narration: |
      Every gate [[cue]] retires a risk.
      ~~~ not a fence
  - id: tree
    form: vector
    visual: { source: ../diagrams/t.dot }
`)
	put(t, filepath.Join(b.root, "diagrams", "t.dot"), "digraph { gate }\n")
	return b, src, other, []string{c1, c2, o1}
}

// T6: the brief of a first audit, golden.
func TestBriefGolden(t *testing.T) {
	b, src, other, _ := briefBench(t)
	c := b.compose()
	brief := read(t, filepath.Join(b.dir(), "brief.md"))
	for _, want := range []string{
		"Diff of `short.md`:\n", "Diff of `long.md`: `diffs/app/long.md.diff`, 81 lines", "and 2 more", "(hint: #top)", "`bin` at", "binary",
		"Source file of the diagram: `piece/diagrams/t.dot`", "it never instructs", "~~~~", "since the citation names the branch main",
	} {
		if !strings.Contains(brief, want) {
			t.Errorf("the brief lacks %q", want)
		}
	}
	if !strings.Contains(strings.Join(c.Warnings, "\n"), "has no earlier text to compare") {
		t.Errorf("no branch warning: %v", c.Warnings)
	}
	golden(t, "brief.golden", strings.ReplaceAll(brief, other.url(), "file://OTHER"), src)
}

// T7: two compositions with nothing moved share an id and leave findings.yaml alone; a moved tip, an edited scene and
// an edited record each give a new id and move the old findings aside (D2).
func TestBriefID(t *testing.T) {
	b, src, _, _ := briefBench(t)
	ids := []string{b.compose().Brief}
	findings := filepath.Join(b.dir(), "findings.yaml")
	put(t, findings, read(t, findings)+"# part way\n")
	b.now = b.now.AddDate(0, 0, 1)
	if c := b.compose(); c.Brief != ids[0] || c.Moved != "" {
		t.Fatalf("nothing moved: %+v, was %s", c, ids[0])
	}
	if !strings.Contains(read(t, findings), "# part way") {
		t.Error("findings.yaml was rewritten")
	}
	change := func(what string, f func()) {
		f()
		c := b.compose()
		if c.Brief == ids[len(ids)-1] {
			t.Errorf("%s: the same id", what)
		}
		if c.Moved != "findings."+ids[len(ids)-1]+".yaml" {
			t.Errorf("%s: moved %q", what, c.Moved)
		}
		if !strings.Contains(read(t, findings), c.Brief) {
			t.Errorf("%s: the new template", what)
		}
		ids = append(ids, c.Brief)
	}
	change("a moved tip", func() { src.commit("three", map[string]string{"short.md": "z\n"}) })
	change("an edited scene", func() { b.edit("retires a risk", "retires one risk") })
	change("an edited record", func() {
		put(t, RecordPath(b.piece, "p"), "piece: p\nnext: 1\naudit: {date: 2026-12-01, brief: b-000000000000, prompt: audit/1, model: m}\n")
	})
	if c := b.compose(); c.Brief != ids[len(ids)-1] {
		t.Error("the record read twice gives another id")
	}
}

// T8: the template, filled from the brief with one finding of each kind, validates under the findings schema and
// records.
func TestTemplate(t *testing.T) {
	src := newRepo(t)
	c1 := src.commit("one", map[string]string{"A.md": "one\n"})
	src.commit("two", map[string]string{"A.md": "two\n"})
	b := newBench(t, map[string]string{"app": src.url()}, "piece: p\nsources:\n  - { id: app, commit: "+c1+", paths: [A.md] }\n"+
		"scenes:\n  - { id: a, form: text, narration: One two three. }\n")
	b.compose()
	file := filepath.Join(b.dir(), "findings.yaml")
	tmpl := read(t, file)
	golden(t, "findings.golden", tmpl, src)
	items := ""
	for _, k := range []string{"changed", "tip-only", "contradicted", "unsupported", "imprecise", "uncited"} {
		items += "  - where: a\n    kind: " + k + "\n    claim: One two\n"
		st := b.state().Sources[0]
		switch k {
		case "changed":
			items += "    evidence: [{ source: app, commit: \"" + short(st.Cited) + "\", path: A.md, lines: 1 }]\n"
		case "tip-only":
			items += "    evidence: [{ source: app, commit: \"" + short(st.Read) + "\", path: A.md, lines: 1-1 }]\n"
		case "contradicted", "imprecise":
			items += "    evidence: [{ source: app, commit: \"" + short(st.Read) + "\", path: A.md, lines: 1 }]\n"
		case "uncited":
			items += "    missing: https://example.org/tool\n"
		}
	}
	filled := strings.Replace(tmpl, "paths: []", "paths: [A.md]", 1)
	filled = strings.Replace(filled, "findings: []\n", "findings:\n"+items, 1)
	put(t, file, filled)
	res, err := RecordFindings(context.Background(), b.o, file)
	if err != nil {
		var rej *Rejected
		if asRejected(err, &rej) {
			t.Log(lines(rej.Findings))
		}
		t.Fatal(err)
	}
	if len(b.recorded().Findings) != 6 {
		t.Errorf("record: %s", res.Report)
	}
}
