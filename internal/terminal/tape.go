package terminal

import (
	"encoding/json"
	"fmt"
	"math"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/width"

	"github.com/nbyoung/tudeo/internal/theme"
)

const (
	staticMin, staticMax = 24, 40  // a static scene's type, in px
	staticSettle         = "200ms" // frames VHS records between Show and the still
	interactivePx        = 24      // an interactive scene's type: the first piece's longest view fits (111 columns)
	lineHeight           = 1.2

	monoAdvance = 1233.0 / 2048 // DejaVu Sans Mono's advance, in em
	monoRow     = 2384.0 / 2048 // its ascent plus descent, in em
)

// The waits (D13). Tests shorten them.
var (
	stepTimeout   = "60s"
	setupTimeout  = "120s"
	sentinelWait  = "10s"
	sentinelWords = "tudeo-ready"
)

// vhsTheme returns the `Set Theme` value for a theme's terminal slots (D3).
func vhsTheme(t *theme.Theme) string {
	m := map[string]string{
		"name": "tudeo", "background": t.Terminal.Background.Hex(), "foreground": t.Terminal.Text.Hex(),
		"cursor": t.Terminal.Text.Hex(), "selection": t.Terminal.ANSI[8].Hex(),
	}
	names := []string{"black", "red", "green", "yellow", "blue", "magenta", "cyan", "white",
		"brightBlack", "brightRed", "brightGreen", "brightYellow", "brightBlue", "brightMagenta", "brightCyan", "brightWhite"}
	for i, n := range names {
		m[n] = t.Terminal.ANSI[i].Hex()
	}
	js, _ := json.Marshal(m) // encoding/json sorts the keys, so the tape stays stable
	return string(js)
}

// rgb returns a colour as the "r;g;b" of a 24-bit SGR sequence.
func rgb(c theme.Colour) string { return fmt.Sprintf("%d;%d;%d", c.R, c.G, c.B) }

// quote returns s as a VHS string in a quote it lacks, for a path or a command; ok is false when s holds all three
// quote characters or a line break. Every path tudeo writes into a tape goes through it.
func quote(s string) (q string, ok bool) {
	if strings.ContainsAny(s, "\n\r") {
		return "", false
	}
	for _, c := range []string{`"`, `'`, "`"} {
		if !strings.Contains(s, c) {
			return c + s + c, true
		}
	}
	return "", false
}

// typeCommands returns the Type commands that type text, or an error for a line break. VHS strings have no escapes,
// so each run is the longest stretch from the current position that lacks at least one quote character, quoted with
// that character; consecutive Type commands type as one command line.
func typeCommands(text string) ([]string, error) {
	if strings.ContainsAny(text, "\n\r") {
		return nil, fmt.Errorf("a typed command holds a line break")
	}
	var out []string
	for pos := 0; pos < len(text); {
		bestEnd, bestQ := pos, ""
		for _, q := range []string{`"`, `'`, "`"} {
			end := len(text)
			if i := strings.Index(text[pos:], q); i >= 0 {
				end = pos + i
			}
			if end > bestEnd {
				bestEnd, bestQ = end, q
			}
		}
		out = append(out, "Type "+bestQ+text[pos:bestEnd]+bestQ)
		pos = bestEnd
	}
	return out, nil
}

// header returns the tape's settings that both forms share, from `Output` to `Set Theme` (D6).
func header(t *theme.Theme, w, h int, tape, output string, px int) (string, error) {
	out, ok := quote(tape + "/" + output)
	if !ok {
		return "", fmt.Errorf("quote cannot write %s into the tape", tape+"/"+output)
	}
	return strings.Join([]string{
		"Output " + out,
		`Set Shell "bash"`,
		fmt.Sprintf("Set Width %d", w), fmt.Sprintf("Set Height %d", h), "Set Padding 0",
		`Set FontFamily "` + Family + `"`,
		fmt.Sprintf("Set FontSize %d", px), fmt.Sprintf("Set LineHeight %.1f", lineHeight),
		"Set Framerate 30", "Set Theme " + vhsTheme(t),
	}, "\n") + "\n", nil
}

// hiddenTyping is the speed of the hidden line that sources a script.
const hiddenTyping = "1ms"

// shq single-quotes s for the shell.
func shq(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }

// sourceCommand returns the tape's `Type` that sources a script. The line is hidden, so VHS types it at hiddenTyping
// rather than the visible speed: at VHS's default of 50 ms a character, a workspace path of 100 characters costs 5 s.
func sourceCommand(path string) (string, error) {
	q, ok := quote("source " + shq(path))
	if !ok {
		return "", fmt.Errorf("quote cannot write %s into the tape", path)
	}
	return "Type@" + hiddenTyping + " " + q, nil
}

