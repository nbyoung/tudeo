package terminal

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/nbyoung/tudeo/internal/scene"
	"github.com/nbyoung/tudeo/internal/session"
	"github.com/nbyoung/tudeo/internal/theme"
)

// golden compares got with testdata/tapes/<name>; UPDATE_GOLDEN=1 rewrites it.
func golden(t *testing.T, name, got string) {
	t.Helper()
	path := filepath.Join("testdata", "tapes", name)
	if os.Getenv("UPDATE_GOLDEN") != "" {
		if err := os.WriteFile(path, []byte(got), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(want) != got {
		t.Errorf("%s differs from the golden file:\n%s", name, got)
	}
}

const tapeDir = "/work/tape"

// T1: golden static tapes under the default theme and the fixture theme; every path absolute and quoted.
func TestT1StaticTapes(t *testing.T) {
	for _, c := range []struct {
		name string
		th   *theme.Theme
		px   int
	}{{"static-default.tape", theme.Default(), 40}, {"static-fixture.tape", fixtureTheme(), 31}} {
		in := c.th.Inset(scene.Stage)
		tp, err := staticTape(c.th, in.Dx(), in.Dy(), tapeDir, c.px)
		if err != nil {
			t.Fatal(err)
		}
		golden(t, c.name, tp)
		for _, l := range strings.Split(tp, "\n") {
			if strings.HasPrefix(l, "Output ") || strings.HasPrefix(l, "Screenshot ") {
				if !strings.HasPrefix(l[strings.Index(l, " ")+1:], `"/`) {
					t.Errorf("a path is not absolute and quoted: %s", l)
				}
			}
		}
	}
	if got := listing(theme.Default(), []string{"$ ls", "plain", "\x1b[31mred\x1b[0m"}); got !=
		"\x1b[38;2;138;180;248m$\x1b[0m ls\nplain\n\x1b[31mred\x1b[0m\n" {
		t.Errorf("listing = %q", got)
	}
	golden(t, "show.sh", showScript(fixtureTheme(), tapeDir))
}

// T2: the golden session tape.
func TestT2SessionTape(t *testing.T) {
	th := theme.Default()
	in := th.Inset(scene.Stage)
	tp, err := sessionTape(th, in.Dx(), in.Dy(), tapeDir, []step{
		{wait: 600 * time.Millisecond}, {text: "echo 'hi'", isType: true}, {text: "", isType: true},
		{wait: 3 * time.Second}, {text: "a\"b'c`d", isType: true},
	})
	if err != nil {
		t.Fatal(err)
	}
	golden(t, "session.tape", tp)
}

// T3: typeCommands and quote.
func TestT3TypeCommands(t *testing.T) {
	for _, c := range []struct {
		in   string
		want []string
	}{
		{"", nil},
		{"ls -l", []string{`Type "ls -l"`}},
		{"echo 'hi'", []string{`Type "echo 'hi'"`}},
		{`say "hi"`, []string{`Type 'say "hi"'`}},
		{"echo `x`", []string{`Type "echo ` + "`x`" + `"`}},
		{"a\"b'c`d", []string{"Type `a\"b'c`", "Type \"`d\""}},
		{"héllo ✓", []string{`Type "héllo ✓"`}},
	} {
		got, err := typeCommands(c.in)
		if err != nil || !reflect.DeepEqual(got, c.want) {
			t.Errorf("typeCommands(%q) = %q, %v; want %q", c.in, got, err, c.want)
		}
	}
	// The runs together type the text.
	text := "x\"y'z`w\"'`"
	cmds, _ := typeCommands(text)
	var joined string
	for _, c := range cmds {
		body := strings.TrimPrefix(c, "Type ")
		joined += body[1 : len(body)-1]
	}
	if joined != text {
		t.Errorf("runs type %q, want %q", joined, text)
	}
	if _, err := typeCommands("a\nb"); err == nil {
		t.Error("a line break was accepted")
	}
	for _, c := range []struct {
		in string
		ok bool
		q  string
	}{{"plain", true, `"plain"`}, {`a"b`, true, `'a"b'`}, {`a"b'c`, true, "`a\"b'c`"}, {"a\"b'c`d", false, ""}, {"a\nb", false, ""}, {"", true, `""`}} {
		q, ok := quote(c.in)
		if ok != c.ok || q != c.q {
			t.Errorf("quote(%q) = %q, %v", c.in, q, ok)
		}
	}
}

// T4: the golden setup.sh, and the shell's behaviour on it.
func TestT4SetupScript(t *testing.T) {
	th := fixtureTheme()
	golden(t, "setup.sh", setupScript(th, "/work/it's/tape", []string{"echo one", "cd /tmp\nexport A=1"}))
	golden(t, "setup-empty.sh", setupScript(th, tapeDir, nil))
	// Run it: the second item fails, the third never runs, the failure marker and the done marker exist.
	dir := t.TempDir()
	setup := setupScript(th, dir, []string{"echo one; cd /", "nosuchcommand_tudeo", "touch " + filepath.Join(dir, "third")})
	if err := os.WriteFile(filepath.Join(dir, "setup.sh"), []byte(setup), 0o644); err != nil {
		t.Fatal(err)
	}
	out, err := exec.Command("bash", "-c", "source "+dir+"/setup.sh; pwd").CombinedOutput()
	if err != nil {
		t.Fatal(err, string(out))
	}
	if !strings.HasSuffix(strings.TrimSpace(string(out)), "/") {
		t.Errorf("the cd did not stay: %q", out)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "setup.failed")); strings.TrimSpace(string(b)) != "2 127" {
		t.Errorf("setup.failed = %q", b)
	}
	if _, err := os.Stat(filepath.Join(dir, "setup.done")); err != nil {
		t.Error("no done marker")
	}
	if _, err := os.Stat(filepath.Join(dir, "third")); err == nil {
		t.Error("the third item ran after a failure")
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "setup.log")); !strings.Contains(string(b), "one") || !strings.Contains(string(b), "nosuchcommand_tudeo") {
		t.Errorf("setup.log = %q", b)
	}
}

