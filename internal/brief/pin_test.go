package brief

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/nbyoung/tudeo/internal/mirror"
)

func pinOf(t *testing.T, src progSource, mirrors string, offline bool) (Pin, []string) {
	t.Helper()
	p, fs, err := pinSource(context.Background(), src, mirrors, offline, fixedNow)
	if err != nil {
		t.Fatal(err)
	}
	var msgs []string
	for _, f := range fs {
		msgs = append(msgs, f.Msg)
	}
	return p, msgs
}

func pins(t *testing.T, url, mirrors string) string {
	t.Helper()
	m := mirror.Open(mirrors, url)
	return git(t, m.Dir, "for-each-ref", "--format=%(refname)", "refs/tudeo/pins")
}

// T7: pinning: the trunk's tip; a branch ref; an annotated tag, peeled; a ref naming a branch and a tag; a missing
// ref; a HEAD that names no branch; each pin under refs/tudeo/pins/.
func TestPinning(t *testing.T) {
	needGit(t)
	origin, c1 := repo(t, map[string]string{"a.md": "one\n"})
	put(t, origin, "a.md", "two\n")
	git(t, origin, "commit", "-q", "-am", "second")
	c2 := git(t, origin, "rev-parse", "HEAD")
	git(t, origin, "branch", "side", c1)
	git(t, origin, "tag", "-a", "-m", "release", "v1", c1)
	git(t, origin, "branch", "both", c2)
	git(t, origin, "tag", "both", c1)
	mirrors := t.TempDir()
	src := func(ref string) progSource { return progSource{ID: "s", URL: origin, Ref: ref, Index: 2} }

	p, msgs := pinOf(t, src(""), mirrors, false)
	if p.Commit != c2 || p.Ref != "trunk" || !p.Fetched || len(msgs) != 0 {
		t.Errorf("tip: %+v %v", p, msgs)
	}
	for ref, want := range map[string]string{"side": c1, "v1": c1, "trunk": c2} {
		if p, msgs := pinOf(t, src(ref), mirrors, false); p.Commit != want || p.Ref != ref || len(msgs) != 0 {
			t.Errorf("ref %s: %+v %v", ref, p, msgs)
		}
	}
	if p, msgs := pinOf(t, src("both"), mirrors, false); p.Commit != c1 || len(msgs) != 1 || !strings.Contains(msgs[0], "a branch and a tag") {
		t.Errorf("both: %+v %v", p, msgs)
	}
	p, msgs = pinOf(t, src("nowhere"), mirrors, false)
	if p.Commit != "" || !strings.Contains(p.Why, "nowhere") || len(msgs) != 1 || !strings.Contains(msgs[0], "sources[2].ref") {
		t.Errorf("missing ref: %+v %v", p, msgs)
	}
	got := pins(t, origin, mirrors)
	for _, c := range []string{c1, c2} {
		if !strings.Contains(got, "refs/tudeo/pins/"+c) {
			t.Errorf("no pin for %s in %q", c, got)
		}
	}
	if len(p.Commit) != 0 || len(commit40.FindString(c1)) != 40 {
		t.Error("commits are 40 digits")
	}
	// A HEAD that names no branch.
	git(t, origin, "checkout", "-q", "--detach")
	p, _ = pinOf(t, src(""), t.TempDir(), false)
	if p.Commit != "" || !strings.Contains(p.Why, "has no trunk") {
		t.Errorf("detached HEAD: %+v", p)
	}
	if p, _ := pinOf(t, src("side"), t.TempDir(), false); p.Commit != c1 {
		t.Errorf("a ref still pins without a trunk: %+v", p)
	}
}

