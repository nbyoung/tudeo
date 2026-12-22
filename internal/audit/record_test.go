package audit

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// recordBench holds a source cited at a commit, a source cited by branch, and a record of two earlier findings, F1
// (imprecise) and F2 (unsupported), against which a second brief stands.
func recordBench(t *testing.T) (*bench, *repo) {
	t.Helper()
	src := newRepo(t)
	c1 := src.commit("one", map[string]string{"A.md": "alpha\nbravo\ncharlie\n", "B.md": "stays\n"})
	src.commit("two", map[string]string{"A.md": "alpha\nbravo\ncharlie\ndelta\n"})
	lib := newRepo(t)
	lib.commit("lib", map[string]string{"L.md": "lib\n"})
	b := newBench(t, map[string]string{"app": src.url(), "lib": lib.url()}, `piece: p
sources:
  - { id: app, commit: `+c1+`, paths: [A.md, B.md] }
  - { id: lib, commit: main, paths: [L.md] }
scenes:
  - { id: one, form: text, narration: "The plan lives in Git." }
  - { id: two, form: text, narration: "Every gate retires a risk." }
`)
	b.compose()
	b.record(header + `findings:
  - { where: one, kind: imprecise, claim: lives in Git, evidence: [{ source: app, commit: READ:app, path: A.md, lines: 2 }] }
  - { where: two, kind: unsupported, claim: Every gate }
`)
	b.compose()
	return b, src
}

const header = `piece: p
brief: BRIEF
model: test-model
sources:
  - { id: app, cited: CITED:app, read: READ:app, paths: [A.md, B.md] }
  - { id: lib, read: READ:lib, paths: [L.md] }
`

const answers = `previous:
  - { id: F1, answer: gone, reason: fixed }
  - { id: F2, answer: gone, reason: fixed }
`

