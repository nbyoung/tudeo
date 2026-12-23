package media

import (
	"bytes"
	"context"
	"encoding/xml"
	"fmt"
	"image"
	"io"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

// SVG is one SVG document for ffmpeg's librsvg decoder to draw (0ed2 D9).
type SVG struct {
	Doc        []byte          // the document; every file it draws is inline (the decoder loads none)
	Canvas     image.Point     // the output's size in pixels
	At         image.Rectangle // where the drawing lands on the canvas; the decoder draws it at At's size
	Ground     string          // "#rrggbb": the canvas's colour and a rectangle behind the drawing in the document; "" leaves both transparent and the output RGBA
	Fontconfig string          // the FONTCONFIG_FILE under which the decoder resolves faces; "" inherits the host's
}

// unitScale gives the user units that one unit of a length is worth, at 96 px to the inch.
var unitScale = map[string]float64{
	"": 1, "px": 1, "pt": 4.0 / 3, "pc": 16, "mm": 96 / 25.4, "cm": 96 / 2.54, "in": 96,
}

var lengthRE = regexp.MustCompile(`^\s*([+-]?(?:\d+\.?\d*|\.\d+)(?:[eE][+-]?\d+)?)\s*([a-z%]*)\s*$`)

func parseLength(s string) (float64, bool) {
	m := lengthRE.FindStringSubmatch(s)
	if m == nil {
		return 0, false
	}
	k, ok := unitScale[m[2]]
	if !ok {
		return 0, false
	}
	v, err := strconv.ParseFloat(m[1], 64)
	if err != nil || math.IsInf(v, 0) || math.IsNaN(v) {
		return 0, false
	}
	return v * k, true
}

// rootTag returns the root element's start tag, with its attributes, and the offsets of the tag in doc.
func rootTag(doc []byte) (el xml.StartElement, start, end int, err error) {
	d := xml.NewDecoder(bytes.NewReader(doc))
	d.Strict = false
	d.Entity = xml.HTMLEntity
	for {
		start = int(d.InputOffset())
		tok, e := d.Token()
		if e != nil {
			if e == io.EOF {
				e = fmt.Errorf("the document has no <svg> root element")
			}
			return el, 0, 0, e
		}
		if se, ok := tok.(xml.StartElement); ok {
			if se.Name.Local != "svg" {
				return el, 0, 0, fmt.Errorf("the document's root is <%s>, not <svg>", se.Name.Local)
			}
			return se, start, int(d.InputOffset()), nil
		}
	}
}

func attr(el xml.StartElement, name string) (string, bool) {
	for _, a := range el.Attr {
		if a.Name.Local == name && a.Name.Space == "" {
			return a.Value, true
		}
	}
	return "", false
}

// SVGExtent returns the extent of a document's drawing in user units: its viewBox, else (0, 0) and its width and
// height, unitless or in px, pt, pc, mm, cm or in, at 96 px to the inch. It fails without a root element, and for a
// document that states neither a viewBox nor a width and height in those units.
func SVGExtent(doc []byte) (x, y, w, h float64, err error) {
	el, _, _, err := rootTag(doc)
	if err != nil {
		return 0, 0, 0, 0, err
	}
	if vb, ok := attr(el, "viewBox"); ok {
		f := strings.FieldsFunc(vb, func(r rune) bool { return r == ' ' || r == ',' || r == '\t' || r == '\n' || r == '\r' })
		if len(f) == 4 {
			var v [4]float64
			good := true
			for i, s := range f {
				v[i], err = strconv.ParseFloat(s, 64)
				good = good && err == nil
			}
			if good && v[2] > 0 && v[3] > 0 {
				return v[0], v[1], v[2], v[3], nil
			}
		}
		return 0, 0, 0, 0, fmt.Errorf("the root's viewBox %q is not four numbers with a positive size", vb)
	}
	ws, wok := attr(el, "width")
	hs, hok := attr(el, "height")
	if !wok || !hok {
		return 0, 0, 0, 0, fmt.Errorf("the root states neither a viewBox nor a width and height")
	}
	w, wgood := parseLength(ws)
	h, hgood := parseLength(hs)
	if !wgood || !hgood || w <= 0 || h <= 0 {
		return 0, 0, 0, 0, fmt.Errorf("the root's width %q and height %q are not lengths in px, pt, pc, mm, cm or in", ws, hs)
	}
	return 0, 0, w, h, nil
}

var sizeAttrRE = regexp.MustCompile(`(?s)\s(?:width|height|viewBox)\s*=\s*(?:"[^"]*"|'[^']*')`)

// rewrite returns the document with the root's size set to At's size, its viewBox kept or added, and the ground
// rectangle inserted as the first child.
func (s SVG) rewrite() ([]byte, error) {
	x, y, w, h, err := SVGExtent(s.Doc)
	if err != nil {
		return nil, err
	}
	_, start, end, err := rootTag(s.Doc)
	if err != nil {
		return nil, err
	}
	tag := string(s.Doc[start:end])
	closed := strings.HasSuffix(tag, "/>")
	tag = strings.TrimSuffix(strings.TrimSuffix(tag, ">"), "/")
	tag = sizeAttrRE.ReplaceAllString(tag, "")
	tag += fmt.Sprintf(` width="%dpx" height="%dpx" viewBox="%s %s %s %s">`, s.At.Dx(), s.At.Dy(), num(x), num(y), num(w), num(h))
	if s.Ground != "" {
		tag += fmt.Sprintf(`<rect x="%s" y="%s" width="%s" height="%s" fill="%s"/>`,
			num(x-w/100), num(y-h/100), num(w*1.02), num(h*1.02), s.Ground)
	}
	if closed {
		tag += "</svg>"
	}
	var b bytes.Buffer
	b.Write(s.Doc[:start])
	b.WriteString(tag)
	b.Write(s.Doc[end:])
	return b.Bytes(), nil
}

func num(v float64) string { return strconv.FormatFloat(v, 'f', -1, 64) }

// DrawSVG writes s as a PNG at out. It rewrites the root element's width and height to At's size in px, keeps its
// viewBox or adds one from the extent SVGExtent reads, inserts the ground rectangle when Ground is set, writes the
// document beside out as out+".svg", and overlays the decoded drawing at At on a canvas of Canvas, in RGB when Ground
// is set.
func (f *FFmpeg) DrawSVG(ctx context.Context, s SVG, out string) error {
	if s.At.Empty() || s.Canvas.X <= 0 || s.Canvas.Y <= 0 || !s.At.In(image.Rectangle{Max: s.Canvas}) {
		return fmt.Errorf("the drawing's place %v does not lie on the %v canvas", s.At, s.Canvas)
	}
	doc, err := s.rewrite()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
		return err
	}
	src := out + ".svg"
	if err := os.WriteFile(src, doc, 0o644); err != nil {
		return err
	}
	pad := "black@0"
	format := "rgba"
	if s.Ground != "" {
		pad, format = "0x"+strings.TrimPrefix(s.Ground, "#"), "rgb24"
	}
	vf := fmt.Sprintf("format=rgba,pad=%d:%d:%d:%d:color=%s,format=%s", s.Canvas.X, s.Canvas.Y, s.At.Min.X, s.At.Min.Y, pad, format)
	args := []string{"-hide_banner", "-loglevel", "error", "-y", "-i", src, "-vf", vf, "-frames:v", "1", out}
	trace(f.ffmpeg, args)
	cmd := exec.CommandContext(ctx, f.ffmpeg, args...)
	var errb bytes.Buffer
	cmd.Stderr = &errb
	if s.Fontconfig != "" {
		cmd.Env = append(os.Environ(), "FONTCONFIG_FILE="+s.Fontconfig)
	}
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return fmt.Errorf("ffmpeg: %v: %s", err, Tail(errb.String()))
	}
	return nil
}