// gitWrapper puts a `git` first on PATH that logs its arguments, and sleeps before a fetch for the given seconds.
func gitWrapper(t *testing.T, sleep int) (log string) {
	t.Helper()
	real, err := exec.LookPath("git")
	if err != nil {
		t.Skip("git is absent")
	}
	dir := t.TempDir()
	log = filepath.Join(dir, "calls.log")
	script := "#!/bin/sh\necho \"$@\" >> '" + log + "'\ncase \"$*\" in *fetch*|*ls-remote*) sleep " + itoa(sleep) + ";; esac\nexec '" + real + "' \"$@\"\n"
	if err := os.WriteFile(filepath.Join(dir, "git"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	return log
}

// T8: --offline runs no git fetch and states the mirrors' ages from the clock; a failed fetch with a mirror pins from
// it and warns; without one, the source stays unpinned; with no source pinned the brief composes for a piece without
// citations.
func TestFetching(t *testing.T) {
	root, srcs, _ := fixture(t)
	t.Chdir(root)
	o := opts(t, &bytes.Buffer{})
	if _, err := Run(context.Background(), ".", "pieces/p2.yaml", o); err != nil {
		t.Fatal(err)
	}
	log := gitWrapper(t, 0)
	var out bytes.Buffer
	o.Offline, o.Log = true, &out
	o.Now = func() time.Time { return time.Now().Add(3*time.Hour + time.Minute) }
	res, err := Run(context.Background(), ".", "pieces/p2.yaml", o)
	if err != nil {
		t.Fatal(err)
	}
	calls, _ := os.ReadFile(log)
	if strings.Contains(string(calls), "fetch") || strings.Contains(string(calls), "ls-remote") {
		t.Errorf("--offline ran %s", calls)
	}
	if !strings.Contains(out.String(), "--offline; pinned from the mirrors as fetched 3 hours ago") || !strings.Contains(string(res.Brief), "as fetched 3 hours ago") {
		t.Errorf("the ages: %s", out.String())
	}
	if strings.Contains(out.String(), "warning") {
		t.Errorf("--offline warns: %s", out.String())
	}
	// A fetch that fails, with a mirror.
	os.RemoveAll(srcs["tablo"])
	out.Reset()
	o.Offline = false
	res, err = Run(context.Background(), ".", "pieces/p2.yaml", o)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "tablo was not fetched") || !strings.Contains(out.String(), "tablo not fetched (") || res.Pins[1].Commit == "" || res.Pins[1].Fetched {
		t.Errorf("failed fetch with a mirror:\n%s", out.String())
	}
	// Without a mirror, and with no source pinned.
	o.Mirrors = t.TempDir()
	os.RemoveAll(srcs["tableaux"])
	os.RemoveAll(srcs["tabloio"])
	out.Reset()
	res, err = Run(context.Background(), ".", "pieces/p2.yaml", o)
	if err != nil {
		t.Fatal(err)
	}
	b := string(res.Brief)
	for _, p := range res.Pins {
		if p.Commit != "" || p.Why == "" {
			t.Errorf("pin %+v", p)
		}
	}
	if !strings.Contains(b, "No source of the programme is pinned") || strings.Contains(b, "Each source below sits") || !strings.Contains(out.String(), "tablo unpinned (") {
		t.Errorf("no source pinned:\n%s\n%s", b, out.String())
	}
	if tr := tree(t, "cuts/extract/p2"); len(tr) != 1 || tr[0] != "brief.md" {
		t.Errorf("an unpinned source exports %v", tr)
	}
	// --offline without a mirror.
	o.Offline, o.Mirrors = true, t.TempDir()
	out.Reset()
	if res, err = Run(context.Background(), ".", "pieces/p2.yaml", o); err != nil || res.Pins[0].Why != "no mirror; run tudeo brief extract without --offline once" {
		t.Errorf("offline without a mirror: %v %+v", err, res.Pins)
	}
}

// T16: an interrupt during a fetch ends the run with the context's error and leaves the previous brief whole.
func TestInterruptDuringFetch(t *testing.T) {
	root, _, _ := fixture(t)
	t.Chdir(root)
	o := opts(t, &bytes.Buffer{})
	if _, err := Run(context.Background(), ".", "pieces/p2.yaml", o); err != nil {
		t.Fatal(err)
	}
	before, _ := os.ReadFile("cuts/extract/p2/brief.md")
	gitWrapper(t, 30)
	ctx, cancel := context.WithCancel(context.Background())
	time.AfterFunc(500*time.Millisecond, cancel)
	start := time.Now()
	_, err := Run(ctx, ".", "pieces/p2.yaml", o)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("got %v", err)
	}
	if time.Since(start) > 10*time.Second {
		t.Error("the interrupt waited for the fetch")
	}
	after, _ := os.ReadFile("cuts/extract/p2/brief.md")
	if !bytes.Equal(before, after) {
		t.Error("the previous brief changed")
	}
	if left, _ := filepath.Glob("cuts/extract/p2.*"); len(left) > 0 {
		t.Errorf("left over: %v", left)
	}
}
