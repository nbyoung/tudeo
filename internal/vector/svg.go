package vector

import (
	"encoding/base64"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

var (
	rootRe  = regexp.MustCompile(`(?s)<svg\b[^>]*>`)
	attrRe  = regexp.MustCompile(`([A-Za-z_][\w:.-]*)\s*=\s*"([^"]*)"`)
	imageRe = regexp.MustCompile(`(?s)<image\b[^>]*>`)
	hrefRe  = regexp.MustCompile(`((?:xlink:)?href)="([^"]*)"`)
	sizeRe  = regexp.MustCompile(`font-size="([\d.]+)"`)
)

// geometry is a drawing's extent in user units, read from the root element.
type geometry struct {
	X, Y, W, H float64
}

// number reads a length in px or pt (dot's unit is the user unit) or a bare number.
func number(s string) (float64, bool) {
	s = strings.TrimSpace(s)
	s = strings.TrimSuffix(strings.TrimSuffix(s, "px"), "pt")
	f, err := strconv.ParseFloat(s, 64)
	return f, err == nil && f > 0
}

// measure reads the extent from the viewBox, else from width and height.
func measure(svg string) (geometry, error) {
	root := rootRe.FindString(svg)
	if root == "" {
		return geometry{}, fmt.Errorf("the SVG has no root element")
	}
	attrs := map[string]string{}
	for _, m := range attrRe.FindAllStringSubmatch(root, -1) {
		attrs[m[1]] = m[2]
	}
	if vb := strings.Fields(strings.ReplaceAll(attrs["viewBox"], ",", " ")); len(vb) == 4 {
		var v [4]float64
		ok := true
		for i := range v {
			f, err := strconv.ParseFloat(vb[i], 64)
			ok = ok && err == nil
			v[i] = f
		}
		if ok && v[2] > 0 && v[3] > 0 {
			return geometry{v[0], v[1], v[2], v[3]}, nil
		}
	}
	w, okW := number(attrs["width"])
	h, okH := number(attrs["height"])
	if !okW || !okH {
		return geometry{}, fmt.Errorf("the SVG states neither a viewBox nor a width and height in px or pt")
	}
	return geometry{0, 0, w, h}, nil
}

// fit returns the scale that fills the box with the drawing, and the drawing's final size in whole pixels.
func fit(g geometry, boxW, boxH int) (s float64, w, h int) {
	s = math.Min(float64(boxW)/g.W, float64(boxH)/g.H)
	w, h = int(math.Round(g.W*s)), int(math.Round(g.H*s))
	if w > boxW {
		w = boxW
	}
	if h > boxH {
		h = boxH
	}
	return s, w, h
}

// smallestType returns the smallest font-size attribute in the drawing, in user units, or 0 without text.
func smallestType(svg string) float64 {
	min := 0.0
	for _, m := range sizeRe.FindAllStringSubmatch(svg, -1) {
		if f, err := strconv.ParseFloat(m[1], 64); err == nil && f > 0 && (min == 0 || f < min) {
			min = f
		}
	}
	return min
}

// resize rewrites the root element to the final size in pixels, keeping a viewBox, and gives the drawing the
// ground. A DOT drawing carries its ground as a polygon, which gets a stroke of its own colour so that its soft
// edge falls off the canvas; a plain SVG gets a rectangle behind everything.
func resize(svg string, g geometry, w, h int, bg string, dot bool) string {
	root := rootRe.FindString(svg)
	tag := regexp.MustCompile(`\s(width|height|viewBox)\s*="[^"]*"`).ReplaceAllString(root, "")
	tag = strings.TrimSuffix(tag, ">")
	selfClosed := strings.HasSuffix(tag, "/")
	tag = strings.TrimSuffix(tag, "/")
	tag += fmt.Sprintf(` width="%dpx" height="%dpx" viewBox="%g %g %g %g"`, w, h, g.X, g.Y, g.W, g.H)
	if selfClosed {
		tag += "/"
	}
	tag += ">"
	body := strings.Replace(svg, root, tag, 1)
	if dot {
		return strings.Replace(body, `stroke="transparent"`, fmt.Sprintf(`stroke="%s" stroke-width="8"`, bg), 1)
	}
	rect := fmt.Sprintf(`<rect x="%g" y="%g" width="%g" height="%g" fill="%s"/>`, g.X-8, g.Y-8, g.W+16, g.H+16, bg)
	return strings.Replace(body, tag, tag+rect, 1)
}

// inside reports whether path lies within dir once symlinks resolve.
func inside(dir, path string) (string, bool) {
	d, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return "", false
	}
	p, err := filepath.EvalSymlinks(path)
	if err != nil {
		return "", false
	}
	return p, p == d || strings.HasPrefix(p, d+string(os.PathSeparator))
}

// inlineImages replaces each referenced image with a data URI. ffmpeg's SVG decoder reads the drawing from memory
// and loads no referenced image, whatever the reference. An image outside dir is an error.
func inlineImages(svg, dir string) (string, error) {
	var ferr error
	out := imageRe.ReplaceAllStringFunc(svg, func(tag string) string {
		return hrefRe.ReplaceAllStringFunc(tag, func(attr string) string {
			m := hrefRe.FindStringSubmatch(attr)
			ref := m[2]
			if strings.HasPrefix(ref, "data:") {
				return attr
			}
			p, ok := inside(dir, filepath.Join(dir, ref))
			if !ok {
				ferr = fmt.Errorf("the image %q lies outside the piece's directory or does not exist", ref)
				return attr
			}
			data, err := os.ReadFile(p)
			if err != nil {
				ferr = err
				return attr
			}
			kind := "image/png"
			if strings.HasSuffix(strings.ToLower(p), ".svg") {
				kind = "image/svg+xml"
			}
			return m[1] + `="data:` + kind + `;base64,` + base64.StdEncoding.EncodeToString(data) + `"`
		})
	})
	return out, ferr
}
