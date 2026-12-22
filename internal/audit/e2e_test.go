package audit

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func asRejected(err error, out **Rejected) bool { return errors.As(err, out) }

const e2ePiece = `piece: p
title: A demo
sources:
  - { id: app, commit: "COMMIT", paths: [A.md] }
scenes:
  - id: one
    form: text
    cites: [app:B.md#top]
    visual: { heading: Hello there, describe: A plain card }
    narration: Claim one is true. [[cue]]
  - id: two
    form: text
    visual: { heading: Bye }
    narration: Claim two is false.
`

// T18: compose, record a scripted findings file, commit a change to a cited path in the source, see status due with
// the scene named, compose again with the previous section, record answers of each sort, and see the ids persist and
// next advance.
func TestEndToEnd(t *testing.T) {
	src := newRepo(t)
	c1 := src.commit("first", map[string]string{"A.md": "one\ntwo\nthree\n", "B.md": "stays\n"})
	src.commit("second", map[string]string{"A.md": "one\ntwo changed\nthree\nfour\n"})
	b := newBench(t, map[string]string{"app": src.url()}, strings.Replace(e2ePiece, "COMMIT", c1, 1))
	b.compose()
	st := b.state()
	if st.Sources[0].Cited != c1 || st.Sources[0].Ref != "main" {
		t.Fatalf("state %+v", st.Sources[0])
	}
	header := `piece: p
brief: BRIEF
model: test-model
sources:
  - { id: app, cited: CITED:app, read: READ:app, paths: [A.md, B.md] }
`
	res := b.record(header + `findings:
  - where: one
    kind: changed
    claim: "Claim one"
    evidence:
      - { source: app, commit: CITED:app, path: A.md, lines: 2 }
  - where: two
    kind: unsupported
    claim: "Claim two"
  - where: one
    kind: imprecise
    claim: "Hello there"
    evidence:
      - { source: app, commit: READ:app, path: B.md, lines: 1 }
notes: nothing else
`)
	t.Logf("\n%s", res.Report)
	rec := b.recorded()
	if rec.Next != 4 || len(rec.Findings) != 3 || rec.Findings[0].Evidence[0].Lines != "2-2" || rec.Findings[0].Evidence[0].Commit != c1 {
		t.Fatalf("record %+v", rec)
	}
	if r := b.status(b.o); r.Standing != Current {
		t.Fatalf("status after recording: %s", r)
	}
	// The author sets dispositions; the source and a scene change.
	file := RecordPath(b.piece, "p")
	text := read(t, file)
	text = strings.Replace(text, `claim: Claim two`, "claim: Claim two\n    disposition: dismissed\n    reason: framing", 1)
	text = strings.Replace(text, "claim: Hello there", "claim: Hello there\n    disposition: fixed", 1)
	put(t, file, text)
	src.commit("third", map[string]string{"A.md": "rewritten\n"})
	b.edit("Claim two is false.", "Claim two is now different.")
	r := b.status(b.o)
	t.Logf("\n%s", r)
	if r.Standing != Due || !strings.Contains(r.String(), "source app has moved") || !strings.Contains(r.String(), "scene two") {
		t.Fatalf("status: %s", r)
	}
	b.compose()
	brief := read(t, filepath.Join(b.dir(), "brief.md"))
	t.Logf("\n%s", brief)
	tmpl := read(t, filepath.Join(b.dir(), "findings.yaml"))
	t.Logf("\n%s", tmpl)
	res = b.record(header + `findings:
  - where: two
    kind: unsupported
    claim: "now different"
previous:
  - id: F1
    answer: gone
    reason: the text is rewritten
  - id: F2
    answer: stands
    claim: "Claim two"
  - id: F3
    answer: stands
    claim: "Hello there"
    evidence:
      - { source: app, commit: READ:app, path: B.md, lines: 1 }
`)
	t.Logf("\n%s", res.Report)
	rec = b.recorded()
	if rec.Next != 5 || rec.Findings[0].ID != "F2" || rec.Findings[0].Disposition != "dismissed" || rec.Findings[2].ID != "F4" || rec.Previous[1].Disposition != "dismissed" || rec.Previous[0].Cause[0] != "evidence changed" {
		t.Fatalf("record %+v", rec)
	}
	if _, err := os.Stat(filepath.Join(b.dir(), "baseline.audit.yaml")); err != nil {
		t.Fatal(err)
	}
}