// T9: --record errors, golden with positions: one fixture per error row of D8, and one holding many, all reported,
// nothing written (M3).
func TestRecordErrors(t *testing.T) {
	b, src := recordBench(t)
	record := read(t, RecordPath(b.piece, "p"))
	ev := func(commit, path, lines string) string {
		return "evidence: [{ source: app, commit: " + commit + ", path: " + path + ", lines: " + lines + " }]"
	}
	one := func(finding string) string { return header + "findings:\n  - " + finding + "\n" + answers }
	cases := []struct{ name, body string }{
		{"malformed YAML", "piece: [\n"},
		{"unknown field, missing field, wrong type, unknown kind", header + "extra: 1\nfindings:\n  - { where: one, kind: guess, claim: lives in Git, other: 2 }\n  - { where: one, kind: unsupported }\n  - { where: 3, kind: unsupported, claim: [x] }\n" + answers},
		{"another piece", strings.Replace(header, "piece: p", "piece: q", 1) + answers},
		{"another brief", strings.Replace(header, "BRIEF", "b-000000000000", 1) + answers},
		{"a source the brief lacks, one missing and one twice", "piece: p\nbrief: BRIEF\nmodel: m\nsources:\n  - { id: app, cited: CITED:app, read: READ:app, paths: [] }\n  - { id: app, cited: CITED:app, read: READ:app, paths: [] }\n  - { id: nope, read: READ:app, paths: [] }\n" + answers},
		{"wrong commits", "piece: p\nbrief: BRIEF\nmodel: m\nsources:\n  - { id: app, cited: \"0000000\", read: \"000\", paths: [A.md, B.md] }\n  - { id: lib, cited: READ:lib, read: READ:lib, paths: [L.md] }\n" + answers},
		{"a path not exported", strings.Replace(header, "[A.md, B.md]", "[A.md, B.md, C.md]", 1) + answers},
		{"a scene the brief lacks", one("{ where: [one, nine], kind: unsupported, claim: lives in Git }")},
		{"evidence", one("{ where: one, kind: imprecise, claim: lives in Git, evidence: [" +
			"{ source: nope, commit: \"abc1234\", path: A.md, lines: 1 }, { source: app, commit: \"abc1234\", path: A.md, lines: 1 }, " +
			"{ source: app, commit: READ:app, path: C.md, lines: 1 }, { source: app, commit: READ:app, path: A.md, lines: 0 }, " +
			"{ source: app, commit: READ:app, path: A.md, lines: 3-2 }, { source: app, commit: READ:app, path: A.md, lines: 2-9 }] }")},
		{"evidence on a file not read", strings.Replace(header, "[A.md, B.md]", "[B.md]", 1) + "findings:\n  - { where: one, kind: imprecise, claim: lives in Git, " + ev("READ:app", "A.md", "1") + " }\n" + answers},
		{"changed without cited evidence", one("{ where: one, kind: changed, claim: lives in Git, " + ev("READ:app", "A.md", "1") + " }")},
		{"tip-only without read evidence", one("{ where: one, kind: tip-only, claim: lives in Git, " + ev("CITED:app", "A.md", "1") + " }")},
		{"changed under a branch citation", one("{ where: one, kind: changed, claim: lives in Git, evidence: [{ source: lib, commit: READ:lib, path: L.md, lines: 1 }] }")},
		{"evidence by kind", one("{ where: one, kind: imprecise, claim: lives in Git }") + "  \n" + ""},
		{"unsupported with evidence", one("{ where: one, kind: unsupported, claim: lives in Git, " + ev("READ:app", "A.md", "1") + " }")},
		{"missing", header + "findings:\n  - { where: one, kind: uncited, claim: lives in Git }\n  - { where: one, kind: unsupported, claim: lives in Git, missing: x }\n" + answers},
		{"no answer, an unknown id, two answers", header + "previous:\n  - { id: F9, answer: gone, reason: r }\n  - { id: F2, answer: gone, reason: r }\n  - { id: F2, answer: gone, reason: r }\n"},
		{"stands and gone", header + "previous:\n  - { id: F1, answer: stands }\n  - { id: F2, answer: gone }\n"},
		{"stands with the wrong evidence", header + "previous:\n  - { id: F1, answer: stands, claim: lives in Git }\n  - { id: F2, answer: stands, claim: Every gate, " + ev("READ:app", "A.md", "1") + " }\n"},
		{"replaces", header + "findings:\n  - { where: one, kind: unsupported, claim: lives in Git, replaces: [F9, F1] }\nprevious:\n  - { id: F1, answer: stands, claim: lives in Git, " + ev("READ:app", "A.md", "1") + " }\n  - { id: F2, answer: gone, reason: r }\n"},
		{"many at once", strings.Replace(header, "piece: p", "piece: q", 1) + "findings:\n  - { where: nine, kind: guess, claim: x }\n  - { where: one, kind: imprecise, claim: lives in Git, " + ev("READ:app", "A.md", "9") + " }\nprevious: []\n"},
	}
	var all strings.Builder
	for _, c := range cases {
		file := b.findingsFile(c.body)
		_, err := RecordFindings(context.Background(), b.o, file)
		var rej *Rejected
		if !errors.As(err, &rej) {
			t.Errorf("%s: %v", c.name, err)
			continue
		}
		all.WriteString("## " + c.name + "\n" + lines(rej.Findings))
	}
	if read(t, RecordPath(b.piece, "p")) != record {
		t.Error("a rejected file wrote the record")
	}
	golden(t, "errors.golden", strings.ReplaceAll(all.String(), b.root, "ROOT"), src)
	os.Remove(stateFile(b.dir()))
	_, err := RecordFindings(context.Background(), b.o, filepath.Join(b.dir(), "findings.yaml"))
	if err == nil || err.Error() != "no brief for p; run tudeo audit "+b.piece {
		t.Errorf("no brief: %v", err)
	}
}

