package vector

import (
	"encoding/xml"
	"math"
	"regexp"
	"strconv"
	"strings"
)

var (
	lengthRe = regexp.MustCompile(`^\s*(\d+\.?\d*|\.\d+)\s*(px|pt|pc|mm|cm|in)?\s*(?:!important)?\s*$`)
	scaleRe  = regexp.MustCompile(`scale\(\s*([\d.eE+-]+)(?:[\s,]+([\d.eE+-]+))?\s*\)`)
)

// units gives the user units that one unit of a length is worth, at 96 px to the inch.
var units = map[string]float64{"": 1, "px": 1, "pt": 4.0 / 3, "pc": 16, "mm": 96 / 25.4, "cm": 96 / 2.54, "in": 96}

// smallest returns the smallest type in a laid-out document, in its user units, or 0 when it holds no <text>
// element: the least
// font-size attribute or inline style font-size, times the scale of the root group's transform when dot wrote one.
func smallest(svg []byte) float64 {
	least, scale, depth, grouped, text := 0.0, 1.0, 0, false, false
	size := func(s string) {
		if m := lengthRe.FindStringSubmatch(s); m != nil {
			v, err := strconv.ParseFloat(m[1], 64)
			if v *= units[m[2]]; err == nil && v > 0 && (least == 0 || v < least) {
				least = v
			}
		}
	}
	for d := decoder(svg); ; {
		tok, err := d.Token()
		if err != nil {
			if !text {
				return 0
			}
			return least * scale
		}
		switch el := tok.(type) {
		case xml.EndElement:
			depth--
		case xml.StartElement:
			depth++
			text = text || el.Name.Local == "text"
			attrs := map[string]string{}
			for _, a := range el.Attr {
				attrs[a.Name.Local] = a.Value
			}
			if depth == 2 && el.Name.Local == "g" && !grouped {
				grouped = true
				if m := scaleRe.FindStringSubmatch(attrs["transform"]); m != nil && attrs["class"] == "graph" {
					x, err := strconv.ParseFloat(m[1], 64)
					y, yerr := strconv.ParseFloat(m[2], 64)
					if yerr != nil {
						y = x
					}
					if err == nil && x > 0 && y > 0 {
						scale = math.Min(x, y)
					}
				}
			}
			size(attrs["font-size"])
			for _, decl := range strings.Split(attrs["style"], ";") {
				if k, v, ok := strings.Cut(decl, ":"); ok && strings.TrimSpace(k) == "font-size" {
					size(v)
				}
			}
		}
	}
}
