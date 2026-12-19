package terminal

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"
)

// Geometry (the rulings: the theme's 6% margin of the whole 1920×1080 frame, S15).
const (
	frameW, frameH = 1920, 1080
	marginX        = 115 // round(0.06 × 1920)
	marginY        = 65  // round(0.06 × 1080)
	boxW           = frameW - 2*marginX
	boxH           = frameH - 2*marginY

	staticMin, staticMax = 24, 40 // a static scene's type, in px
	interactivePx        = 24     // an interactive scene's type: the first piece's longest view fits (111 columns)
	lineHeight           = 1.2

	monoAdvance = 1233.0 / 2048 // DejaVu Sans Mono's advance, in em
	monoRow     = 1.164         // its ascent plus descent, in em
)

// staticPx returns the largest whole size from 24 to 40 px at which the lines fit the margin box, counting one
// spare column and the hidden cursor's row. A listing that needs less than 24 px stays at 24 and fits is false.
func staticPx(lines []string) (px int, fits bool) {
	cols, rows := 0, len(lines)+1
	for _, l := range lines {
		cols = max(cols, cells(l))
	}
	cols++
	for px = staticMax; px >= staticMin; px-- {
		if cols*ceil(float64(px)*monoAdvance) <= boxW && rows*ceil(float64(px)*monoRow*lineHeight) <= boxH {
			return px, true
		}
	}
	return staticMin, false
}

func ceil(f float64) int {
	i := int(f)
	if float64(i) < f {
		i++
	}
	return i
}

// cells counts the terminal columns of a line: an emoji or another wide rune takes two.
func cells(s string) int {
	n := 0
	for _, r := range s {
		if r >= 0x1F000 && r <= 0x1FAFF || r >= 0x2E80 && r <= 0xA4CF || r >= 0xFF00 && r <= 0xFF60 {
			n += 2
		} else {
			n++
		}
	}
	return n
}

// quote returns s as a VHS string literal. VHS has no escapes, so it picks a quote that the text lacks.
func quote(s string) (string, error) {
	if strings.ContainsAny(s, "\n\r") {
		return "", fmt.Errorf("a typed command holds a line break")
	}
	for _, q := range []string{`"`, `'`, "`"} {
		if !strings.Contains(s, q) {
			return q + s + q, nil
		}
	}
	return "", fmt.Errorf("a typed command holds all three quote characters: %q", s)
}

// header returns the tape's settings, which both forms share. The tape records at the margin box's size, so the
// frame's margin comes from padding it afterwards.
func header(th Theme, output string, px int) string {
	theme := map[string]string{
		"name": "tudeo", "background": th.Background, "foreground": th.Text, "cursor": th.Text, "selection": th.Selection,
	}
	for k, v := range th.Palette {
		theme[k] = v
	}
	js, _ := json.Marshal(theme) // encoding/json sorts the keys, so the tape is stable
	return strings.Join([]string{
		"Output " + output,
		`Set Shell "bash"`,
		fmt.Sprintf("Set Width %d", boxW), fmt.Sprintf("Set Height %d", boxH), "Set Padding 0",
		`Set FontFamily "DejaVu Sans Mono"`,
		fmt.Sprintf("Set FontSize %d", px), fmt.Sprintf("Set LineHeight %.1f", lineHeight),
		"Set Framerate 30", "Set TypingSpeed 45ms", "Set WaitTimeout 60s", `Set WaitPattern /\$\s*$/`,
		"Set Theme " + string(js), "",
	}, "\n")
}

// staticTape prints the lines through a hidden command, then takes the screenshot.
func staticTape(th Theme, px int) string {
	return header(th, "discard.mp4", px) + strings.Join([]string{
		"Hide", `Type "source show.sh"`, "Enter", "Sleep 1.5s", "Show", "Sleep 100ms", "Screenshot still.png", "",
	}, "\n")
}

// showScript returns the hidden script that prints a static scene: no cursor, a clear screen, then the lines.
func showScript() string {
	return "printf '\\033[?25l'; clear; cat lines.ans; sleep 120\n"
}

// listing returns the lines as the terminal prints them; a line that starts with the prompt takes the prompt colour.
func listing(th Theme, lines []string) string {
	var b strings.Builder
	for _, l := range lines {
		if rest, ok := strings.CutPrefix(l, "$ "); ok {
			l = "\x1b[38;2;" + th.promptRGB() + "m$\x1b[0m " + rest
		}
		b.WriteString(l + "\n")
	}
	return b.String()
}

// Step is one visible step of an interactive session (M3).
type step struct {
	typ  string
	wait time.Duration
	isT  bool
}

// setupScript returns the hidden script of a session: the prompt, then the scene's setup commands with their output
// and errors kept in setup.log, then a clear screen. It runs in the shell that the tape records, so a `cd` stays.
func setupScript(th Theme, setup []string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "export PS1='\\[\\e[38;2;%sm\\]$\\[\\e[0m\\] '\n", th.promptRGB())
	b.WriteString("{\n")
	for _, c := range setup {
		b.WriteString(c + "\n")
	}
	b.WriteString("} >setup.log 2>&1\nclear\n")
	return b.String()
}

// sessionTape returns the tape of an interactive session: hidden setup, then each step, the clip ending at the last.
func sessionTape(th Theme, steps []step) (string, error) {
	lines := []string{"Hide", `Type "source setup.sh"`, "Enter", "Wait", "Show"}
	for _, s := range steps {
		if s.isT {
			q, err := quote(s.typ)
			if err != nil {
				return "", err
			}
			lines = append(lines, "Type "+q, "Enter", "Wait")
		} else {
			lines = append(lines, fmt.Sprintf("Sleep %dms", s.wait.Milliseconds()))
		}
	}
	return header(th, "session.mp4", interactivePx) + strings.Join(lines, "\n") + "\n", nil
}

// longest returns the widest line of the text, for the report.
func longest(lines []string) int {
	n := 0
	for _, l := range lines {
		n = max(n, utf8.RuneCountInString(l))
	}
	return n
}