// T10: --record warnings: an unread path, a claim that quotes no scene, a duplicate of an earlier finding, a piece
// changed since the brief; each records.
func TestRecordWarnings(t *testing.T) {
	b, _ := recordBench(t)
	b.edit("Every gate retires a risk.", "Every gate retires one risk.")
	res := b.record(strings.Replace(header, "[A.md, B.md]", "[A.md]", 1) + `findings:
  - { where: one, kind: imprecise, claim: LIVES in git!, evidence: [{ source: app, commit: READ:app, path: A.md, lines: 1 }] }
  - { where: two, kind: unsupported, claim: no such words }
` + answers)
	got := lines(res.Warnings)
	for _, want := range []string{"app B.md is not listed as read", "the claim does not quote scene two", "it repeats F1; answer F1 `stands` instead",
		"the piece changed since the brief: scenes two;"} {
		if !strings.Contains(got, want) {
			t.Errorf("no warning %q in\n%s", want, got)
		}
	}
	rec := b.recorded()
	if !rec.Audit.Sources[0].Paths[1].Unread || rec.Audit.Sources[0].Paths[0].Unread || rec.Findings[0].ID != "F3" {
		t.Errorf("%+v", rec)
	}
}

// T11, T13: the record: ids from `next`; the counter; carried findings with dispositions from the record on disk and from
// the baseline; a dismissal lapsing on a reworded claim, on changed evidence, and holding on an edit elsewhere in the
// evidence file; no disposition written; `previous` with causes and `by`; scene hashes from the state, not the piece;
// path objects and `unread`; the header and field order; the record validates, and check gives it no finding (M4, M5).
func TestRecord(t *testing.T) {
	src := newRepo(t)
	c1 := src.commit("one", map[string]string{"A.md": "keep\nmoves\nlapses\nelsewhere\n", "B.md": "b\n", "d/x": "x\n"})
	b := newBench(t, map[string]string{"app": src.url()}, "piece: p\nsources:\n  - { id: app, commit: "+c1+", paths: [A.md, B.md, d] }\nscenes:\n"+
		"  - { id: one, form: text, narration: \"Claim one, claim two, claim three, claim four.\" }\n")
	const head = "piece: p\nbrief: BRIEF\nmodel: m\nsources:\n  - { id: app, cited: CITED:app, read: READ:app, paths: [A.md, B.md, d] }\n"
	const headOne = "piece: p\nbrief: BRIEF\nmodel: m\nsources:\n  - { id: app, read: READ:app, paths: [A.md] }\n"
	f := func(claim string, line int) string {
		return "  - { where: one, kind: imprecise, claim: " + claim + ", evidence: [{ source: app, commit: READ:app, path: A.md, lines: " + string(rune('0'+line)) + " }] }\n"
	}
	b.compose()
	b.record(headOne + "findings:\n" + f("claim one", 1) + f("claim two", 2) + f("claim three", 3) + f("claim four", 4) +
		"  - { where: one, kind: unsupported, claim: Claim }\n")
	rec := b.recorded()
	if rec.Next != 6 || rec.Findings[0].Disposition != "" {
		t.Fatalf("%+v", rec)
	}
	// The author dismisses F1 to F3, and fixes F4.
	file := RecordPath(b.piece, "p")
	text := read(t, file)
	for _, c := range []string{"claim one", "claim two", "claim three"} {
		text = strings.Replace(text, "claim: "+c+"\n", "claim: "+c+"\n    disposition: dismissed\n    reason: because "+c+"\n", 1)
	}
	put(t, file, text)
	src.commit("two", map[string]string{"A.md": "keep\nsome new text\nmoves\nlapsed\n", "B.md": "c\n"})
	b.compose()
	// The author sets another disposition after the brief; the piece changes before recording.
	put(t, file, strings.Replace(read(t, file), "claim: claim four\n", "claim: claim four\n    disposition: fixed\n", 1))
	b.edit("claim four.", "claim four again.")
	stands := func(id, claim string, line int) string {
		return "  - { id: " + id + ", answer: stands, claim: " + claim + ", evidence: [{ source: app, commit: READ:app, path: A.md, lines: " + string(rune('0'+line)) + " }] }\n"
	}
	body := head + "findings:\n  - { where: one, kind: unsupported, claim: claim one claim, replaces: [F5] }\nprevious:\n" +
		stands("F1", "claim one", 1) + stands("F2", "claim two claim", 3) + stands("F3", "claim three", 2) + stands("F4", "claim four", 4) +
		"  - { id: F5, answer: gone }\n"
	res := b.record(body)
	golden(t, "report.golden", strings.ReplaceAll(res.Report, c1, "CITED"), src)
	rec = b.recorded()
	want := map[string]string{"F1": "dismissed", "F2": "", "F3": "", "F4": "fixed", "F6": ""}
	for _, x := range rec.Findings {
		if x.Disposition != want[x.ID] {
			t.Errorf("%s: disposition %q", x.ID, x.Disposition)
		}
		delete(want, x.ID)
	}
	if len(want) != 0 || rec.Next != 7 {
		t.Errorf("missing %v, next %d", want, rec.Next)
	}
	p5 := rec.previous("F5")
	if p5.Answer != "gone" || p5.By != "F6" || rec.previous("F3").Reason != "because claim three" || rec.previous("F2").Reason != "because claim two" {
		t.Errorf("previous %+v %+v", p5, rec.previous("F3"))
	}
	st := b.state()
	if rec.Audit.Scenes[0] != st.Scenes[0] {
		t.Error("the scene hashes are not the brief's")
	}
	s := rec.Audit.Sources[0]
	if s.Ref != "main" || s.Cited != c1 || len(s.Paths) != 3 || s.Paths[2].Path != "d" || s.Paths[2].Object == "" || s.Paths[0].Unread {
		t.Errorf("source %+v", s)
	}
	out := read(t, file)
	if !strings.HasPrefix(out, recordHeader+"piece: p\nnext: 7\naudit:\n") {
		t.Errorf("header or order:\n%s", out)
	}
	for _, order := range [][]string{{"  date:", "  brief:", "  prompt:", "  model:", "  sources:", "  scenes:", "findings:", "previous:"}} {
		at := 0
		for _, k := range order {
			i := strings.Index(out[at:], k)
			if i < 0 {
				t.Errorf("order: %s", k)
				break
			}
			at += i
		}
	}
	golden(t, "record.golden", strings.ReplaceAll(out, c1, "CITED"), src)
	// T13: recording again against the same baseline gives the same ids, the lapse stands, and a restated claim
	// restores the dismissal the first record dropped.
	res2 := b.record(body)
	if res2.Report != res.Report {
		t.Errorf("the second record differs:\n%s", res2.Report)
	}
	b.record(strings.Replace(body, "claim two claim", "claim two", 1))
	if x := b.recorded().finding("F2"); x.Disposition != "dismissed" || x.Reason != "because claim two" {
		t.Errorf("F2 %+v", x)
	}
}

