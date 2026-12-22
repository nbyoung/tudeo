// Package fonts embeds the proxy cards' typefaces and lays text out with them.
package fonts

import (
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"encoding/xml"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"

	xfont "golang.org/x/image/font"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/font/sfnt"
	"golang.org/x/image/math/fixed"
)

//go:embed DejaVuSans.ttf
var sansData []byte

//go:embed DejaVuSansMono.ttf
var monoData []byte

//go:embed DejaVuSans-Bold.ttf
var boldData []byte

//go:embed LICENSE
var licenceData []byte

// Face is one embedded typeface.
type Face int

const (
	Sans Face = iota // DejaVu Sans
	Mono             // DejaVu Sans Mono
	Bold             // DejaVu Sans Bold
)

// Set holds the installed font files.
type Set struct{ dir string }

// Digest returns the SHA-256 of both fonts, for the segment key.
func Digest() string {
	h := sha256.New()
	h.Write(sansData)
	h.Write(monoData)
	h.Write(boldData)
	return hex.EncodeToString(h.Sum(nil))
}

func prefix() string { return Digest()[:16] }

// Install writes the embedded fonts under dir, unless they exist there, and returns the set.
func Install(dir string) (*Set, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	s := &Set{dir: dir}
	files := []struct {
		name string
		data []byte
	}{
		{prefix() + "-sans.ttf", sansData},
		{prefix() + "-mono.ttf", monoData},
		{prefix() + "-bold.ttf", boldData},
		{prefix() + "-LICENSE", licenceData},
	}
	for _, f := range files {
		path := filepath.Join(dir, f.name)
		if st, err := os.Stat(path); err == nil && st.Size() == int64(len(f.data)) {
			continue
		}
		part := fmt.Sprintf("%s.%d.part", path, os.Getpid())
		if err := os.WriteFile(part, f.data, 0o644); err != nil {
			return nil, err
		}
		if err := os.Rename(part, path); err != nil {
			os.Remove(part)
			return nil, err
		}
	}
	return s, nil
}

// Path returns the file of a face, for drawtext's fontfile.
func (s *Set) Path(f Face) string {
	if f == Mono {
		return filepath.Join(s.dir, prefix()+"-mono.ttf")
	}
	if f == Bold {
		return filepath.Join(s.dir, prefix()+"-bold.ttf")
	}
	return filepath.Join(s.dir, prefix()+"-sans.ttf")
}

var (
	parseOnce sync.Once
	parsed    [3]*opentype.Font
	parseErr  error
)

func face(f Face, size int) xfont.Face {
	parseOnce.Do(func() {
		for i, d := range [][]byte{sansData, monoData, boldData} {
			parsed[i], parseErr = opentype.Parse(d)
			if parseErr != nil {
				return
			}
		}
	})
	if parseErr != nil {
		panic("fonts: embedded font does not parse: " + parseErr.Error())
	}
	// A new face each call: an opentype.Face holds a scratch buffer and is not safe for concurrent use, and the cut
	// renders scenes in parallel (--jobs). The parsed font is shared; making a face costs one small allocation.
	fc, err := opentype.NewFace(parsed[f], &opentype.FaceOptions{Size: float64(size), DPI: 72, Hinting: xfont.HintingNone})
	if err != nil {
		panic("fonts: " + err.Error())
	}
	return fc
}

// Open returns the face at a size in pixels, for a renderer that draws the glyphs itself.
func Open(f Face, size int) xfont.Face { return face(f, size) }

// Width returns the width in pixels of a line of text, rounded up.
func Width(f Face, size int, text string) int {
	return xfont.MeasureString(face(f, size), text).Ceil()
}

// Fit lays paragraphs out in a box of width×height pixels. It wraps each paragraph at word boundaries (Sans)
// or at characters (Mono), breaking a word wider than the box at characters. While the lines overflow the
// height, it shrinks the size by a tenth, rounded down, to no less than minSize. If they still overflow, it keeps
// the lines that fit and ends the last of them with "…", and truncated is true.
func Fit(f Face, paras []string, size, minSize, width, height, spacing int) (lines []string, used int, truncated bool) {
	if minSize > size {
		minSize = size
	}
	for {
		lines = wrapAll(f, paras, size, width)
		if textHeight(f, size, len(lines), spacing) <= height || size <= minSize {
			break
		}
		next := size * 9 / 10
		if next >= size {
			next = size - 1
		}
		if next < minSize {
			next = minSize
		}
		size = next
	}
	used = size
	if textHeight(f, size, len(lines), spacing) <= height {
		return lines, used, false
	}
	n := len(lines)
	for n > 0 && textHeight(f, size, n, spacing) > height {
		n--
	}
	if n == 0 {
		return []string{ellipsise(f, size, "", width)}, used, true
	}
	lines = append([]string(nil), lines[:n]...)
	lines[n-1] = ellipsise(f, size, lines[n-1], width)
	return lines, used, true
}

func textHeight(f Face, size, n, spacing int) int {
	if n == 0 {
		return 0
	}
	lh := face(f, size).Metrics().Height.Ceil()
	return n*lh + (n-1)*spacing
}

