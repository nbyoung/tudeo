package vector

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// defaults returns the theme's DOT defaults as statements (M3, M4). The source's own statements follow them and
// override them. dot 2.42 lets command-line -N, -E and -G defaults beat a file's own `node [...]` statement, so the
// defaults travel as statements at the head of the graph's body instead.
func (t theme) defaults() string {
	q := func(s string) string { return `"` + s + `"` }
	return fmt.Sprintf(`graph [bgcolor=%[1]s, fontname="DejaVu Sans", fontcolor=%[4]s, fontsize=%[5]g, pad=0];
node [fontname="DejaVu Sans", fontsize=%[5]g, style=filled, fillcolor=%[2]s, color=%[3]s, fontcolor=%[4]s];
edge [fontname="DejaVu Sans", fontsize=%[6]g, color=%[3]s, fontcolor=%[4]s];
`, q(t.Background), q(t.Panel), q(t.Rule), q(t.Text), t.NodeFont, t.EdgeFont)
}

// bodyStart returns the index just after the opening brace of the source's first graph, skipping comments, quoted
// strings and HTML-like strings in the header. It returns -1 without a brace.
func bodyStart(src string) int {
	for i := 0; i < len(src); i++ {
		switch {
		case strings.HasPrefix(src[i:], "//"):
			if j := strings.IndexByte(src[i:], '\n'); j >= 0 {
				i += j
			} else {
				return -1
			}
		case strings.HasPrefix(src[i:], "/*"):
			j := strings.Index(src[i+2:], "*/")
			if j < 0 {
				return -1
			}
			i += j + 3
		case src[i] == '#' && (i == 0 || src[i-1] == '\n'):
			if j := strings.IndexByte(src[i:], '\n'); j >= 0 {
				i += j
			} else {
				return -1
			}
		case src[i] == '"':
			for i++; i < len(src) && src[i] != '"'; i++ {
				if src[i] == '\\' {
					i++
				}
			}
		case src[i] == '<':
			for depth := 1; depth > 0 && i+1 < len(src); {
				i++
				switch src[i] {
				case '<':
					depth++
				case '>':
					depth--
				}
			}
		case src[i] == '{':
			return i + 1
		}
	}
	return -1
}

// withDefaults returns the source with the theme's defaults at the head of its first graph.
func (t theme) withDefaults(src string) (string, error) {
	i := bodyStart(src)
	if i < 0 {
		return "", fmt.Errorf("the DOT source holds no graph body")
	}
	return src[:i] + "\n" + t.defaults() + src[i:], nil
}

// fontConfig writes a fontconfig file in dir that names the embedded faces' directory alone and returns its path,
// so that dot and ffmpeg see no other font (M: the embedded DejaVu faces only).
func fontConfig(dir, fontDir string) (string, error) {
	conf := fmt.Sprintf(`<?xml version="1.0"?>
<!DOCTYPE fontconfig SYSTEM "fonts.dtd">
<fontconfig>
  <dir>%s</dir>
  <cachedir>%s</cachedir>
</fontconfig>
`, fontDir, filepath.Join(dir, "fc-cache"))
	p := filepath.Join(dir, "fonts.conf")
	return p, os.WriteFile(p, []byte(conf), 0o644)
}

// layout runs dot over the source, with the theme's defaults, from dir so that relative image paths resolve, and
// returns the SVG. Warnings on dot's standard error that name a missing image are errors.
func layout(ctx context.Context, t theme, src, dir, fontconf string, warn func(string)) ([]byte, error) {
	text, err := t.withDefaults(src)
	if err != nil {
		return nil, err
	}
	var out, errb bytes.Buffer
	cmd := exec.CommandContext(ctx, "dot", "-Tsvg")
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "FONTCONFIG_FILE="+fontconf)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = strings.NewReader(text), &out, &errb
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, fmt.Errorf("dot: %v: %s", err, tail(errb.String()))
	}
	for _, l := range strings.Split(errb.String(), "\n") {
		if l = strings.TrimSpace(l); l == "" {
			continue
		}
		if strings.Contains(l, "was not found as a file") {
			return nil, fmt.Errorf("dot cannot load an image (an SVG image needs an XML declaration first): %s", l)
		}
		warn(l)
	}
	return out.Bytes(), nil
}

func tail(s string) string {
	if s = strings.TrimSpace(s); len(s) > 400 {
		s = s[len(s)-400:]
	}
	return s
}
