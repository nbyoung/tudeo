package theme

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/nbyoung/tudeo/internal/yamlx"
	"gopkg.in/yaml.v3"
)

// Finding is a problem with a motif file that never stops a cut. Every finding is a warning.
type Finding struct {
	File      string // the file's path: root joined with motifs/<name>.<kind>.yaml, or Ref.File
	Line, Col int    // from 1
	Msg       string // "<path>: <what is wrong>; <what follows>", in 6d63 D12's form
}

// String returns `<file>:<line>:<column>: warning: <message>`, the form of the cut's warnings (fcb6 D12).
func (f Finding) String() string {
	return fmt.Sprintf("%s:%d:%d: warning: %s", f.File, f.Line, f.Col, f.Msg)
}

// Ref is where the cut read a theme's name: the series file and the position of its `theme` value.
type Ref struct {
	File      string
	Line, Col int
}

var nameRE = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,62}$`)
var marginRE = regexp.MustCompile(`^[0-9]+(\.[0-9]+)?%$`)

// faceNames names the embedded face of each face slot (D9).
var faceNames = map[string]string{"faces.heading": "DejaVu Sans Bold", "faces.body": "DejaVu Sans", "faces.mono": "DejaVu Sans Mono"}

// resolver holds one resolution.
type resolver struct {
	th     *yamlx.Doc
	root   string
	brand  string            // the brand's name as the theme states it
	bpath  string            // motifs/<brand>.brand.yaml
	colour map[string]string // the brand's colours as written; nil without a brand
	faces  map[string]bool
	lockup *string // the brand's logo.lockup; nil when it names none
	hasBr  bool
	out    []Finding
}

// name returns the value of a field of a mapping that holds a name, with its value node.
func name(m *yaml.Node, key string) (string, *yaml.Node) {
	n := yamlx.Value(m, key)
	if n == nil || n.Kind != yaml.ScalarNode || n.ShortTag() != "!!str" || !nameRE.MatchString(n.Value) {
		return "", nil
	}
	return n.Value, n
}

func mapping(m *yaml.Node, key string) *yaml.Node {
	n := yamlx.Value(m, key)
	if n == nil || n.Kind != yaml.MappingNode {
		return nil
	}
	return n
}

func (r *resolver) warn(n *yaml.Node, format string, args ...any) {
	r.out = append(r.out, Finding{File: r.th.File, Line: n.Line, Col: n.Column, Msg: fmt.Sprintf(format, args...)})
}

// brandColour looks a name up in the brand. It returns the colour, or the finding's reason: "no colour <n> in brand
// <b> (<path>)" or "colour <n> of brand <b> is not a colour".
func (r *resolver) brandColour(n string) (Colour, string) {
	v, ok := r.colour[n]
	if !ok {
		return Colour{}, fmt.Sprintf("no colour %s in brand %s (%s)", n, r.brand, r.bpath)
	}
	c, ok := ParseColour(v)
	if !ok {
		return Colour{}, fmt.Sprintf("colour %s of brand %s is not a colour", n, r.brand)
	}
	return c, ""
}

// Resolve resolves a decoded theme against its decoded brand, which is nil when the theme names none or its file
// is absent. It reports the findings of D5 to D9 and of the table below, all in the theme's file, and never a
// finding that a schema states. root is the workspace root, against which the brand's paths resolve.
func Resolve(root string, th, br *yamlx.Doc) (*Theme, []Finding) {
	t := Default()
	r := &resolver{th: th, root: root}
	t.Name, _ = name(th.Root, "theme")
	if bn, _ := name(th.Root, "brand"); bn != "" {
		t.Brand = bn
		if br != nil {
			r.hasBr, r.brand, r.bpath = true, bn, "motifs/"+bn+".brand.yaml"
			r.readBrand(br)
		}
	}
	// stated records each slot's value node and the brand name that gave it; "" means the default stands.
	node := map[string]*yaml.Node{}
	used := map[string]string{}
	stated := func(path string, m *yaml.Node, key string) {
		if n, nn := name(m, key); n != "" {
			node[path] = nn
			if c := t.slot(path); r.hasBr && c != nil {
				v, why := r.brandColour(n)
				if why != "" {
					r.warn(nn, "%s: %s; the slot's default stands", path, why)
					return
				}
				*c, used[path] = v, n
			}
		}
	}
	for _, s := range ColourSlots {
		if g, k, ok := strings.Cut(s, "."); ok {
			if m := mapping(th.Root, g); m != nil {
				stated(s, m, k)
			}
		} else {
			stated(s, th.Root, s)
		}
	}
	// contrast
	var contrastNode *yaml.Node
	if n := yamlx.Value(th.Root, "contrast"); n != nil && n.Kind == yaml.ScalarNode {
		if f, ok := Floors[n.Value]; ok && n.ShortTag() == "!!str" {
			t.Contrast, t.Floor, contrastNode = n.Value, f, n
		}
	}
	// framing
	if fr := mapping(th.Root, "framing"); fr != nil {
		if n := yamlx.Value(fr, "margin"); n != nil && n.Kind == yaml.ScalarNode && n.ShortTag() == "!!str" && marginRE.MatchString(n.Value) {
			v, _ := strconv.ParseFloat(strings.TrimSuffix(n.Value, "%"), 64)
			if v > 20 {
				r.warn(n, "framing.margin: %q is not from 0%% to 20%%; 6%% stands", n.Value)
			} else {
				t.Margin = v / 100
			}
		}
		if n := yamlx.Value(fr, "logo"); n != nil && n.Kind == yaml.ScalarNode && n.ShortTag() == "!!str" {
			switch n.Value {
			case "none":
			case "lockup":
				r.lockupOf(t, n)
			}
		}
	}
	r.palette(t, node)
	r.faceSlots(t)
	t.seal()
	r.pairs(t, node, used, contrastNode)
	r.sortOut()
	return t, r.out
}

// readBrand reads what Resolve needs of the brand.
func (r *resolver) readBrand(br *yamlx.Doc) {
	r.colour = map[string]string{}
	r.faces = map[string]bool{}
	for _, f := range yamlx.Fields(yamlx.Value(br.Root, "colours")) {
		if f.Key.Kind != yaml.ScalarNode {
			continue
		}
		v := yamlx.Resolve(f.Value)
		if v.Kind == yaml.ScalarNode && v.ShortTag() == "!!str" {
			r.colour[f.Key.Value] = v.Value
		} else {
			r.colour[f.Key.Value] = ""
		}
	}
	for _, f := range yamlx.Fields(yamlx.Value(br.Root, "typefaces")) {
		if f.Key.Kind == yaml.ScalarNode {
			r.faces[f.Key.Value] = true
		}
	}
	if lg := mapping(br.Root, "logo"); lg != nil {
		if n := yamlx.Value(lg, "lockup"); n != nil && n.Kind == yaml.ScalarNode && n.Value != "" {
			v := n.Value
			r.lockup = &v
		}
	}
}

// lockupOf settles framing.logo: lockup (D8).
func (r *resolver) lockupOf(t *Theme, n *yaml.Node) {
	if !r.hasBr {
		return // the theme's brand reference reports it; every slot has its default
	}
	if r.lockup == nil {
		r.warn(n, "framing.logo: brand %s names no lockup; title cards draw without it", r.brand)
		return
	}
	rel := filepath.FromSlash(*r.lockup)
	if filepath.IsAbs(rel) || !filepath.IsLocal(rel) {
		r.warn(n, "framing.logo: the lockup of brand %s lies outside the workspace; title cards draw without it", r.brand)
		return
	}
	root := r.root
	if abs, err := filepath.Abs(root); err == nil {
		root = abs
	}
	t.Logo, t.Lockup = "lockup", filepath.Join(root, rel)
}

// palette settles terminal.palette (D6).
func (r *resolver) palette(t *Theme, node map[string]*yaml.Node) {
	defer func() {
		if t.Terminal.Stock {
			r.lightGround(t, node)
		}
	}()
	tm := mapping(r.th.Root, "terminal")
	if tm == nil {
		return
	}
	n := yamlx.Value(tm, "palette")
	if n == nil || n.Kind != yaml.SequenceNode || len(n.Content) != 16 || !r.hasBr {
		return
	}
	var own [16]Colour
	ok := true
	for i, it := range yamlx.Items(n) {
		if it.Kind != yaml.ScalarNode || it.ShortTag() != "!!str" || !nameRE.MatchString(it.Value) {
			return // the schema's finding; the stock palette stands
		}
		c, why := r.brandColour(it.Value)
		if why != "" {
			r.warn(it, "terminal.palette[%d]: %s; the stock palette stands", i, why)
			ok = false
			continue
		}
		own[i] = c
	}
	if ok {
		t.Terminal.ANSI, t.Terminal.Stock = own, false
	}
}

// lightGround warns when the stock palette meets a light terminal ground (D6).
func (r *resolver) lightGround(t *Theme, node map[string]*yaml.Node) {
	g := t.Terminal.Background
	white, black := Colour{255, 255, 255}, Colour{}
	if Ratio(g, white) >= Ratio(g, black) {
		return
	}
	at := node["terminal.background"]
	if at == nil {
		at = r.themeKey()
	}
	r.warn(at, "terminal.background: %s (%s) is a light ground, and the stock palette suits a dark one; some program output may be illegible",
		r.colourName("terminal.background", node), g.Hex())
}

// colourName returns the brand name a stated slot names, or "default".
func (r *resolver) colourName(slot string, node map[string]*yaml.Node) string {
	if n := node[slot]; n != nil {
		return n.Value
	}
	return "default"
}

func (r *resolver) themeKey() *yaml.Node {
	if k := yamlx.Key(r.th.Root, "theme"); k != nil {
		return k
	}
	return r.th.Root
}

// faceSlots reports each face slot that names a typeface (D9). No face is drawn yet, so Faces stays empty.
func (r *resolver) faceSlots(t *Theme) {
	fm := mapping(r.th.Root, "faces")
	if fm == nil || !r.hasBr {
		return
	}
	for _, s := range FaceSlots {
		n, nn := name(fm, strings.TrimPrefix(s, "faces."))
		if n == "" {
			continue
		}
		if r.faces[n] {
			r.warn(nn, "%s: brand faces are not drawn yet; %s stands", s, faceNames[s])
		} else {
			r.warn(nn, "%s: no typeface %s in brand %s (%s); DejaVu stands", s, n, r.brand, r.bpath)
		}
	}
}

// pairs warns of each pair below the floor (D5).
func (r *resolver) pairs(t *Theme, node map[string]*yaml.Node, used map[string]string, contrast *yaml.Node) {
	label := func(slot string) string {
		c, _ := t.Slot(slot)
		if n := used[slot]; n != "" {
			return fmt.Sprintf("%s %s (%s)", slot, n, c.Hex())
		}
		return fmt.Sprintf("%s (default %s)", slot, c.Hex())
	}
	for _, p := range t.Pairs() {
		if passes(p.Ratio, t.Floor) {
			continue
		}
		var at *yaml.Node
		path := "theme"
		switch {
		case node[p.Text] != nil:
			at, path = node[p.Text], p.Text
		case node[p.Ground] != nil:
			at, path = node[p.Ground], p.Ground
		case contrast != nil:
			at, path = contrast, "contrast"
		default:
			at = r.themeKey()
		}
		r.warn(at, "%s: %s on %s has contrast %.2f:1, below the %s floor of %g:1; it draws as chosen",
			path, label(p.Text), label(p.Ground), math.Floor(p.Ratio*100+1e-12)/100, t.Contrast, t.Floor)
	}
}

// sortOut orders the findings by line and column; ties keep their order of generation.
func (r *resolver) sortOut() {
	sort.SliceStable(r.out, func(i, j int) bool {
		a, b := r.out[i], r.out[j]
		return a.Line < b.Line || a.Line == b.Line && a.Col < b.Col
	})
}

// Load reads <root>/motifs/<name>.theme.yaml and the brand it names, and resolves them. A theme that cannot be read
// warns and Default stands; Load never fails. An empty name returns Default and no finding.
func Load(root, name string, ref Ref) (*Theme, []Finding) {
	if name == "" {
		return Default(), nil
	}
	at := func(msg string) []Finding { return []Finding{{File: ref.File, Line: ref.Line, Col: ref.Col, Msg: msg}} }
	const noTheme = "; every scene takes the default theme"
	if !nameRE.MatchString(name) {
		return Default(), at("theme: " + name + " is not a name" + noTheme)
	}
	tpath := filepath.Join(root, "motifs", name+".theme.yaml")
	th, fs, ok := readDoc(tpath, noTheme)
	if th == nil && !ok {
		return Default(), at(fmt.Sprintf("theme: no theme %s (motifs/%s.theme.yaml)%s", name, name, noTheme))
	}
	if th == nil {
		return Default(), fs
	}
	var br *yamlx.Doc
	if bn, bnode := themeBrand(th); bn != "" {
		bpath := filepath.Join(root, "motifs", bn+".brand.yaml")
		var bf []Finding
		var bok bool
		br, bf, bok = readDoc(bpath, "; every slot takes its default")
		if br == nil && !bok {
			fs = append(fs, Finding{File: tpath, Line: bnode.Line, Col: bnode.Column,
				Msg: fmt.Sprintf("brand: no brand %s (motifs/%s.brand.yaml); every slot takes its default", bn, bn)})
		} else {
			fs = append(fs, bf...)
		}
	}
	t, rf := Resolve(root, th, br)
	fs = append(fs, rf...)
	sort.SliceStable(fs, func(i, j int) bool {
		a, b := fs[i], fs[j]
		switch {
		case a.File != b.File:
			return a.File < b.File
		case a.Line != b.Line:
			return a.Line < b.Line
		}
		return a.Col < b.Col
	})
	return t, fs
}

// themeBrand returns the brand a decoded theme names and its value node.
func themeBrand(th *yamlx.Doc) (string, *yaml.Node) { return name(th.Root, "brand") }

// readDoc reads and decodes a motif file. It returns the document with the decoding's non-fatal issues as findings;
// a file that cannot be read or decoded returns no document, and ok is true unless the file is absent. tail follows a
// fatal finding.
func readDoc(path, tail string) (doc *yamlx.Doc, fs []Finding, ok bool) {
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return nil, nil, false
	}
	if err != nil {
		return nil, []Finding{{File: path, Line: 1, Col: 1, Msg: err.Error() + tail}}, true
	}
	doc, issues := yamlx.Decode(path, data)
	for _, is := range issues {
		if is.Fatal {
			fs = append(fs, Finding{File: path, Line: is.Line, Col: is.Col, Msg: is.Msg + tail})
		} else {
			fs = append(fs, Finding{File: path, Line: is.Line, Col: is.Col, Msg: is.Msg})
		}
	}
	return doc, fs, true
}
