package audit

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// statusBench cites a commit of app (a file and a directory), a branch of lib and, with side, more.
func statusBench(t *testing.T) (*bench, *repo, *repo, string) {
	t.Helper()
	app := newRepo(t)
	c1 := app.commit("one", map[string]string{"A.md": "one\n", "d/x.md": "x\n", "d/y.md": "y\n"})
	lib := newRepo(t)
	lib.commit("l", map[string]string{"L.md": "l\n"})
	lib.git("branch", "rel")
	b := newBench(t, map[string]string{"app": app.url(), "lib": lib.url()}, `piece: p
sources:
  - { id: app, commit: `+c1+`, paths: [A.md, d] }
  - { id: lib, commit: rel, paths: [L.md] }
scenes:
  - { id: title, form: text, cites: [app:A.md], narration: The title of it. }
  - { id: gates, form: text, cites: [app:d/x.md], narration: The gates are open. }
  - { id: close, form: text, visual: { heading: Close } }
  - { id: kept, form: text, narration: "This one stays." }
`)
	return b, app, lib, c1
}

func recordStatus(b *bench) {
	b.compose()
	b.record(`piece: p
brief: BRIEF
model: m
sources:
  - { id: app, read: READ:app, paths: [A.md] }
  - { id: lib, read: READ:lib, paths: [L.md] }
findings:
  - { where: gates, kind: unsupported, claim: The gates }
  - { where: kept, kind: unsupported, claim: This one }
  - { where: title, kind: unsupported, claim: The title }
  - { where: close, kind: unsupported, claim: Close }
`)
}

// statusGolden collects one status per case.
type statusGolden struct {
	t   *testing.T
	all strings.Builder
}

func (g *statusGolden) add(name string, b *bench, o Options, src ...string) *Report {
	r := b.status(o)
	text := r.String()
	text = strings.ReplaceAll(text, b.root, "ROOT")
	for i, s := range src {
		text = strings.ReplaceAll(text, s, "C"+string(rune('1'+i)))
	}
	g.all.WriteString("## " + name + "\n" + text)
	return r
}