// T5: grid and staticPx.
func TestT5StaticSize(t *testing.T) {
	for _, c := range []struct{ px, cols, rows int }{{24, 110, 28}, {32, 82, 20}, {40, 65, 16}} {
		if cols, rows := grid(c.px, 1690, 950); cols != c.cols || rows != c.rows {
			t.Errorf("grid(%d) = %d×%d, want %d×%d", c.px, cols, rows, c.cols, c.rows)
		}
	}
	cases := []struct {
		name  string
		lines []string
		px    int
		fits  bool
	}{
		{"short listing", lines(6, 20), 40, true},
		{"the first piece's widest listing", append(lines(5, 20), strings.Repeat("y", 64)), 40, true},
		{"a listing that needs 30 px", lines(21, 10), 30, true},
		{"too wide for 24 px", lines(3, 130), 24, false},
		{"too tall", lines(40, 10), 24, false},
	}
	for _, c := range cases {
		px, fits := staticPx(c.lines, 1690, 950)
		if px != c.px || fits != c.fits {
			t.Errorf("%s: %d px, fits %v; want %d, %v", c.name, px, fits, c.px, c.fits)
		}
	}
	// Margins of 0%, 6% and 20%: the box shrinks, and so does the type.
	prev := 41
	for _, m := range []float64{0, 0.06, 0.2} {
		th := theme.Default()
		th.Margin = m
		in := th.Inset(scene.Stage)
		px, _ := staticPx(lines(10, 70), in.Dx(), in.Dy())
		if px > prev {
			t.Errorf("margin %v: %d px after %d", m, px, prev)
		}
		prev = px
		if in.Dx()%2 != 0 || in.Dy()%2 != 0 {
			t.Errorf("margin %v: box %v is odd", m, in)
		}
	}
	// A listing that does not fit at 24 px warns before VHS runs (T25 checks the pixels). A fake vhs that fails
	// ends the render there.
	t.Setenv("PATH", fakeVHS(t, "exit 1")+":"+os.Getenv("PATH"))
	env, warns := testEnv(t, nil)
	_, err := (&Renderer{form: Static}).Render(context.Background(), sc(Static, map[string]any{
		"lines": []any{strings.Repeat("y", 130)},
	}), env)
	if err == nil {
		t.Error("a failing vhs rendered")
	}
	want := "lines: the listing needs 130 columns and 2 rows, and 24 px holds 110×28 inside the theme's margin; " +
		"long lines wrap and the first 0 lines scroll off"
	if len(*warns) != 1 || (*warns)[0] != want {
		t.Errorf("warnings %q", *warns)
	}
}

