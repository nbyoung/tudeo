package vector

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"time"

	"github.com/nbyoung/tudeo/internal/media"
	"github.com/nbyoung/tudeo/internal/theme"
)

// The type sizes in points are the renderer's, not the theme's (D4).
const (
	nodeSize = 26
	edgeSize = 24
)

// face is every default face in a drawing (D5).
const face = "DejaVu Sans"

// defaults returns the theme's DOT defaults as three statements. They stand at the head of the source's graph body,
// so every statement of the source follows and wins; dot 2.42 lets a command-line -N default beat a file's own
// `node [...]` statement (M3, D4).
func defaults(t *theme.Theme) string {
	bg, text, panel, rule := t.Background.Hex(), t.Text.Hex(), t.Panel.Hex(), t.Rule.Hex()
	return fmt.Sprintf(`graph [bgcolor="%[1]s", color="%[4]s", fillcolor="%[3]s", fontcolor="%[2]s", fontname="%[5]s", fontsize=%[6]d, pad=0];
node [style=filled, fillcolor="%[3]s", color="%[4]s", fontcolor="%[2]s", fontname="%[5]s", fontsize=%[6]d];
edge [color="%[4]s", fontcolor="%[2]s", fontname="%[5]s", fontsize=%[7]d];
`, bg, text, panel, rule, face, nodeSize, edgeSize)
}

// bodyStart returns the index just after the opening brace of the source's first graph, skipping comments
// (//, /* */ and lines that start with #), quoted strings and HTML-like strings; -1 when the source has no brace.
func bodyStart(src string) int {
	for i := 0; i < len(src); {
		if end, ok := skipComment(src, i); ok {
			i = end
			continue
		}
		switch src[i] {
		case '"':
			i = skipQuoted(src, i)
		case '<':
			i = skipHTML(src, i)
		case '{':
			return i + 1
		default:
			i++
		}
	}
	return -1
}

// skipComment returns the end of the comment that starts at i, if one does. A line comment ends before its newline.
func skipComment(src string, i int) (int, bool) {
	rest := src[i:]
	switch {
	case strings.HasPrefix(rest, "//"), rest[0] == '#' && (i == 0 || src[i-1] == '\n'):
		if j := strings.IndexByte(rest, '\n'); j >= 0 {
			return i + j, true
		}
		return len(src), true
	case strings.HasPrefix(rest, "/*"):
		if j := strings.Index(rest[2:], "*/"); j >= 0 {
			return i + j + 4, true
		}
		return len(src), true
	}
	return i, false
}

// skipQuoted returns the end of the quoted string that opens at i.
func skipQuoted(src string, i int) int {
	for i++; i < len(src); i++ {
		switch src[i] {
		case '\\':
			i++
		case '"':
			return i + 1
		}
	}
	return len(src)
}

// skipHTML returns the end of the HTML-like string that opens at i, whose angle brackets balance.
func skipHTML(src string, i int) int {
	depth := 0
	for ; i < len(src); i++ {
		switch src[i] {
		case '<':
			depth++
		case '>':
			if depth--; depth == 0 {
				return i + 1
			}
		}
	}
	return len(src)
}

var svgRootRe = regexp.MustCompile(`<svg[\s>]`)

// command returns dot under the private fontconfig, stopping with the context.
func command(ctx context.Context, fontconf string, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, "dot", args...)
	cmd.Env = append(os.Environ(), "FONTCONFIG_FILE="+fontconf)
	cmd.WaitDelay = time.Second
	return cmd
}

// layout runs `dot -Tsvg` on src with the theme's defaults inserted, from pieceDir so that relative image paths
// resolve, under the private fontconfig. It returns dot's SVG, or an error with the tail of dot's standard error.
// Each other line of dot's standard error reaches warn.
func layout(ctx context.Context, t *theme.Theme, src []byte, pieceDir, fontconf string, warn func(string)) ([]byte, error) {
	i := bodyStart(string(src))
	if i < 0 {
		return nil, errors.New("the DOT source holds no graph body")
	}
	text := string(src[:i]) + "\n" + defaults(t) + string(src[i:])
	var out, errb bytes.Buffer
	cmd := command(ctx, fontconf, "-Tsvg")
	cmd.Dir = pieceDir
	cmd.Stdin, cmd.Stdout, cmd.Stderr = strings.NewReader(text), &out, &errb
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, fmt.Errorf("dot: %v: %s", err, media.Tail(errb.String()))
	}
	var lines []string
	for _, l := range strings.Split(errb.String(), "\n") {
		if l = strings.TrimSpace(l); l == "" {
			continue
		}
		if strings.Contains(l, "was not found as a file") {
			return nil, fmt.Errorf("dot cannot load an image: %s", l)
		}
		lines = append(lines, l)
	}
	if len(svgRootRe.FindAll(out.Bytes(), 2)) > 1 {
		return nil, errors.New("the DOT source holds more than one graph; a file holds one")
	}
	for _, l := range lines {
		warn("dot: " + l)
	}
	return mono(embolden(out.Bytes())), nil
}

var textRe = regexp.MustCompile(`<text [^>]*>`)

// embolden states the weight of a label whose `fontname` is DejaVu Sans Bold. dot writes that name as a family, which
// no face bears, so ffmpeg would draw the regular face where dot measured the bold one (D5).
func embolden(svg []byte) []byte {
	const family = `font-family="` + face + ` Bold"`
	return textRe.ReplaceAllFunc(svg, func(tag []byte) []byte {
		if !bytes.Contains(tag, []byte(family)) {
			return tag
		}
		weight := ""
		if !bytes.Contains(tag, []byte("font-weight=")) {
			weight = ` font-weight="bold"`
		}
		return bytes.Replace(tag, []byte(family), []byte(`font-family="`+face+`"`+weight), 1)
	})
}

// monoFace is the mono face's family (D5).
const monoFace = face + " Mono"

// mono names the mono face for a label that dot measured in it under another family: dot writes `Courier` as
// `Courier,monospace` and `DejaVu Sans Mono Bold` as a family with no weight, neither of which a face bears, so ffmpeg
// would draw DejaVu Sans, which is wider and overflows the box (D5).
func mono(svg []byte) []byte {
	const courier = `font-family="Courier,monospace"`
	const bold = `font-family="` + monoFace + ` Bold"`
	const family = `font-family="` + monoFace + `"`
	return textRe.ReplaceAllFunc(svg, func(tag []byte) []byte {
		tag = bytes.Replace(tag, []byte(courier), []byte(family), 1)
		if !bytes.Contains(tag, []byte(bold)) {
			return tag
		}
		weight := ""
		if !bytes.Contains(tag, []byte("font-weight=")) {
			weight = ` font-weight="bold"`
		}
		return bytes.Replace(tag, []byte(bold), []byte(family+weight), 1)
	})
}