func ellipsise(f Face, size int, line string, width int) string {
	r := []rune(strings.TrimRight(line, " "))
	for {
		t := string(r) + "…"
		if Width(f, size, t) <= width || len(r) == 0 {
			return t
		}
		r = r[:len(r)-1]
	}
}

func wrapAll(f Face, paras []string, size, width int) []string {
	var out []string
	for _, p := range paras {
		out = append(out, wrapPara(f, p, size, width)...)
	}
	return out
}

func wrapPara(f Face, p string, size, width int) []string {
	if strings.TrimSpace(p) == "" {
		return []string{""}
	}
	fc := face(f, size)
	adv := func(s string) fixed.Int26_6 { return xfont.MeasureString(fc, s) }
	max := fixed.I(width)
	if f == Mono {
		return wrapChars(p, adv, max)
	}
	var lines []string
	cur := ""
	for _, w := range strings.FieldsFunc(p, func(r rune) bool { return r == ' ' || r == '\t' || r == '\n' }) { // a no-break space stays inside its word
		for adv(w) > max { // a word wider than the box breaks at characters
			if cur != "" {
				lines = append(lines, cur)
				cur = ""
			}
			head, rest := splitFit(w, adv, max)
			lines = append(lines, head)
			w = rest
			if w == "" {
				break
			}
		}
		if w == "" {
			continue
		}
		switch {
		case cur == "":
			cur = w
		case adv(cur+" "+w) <= max:
			cur += " " + w
		default:
			lines = append(lines, cur)
			cur = w
		}
	}
	if cur != "" {
		lines = append(lines, cur)
	}
	return lines
}

// splitFit returns the longest prefix of w within max (at least one rune) and the rest.
func splitFit(w string, adv func(string) fixed.Int26_6, max fixed.Int26_6) (string, string) {
	r := []rune(w)
	n := 1
	for n < len(r) && adv(string(r[:n+1])) <= max {
		n++
	}
	return string(r[:n]), string(r[n:])
}

func wrapChars(p string, adv func(string) fixed.Int26_6, max fixed.Int26_6) []string {
	var lines []string
	rest := strings.TrimRight(p, " ")
	for rest != "" {
		if adv(rest) <= max {
			lines = append(lines, rest)
			break
		}
		head, tail := splitFit(rest, adv, max)
		lines = append(lines, head)
		rest = tail
	}
	if len(lines) == 0 {
		lines = []string{""}
	}
	return lines
}

// Missing returns the distinct runes of s, in order of first appearance, that the face has no glyph for (38b5 D9).
// White space and control characters count as present.
func Missing(f Face, s string) []rune {
	face(f, 12) // parses the faces
	var buf sfnt.Buffer
	seen := map[rune]bool{}
	var out []rune
	for _, r := range s {
		if seen[r] || r == '\n' || r == '\t' || r == '\r' {
			continue
		}
		seen[r] = true
		if i, err := parsed[f].GlyphIndex(&buf, r); err != nil || i == 0 {
			out = append(out, r)
		}
	}
	return out
}

// WriteConfig makes dir/fonts, holding a link to each of the set's three faces, and writes dir/fonts.conf, a
// fontconfig file that names that directory alone, with its cache in dir/fc-cache. It returns the file's path
// (0ed2 D5). A tool that runs with FONTCONFIG_FILE set to it sees no host font.
func (s *Set) WriteConfig(dir string) (string, error) {
	dir, err := filepath.Abs(dir)
	if err != nil {
		return "", err
	}
	links := filepath.Join(dir, "fonts")
	if err := os.MkdirAll(links, 0o755); err != nil {
		return "", err
	}
	// Without the host's aliases, fontconfig gives a family that it does not hold to the first regular face in the
	// files' sort order. The links' names put DejaVu Sans first, so the face that dot measures is the face that
	// ffmpeg draws.
	for _, l := range []struct {
		face Face
		name string
	}{{Sans, "0-sans.ttf"}, {Mono, "1-mono.ttf"}, {Bold, "2-bold.ttf"}} {
		target, err := filepath.Abs(s.Path(l.face))
		if err != nil {
			return "", err
		}
		link := filepath.Join(links, l.name)
		if err := os.Remove(link); err != nil && !os.IsNotExist(err) {
			return "", err
		}
		if err := os.Symlink(target, link); err != nil {
			return "", err
		}
	}
	var b strings.Builder
	b.WriteString("<?xml version=\"1.0\"?>\n<!DOCTYPE fontconfig SYSTEM \"fonts.dtd\">\n<fontconfig>\n  <dir>")
	xml.EscapeText(&b, []byte(links))
	b.WriteString("</dir>\n  <cachedir>")
	xml.EscapeText(&b, []byte(filepath.Join(dir, "fc-cache")))
	b.WriteString("</cachedir>\n</fontconfig>\n")
	path := filepath.Join(dir, "fonts.conf")
	return path, os.WriteFile(path, []byte(b.String()), 0o644)
}
