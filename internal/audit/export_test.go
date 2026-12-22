package audit

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/nbyoung/tudeo/internal/mirror"
)

// T4: a file, a directory recursively, a binary, a link, a submodule, a Git LFS pointer, an empty file, a last line
// without a newline and its count, and a path absent (D4, M9).
func TestExport(t *testing.T) {
	ctx := context.Background()
	src := newRepo(t)
	sub := newRepo(t)
	sub.commit("sub", map[string]string{"s": "s\n"})
	src.git("-c", "protocol.file.allow=always", "submodule", "add", "-q", sub.url(), "d/mod")
	if err := os.Symlink("a.md", filepath.Join(src.dir, "d", "link")); err != nil {
		t.Fatal(err)
	}
	put(t, filepath.Join(src.dir, "d", "none"), "")
	c := src.commit("files", map[string]string{
		"d/a.md": "one\ntwo\nthree", "d/deep/b.md": "x\n", "d/bin": "a\x00b",
		"d/lfs": "version https://git-lfs.github.com/spec/v1\noid sha256:0\nsize 1\n", "d/empty": "e"})
	m := mirror.Open(t.TempDir(), src.url())
	if err := m.Fetch(ctx); err != nil {
		t.Fatal(err)
	}
	dest := t.TempDir()
	files, ok, err := export(ctx, m, c, "d", dest)
	if !ok || err != nil {
		t.Fatal(ok, err)
	}
	got := map[string]string{}
	for _, f := range files {
		got[f.Path] = f.Skipped
		if f.Skipped == "" {
			got[f.Path] = strings.Repeat("|", f.Lines)
		}
		if f.Object == "" {
			t.Errorf("%s has no object", f.Path)
		}
	}
	want := map[string]string{"d/a.md": "|||", "d/deep/b.md": "|", "d/bin": "binary", "d/lfs": "Git LFS pointer",
		"d/empty": "|", "d/none": "", "d/link": "symbolic link", "d/mod": "submodule"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("files %v", got)
	}
	if got := read(t, filepath.Join(dest, "d", "a.md")); got != "one\ntwo\nthree" {
		t.Errorf("a.md %q", got)
	}
	var written []string
	filepath.WalkDir(dest, func(p string, d os.DirEntry, err error) error {
		if !d.IsDir() {
			info, _ := d.Info()
			if !info.Mode().IsRegular() {
				t.Errorf("%s is not regular", p)
			}
			written = append(written, p)
		}
		return nil
	})
	if len(written) != 4 {
		t.Errorf("written %v", written)
	}
	one, ok, err := export(ctx, m, c, "d/a.md", t.TempDir())
	if !ok || err != nil || len(one) != 1 || one[0].Lines != 3 {
		t.Errorf("a file: %v %v %v", one, ok, err)
	}
	if _, ok, err := export(ctx, m, c, "nothing", t.TempDir()); ok || err != nil {
		t.Errorf("an absent path: %v %v", ok, err)
	}
}

// T5: the export's table: unchanged, changed with its count and diff file, added, renamed with the new path
// exported, gone, absent at both; one directory for one commit; earlier evidence exported at its commit only where its
// object differs (D4, M2, M5).
func TestExportTable(t *testing.T) {
	src := newRepo(t)
	body := strings.Repeat("a line that stays put\n", 20)
	c1 := src.commit("one", map[string]string{"same.md": "s\n", "chg.md": "1\n2\n", "old.md": body, "gone.md": "g\n", "dir/a": "a\n"})
	c2 := src.commit("two", map[string]string{"chg.md": "1\n3\n", "added.md": "n\n", "dir/b": "b\n"})
	src.git("mv", "old.md", "new.md")
	c3 := src.commit("three", map[string]string{"gone.md": "", "chg.md": "1\n4\n"})
	piece := "piece: p\nsources:\n  - { id: app, commit: " + c1 + ", paths: [same.md, chg.md, added.md, old.md, gone.md, dir, never.md] }\n" +
		"scenes:\n  - { id: a, form: text, narration: Hi there. }\n"
	b := newBench(t, map[string]string{"app": src.url()}, piece)
	b.compose()
	brief := read(t, filepath.Join(b.dir(), "brief.md"))
	for _, want := range []string{
		"| `same.md` | `sources/app/" + c1[:12] + "/same.md` | 1 | `sources/app/" + c3[:12] + "/same.md` | 1 | unchanged |",
		"| changed in 2 commits, last " + c3[:12] + " (2026-12-04) |",
		"| `added.md` | — | — | `sources/app/" + c3[:12] + "/added.md` | 1 | added since the cited commit |",
		"| `old.md` | `sources/app/" + c1[:12] + "/old.md` | 20 | `sources/app/" + c3[:12] + "/new.md` | 20 | renamed to `new.md` in 1 commit |",
		"| `gone.md` | `sources/app/" + c1[:12] + "/gone.md` | 1 | — | — | gone from main, removed in " + c3[:12] + " (2026-12-04) |",
		"| `never.md` | — | — | — | — | absent at both commits |",
		"| `dir/` | `sources/app/" + c1[:12] + "/dir` | 1 file | `sources/app/" + c3[:12] + "/dir` | 2 files |",
		"Commits that touch `chg.md`",
		"Commits that touch `dir/b`",
		"+4",
		c2[:12] + " 2026-12-03 two",
	} {
		if !strings.Contains(brief, want) {
			t.Errorf("the brief lacks %q\n%s", want, brief)
		}
	}
	for _, f := range []string{"diffs/app/chg.md.diff", "sources/app/" + c3[:12] + "/new.md"} {
		if _, err := os.Stat(filepath.Join(b.dir(), f)); err != nil {
			t.Error(err)
		}
	}
	var paths []string
	for _, p := range b.state().Sources[0].Paths {
		paths = append(paths, p.Path)
	}
	if !strings.Contains(strings.Join(paths, " "), "new.md") {
		t.Errorf("the renamed path does not join the record's: %v", paths)
	}
	// One commit, one directory.
	b.edit(c1, c3)
	b.compose()
	if entries, _ := os.ReadDir(filepath.Join(b.dir(), "sources", "app")); len(entries) != 1 {
		t.Errorf("directories %v", entries)
	}
	// Earlier evidence: its file at the earlier commit only where its object differs from each of the brief's.
	b.edit(c3, c1)
	b.compose()
	b.record(`piece: p
brief: BRIEF
model: m
sources:
  - { id: app, cited: CITED:app, read: READ:app, paths: [same.md, chg.md, added.md, old.md, new.md, gone.md, dir] }
findings:
  - where: a
    kind: imprecise
    claim: Hi there
    evidence:
      - { source: app, commit: CITED:app, path: same.md, lines: 1 }
      - { source: app, commit: READ:app, path: chg.md, lines: 1 }
`)
	src.commit("four", map[string]string{"chg.md": "9\n"})
	b.compose()
	brief = read(t, filepath.Join(b.dir(), "brief.md"))
	if _, err := os.Stat(filepath.Join(b.dir(), "sources", "app", c3[:12], "chg.md")); err != nil {
		t.Error("the earlier evidence is not exported: ", err)
	}
	if _, err := os.Stat(filepath.Join(b.dir(), "sources", "app", c3[:12], "same.md")); err == nil {
		t.Error("unchanged evidence exported at its old commit")
	}
	if !strings.Contains(brief, "`app` `"+c3[:12]+"` `chg.md` lines 1-1: `sources/app/"+c3[:12]+"/chg.md`") {
		t.Errorf("the previous section names no earlier location\n%s", brief)
	}
}