// T6: cells.
func TestT6Cells(t *testing.T) {
	for _, c := range []struct {
		in   string
		want int
	}{
		{"abc", 3}, {"日本", 4}, {"🔴", 2}, {"⚙", 1}, {"e\u0301", 1}, {"a\u200db", 2}, {"é️", 1},
		{"\tx", 9}, {"ab\tx", 9}, {"abcdefgh\tx", 17}, {"\x1b[38;2;1;2;3mhi\x1b[0m", 2}, {"\x1b]0;title\x07x", 1}, {"", 0},
	} {
		if got := cells(c.in); got != c.want {
			t.Errorf("cells(%q) = %d, want %d", c.in, got, c.want)
		}
	}
}

// T7: parse skips what the schema reports. 6d63's agreement test runs over both forms in cmd/tudeo and internal/lang.
func TestT7Parse(t *testing.T) {
	v := parse(Static, map[string]any{"lines": []any{"a", 1, true, map[string]any{"x": 1}, 2.5}})
	if want := []string{"a", "1", "true", "2.5"}; !reflect.DeepEqual(v.lines, want) {
		t.Errorf("lines %q", v.lines)
	}
	v = parse(Interactive, map[string]any{
		"session": map[string]any{"setup": "sh build.sh", "env": map[string]any{"A": "b", "N": 3, "M": map[string]any{}}},
		"steps": []any{
			map[string]any{"type": "ls"}, map[string]any{"wait": "1.5s"}, map[string]any{"type": "x", "wait": "1s"}, map[string]any{},
			map[string]any{"wait": 3}, map[string]any{"wait": "soon"}, map[string]any{"type": map[string]any{}}, "str", map[string]any{"type": 7},
		},
	})
	if !reflect.DeepEqual(v.setup, []string{"sh build.sh"}) {
		t.Errorf("setup %q", v.setup)
	}
	if !reflect.DeepEqual(v.env, map[string]string{"A": "b", "N": "3"}) {
		t.Errorf("env %v", v.env)
	}
	want := []step{{text: "ls", isType: true}, {wait: 1500 * time.Millisecond, at: 1}, {text: "7", isType: true, at: 8}}
	if !reflect.DeepEqual(v.steps, want) {
		t.Errorf("steps %+v", v.steps)
	}
	if v := parse(Interactive, map[string]any{"session": map[string]any{"setup": []any{"a", "b"}}}); !reflect.DeepEqual(v.setup, []string{"a", "b"}) {
		t.Errorf("setup list %q", v.setup)
	}
	r := &Renderer{form: Interactive}
	steps := []any{map[string]any{"type": "x"}, map[string]any{"wait": "1s", "pause": 1}}
	got := r.Check(sc(Interactive, map[string]any{
		"session": map[string]any{"setup": []any{}, "env": map[string]any{"A": "b"}, "shell": "zsh"}, "steps": steps, "lines": []any{},
	}))
	if want := []string{"lines", "session.shell", "steps[1].pause"}; !reflect.DeepEqual(got, want) {
		t.Errorf("check %v want %v", got, want)
	}
	s := &Renderer{form: Static}
	if got := s.Check(sc(Static, map[string]any{"lines": []any{"a"}, "steps": []any{}})); !reflect.DeepEqual(got, []string{"steps"}) {
		t.Errorf("static check %v", got)
	}
}

// The line-break error names the step's place in the visual, past a malformed step that parse skips (D13).
func TestStepIndexPastMalformed(t *testing.T) {
	v := parse(Interactive, map[string]any{"steps": []any{
		map[string]any{"pause": 1}, map[string]any{"type": "a\nb"},
	}})
	_, err := sessionTape(theme.Default(), 1690, 950, tapeDir, v.steps)
	if err == nil || !strings.HasPrefix(err.Error(), "steps[1].type: ") {
		t.Errorf("error %v", err)
	}
}