// T11: check gives the record no finding, and warns of a dismissal without a reason (D9).
func TestRecordChecks(t *testing.T) {
	b, _ := recordBench(t)
	found := checkWorkspace(t, b.root)
	if strings.Contains(found, "audit.yaml") {
		t.Errorf("check: %s", found)
	}
	file := RecordPath(b.piece, "p")
	put(t, file, strings.Replace(read(t, file), "claim: Every gate\n", "claim: Every gate\n    disposition: dismissed\n", 1))
	if found := checkWorkspace(t, b.root); !strings.Contains(found, "p.audit.yaml") || !strings.Contains(found, `missing field "reason"`) {
		t.Errorf("check: %s", found)
	}
}

// T12: the computed causes: a reworded claim, an advanced citation, changed evidence, all three, none (D10).
func TestCauses(t *testing.T) {
	src := newRepo(t)
	c1 := src.commit("one", map[string]string{"A.md": "a1\na2\n"})
	c2 := src.commit("two", map[string]string{"A.md": "a1\nb2\n"})
	const head = "piece: p\nbrief: BRIEF\nmodel: m\nsources:\n  - { id: app, cited: CITED:app, read: READ:app, paths: [A.md] }\n"
	gone := "previous:\n  - { id: F1, answer: gone, reason: r }\n  - { id: F2, answer: gone, reason: r }\n  - { id: F3, answer: gone, reason: r }\n"
	first := func() *bench {
		b := newBench(t, map[string]string{"app": src.url()}, "piece: p\nsources:\n  - { id: app, commit: "+c1+", paths: [A.md] }\nscenes:\n"+
			"  - { id: one, form: text, narration: \"Reworded words, stay words, other words.\", cites: [app:A.md] }\n")
		b.compose()
		b.record(head + `findings:
  - { where: one, kind: unsupported, claim: Reworded words }
  - { where: one, kind: contradicted, claim: other words, evidence: [{ source: app, commit: CITED:app, path: A.md, lines: 2 }] }
  - { where: one, kind: unsupported, claim: stay words }
`)
		return b
	}
	cause := func(b *bench, id string) string { return strings.Join(b.recorded().previous(id).Cause, ", ") }
	b := first()
	b.compose()
	res := b.record(head + gone)
	if cause(b, "F1") != "" || cause(b, "F2") != "evidence changed" || cause(b, "F3") != "" || !strings.Contains(res.Report, "gone with no change Tudeo can see") {
		t.Errorf("causes %q %q %q\n%s", cause(b, "F1"), cause(b, "F2"), cause(b, "F3"), res.Report)
	}
	// All three: the claim is reworded, the citation advances, and the evidence changes.
	b = first()
	b.edit(c1, c2)
	b.edit("other words.", "new ones.")
	b.compose()
	// T6: the previous audit in the brief, with every computed fact.
	brief := read(t, filepath.Join(b.dir(), "brief.md"))
	at := strings.Index(brief, "## The previous audit")
	golden(t, "previous.golden", brief[max(at, 0):], src)
	b.record(strings.Replace(head, "cited: CITED:app, ", "", 1) + gone)
	if cause(b, "F2") != "claim reworded, citation advanced, evidence changed" || cause(b, "F3") != "citation advanced" {
		t.Errorf("causes %q; %q", cause(b, "F2"), cause(b, "F3"))
	}
}

