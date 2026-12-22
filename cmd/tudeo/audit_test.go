package main

import (
	"bytes"
	"context"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
)

// auditBench makes a workspace whose piece cites a commit of a local source, and returns the workspace and the
// source's directory.
func auditBench(t *testing.T) (ws, src string) {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is absent")
	}
	noConfig(t)
	src, ws = t.TempDir(), t.TempDir()
	git := func(args ...string) string {
		cmd := exec.Command("git", append([]string{"-C", src, "-c", "user.name=T", "-c", "user.email=t@example.org"}, args...)...)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	git("init", "-q", "-b", "main")
	write(t, src, "A.md", "one\n")
	git("add", "-A")
	git("commit", "-q", "-m", "one")
	commit := git("rev-parse", "HEAD")
	write(t, ws, "programme.yaml", "programme: demo\nlanguage: 1\nsources:\n  - { id: app, url: 'file://"+src+"' }\n")
	write(t, ws, "pieces/p.yaml", "piece: p\nsources:\n  - { id: app, commit: "+commit+", paths: [A.md] }\n"+
		"scenes:\n  - { id: a, form: text, narration: One is one. }\n")
	return ws, src
}

// T17: tudeo audit through run: each usage error; tudeo brief audit writing the files tudeo audit writes; --offline
// without a mirror; --out; a held lock; an interrupt during composition leaving no state, and during recording leaving
// the record as it was (3fac D1, D2, D15).
func TestAudit(t *testing.T) {
	ws, _ := auditBench(t)
	t.Chdir(ws)
	piece := filepath.Join("pieces", "p.yaml")
	exit := func(want int, contains string, args ...string) string {
		t.Helper()
		var out, errb bytes.Buffer
		code := run(args, &out, &errb)
		all := out.String() + errb.String()
		if code != want || !strings.Contains(all, contains) {
			t.Errorf("%v: exit %d, want %d and %q:\n%s", args, code, want, contains, all)
		}
		return all
	}
	for _, x := range []struct {
		msg  string
		args []string
	}{
		{"no piece given", []string{"audit"}},
		{"no piece given", []string{"brief", "audit"}},
		{"more than one piece", []string{"audit", piece, piece}},
		{"neither --record nor --status", []string{"brief", "audit", piece, "--record", "f.yaml"}},
		{"neither --record nor --status", []string{"brief", "audit", "--status"}},
		{"--record takes neither", []string{"audit", piece, "--record", "f.yaml", "--status"}},
		{"--record takes neither", []string{"audit", piece, "--record", "f.yaml", "--offline"}},
		{"--record needs a findings file", []string{"audit", piece, "--record", ""}},
		{"--status takes no --out", []string{"audit", "--status", "--out", "x"}},
		{"flag provided but not defined", []string{"audit", piece, "--bogus"}},
		{"usage: tudeo audit", []string{"audit", "--record"}},
	} {
		exit(exitUsage, x.msg, x.args...)
	}
	// No mirror yet, so offline composes nothing.
	exit(exitError, "mirror", "audit", piece, "--offline")
	exit(0, "p: no audit has run", "audit", "--status", "--offline")
	exit(exitError, "no brief for p; run tudeo audit", "audit", piece, "--record", "f.yaml")
	out := exit(0, "tudeo audit "+piece+" --record cuts/audit/p/findings.yaml", "audit", piece)
	for _, want := range []string{"brief:    cuts/audit/p/brief.md (b-", "findings: cuts/audit/p/findings.yaml", "sources:  cuts/audit/p/sources"} {
		if !strings.Contains(out, want) {
			t.Errorf("the report lacks %q:\n%s", want, out)
		}
	}
	files := func(dir string) string {
		var all []string
		filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
			if err == nil && !d.IsDir() {
				r, _ := filepath.Rel(dir, p)
				all = append(all, r)
			}
			return nil
		})
		return strings.Join(all, " ")
	}
	exit(0, "other/audit/p/brief.md", "brief", "audit", piece, "--out", "other", "--offline")
	if a, b := files("cuts/audit/p"), files("other/audit/p"); a != b || !strings.Contains(a, "state.yaml") || !strings.Contains(a, "brief.md") {
		t.Errorf("tudeo audit wrote %q, tudeo brief audit %q", a, b)
	}

	// A held lock.
	lock, err := os.OpenFile("cuts/audit/p/.lock", os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX); err != nil {
		t.Fatal(err)
	}
	exit(exitError, "another command holds the lock", "audit", piece)
	findings := "cuts/audit/p/findings.yaml"
	exit(exitError, "another command holds the lock", "audit", piece, "--record", findings)
	lock.Close()

	// The template records once the agent gives its model, and rejects every error until then.
	exit(exitError, "nothing was recorded", "audit", piece, "--record", "programme.yaml")
	text := mustRead(t, ws, findings)
	text = strings.Replace(text, "<your model's identifier>", "m", 1)
	write(t, ws, findings, strings.Replace(text, "paths: []", "paths: [A.md]", 1))
	exit(0, "pieces/p.audit.yaml: the audit of", "audit", piece, "--record", findings)
	exit(0, "p: audited ", "audit", "--status", piece)

	// An interrupt: composing again leaves no state, and recording leaves the record as it was.
	record := mustRead(t, ws, "pieces/p.audit.yaml")
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := runAudit(ctx, []string{piece, "--record", findings}, io.Discard, io.Discard, false); err == nil {
		t.Error("an interrupted recording succeeds")
	}
	if mustRead(t, ws, "pieces/p.audit.yaml") != record {
		t.Error("an interrupted recording changed the record")
	}
	if err := runAudit(ctx, []string{piece}, io.Discard, io.Discard, false); err == nil {
		t.Error("an interrupted composition succeeds")
	}
	if _, err := os.Stat("cuts/audit/p/state.yaml"); err == nil {
		t.Error("an interrupted composition leaves a state")
	}

	// T15, T17: a stub is valid (6d63 D12). --status passes over it with a note and exits 0; tudeo audit and tudeo
	// brief audit stop.
	const why = "a stub: the piece has no scenes yet, so there is nothing to audit"
	for name, text := range map[string]string{"s": "piece: s\ngoals:\n  aim: A stub.\n", "e": "piece: e\nscenes: []\n"} {
		stub := filepath.Join("pieces", name+".yaml")
		write(t, ws, stub, text)
		exit(exitError, stub+": "+why, "audit", stub)
		exit(exitError, stub+": "+why, "brief", "audit", stub)
		exit(exitError, stub+": "+why, "audit", stub, "--record", "f.yaml")
		out = exit(0, stub+":1:1: note: "+why, "audit", "--status", stub, "--offline")
		if strings.HasPrefix(out, name+": ") || strings.Contains(out, "\n"+name+": ") {
			t.Errorf("a stub draws a report:\n%s", out)
		}
		if _, err := os.Stat(filepath.Join("cuts", "audit", name)); err == nil {
			t.Errorf("a stub gets an audit directory")
		}
	}
	exit(0, "p: audited ", "audit", "--status", "--offline")

	// T15: every piece of the workspace, and a malformed record exits 1 after the others (D13).
	write(t, ws, "pieces/q.yaml", strings.Replace(mustRead(t, ws, piece), "piece: p", "piece: q", 1))
	write(t, ws, "pieces/p.audit.yaml", "piece: [\n")
	out = exit(exitError, "p: cannot read ", "audit", "--status")
	if !strings.Contains(out, "\nq: no audit has run") || !strings.Contains(out, "1 piece cannot be read") {
		t.Errorf("status of every piece:\n%s", out)
	}
	outside := t.TempDir()
	t.Chdir(outside)
	exit(exitError, "no programme.yaml in . or above", "audit", "--status")
}

// T19: tudeo schema prints the committed JSON of both schemas, and their `with` rules stand as if-then (3fac D7, D9;
// the warning of a dismissal without a reason is internal/audit's TestRecordChecks).
func TestAuditSchemas(t *testing.T) {
	noConfig(t)
	for _, name := range []string{"audit", "findings"} {
		var out, errb bytes.Buffer
		if code := run([]string{"schema", name}, &out, &errb); code != 0 {
			t.Fatalf("schema %s: %d %s", name, code, errb.String())
		}
		want, err := os.ReadFile(filepath.Join(repo, "schemas", "1", name+".schema.json"))
		if err != nil {
			t.Fatal(err)
		}
		if out.String() != string(want) || !strings.Contains(out.String(), `"if"`) || !strings.Contains(out.String(), `"then"`) {
			t.Errorf("schema %s:\n%s", name, out.String())
		}
	}
}