// T8: registration at rendered alone; no Timer.
func TestT8Registration(t *testing.T) {
	for _, form := range []string{Static, Interactive} {
		rd, f := scene.Lookup(form, scene.Final, func(scene.Renderer) bool { return true })
		if f != scene.Rendered || rd.Name() != form+"/2" {
			t.Errorf("%s at final: %v %v", form, rd.Name(), f)
		}
		if _, ok := rd.(scene.Timer); ok {
			t.Errorf("%s implements Timer", form)
		}
		if _, ok := rd.(scene.Prober); !ok {
			t.Errorf("%s does not implement Prober", form)
		}
		rd, f = scene.Lookup(form, scene.Sketch, func(scene.Renderer) bool { return true })
		if f == scene.Rendered || strings.HasSuffix(rd.Name(), "/2") && strings.HasPrefix(rd.Name(), form) {
			t.Errorf("%s at sketch gives %s at %v", form, rd.Name(), f)
		}
	}
}

// fakeVHS writes an executable `vhs` that prints the body to a private directory and returns the directory.
func fakeVHS(t *testing.T, body string) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "vhs"), []byte("#!/bin/sh\n"+body+"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	return dir
}

// T9: the probe and the key with a fake vhs.
func TestT9ProbeAndKey(t *testing.T) {
	for _, c := range []struct {
		out  string
		ok   bool
		part string
	}{
		{"vhs version v2.0.0 (dda4e9d)", true, ""}, {"vhs version v2.3.1", true, ""}, {"vhs version v10.0.0", true, ""},
		{"vhs version v1.9.0", false, "older"}, {"vhs version v0.11.1", false, "older"}, {"vhs, no number", false, "no version"},
	} {
		t.Setenv("PATH", fakeVHS(t, "echo '"+c.out+"'"))
		r := &Renderer{form: Static}
		err := r.Probe(context.Background(), scene.Env{})
		if (err == nil) != c.ok || (err != nil && !strings.Contains(err.Error(), c.part)) {
			t.Errorf("%q: %v", c.out, err)
		}
		if err == nil {
			k, err := r.Key(context.Background(), scene.Scene{}, scene.Env{Theme: theme.Default()})
			if err != nil || !strings.HasPrefix(k, "vhs="+c.out+" emoji=") {
				t.Errorf("key %q, %v", k, err)
			}
			if e := EmojiFont(); e != "" && !strings.Contains(k, filepath.Base(e)+":") || e == "" && !strings.HasSuffix(k, "emoji=none") {
				t.Errorf("key %q and emoji font %q", k, e)
			}
			// No theme value enters the key.
			k2, _ := r.Key(context.Background(), scene.Scene{}, scene.Env{Theme: fixtureTheme()})
			if k2 != k {
				t.Errorf("the theme changes the key: %q, %q", k, k2)
			}
		}
	}
	t.Setenv("PATH", t.TempDir())
	if err := (&Renderer{form: Static}).Probe(context.Background(), scene.Env{}); err == nil || !strings.Contains(err.Error(), "not on PATH") {
		t.Errorf("no vhs: %v", err)
	}
	line, a, b, c, err := VHSVersion(context.Background(), "/nonexistent/vhs")
	if err == nil {
		t.Errorf("VHSVersion of a missing file: %q %d.%d.%d", line, a, b, c)
	}
	t.Setenv("PATH", fakeVHS(t, "echo 'vhs version v2.0.0 (dda4e9d)'"))
	if line, a, b, c, err := VHSVersion(context.Background(), "vhs"); err != nil || line != "vhs version v2.0.0 (dda4e9d)" || a != 2 || b != 0 || c != 0 {
		t.Errorf("VHSVersion = %q %d.%d.%d, %v", line, a, b, c, err)
	}
}

// T11: the extra variables.
func TestT11Extra(t *testing.T) {
	var warns []string
	env := scene.Env{Warn: func(p, m string) { warns = append(warns, p+": "+m) }}
	extra := sessionExtra(env, map[string]string{
		"TZ": "Europe/Paris", "LANG": "fr_FR.UTF-8", "GIT_AUTHOR_NAME": "Ada",
		"PATH": "/x", "HOME": "/y", "TUDEO_PIECE_DIR": "/z", "WSL_INTEROP": "/w", "FONTCONFIG_FILE": "/v",
	}, "/work/tape/fonts.conf")
	want := map[string]string{"TZ": "Europe/Paris", "LANG": "fr_FR.UTF-8", "GIT_AUTHOR_NAME": "Ada", "FONTCONFIG_FILE": "/work/tape/fonts.conf"}
	if !reflect.DeepEqual(extra, want) {
		t.Errorf("extra %v", extra)
	}
	if len(warns) != 5 || warns[0] != "session.env.FONTCONFIG_FILE: FONTCONFIG_FILE is the session's own; ignored" {
		t.Errorf("warnings %q", warns)
	}
}