// staticTape returns the tape of a static scene at px in a box of w×h (D6).
func staticTape(t *theme.Theme, w, h int, tape string, px int) (string, error) {
	hd, err := header(t, w, h, tape, "discard.mp4", px)
	if err != nil {
		return "", err
	}
	src, err := sourceCommand(tape + "/show.sh")
	if err != nil {
		return "", err
	}
	shot, ok := quote(tape + "/still.png")
	if !ok {
		return "", fmt.Errorf("quote cannot write %s into the tape", tape+"/still.png")
	}
	// The Sleep makes VHS record several frames after Show: with one frame, VHS's encode of its discarded clip never
	// ends under ffmpeg 6.1.1 (overlay shortest=1 over an endless colour source), and the scene times out.
	return hd + strings.Join([]string{
		"Hide", src, "Enter", "Wait@" + sentinelWait + " /" + sentinelWords + "$/", "Show", "Sleep " + staticSettle,
		"Screenshot " + shot, "",
	}, "\n"), nil
}

// listing returns the lines as the terminal prints them; a line that starts with `$ ` takes the prompt colour.
func listing(t *theme.Theme, lines []string) string {
	var b strings.Builder
	for _, l := range lines {
		if rest, ok := strings.CutPrefix(l, "$ "); ok {
			l = "\x1b[38;2;" + rgb(t.Terminal.Prompt) + "m$\x1b[0m " + rest
		}
		b.WriteString(l + "\n")
	}
	return b.String()
}

// showScript returns show.sh: no cursor, a clear screen, the lines, then an invisible sentinel prompt on the next row.
func showScript(t *theme.Theme, tape string) string {
	return "printf '\\033[?25l\\033[H\\033[2J\\033[3J'\ncat " + shq(tape+"/lines.ans") + "\n" +
		"PS1='\\[\\e[38;2;" + rgb(t.Terminal.Background) + "m\\]" + sentinelWords + "\\[\\e[0m\\]'\n"
}

// step is one visible step: a typed command, a started command, keys, or a pause.
type step struct {
	text   string // the command when isType or start
	isType bool
	start  bool          // the command enters without waiting for the prompt
	keys   []string      // the keys, in turn
	at     int           // the step's index in the visual's steps, which a render error names
	wait   time.Duration // the pause otherwise
}

// keyPause is the pause after each key, so the viewer sees what each key does.
const keyPause = 700 * time.Millisecond

// namedKeys maps a key's name to its VHS command.
var namedKeys = map[string]string{
	"enter": "Enter", "tab": "Tab", "space": "Space", "backspace": "Backspace", "delete": "Delete", "esc": "Escape",
	"up": "Up", "down": "Down", "left": "Left", "right": "Right", "pgup": "PageUp", "pgdown": "PageDown",
}

// keyCommand returns the VHS command that presses a key: a named key, ctrl+ and one character, or one character.
func keyCommand(k string) (string, error) {
	if c, ok := namedKeys[k]; ok {
		return c, nil
	}
	if r, ok := strings.CutPrefix(k, "ctrl+"); ok && utf8.RuneCountInString(r) == 1 && r != `"` && r != " " {
		return "Ctrl+" + r, nil
	}
	if utf8.RuneCountInString(k) == 1 && k != "\n" && k != "\r" {
		cmds, err := typeCommands(k)
		if err == nil && len(cmds) == 1 {
			return cmds[0], nil
		}
	}
	return "", fmt.Errorf("%q is not a key: one character, ctrl+ and one character, or one of enter, tab, space, "+
		"backspace, delete, esc, up, down, left, right, pgup, pgdown", k)
}

// setupScript returns setup.sh (D8).
func setupScript(t *theme.Theme, tape string, setup []string) string {
	log, failed, done := shq(tape+"/setup.log"), shq(tape+"/setup.failed"), shq(tape+"/setup.done")
	var b strings.Builder
	fmt.Fprintf(&b, "export PS1='\\[\\e[38;2;%sm\\]$\\[\\e[0m\\] '\n", rgb(t.Terminal.Prompt))
	for i, item := range setup {
		guard := ""
		if i > 0 {
			guard = "[ -e " + failed + " ] || "
		}
		fmt.Fprintf(&b, "%s{ %s\n} </dev/null >>%s 2>&1 || echo \"%d $?\" >%s\n", guard, item, log, i+1, failed)
	}
	fmt.Fprintf(&b, ": >%s\nprintf '\\033[H\\033[2J\\033[3J'\n", done)
	return b.String()
}

