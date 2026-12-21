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

// T11: MediaDir resolves the piece's, the series', the programme's media, then the programme's name.
func TestMediaDir(t *testing.T) {
	dir := t.TempDir()
	write := func(rel, text string) {
		path := filepath.Join(dir, rel)
		os.MkdirAll(filepath.Dir(path), 0o755)
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("programme.yaml", "programme: prog\nmedia: prog-media\n")
	write("series/s.yaml", "series: s\nmedia: series-media\npieces: [a]\n")
	write("pieces/a.yaml", "piece: a\nmedia: piece-media\nscenes: [{id: x, form: text}]\n")
	write("pieces/b.yaml", "piece: b\nseries: s\nscenes: [{id: x, form: text}]\n")
	write("pieces/c.yaml", "piece: c\nscenes: [{id: x, form: text}]\n")
	look := func(name string) (Workspace, *piece.Piece, Series) {
		p, _, err := piece.Load(filepath.Join(dir, "pieces", name+".yaml"))
		if err != nil {
			t.Fatal(err)
		}
		w, _ := Find(p.File, dir)
		s, _ := w.Series(p.Name, p.Series, workspace(p))
		return w, p, s
	}
	for _, c := range []struct{ piece, want string }{{"a", "piece-media"}, {"b", "series-media"}, {"c", "prog-media"}} {
		w, p, s := look(c.piece)
		if got, err := w.MediaDir("/m", p, s); err != nil || got != "/m/"+c.want {
			t.Errorf("piece %s: %q, %v; want %s", c.piece, got, err, c.want)
		}
	}
	write("programme.yaml", "programme: prog\n")
	if w, p, s := look("c"); true {
		if got, err := w.MediaDir("/m", p, s); err != nil || got != "/m/prog" {
			t.Errorf("the programme's name: %q, %v", got, err)
		}
		if _, err := w.MediaDir("", p, s); err != ErrNoMediaRoot {
			t.Errorf("no root: %v", err)
		}
	}
	write("programme.yaml", "title: x\n")
	if w, p, s := look("c"); true {
		if _, err := w.MediaDir("/m", p, s); err != ErrNoMedia {
			t.Errorf("no name: %v", err)
		}
	}
	// An invalid media warns at its position and the next level applies.
	write("programme.yaml", "programme: prog\nmedia: ../up\n")
	w, p, s := look("c")
	if got, _ := w.MediaDir("/m", p, s); got != "/m/prog" || len(w.Warnings) != 1 || w.Warnings[0].Line != 2 {
		t.Errorf("invalid programme media: %q %v", got, w.Warnings)
	}
	write("series/s.yaml", "series: s\nmedia: Bad Name\npieces: [a]\n")
	w, p, s = look("b")
	_, ws := w.Series(p.Name, p.Series, workspace(p))
	if got, _ := w.MediaDir("/m", p, s); got != "/m/prog" || len(ws) != 1 || ws[0].Line != 2 {
		t.Errorf("invalid series media: %q %v", got, ws)
	}
}