// T15: status, golden, one fixture per case (D12, D13, M6, M7).
func TestStatus(t *testing.T) {
	ctx := context.Background()
	g := &statusGolden{t: t}

	b, _, _, _ := statusBench(t)
	put(t, b.piece, "piece: p\nscenes:\n  - { id: a, form: text, narration: Hi. }\n")
	g.add("no sources", b, b.o)

	b, app, lib, c1 := statusBench(t)
	g.add("no audit, offline without mirrors", b, Options{Root: b.root, Piece: b.piece, Mirrors: b.o.Mirrors, Offline: true, Now: b.o.Now})
	g.add("no audit", b, b.o)
	recordStatus(b)
	g.add("current", b, b.o)
	off := b.o
	off.Offline = true
	off.Now = func() time.Time { return time.Now().Add(49 * time.Hour) }
	g.add("offline, with the mirrors' age", b, off)

	// A change that a later commit reverts moves nothing.
	app.commit("change", map[string]string{"A.md": "two\n"})
	app.commit("revert", map[string]string{"A.md": "one\n"})
	g.add("reverted", b, b.o)

	// A moved file, a directory naming its changed files, an unaudited path.
	app.commit("move", map[string]string{"A.md": "three\n", "d/y.md": "z\n", "d/z.md": "new\n"})
	b.edit("cites: [app:A.md]", "cites: [app:A.md, app:B.md]")
	g.add("moved, a directory and an unaudited path", b, b.o)

	// An unaudited source.
	other := newRepo(t)
	other.commit("o", map[string]string{"o": "o\n"})
	put(t, filepath.Join(b.root, "programme.yaml"), read(t, filepath.Join(b.root, "programme.yaml"))+"  - { id: new, url: '"+other.url()+"' }\n")
	b.edit("  - { id: lib", "  - { id: new, commit: main, paths: [o] }\n  - { id: lib")
	g.add("an unaudited source", b, b.o)

	// Scenes: new, changed, renamed and removed; changed with and without a fixed finding.
	b, _, _, _ = statusBench(t)
	recordStatus(b)
	b.edit("The title of it.", "The title of this.")
	b.edit("The gates are open.", "The gates are shut.")
	b.edit("{ id: close", "{ id: shut")
	b.edit("  - { id: kept, form: text, narration: \"This one stays.\" }\n", "  - { id: recap, form: text, narration: Recap now. }\n")
	file := RecordPath(b.piece, "p")
	put(t, file, strings.Replace(read(t, file), "claim: The gates\n", "claim: The gates\n    disposition: fixed\n", 1))
	g.add("scenes", b, b.o)

	// Flags: fixed and still standing; dismissed with its claim or its evidence changed; a tip-only citation reached.
	// Unread paths.
	app = newRepo(t)
	c1 = app.commit("one", map[string]string{"A.md": "one\n"})
	c2 := app.commit("two", map[string]string{"A.md": "one\ntwo\n", "B.md": "b\n"})
	b = newBench(t, map[string]string{"app": app.url()}, "piece: p\nsources:\n  - { id: app, commit: "+c1+", paths: [A.md, B.md] }\nscenes:\n"+
		"  - { id: s, form: text, narration: \"Alpha beta gamma.\" }\n")
	b.compose()
	const head = "piece: p\nbrief: BRIEF\nmodel: m\nsources:\n  - { id: app, cited: CITED:app, read: READ:app, paths: [A.md] }\n"
	b.record(head + `findings:
  - { where: s, kind: unsupported, claim: Alpha }
  - { where: s, kind: unsupported, claim: beta }
  - { where: s, kind: imprecise, claim: gamma, evidence: [{ source: app, commit: READ:app, path: A.md, lines: 2 }] }
  - { where: s, kind: tip-only, claim: gamma beta, evidence: [{ source: app, commit: READ:app, path: A.md, lines: 2 }] }
`)
	file = RecordPath(b.piece, "p")
	set := func(claim, disposition, reason string) {
		put(t, file, strings.Replace(read(t, file), "claim: "+claim+"\n", "claim: "+claim+"\n    disposition: "+disposition+"\n"+reason, 1))
	}
	set("Alpha", "fixed", "")
	b.compose()
	b.record(head + "previous:\n  - { id: F1, answer: stands, claim: Alpha }\n  - { id: F2, answer: stands, claim: beta }\n" +
		"  - { id: F3, answer: stands, claim: gamma, evidence: [{ source: app, commit: READ:app, path: A.md, lines: 2 }] }\n" +
		"  - { id: F4, answer: stands, claim: gamma, evidence: [{ source: app, commit: READ:app, path: A.md, lines: 2 }] }\n")
	set("beta", "dismissed", "    reason: r\n")
	set("gamma", "dismissed", "    reason: r\n")
	b.edit("Alpha beta gamma.", "Alpha gamma.")
	app.commit("three", map[string]string{"A.md": "one\nchanged\n"})
	b.edit(c1, c2)
	g.add("flags and unread", b, b.o, c1, c2)

	// A read commit off the trunk.
	app.git("reset", "-q", "--hard", c1)
	app.commit("other", map[string]string{"A.md": "one\nelse\n"})
	g.add("off the trunk", b, b.o, c1, c2)

	// A gone branch.
	b, _, lib, _ = statusBench(t)
	recordStatus(b)
	lib.git("branch", "-D", "rel")
	g.add("a gone branch", b, b.o)

	// A mirror missing under --offline, and a source with no trunk.
	b, _, _, _ = statusBench(t)
	recordStatus(b)
	none := Options{Root: b.root, Piece: b.piece, Mirrors: t.TempDir(), Offline: true, Now: b.o.Now}
	g.add("no mirror", b, none)
	b, app, _, _ = statusBench(t)
	recordStatus(b)
	app.git("checkout", "-q", "--detach")
	g.add("no trunk", b, b.o)

	golden(t, "status.golden", g.all.String(), app)

	// A malformed record, and one of another piece.
	put(t, RecordPath(b.piece, "p"), "piece: [\n")
	if _, err := Status(ctx, b.o); err == nil || !strings.Contains(err.Error(), "cannot be read") {
		t.Errorf("malformed: %v", err)
	}
	put(t, RecordPath(b.piece, "p"), "piece: q\nnext: 1\naudit: {date: 2026-12-01, brief: b-000000000000, prompt: audit/1, model: m}\n")
	if _, err := Status(ctx, b.o); err == nil || !strings.Contains(err.Error(), `names the piece "q"`) {
		t.Errorf("another piece: %v", err)
	}
}

