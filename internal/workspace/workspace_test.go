package workspace

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nbyoung/tudeo/internal/piece"
)

func abs(t *testing.T, p string) string {
	t.Helper()
	a, err := filepath.Abs(p)
	if err != nil {
		t.Fatal(err)
	}
	return a
}

// T5: Find from nested directories, with and without programme.yaml.
func TestFind(t *testing.T) {
	ws := abs(t, "../../testdata/workspace")
	bare := abs(t, "../../testdata/workspace-bare")
	w, err := Find(filepath.Join(ws, "pieces/nested/p-listed.yaml"), "/elsewhere")
	if err != nil || w.Root != ws || !w.Programme {
		t.Errorf("nested: %+v %v", w, err)
	}
	w, _ = Find("pieces/nested/p-listed.yaml", ws) // relative to the cwd
	if w.Root != ws || !w.Programme {
		t.Errorf("relative: %+v", w)
	}
	w, _ = Find(filepath.Join(bare, "pieces/p.yaml"), bare)
	if w.Root != bare || w.Programme {
		t.Errorf("bare: %+v", w)
	}
	// A programme.yaml next to the piece wins over one above it.
	dir := t.TempDir()
	os.MkdirAll(filepath.Join(dir, "in"), 0o755)
	os.WriteFile(filepath.Join(dir, "programme.yaml"), nil, 0o644)
	os.WriteFile(filepath.Join(dir, "in", "programme.yaml"), nil, 0o644)
	w, _ = Find(filepath.Join(dir, "in", "x.yaml"), "/")
	if w.Root != filepath.Join(dir, "in") {
		t.Errorf("nearest: %+v", w)
	}
}

func load(t *testing.T, ws, rel string) (Workspace, *piece.Piece) {
	t.Helper()
	root := abs(t, ws)
	p, _, err := piece.Load(filepath.Join(root, rel))
	if err != nil {
		t.Fatal(err)
	}
	w, _ := Find(p.File, root)
	return w, p
}

// T2: series resolution over a workspace fixture holding programme.yaml and series files, and the series level
// of voice resolution.
func TestSeries(t *testing.T) {
	w, p := load(t, "../../testdata/workspace", "pieces/nested/p-listed.yaml")
	s, warns := w.Series(p.Name, p.Series, workspace(p))
	if s.Name != "alpha" || s.Voice != "alpha-voice" {
		t.Errorf("listed: %+v", s)
	}
	// The malformed file warns, and supplies no voice.
	if len(warns) != 1 || !strings.Contains(warns[0].File, "broken.yaml") || !strings.Contains(warns[0].Msg, "malformed") {
		t.Errorf("warnings: %v", warns)
	}
	if v := p.ResolveVoice(p.Scenes[0], s.Voice, "default"); v != "alpha-voice" {
		t.Errorf("voice %q", v)
	}

	w, p = load(t, "../../testdata/workspace", "pieces/nested/p-stated.yaml")
	s, warns = w.Series(p.Name, p.Series, workspace(p))
	if s.Name != "gamma" || s.Voice != "gamma-voice" || len(warns) != 0 {
		t.Errorf("stated: %+v %v", s, warns)
	}

	// Two series name the piece: the first by file name wins, with a warning.
	p.Series, p.Name = "", "p-twice"
	s, warns = w.Series(p.Name, p.Series, workspace(p))
	var two *piece.Warning
	for i := range warns {
		if strings.Contains(warns[i].Msg, "alpha.yaml and beta.yaml") {
			two = &warns[i]
		}
	}
	if s.Name != "alpha" || two == nil || !strings.Contains(two.Msg, "alpha.yaml applies") {
		t.Errorf("twice: %+v %v", s, warns)
	}

	// No series names the piece.
	p.Name = "unlisted"
	if s, _ = w.Series(p.Name, p.Series, workspace(p)); s.Name != "" || s.Voice != "" {
		t.Errorf("none: %+v", s)
	}

	// A stated series without a file, and a stated series with a malformed file.
	p.Series = "nowhere"
	s, warns = w.Series(p.Name, p.Series, workspace(p))
	if s.Name != "nowhere" || s.Voice != "" || len(warns) != 1 || !strings.Contains(warns[0].Msg, "does not exist") {
		t.Errorf("missing: %+v %v", s, warns)
	}
	p.Series = "broken"
	if s, warns = w.Series(p.Name, p.Series, workspace(p)); s.Voice != "" || len(warns) != 1 {
		t.Errorf("malformed: %+v %v", s, warns)
	}
	p.Series = "../x"
	if _, warns = w.Series(p.Name, p.Series, workspace(p)); len(warns) != 1 {
		t.Errorf("path: %v", warns)
	}

	// Without series files the default voice applies.
	bw, bp := load(t, "../../testdata/workspace-bare", "pieces/p.yaml")
	if s, warns = bw.Series(bp.Name, bp.Series, workspace(bp)); s != (Series{}) || len(warns) != 0 {
		t.Errorf("bare: %+v %v", s, warns)
	}
	if v := bp.ResolveVoice(bp.Scenes[0], s.Voice, "default"); v != "default" {
		t.Errorf("default voice %q", v)
	}
}

// T19: Series returns the series file, its `theme` and the theme's position; a piece in no series returns ""; a
// malformed series supplies no theme (a214 D11).
func TestT19SeriesTheme(t *testing.T) {
	dir := t.TempDir()
	put := func(rel, body string) {
		os.MkdirAll(filepath.Dir(filepath.Join(dir, rel)), 0o755)
		os.WriteFile(filepath.Join(dir, rel), []byte(body), 0o644)
	}
	put("programme.yaml", "programme: x\nlanguage: 1\n")
	put("series/a.yaml", "series: a\nvoice: v\ntheme:   calm\npieces: [p1]\n")
	put("series/b.yaml", "series: b\ntheme: [1\n")
	put("series/c.yaml", "series: c\npieces: [p3]\n")
	w := Workspace{Root: dir, Programme: true}
	s, warns := w.Series("p1", "", Place{})
	if s.Name != "a" || s.File != filepath.Join(dir, "series/a.yaml") || s.Theme != "calm" || s.ThemePos != (piece.Pos{Line: 3, Col: 10}) || s.Voice != "v" {
		t.Errorf("listed: %+v", s)
	}
	for _, x := range warns {
		if !strings.Contains(x.File, "b.yaml") {
			t.Errorf("warning %v", x)
		}
	}
	s, _ = w.Series("p3", "c", Place{})
	if s.Name != "c" || s.Theme != "" || s.File == "" {
		t.Errorf("no theme: %+v", s)
	}
	if s, _ = w.Series("nobody", "", Place{}); s != (Series{}) {
		t.Errorf("no series: %+v", s)
	}
	s, warns = w.Series("p2", "b", Place{})
	if s.Theme != "" || s.File != "" || s.Name != "b" || len(warns) != 1 || !strings.Contains(warns[0].Msg, "supplies no voice or theme") {
		t.Errorf("malformed: %+v %v", s, warns)
	}
}

func workspace(p *piece.Piece) Place { return Place{File: p.File, Pos: p.Pos, SeriesPos: p.SeriesPos} }