// sessionTape returns the interactive tape for the steps in a box of w×h (D8).
func sessionTape(t *theme.Theme, w, h int, tape string, steps []step) (string, error) {
	hd, err := header(t, w, h, tape, "session.mp4", interactivePx)
	if err != nil {
		return "", err
	}
	src, err := sourceCommand(tape + "/setup.sh")
	if err != nil {
		return "", err
	}
	lines := []string{
		"Set TypingSpeed 45ms", "Set WaitTimeout " + stepTimeout, `Set WaitPattern /^\$\s*$/`,
		"Hide", src, "Enter", "Wait@" + setupTimeout, "Show",
	}
	held := false // a started command may still hold the terminal
	for _, s := range steps {
		switch {
		case s.keys != nil:
			for j, k := range s.keys {
				c, err := keyCommand(k)
				if err != nil {
					return "", fmt.Errorf("steps[%d].keys[%d]: %w", s.at, j, err)
				}
				lines = append(lines, c, fmt.Sprintf("Sleep %dms", keyPause.Milliseconds()))
			}
			continue
		case !s.isType && !s.start:
			lines = append(lines, fmt.Sprintf("Sleep %dms", s.wait.Milliseconds()))
			continue
		}
		field := "type"
		if s.start {
			field = "start"
		}
		cmds, err := typeCommands(s.text)
		if err != nil {
			return "", fmt.Errorf("steps[%d].%s: %w", s.at, field, err)
		}
		if held {
			lines = append(lines, "Wait") // the started command returns to the prompt before the next line types
		}
		held = s.start
		lines = append(lines, cmds...)
		if s.start {
			lines = append(lines, "Enter")
		} else {
			lines = append(lines, "Enter", "Wait")
		}
	}
	return hd + strings.Join(lines, "\n") + "\n", nil
}

// grid returns the columns and rows that D7's rule guarantees at px in a box of w×h pixels. It never exceeds the
// grid VHS 2 makes there (T16).
func grid(px, w, h int) (cols, rows int) {
	cw := int(math.Ceil(float64(px) * monoAdvance))
	rh := math.Ceil(float64(px)*monoRow) * lineHeight
	return (w-20)/cw - 1, int(math.Floor(float64(h) / rh))
}

// staticPx returns the size for the lines and whether they fit at it; at 24 px fits may be false.
func staticPx(lines []string, w, h int) (px int, fits bool) {
	need := 0
	for _, l := range lines {
		need = max(need, cells(l))
	}
	for px = staticMax; px >= staticMin; px-- {
		cols, rows := grid(px, w, h)
		if need < cols && len(lines)+1 <= rows {
			return px, true
		}
	}
	return staticMin, false
}

// cells returns the terminal columns a line takes: two for a rune of East Asian width W or F (golang.org/x/text/width),
// none for a nonspacing or enclosing mark, a zero-width joiner or a variation selector, a tab to the next multiple of
// eight, one otherwise; escape sequences take none.
func cells(line string) int {
	n := 0
	for i := 0; i < len(line); {
		r, sz := utf8.DecodeRuneInString(line[i:])
		if r == 0x1b {
			i += escLen(line[i:])
			continue
		}
		i += sz
		switch {
		case r == '\t':
			n += 8 - n%8
		case r == 0x200d, r >= 0xfe00 && r <= 0xfe0f, r >= 0xe0100 && r <= 0xe01ef,
			unicode.Is(unicode.Mn, r), unicode.Is(unicode.Me, r):
		default:
			if k := width.LookupRune(r).Kind(); k == width.EastAsianWide || k == width.EastAsianFullwidth {
				n += 2
			} else {
				n++
			}
		}
	}
	return n
}

// escLen returns the byte length of the escape sequence that starts s, which begins with ESC.
func escLen(s string) int {
	if len(s) < 2 {
		return len(s)
	}
	switch s[1] {
	case '[': // CSI: parameters, then a final byte from @ to ~
		for i := 2; i < len(s); i++ {
			if s[i] >= 0x40 && s[i] <= 0x7e {
				return i + 1
			}
		}
		return len(s)
	case ']': // OSC: up to BEL or ST
		for i := 2; i < len(s); i++ {
			if s[i] == 0x07 {
				return i + 1
			}
			if s[i] == 0x1b && i+1 < len(s) && s[i+1] == '\\' {
				return i + 2
			}
		}
		return len(s)
	}
	return 2
}