// T15: a source declared without a url is unaudited, and its reason names its id and each path (D12, D16).
func TestStatusSourceWithoutURL(t *testing.T) {
	b, _, _, _ := statusBench(t)
	recordStatus(b)
	put(t, filepath.Join(b.root, "programme.yaml"), "programme: demo\nlanguage: 1\nsources:\n  - { id: app }\n  - { id: lib }\n")
	r := b.status(b.o)
	want := []string{"no audit has read app:A.md", "no audit has read app:d", "no audit has read lib:L.md"}
	if !slices.Equal(r.Reasons, want) {
		t.Errorf("reasons %q, want %q", r.Reasons, want)
	}
	if head := "p: an audit may be due: " + strings.Join(want, "; ") + "\n"; !strings.HasPrefix(r.String(), head) {
		t.Errorf("status:\n%s", r)
	}
}

// T16: Suggest: with fetch false and a git on PATH that records each call, no fetch runs; Due and the reasons for each
// standing; String's line (D14, 043c A4).
func TestSuggest(t *testing.T) {
	ctx := context.Background()
	b, _, _, _ := statusBench(t)
	s, err := Suggest(ctx, b.o, true)
	if err != nil || !s.Due || strings.Join(s.Reasons, ";") != "no audit has run" || s.Mirrors != "fetched now" {
		t.Fatalf("%+v %v", s, err)
	}
	if want := "an audit may be due: no audit has run; run tudeo audit " + b.piece + " (mirrors fetched now)"; s.String() != want {
		t.Errorf("%q", s)
	}
	recordStatus(b)
	if s, _ = Suggest(ctx, b.o, false); s.Due || len(s.Reasons) != 0 {
		t.Errorf("current: %+v", s)
	}
	b.edit("This one stays.", "This one changed.")
	if s, _ = Suggest(ctx, b.o, false); !s.Due || strings.Join(s.Reasons, ";") != "no audit has read scene kept" {
		t.Errorf("due: %+v", s)
	}
	// Record each call of git.
	real, err := exec.LookPath("git")
	if err != nil {
		t.Skip("git is absent")
	}
	bin, log := t.TempDir(), filepath.Join(t.TempDir(), "log")
	put(t, filepath.Join(bin, "git"), "#!/bin/sh\necho \"$@\" >> "+log+"\nexec "+real+" \"$@\"\n")
	os.Chmod(filepath.Join(bin, "git"), 0o755)
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	if _, err := Suggest(ctx, b.o, false); err != nil {
		t.Fatal(err)
	}
	calls := read(t, log)
	if strings.Contains(calls, "fetch") || strings.Contains(calls, "ls-remote") {
		t.Errorf("voice fetched:\n%s", calls)
	}
	o := b.o
	o.Offline = true
	if _, err := Suggest(ctx, o, true); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(read(t, log), "fetch") {
		t.Error("fetch true fetches nothing")
	}
	// Unknown: no suggestion, and why.
	o.Mirrors, o.Offline = t.TempDir(), true
	s, _ = Suggest(ctx, o, false)
	if s.Due || !strings.Contains(strings.Join(s.Reasons, ";"), "has no mirror") {
		t.Errorf("unknown: %+v", s)
	}
	// A fetch that fails leaves a note and reads the mirror as it stands.
	put(t, filepath.Join(b.root, "programme.yaml"), "programme: demo\nlanguage: 1\nsources:\n  - { id: app, url: 'file:///nowhere' }\n  - { id: lib, url: 'file:///nowhere' }\n")
	s, err = Suggest(ctx, b.o, true)
	if err != nil || len(s.Notes) == 0 || !strings.Contains(s.Notes[0], "cannot fetch") {
		t.Errorf("a failed fetch: %+v %v", s, err)
	}
	// A stub: nothing to audit, so no suggestion and no error.
	put(t, b.piece, "piece: p\nscenes: []\n")
	if s, err = Suggest(ctx, b.o, true); err != nil || s.Due || len(s.Reasons) != 0 {
		t.Errorf("a stub: %+v %v", s, err)
	}
	// Scenes that are no list make no stub.
	put(t, b.piece, "piece: p\nscenes: none\n")
	if _, err = Suggest(ctx, b.o, true); err == nil {
		t.Error("scenes that are no list pass")
	}
	// No sources.
	put(t, b.piece, "piece: p\nscenes:\n  - { id: a, form: text, narration: Hi. }\n")
	if s, _ = Suggest(ctx, b.o, true); s.Due || len(s.Reasons) != 0 {
		t.Errorf("no sources: %+v", s)
	}
}
