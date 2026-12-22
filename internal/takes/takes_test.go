package takes

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/nbyoung/tudeo/internal/media"
	"github.com/nbyoung/tudeo/internal/piece"
)

func needFFmpeg(t *testing.T) *media.FFmpeg {
	t.Helper()
	ff, err := media.Probe(context.Background())
	if err != nil {
		t.Skip("no ffmpeg: ", err)
	}
	return ff
}

// testPiece parses a piece of four scenes, one of them silent, with its file in a fresh directory.
func testPiece(t *testing.T) *piece.Piece {
	t.Helper()
	dir := t.TempDir()
	p, _, err := piece.Parse([]byte(`piece: demo
voice: v1
scenes:
  - { id: title, form: text, narration: "One two [[x]] three. Four five six." }
  - { id: task, form: text, narration: "Seven eight nine." }
  - { id: quiet, form: text }
  - { id: close, form: text, narration: "The plan lives in Git." }
`), filepath.Join(dir, "pieces", "demo.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	os.MkdirAll(filepath.Join(dir, "pieces"), 0o755)
	return p
}

func touch(t *testing.T, dir string, names ...string) {
	t.Helper()
	os.MkdirAll(dir, 0o755)
	for _, n := range names {
		if err := os.WriteFile(filepath.Join(dir, n), []byte(n), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func names(fs []File) []string {
	var out []string
	for _, f := range fs {
		out = append(out, f.Name)
	}
	return out
}

// T2: List over a generated directory.
func TestList(t *testing.T) {
	p := testPiece(t)
	dir := t.TempDir()
	touch(t, dir, "title.1.wav", "title.2.FLAC", "title.10.wav", "task.01.m4a", "close.1.wav", "close.1.flac", "other.1.wav",
		"quiet.1.wav", "notes.txt", "title.old.1.wav", ".hidden.1.wav", "Title.1.wav", "task.0.wav", "title.wav")
	os.Mkdir(filepath.Join(dir, "capture"), 0o755)
	touch(t, filepath.Join(dir, "capture"), "title.3.wav")
	l, err := List(dir, p)
	if err != nil {
		t.Fatal(err)
	}
	if got := names(l.Takes["title"]); !reflect.DeepEqual(got, []string{"title.1.wav", "title.2.FLAC", "title.10.wav"}) {
		t.Errorf("title takes %v", got)
	}
	if got := names(l.Takes["task"]); !reflect.DeepEqual(got, []string{"task.01.m4a"}) || l.Takes["task"][0].N != 1 {
		t.Errorf("task takes (leading zeros) %v", l.Takes["task"])
	}
	if len(l.Takes["close"]) != 0 {
		t.Errorf("two files for one attempt were both set aside: %v", l.Takes["close"])
	}
	strays := map[string]string{}
	for _, s := range l.Strays {
		strays[s.Name] = s.Reason
	}
	for _, n := range []string{"close.1.wav", "close.1.flac", "other.1.wav", "quiet.1.wav", "notes.txt", "Title.1.wav", "task.0.wav", "title.wav", "title.old.1.wav"} {
		if strays[n] == "" {
			t.Errorf("%s is no stray; strays = %v", n, strays)
		}
	}
	if len(l.Strays) != 9 {
		t.Errorf("strays = %v", strays)
	}
	if _, hidden := strays[".hidden.1.wav"]; hidden || strays["capture"] != "" || strays["title.3.wav"] != "" {
		t.Errorf("hidden files and subdirectories are no strays: %v", strays)
	}
	if _, err := List(filepath.Join(dir, "none"), p); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("a missing directory gives %v", err)
	}
}

func listing(takes map[string][]int) Listing {
	l := Listing{Takes: map[string][]File{}}
	for sc, ns := range takes {
		for _, n := range ns {
			l.Takes[sc] = append(l.Takes[sc], File{Scene: sc, N: n, Name: fmt.Sprintf("%s.%d.wav", sc, n)})
		}
	}
	return l
}

var voices = map[string]string{"title": "v1", "task": "v1", "quiet": "v1", "close": "v1"}

func status(sts []Status, scene string) Status {
	for _, s := range sts {
		if s.Scene == scene {
			return s
		}
	}
	return Status{}
}

func entry(t *testing.T, r *Record, scene string) Entry {
	t.Helper()
	e, ok := r.Entry(scene)
	if !ok {
		t.Fatalf("no entry for %s in %+v", scene, r.Entries)
	}
	return e
}

// T3: Bind.
func TestBind(t *testing.T) {
	p := testPiece(t)
	l := listing(map[string][]int{"title": {1, 2}, "task": {1}})
	rec, sts, _, err := Bind(p, l, nil, Decisions{}, voices, nil)
	if err != nil {
		t.Fatal(err)
	}
	if e := entry(t, rec, "title"); e.Take != "title.2.wav" || e.Text != "One two three. Four five six." || e.Pinned {
		t.Errorf("title entry %+v", e)
	}
	if s := status(sts, "title"); s.State != Placed || s.Next != "title.3" || s.Take != "title.2.wav" {
		t.Errorf("title status %+v", s)
	}
	if s := status(sts, "close"); s.State != Unrecorded || s.Next != "close.1" {
		t.Errorf("close status %+v", s)
	}
	if s := status(sts, "quiet"); s.State != Silent {
		t.Errorf("quiet status %+v", s)
	}
	if _, ok := rec.Entry("close"); ok {
		t.Error("an unrecorded scene has an entry")
	}
	// A newer attempt binds afresh and clears final and rebound.
	old := &Record{Entries: []Entry{{Scene: "title", Take: "title.1.wav", Text: "One two three. Four five six.", Final: true, Rebound: true}}}
	l1 := listing(map[string][]int{"title": {1}})
	if rec, _, _, _ = Bind(p, l1, old, Decisions{}, voices, nil); !entry(t, rec, "title").Final {
		t.Error("the same file lost its final mark")
	}
	rec, _, notes, _ := Bind(p, l, old, Decisions{}, voices, nil)
	if e := entry(t, rec, "title"); e.Take != "title.2.wav" || e.Final || e.Rebound || len(notes) != 1 {
		t.Errorf("new take: %+v, notes %v", e, notes)
	}
	// --use pins an attempt, and the pin survives a newer attempt.
	rec, sts, _, err = Bind(p, l, nil, Decisions{Use: map[string]int{"title": 1}}, voices, nil)
	if err != nil {
		t.Fatal(err)
	}
	if e := entry(t, rec, "title"); e.Take != "title.1.wav" || !e.Pinned {
		t.Errorf("pinned %+v", e)
	}
	if s := status(sts, "title"); !reflect.DeepEqual(s.Unused, []string{"title.2.wav"}) {
		t.Errorf("unused %v", s.Unused)
	}
	l3 := listing(map[string][]int{"title": {1, 2, 3}})
	rec2, sts, _, _ := Bind(p, l3, rec, Decisions{}, voices, nil)
	if e := entry(t, rec2, "title"); e.Take != "title.1.wav" || !e.Pinned {
		t.Errorf("the pin gave way: %+v", e)
	}
	if s := status(sts, "title"); !reflect.DeepEqual(s.Unused, []string{"title.2.wav", "title.3.wav"}) {
		t.Errorf("unused %v", s.Unused)
	}
	// A usage error leaves no record.
	for _, d := range []Decisions{
		{Use: map[string]int{"title": 9}}, {Use: map[string]int{"nope": 1}}, {Use: map[string]int{"quiet": 1}},
	} {
		if r, _, _, err := Bind(p, l, nil, d, voices, nil); !errors.As(err, new(UsageError)) || r != nil {
			t.Errorf("%+v: err %v, record %v", d, err, r)
		}
	}
	// A stamped take binds to the stamped words, stale at once; without a stamp it binds to the current words.
	p.Scenes[1].Narration = "Quite different words."
	st := Stamps{"task.1": "Seven eight nine."}
	rec, sts, _, _ = Bind(p, listing(map[string][]int{"task": {1}}), nil, Decisions{}, voices, st)
	if e := entry(t, rec, "task"); e.Text != "Seven eight nine." || status(sts, "task").State != Stale {
		t.Errorf("stamped %+v, %v", e, status(sts, "task").State)
	}
	rec, sts, _, _ = Bind(p, listing(map[string][]int{"task": {1}}), nil, Decisions{}, voices, nil)
	if e := entry(t, rec, "task"); e.Text != "Quite different words." || status(sts, "task").State != Placed {
		t.Errorf("unstamped %+v", e)
	}
	// The same file keeps its words after an edit: stale, never silently rebound.
	old = &Record{Entries: []Entry{{Scene: "task", Take: "task.1.wav", Text: "Seven eight nine."}}}
	rec, sts, _, _ = Bind(p, listing(map[string][]int{"task": {1}}), old, Decisions{}, voices, nil)
	if e := entry(t, rec, "task"); e.Text != "Seven eight nine." || status(sts, "task").State != Stale {
		t.Errorf("edit %+v", e)
	}
	// A fold-equal edit keeps the fit.
	p.Scenes[1].Narration = "seven, EIGHT [[c]] nine!"
	if _, sts, _, _ = Bind(p, listing(map[string][]int{"task": {1}}), old, Decisions{}, voices, nil); status(sts, "task").State != Placed {
		t.Errorf("a fold-equal edit left the take %v", status(sts, "task").State)
	}
	// A vanished file falls back to the next attempt, then clears.
	old = &Record{Entries: []Entry{{Scene: "title", Take: "title.2.wav", Text: "One two three. Four five six.", Final: true}}}
	rec, sts, notes, _ = Bind(p, listing(map[string][]int{"title": {1}}), old, Decisions{}, voices, nil)
	if e := entry(t, rec, "title"); e.Take != "title.1.wav" || e.Final || len(notes) == 0 {
		t.Errorf("fell back to %+v, notes %v", e, notes)
	}
	rec, sts, notes, _ = Bind(p, listing(nil), old, Decisions{}, voices, nil)
	if _, ok := rec.Entry("title"); ok || status(sts, "title").State != Unrecorded || len(notes) == 0 {
		t.Errorf("cleared: %+v, %v, notes %v", rec.Entries, status(sts, "title").State, notes)
	}
}

// T4: --rebind.
func TestRebind(t *testing.T) {
	p := testPiece(t)
	l := listing(map[string][]int{"title": {1}, "task": {1}})
	old := &Record{Entries: []Entry{
		{Scene: "title", Take: "title.1.wav", Text: "Old words entirely.", Final: true},
		{Scene: "task", Take: "task.1.wav", Text: "Seven eight nine.", Final: true},
	}}
	rec, sts, _, err := Bind(p, l, old, Decisions{Rebind: []string{"title"}}, voices, nil)
	if err != nil {
		t.Fatal(err)
	}
	e := entry(t, rec, "title")
	if e.Text != "One two three. Four five six." || !e.Rebound || e.Final || status(sts, "title").State != Rebound {
		t.Errorf("rebound %+v, %v", e, status(sts, "title").State)
	}
	// A fitting take draws a note and no change.
	rec, _, notes, err := Bind(p, l, old, Decisions{Rebind: []string{"task"}}, voices, nil)
	if err != nil || len(notes) == 0 || entry(t, rec, "task").Rebound || !entry(t, rec, "task").Final {
		t.Errorf("fitting take: %+v, %v, %v", rec.Entries, notes, err)
	}
	// all rebinds every stale scene.
	rec, _, _, _ = Bind(p, l, old, Decisions{Rebind: []string{"all"}}, voices, nil)
	if !entry(t, rec, "title").Rebound || entry(t, rec, "task").Rebound {
		t.Errorf("all: %+v", rec.Entries)
	}
	// A scene without a take, a silent scene and an unknown scene are usage errors.
	for _, sc := range []string{"close", "quiet", "nope"} {
		if _, _, _, err := Bind(p, l, old, Decisions{Rebind: []string{sc}}, voices, nil); !errors.As(err, new(UsageError)) {
			t.Errorf("--rebind %s: %v", sc, err)
		}
	}
}

// T5: --accept.
func TestAccept(t *testing.T) {
	p := testPiece(t)
	l := listing(map[string][]int{"title": {1, 3}, "task": {1}})
	old := &Record{Entries: []Entry{{Scene: "task", Take: "task.1.wav", Text: "Gone words."}}}
	rec, sts, _, err := Bind(p, l, old, Decisions{Accept: []string{"title", "close"}}, voices, nil)
	if err != nil {
		t.Fatal(err)
	}
	if e := entry(t, rec, "title"); !e.Final || e.Take != "title.3.wav" || !status(sts, "title").Final {
		t.Errorf("take accepted %+v", e)
	}
	if e := entry(t, rec, "close"); !e.Final || e.Voice != "v1" || e.Take != "" || e.Text != "The plan lives in Git." {
		t.Errorf("synthetic accepted %+v", e)
	}
	// A stale scene named on its own, and a silent scene, are usage errors.
	for _, sc := range []string{"task", "quiet"} {
		if _, _, _, err := Bind(p, l, old, Decisions{Accept: []string{sc}}, voices, nil); !errors.As(err, new(UsageError)) {
			t.Errorf("--accept %s: %v", sc, err)
		}
	}
	// all passes over the stale and the silent scenes, with a warning.
	rec, sts, notes, err := Bind(p, l, old, Decisions{Accept: []string{"all"}}, voices, nil)
	if err != nil || entry(t, rec, "task").Final || !entry(t, rec, "title").Final || !entry(t, rec, "close").Final || len(notes) != 1 {
		t.Errorf("all: %+v, %v, %v", rec.Entries, notes, err)
	}
	if status(sts, "quiet").Final {
		t.Error("a silent scene is final")
	}
	// Withdrawal on a change of words, of voice, and by a new take.
	p2 := testPiece(t)
	p2.Scenes[3].Narration = "The plan lives in Git, honestly."
	rec2, _, notes, _ := Bind(p2, l, rec, Decisions{}, voices, nil)
	if _, ok := rec2.Entry("close"); ok || len(notes) == 0 {
		t.Errorf("words changed: %+v, %v", rec2.Entries, notes)
	}
	rec2, _, notes, _ = Bind(p, l, rec, Decisions{}, map[string]string{"close": "v2", "title": "v1"}, nil)
	if _, ok := rec2.Entry("close"); ok || len(notes) == 0 {
		t.Errorf("voice changed: %+v, %v", rec2.Entries, notes)
	}
	l4 := listing(map[string][]int{"title": {1, 3, 4}})
	rec2, _, notes, _ = Bind(p, l4, rec, Decisions{}, voices, nil)
	if e := entry(t, rec2, "title"); e.Final || e.Take != "title.4.wav" || len(notes) == 0 {
		t.Errorf("new take: %+v, %v", e, notes)
	}
	p3 := testPiece(t)
	p3.Scenes[0].Narration = "Words that changed after the take."
	rec2, sts, notes, _ = Bind(p3, l, rec, Decisions{}, voices, nil)
	if e := entry(t, rec2, "title"); e.Final || status(sts, "title").Final || status(sts, "title").State != Stale {
		t.Errorf("stale take kept final: %+v", e)
	}
	// The decisions' order: --use, binding, --rebind, --accept.
	rec2, _, _, err = Bind(p, l, nil, Decisions{Use: map[string]int{"title": 1}, Accept: []string{"title"}}, voices, nil)
	if e := entry(t, rec2, "title"); err != nil || e.Take != "title.1.wav" || !e.Final || !e.Pinned {
		t.Errorf("use then accept: %+v, %v", e, err)
	}
	// A rebound take then accepted in one run.
	old = &Record{Entries: []Entry{{Scene: "title", Take: "title.1.wav", Text: "Old."}}}
	rec2, _, _, err = Bind(p, listing(map[string][]int{"title": {1}}), old, Decisions{Rebind: []string{"title"}, Accept: []string{"title"}}, voices, nil)
	if e := entry(t, rec2, "title"); err != nil || !e.Rebound || !e.Final {
		t.Errorf("rebind then accept: %+v, %v", e, err)
	}
}

// T6: the record.
func TestRecord(t *testing.T) {
	p := testPiece(t)
	rec := &Record{Entries: []Entry{
		{Scene: "close", Voice: "v1", Text: "The plan lives in Git.", Final: true},
		{Scene: "title", Take: "title.2.wav", Text: "One two three. Four five six.", Pinned: true, Final: true},
		{Scene: "task", Take: "task.1.wav", Text: "Seven eight nine.", Rebound: true},
	}}
	if err := rec.Save(p); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(RecordPath(p))
	want := `# Written by ` + "`tudeo voice`" + `; commit it with the piece. The takes stay outside Git, in the takes directory.
piece: demo
scenes:
  title:
    take: title.2.wav
    text: One two three. Four five six.
    pinned: true
    final: true
  task:
    take: task.1.wav
    text: Seven eight nine.
    rebound: true
  close:
    text: The plan lives in Git.
    final: true
    voice: v1
`
	if string(data) != want {
		t.Errorf("record:\n%s\nwant:\n%s", data, want)
	}
	got, warns, err := LoadRecord(p)
	if err != nil || len(warns) != 0 || len(got.Entries) != 3 {
		t.Fatalf("round trip: %+v, %v, %v", got, warns, err)
	}
	for _, e := range got.Entries {
		w, _ := rec.Entry(e.Scene)
		e.Pos = w.Pos
		if e != w {
			t.Errorf("round trip of %s: %+v, want %+v", e.Scene, e, w)
		}
	}
	if e, _ := got.Entry("task"); e.Pos.Line != 9 {
		t.Errorf("task entry at %v", e.Pos)
	}
	// A missing file gives an empty record.
	os.Remove(RecordPath(p))
	if got, warns, err := LoadRecord(p); err != nil || len(got.Entries) != 0 || len(warns) != 0 {
		t.Errorf("missing: %+v %v %v", got, warns, err)
	}
	write := func(s string) { os.WriteFile(RecordPath(p), []byte(s), 0o644) }
	// Malformed YAML and a top level that is no mapping are errors.
	for _, bad := range []string{"piece: [", "- a\n- b\n"} {
		write(bad)
		if _, _, err := LoadRecord(p); !errors.As(err, new(*FormatError)) {
			t.Errorf("%q: %v", bad, err)
		}
	}
	// Each rule of the table warns, at the position, and ignores the entry or field.
	for _, c := range []struct {
		name, doc string
		line      int
		entries   int
	}{
		{"unknown top field", "piece: demo\nextra: 1\n", 2, 0},
		{"scenes no mapping", "piece: demo\nscenes: [a]\n", 2, 0},
		{"unknown entry field", "piece: demo\nscenes:\n  title:\n    take: title.1.wav\n    text: x\n    bogus: 1\n", 6, 1},
		{"take of another scene", "piece: demo\nscenes:\n  title:\n    take: task.1.wav\n    text: x\n", 4, 0},
		{"take with a path", "piece: demo\nscenes:\n  title:\n    take: ../title.1.wav\n    text: x\n", 4, 0},
		{"pinned without take", "piece: demo\nscenes:\n  title:\n    pinned: true\n", 3, 0},
		{"text without take", "piece: demo\nscenes:\n  title:\n    text: x\n", 3, 0},
		{"take without text", "piece: demo\nscenes:\n  title:\n    take: title.1.wav\n", 3, 0},
		{"voice with take", "piece: demo\nscenes:\n  title:\n    take: title.1.wav\n    text: x\n    final: true\n    voice: v\n", 3, 0},
		{"voice without final", "piece: demo\nscenes:\n  close:\n    voice: v\n    text: x\n", 3, 0},
		{"final alone", "piece: demo\nscenes:\n  close:\n    text: x\n    final: true\n", 3, 0},
		{"wrong shape", "piece: demo\nscenes:\n  title:\n    take: title.1.wav\n    text: x\n    pinned: yes please\n", 6, 0},
		{"entry no mapping", "piece: demo\nscenes:\n  title: nope\n", 3, 0},
		{"scene the piece lacks", "piece: demo\nscenes:\n  gone:\n    take: gone.1.wav\n    text: x\n", 3, 1},
	} {
		write(c.doc)
		got, warns, err := LoadRecord(p)
		if err != nil || len(warns) == 0 || warns[0].Line != c.line || len(got.Entries) != c.entries {
			t.Errorf("%s: %d entries, warnings %v, %v", c.name, len(got.Entries), warns, err)
		}
	}
	write("piece: other\nscenes:\n  title:\n    take: title.1.wav\n    text: x\n")
	if got, warns, err := LoadRecord(p); err != nil || len(warns) != 1 || len(got.Entries) != 0 || warns[0].Line != 1 {
		t.Errorf("another piece's record: %+v %v %v", got, warns, err)
	}
	// Save drops an entry for a scene the piece lacks.
	r := &Record{Entries: []Entry{{Scene: "gone", Take: "gone.1.wav", Text: "x"}}}
	r.Save(p)
	if data, _ := os.ReadFile(RecordPath(p)); strings.Contains(string(data), "gone") {
		t.Errorf("Save kept an entry for a missing scene:\n%s", data)
	}
}

func TestStamps(t *testing.T) {
	cache := t.TempDir()
	if s := LoadStamps(cache, "demo"); s != nil {
		t.Errorf("missing stamps: %v", s)
	}
	want := Stamps{"title.2": "One two three.", "task.1": "Seven: eight."}
	if err := want.Save(cache, "demo"); err != nil {
		t.Fatal(err)
	}
	if got := LoadStamps(cache, "demo"); !reflect.DeepEqual(got, want) {
		t.Errorf("stamps %v", got)
	}
	os.WriteFile(filepath.Join(cache, "takes", "demo.stamps.yaml"), []byte("[ not"), 0o644)
	if s := LoadStamps(cache, "demo"); s != nil {
		t.Errorf("malformed stamps: %v", s)
	}
}

// audio makes a test take with ffmpeg: a modulated sine of dur seconds, between lead and trail seconds of silence.
func audio(t *testing.T, path string, dur float64, gainDB float64, lead, trail float64, extra ...string) {
	t.Helper()
	args := []string{"-hide_banner", "-loglevel", "error", "-y", "-f", "lavfi", "-i", fmt.Sprintf("sine=frequency=300:duration=%g:sample_rate=44100", dur),
		"-af", fmt.Sprintf("tremolo=f=5:d=0.6,volume=%gdB,adelay=%d:all=1,apad=pad_dur=%g", gainDB, int(lead*1000), trail)}
	args = append(args, extra...)
	args = append(args, path)
	if out, err := exec.Command("ffmpeg", args...).CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
}

func probeDuration(t *testing.T, path string) time.Duration {
	t.Helper()
	d, err := needFFmpeg(t).Duration(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	return d
}