// T12: the renderer's run of a fake vhs that starts a shell, which forks a child.
func TestT12RunKillsGroup(t *testing.T) {
	dir := t.TempDir()
	body := `case "$1" in --version) echo 'vhs version v2.0.0 (x)'; exit 0;; esac
pwd >` + dir + `/pwd.txt
sh -c 'echo $$ >` + dir + `/child.pid; sleep 300' &
echo $$ >` + dir + `/shell.pid
wait`
	t.Setenv("PATH", fakeVHS(t, body)+":"+os.Getenv("PATH"))
	env, _ := testEnv(t, nil)
	ctx, cancel := context.WithCancel(context.Background())
	errc := make(chan error, 1)
	go func() {
		_, err := (&Renderer{form: Static}).Render(ctx, sc(Static, map[string]any{"lines": []any{"a"}}), env)
		errc <- err
	}()
	pid := func(name string) int {
		for i := 0; i < 200; i++ {
			if b, err := os.ReadFile(filepath.Join(dir, name)); err == nil {
				var n int
				if _, err := fmtSscan(string(b), &n); err == nil {
					return n
				}
			}
			time.Sleep(50 * time.Millisecond)
		}
		t.Fatalf("no %s", name)
		return 0
	}
	child, shell := pid("child.pid"), pid("shell.pid")
	if b, _ := os.ReadFile(filepath.Join(dir, "pwd.txt")); strings.TrimSpace(string(b)) != filepath.Join(env.Work, "session") {
		t.Errorf("the shell started in %q", b)
	}
	cancel()
	if err := <-errc; err == nil {
		t.Error("a cancelled render succeeded")
	}
	for _, p := range []int{child, shell} {
		for i := 0; i < 100 && syscall.Kill(p, 0) == nil; i++ {
			time.Sleep(50 * time.Millisecond)
		}
		if syscall.Kill(p, 0) == nil {
			t.Errorf("process %d lives", p)
		}
	}
}

// A recording that fails because VHS cannot start its shell runs once more; no other failure does, and nor does one
// whose shell has run.
func TestRecordRetriesShellStart(t *testing.T) {
	const refused = "could not start shell bash: fork/exec /usr/bin/bash: operation not permitted"
	for _, c := range []struct {
		name, body string
		done, ok   bool
		runs       int
	}{
		{"refused once", `[ "$n" -gt 1 ] || { echo '` + refused + `'; exit 1; }`, false, true, 2},
		{"refused twice", `echo '` + refused + `'; exit 1`, false, false, 2},
		{"another failure", `echo 'timeout'; exit 1`, false, false, 1},
		{"after the shell ran", `echo '` + refused + `'; exit 1`, true, false, 1},
	} {
		dir := t.TempDir()
		count := filepath.Join(dir, "count")
		vhs := filepath.Join(fakeVHS(t, "echo x >>"+shq(count)+"\n"+"n=$(wc -l <"+shq(count)+")\n"+c.body), "vhs")
		if c.done {
			if err := os.WriteFile(filepath.Join(dir, "setup.done"), nil, 0o644); err != nil {
				t.Fatal(err)
			}
		}
		sess, err := session.New(t.TempDir(), dir, nil)
		if err != nil {
			t.Fatal(err)
		}
		_, err = record(context.Background(), sess, vhs, filepath.Join(dir, "scene.tape"))
		b, _ := os.ReadFile(count)
		if runs := strings.Count(string(b), "x"); (err == nil) != c.ok || runs != c.runs {
			t.Errorf("%s: %d runs, %v", c.name, runs, err)
		}
	}
}

