package vector

import (
	"bytes"
	"encoding/base64"
	"encoding/xml"
	"errors"
	"fmt"
	"html"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

var (
	// dotRefRe matches SRC="…" in an HTML-like label and image="…" on a node.
	dotRefRe = regexp.MustCompile(`(?i)(?:^|[^\w-])(?:src|image)\s*=\s*"([^"]+)"`)
	hrefRe   = regexp.MustCompile(`(\s(?:[\w.-]+:)?href\s*=\s*)(?:"([^"]*)"|'([^']*)')`)
	urlRe    = regexp.MustCompile(`url\(\s*(?:"([^"]*)"|'([^']*)'|([^)\s'"]*))\s*\)`)
)

// uncomment returns a DOT source without its comments. Quoted and HTML-like strings stay whole.
func uncomment(src string) string {
	var b strings.Builder
	for i := 0; i < len(src); {
		if end, ok := skipComment(src, i); ok {
			b.WriteByte(' ')
			i = end
			continue
		}
		end := i + 1
		switch src[i] {
		case '"':
			end = skipQuoted(src, i)
		case '<':
			end = skipHTML(src, i)
		}
		b.WriteString(src[i:end])
		i = end
	}
	return b.String()
}

func isData(ref string) bool { return strings.HasPrefix(strings.ToLower(ref), "data:") }

func decoder(doc []byte) *xml.Decoder {
	d := xml.NewDecoder(bytes.NewReader(doc))
	d.Strict = false
	d.Entity = xml.HTMLEntity
	return d
}

// references returns each image path that a source names, in order and without repeats: for DOT, the value of
// every SRC="…" and image="…" attribute; for SVG, every href and xlink:href of an <image> element. A data: URI
// is no reference.
func references(src []byte, dot bool) []string {
	var out []string
	add := func(ref string) {
		if ref != "" && !isData(ref) && !slices.Contains(out, ref) {
			out = append(out, ref)
		}
	}
	if dot {
		for _, m := range dotRefRe.FindAllStringSubmatch(uncomment(string(src)), -1) {
			add(html.UnescapeString(m[1]))
		}
		return out
	}
	for d := decoder(src); ; {
		tok, err := d.Token()
		if err != nil {
			return out
		}
		if el, ok := tok.(xml.StartElement); ok && el.Name.Local == "image" {
			for _, a := range el.Attr {
				if a.Name.Local == "href" {
					add(a.Value)
				}
			}
		}
	}
}

// mediaType returns the type of an image by its suffix (D7).
func mediaType(ref string) (string, error) {
	switch ext := strings.ToLower(filepath.Ext(ref)); ext {
	case ".svg":
		return "image/svg+xml", nil
	case ".png":
		return "image/png", nil
	case ".jpg", ".jpeg":
		return "image/jpeg", nil
	default:
		return "", fmt.Errorf("the image %s has the suffix %q; an image is .svg, .png, .jpg or .jpeg", ref, ext)
	}
}

// readImage returns an image that lies inside bound.
func readImage(bound, pieceDir, ref string) ([]byte, error) {
	p, err := resolve(bound, pieceDir, ref)
	switch {
	case errors.Is(err, errOutside):
		return nil, fmt.Errorf("the image %s lies outside the workspace", ref)
	case errors.Is(err, errDir):
		return nil, fmt.Errorf("the image %s is a directory", ref)
	case err != nil:
		return nil, fmt.Errorf("the image %s does not exist", ref)
	}
	return os.ReadFile(p)
}

func unkeyed(ref string) error {
	return fmt.Errorf("the image %s lies where tudeo cannot key it; name it by a path relative to the piece's directory", ref)
}

var imagepathRe = regexp.MustCompile(`(?i)(?:^|[^\w-])imagepath\s*=`)

// hasXMLDeclaration reports whether an SVG starts, after any byte-order mark and white space, with an XML
// declaration.
func hasXMLDeclaration(data []byte) bool {
	rest := bytes.TrimLeft(bytes.TrimPrefix(data, []byte("\xef\xbb\xbf")), " \t\r\n")
	rest, ok := bytes.CutPrefix(rest, []byte("<?xml"))
	return ok && len(rest) > 0 && strings.IndexByte(" \t\r\n", rest[0]) >= 0
}

// sharesLine reports whether an SVG's <svg stands on the line that ends its XML declaration.
func sharesLine(data []byte) bool {
	_, rest, ok := bytes.Cut(data, []byte("?>"))
	if !ok {
		return false
	}
	line, _, _ := bytes.Cut(rest, []byte("\n"))
	return bytes.Contains(line, []byte("<svg"))
}

// checkImages checks, before layout, each image that a DOT source names: it lies inside bound, its kind is one that
// inlines, and an SVG starts with an XML declaration on a line of its own, which dot 2.42 needs to load it (D7).
func checkImages(bound, pieceDir string, src []byte, refs []string) error {
	for _, ref := range refs {
		data, err := readImage(bound, pieceDir, ref)
		if err != nil {
			// dot finds a file through imagepath that the path relative to the piece does not name.
			if _, miss := resolve(bound, pieceDir, ref); errors.Is(miss, os.ErrNotExist) && imagepathRe.MatchString(uncomment(string(src))) {
				return unkeyed(ref)
			}
			return err
		}
		kind, err := mediaType(ref)
		if err != nil {
			return err
		}
		if kind == "image/svg+xml" && !hasXMLDeclaration(data) {
			return fmt.Errorf(`the image %s needs an XML declaration as its first line, <?xml version="1.0" encoding="UTF-8"?>, before dot can load it`, ref)
		}
		if kind == "image/svg+xml" && sharesLine(data) {
			return fmt.Errorf("the image %s has <svg on the line of its XML declaration, where dot draws nothing; put <svg on the next line", ref)
		}
	}
	return nil
}

// inline replaces the href of every <image> element in svg that names a file with a data: URI of the file's bytes.
// Every reference must be one of keyed, the paths that Key digested, and resolve inside bound. A <use> or a CSS
// url() that names another file is left as it is, and reaches warn.
func inline(svg []byte, pieceDir, bound string, keyed []string, warn func(string)) ([]byte, error) {
	warned := map[string]bool{}
	external := func(ref string) {
		if ref == "" || strings.HasPrefix(ref, "#") || isData(ref) || warned[ref] {
			return
		}
		warned[ref] = true
		warn(ref + ": an external reference in <use> or url() draws nothing; inline it in the source")
	}
	urls := func(s string) {
		for _, m := range urlRe.FindAllStringSubmatch(s, -1) {
			external(m[1] + m[2] + m[3])
		}
	}
	var (
		out   bytes.Buffer
		done  int // the bytes of svg that out holds
		style int // the depth of <style> elements
	)
	d := decoder(svg)
	for {
		start := int(d.InputOffset())
		tok, err := d.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("the SVG does not parse: %w", err)
		}
		switch el := tok.(type) {
		case xml.CharData:
			if style > 0 {
				urls(string(el))
			}
		case xml.EndElement:
			if el.Name.Local == "style" && style > 0 {
				style--
			}
		case xml.StartElement:
			if el.Name.Local == "style" {
				style++
			}
			for _, a := range el.Attr {
				urls(a.Value)
				if el.Name.Local == "use" && a.Name.Local == "href" {
					external(a.Value)
				}
			}
			if el.Name.Local != "image" {
				continue
			}
			var ferr error
			tag := hrefRe.ReplaceAllStringFunc(string(svg[start:d.InputOffset()]), func(attr string) string {
				m := hrefRe.FindStringSubmatch(attr)
				ref := html.UnescapeString(m[2] + m[3])
				if ref == "" || isData(ref) || ferr != nil {
					return attr
				}
				if !slices.Contains(keyed, ref) {
					ferr = unkeyed(ref)
					return attr
				}
				data, err := readImage(bound, pieceDir, ref)
				if err != nil {
					ferr = err
					return attr
				}
				kind, err := mediaType(ref)
				if err != nil {
					ferr = err
					return attr
				}
				return m[1] + `"data:` + kind + `;base64,` + base64.StdEncoding.EncodeToString(data) + `"`
			})
			if ferr != nil {
				return nil, ferr
			}
			out.Write(svg[done:start])
			out.WriteString(tag)
			done = int(d.InputOffset())
		}
	}
	out.Write(svg[done:])
	return out.Bytes(), nil
}