// T14: the citation advice, golden: tip-only, changed, neither, a branch, a tag, a renamed path, none differing (D11,
// M8).
func TestAdvice(t *testing.T) {
	src := newRepo(t)
	body := strings.Repeat("a line that stays put\n", 20)
	c1 := src.commit("one", map[string]string{"A.md": "a\n", "old.md": body})
	src.git("tag", "v1")
	src.git("mv", "old.md", "new.md")
	c2 := src.commit("two", map[string]string{"A.md": "b\n"})
	piece := func(commit string) string {
		return "piece: p\nsources:\n  - { id: app, commit: " + commit + ", paths: [A.md, old.md] }\nscenes:\n  - { id: one, form: text, narration: Words here. }\n"
	}
	var all strings.Builder
	run := func(name, commit, findings string, paths string) {
		b := newBench(t, map[string]string{"app": src.url()}, piece(commit))
		b.compose()
		st := b.state().Sources[0]
		cited := "cited: CITED:app, "
		if st.Cited == "" {
			cited = ""
		}
		res := b.record("piece: p\nbrief: BRIEF\nmodel: m\nsources:\n  - { id: app, " + cited + "read: READ:app, paths: " + paths + " }\nfindings:\n" + findings)
		_, advice, _ := strings.Cut(res.Report, "open, 0 fixed, 0 dismissed\n")
		advice = strings.ReplaceAll(advice, c1, "CITED")
		all.WriteString("## " + name + "\n" + strings.ReplaceAll(advice, c2, "TIP"))
	}
	ev := func(k, commit, path string) string {
		return "  - { where: one, kind: " + k + ", claim: words, evidence: [{ source: app, commit: " + commit + ", path: " + path + ", lines: 1 }] }\n"
	}
	run("tip-only and changed", c1, ev("tip-only", "READ:app", "A.md")+ev("changed", "CITED:app", "A.md"), "[A.md, old.md, new.md]")
	run("neither", c1[:10], "  []\n", "[A.md, old.md, new.md]")
	run("a branch", "main", "  []\n", "[A.md]")
	run("a tag", "v1", "  []\n", "[A.md, old.md, new.md]")
	run("none differing", c2, "  []\n", "[A.md]")
	golden(t, "advice.golden", all.String(), src)
}