// T13: vhsTheme and the pad colour.
func TestT13Theme(t *testing.T) {
	for _, th := range []*theme.Theme{theme.Default(), fixtureTheme()} {
		js := vhsTheme(th)
		for _, want := range []string{
			`"name":"tudeo"`, `"background":"` + th.Terminal.Background.Hex() + `"`, `"foreground":"` + th.Terminal.Text.Hex() + `"`,
			`"cursor":"` + th.Terminal.Text.Hex() + `"`, `"selection":"` + th.Terminal.ANSI[8].Hex() + `"`,
			`"black":"` + th.Terminal.ANSI[0].Hex() + `"`, `"white":"` + th.Terminal.ANSI[7].Hex() + `"`,
			`"brightBlack":"` + th.Terminal.ANSI[8].Hex() + `"`, `"brightWhite":"` + th.Terminal.ANSI[15].Hex() + `"`,
			`"red":"` + th.Terminal.ANSI[1].Hex() + `"`, `"brightCyan":"` + th.Terminal.ANSI[14].Hex() + `"`,
		} {
			if !strings.Contains(js, want) {
				t.Errorf("theme lacks %s:\n%s", want, js)
			}
		}
		if !strings.Contains(pad(scene.Env{Theme: th}), "color="+th.Terminal.Background.FFmpeg()) {
			t.Error("the pad colour is not the terminal ground")
		}
	}
	if !strings.Contains(setupScript(fixtureTheme(), tapeDir, nil), "38;2;208;128;64m") {
		t.Error("the prompt colour is not in PS1")
	}
	// No file in the package reads a stand-in.
	ents, _ := os.ReadDir(".")
	for _, e := range ents {
		if b, _ := os.ReadFile(e.Name()); !strings.HasSuffix(e.Name(), "_test.go") && strings.Contains(string(b), "standIn") {
			t.Errorf("%s names the stand-in", e.Name())
		}
	}
}

// T27: start and keys (D2 as amended at integrate, 2026-12-24): parse reads them, Check knows them, and the tape
// enters a started command without waiting, presses each key with a pause, and waits for the prompt before the next
// typed line.
func TestT27StartKeys(t *testing.T) {
	v := parse(Interactive, map[string]any{"steps": []any{
		map[string]any{"start": "tablotui"}, map[string]any{"keys": []any{"tab", "down", 2, "q"}},
		map[string]any{"keys": "tab"}, map[string]any{"keys": []any{}}, map[string]any{"start": "x", "keys": []any{"q"}},
		map[string]any{"type": "ls"},
	}})
	want := []step{{text: "tablotui", start: true}, {keys: []string{"tab", "down", "2", "q"}, at: 1}, {text: "ls", isType: true, at: 5}}
	if !reflect.DeepEqual(v.steps, want) {
		t.Errorf("steps %+v", v.steps)
	}
	r := &Renderer{form: Interactive}
	if got := r.Check(sc(Interactive, map[string]any{"steps": []any{
		map[string]any{"start": "x"}, map[string]any{"keys": []any{"q"}}, map[string]any{"press": "q"},
	}})); !reflect.DeepEqual(got, []string{"steps[2].press"}) {
		t.Errorf("check %v", got)
	}
	th := theme.Default()
	in := th.Inset(scene.Stage)
	tp, err := sessionTape(th, in.Dx(), in.Dy(), tapeDir, want)
	if err != nil {
		t.Fatal(err)
	}
	golden(t, "keys.tape", tp)
}

// Every key name has its command; a word that names no key is an error that names the key's place.
func TestKeyCommand(t *testing.T) {
	for k, want := range map[string]string{
		"enter": "Enter", "esc": "Escape", "pgdown": "PageDown", "ctrl+c": "Ctrl+c", "q": `Type "q"`, `"`: `Type '"'`,
		"é": `Type "é"`,
	} {
		if got, err := keyCommand(k); err != nil || got != want {
			t.Errorf("%q: %q %v, want %q", k, got, err, want)
		}
	}
	for _, k := range []string{"", "return", "ctrl+", "ctrl+ab", "\n"} {
		if _, err := keyCommand(k); err == nil {
			t.Errorf("%q is a key", k)
		}
	}
	_, err := sessionTape(theme.Default(), 1690, 950, tapeDir, []step{{keys: []string{"q", "return"}, at: 3}})
	if err == nil || !strings.HasPrefix(err.Error(), "steps[3].keys[1]: ") {
		t.Errorf("error %v", err)
	}
	_, err = sessionTape(theme.Default(), 1690, 950, tapeDir, []step{{text: "a\nb", start: true, at: 2}})
	if err == nil || !strings.HasPrefix(err.Error(), "steps[2].start: ") {
		t.Errorf("error %v", err)
	}
}
