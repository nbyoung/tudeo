// Package theme resolves a series' theme against its programme's brand and checks it for legibility (a214).
//
// A brand names colours, and optionally typefaces and a lockup, freely. A theme fills a fixed list of slots with the
// brand's names, so renderers read only the resolved Theme, which is never nil: every slot has a built-in default.
package theme

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"image"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"
)

// Colour is an opaque sRGB colour.
type Colour struct{ R, G, B uint8 }

// Hex returns "#rrggbb".
func (c Colour) Hex() string { return fmt.Sprintf("#%02x%02x%02x", c.R, c.G, c.B) }

// FFmpeg returns the colour as ffmpeg spells it, "0xrrggbb".
func (c Colour) FFmpeg() string { return "0x" + c.Hex()[1:] }

var hexRE = regexp.MustCompile(`^#([0-9A-Fa-f]{6})$`)

// ParseColour reads "#rrggbb".
func ParseColour(s string) (Colour, bool) {
	m := hexRE.FindStringSubmatch(s)
	if m == nil {
		return Colour{}, false
	}
	v, _ := strconv.ParseUint(m[1], 16, 32)
	return Colour{uint8(v >> 16), uint8(v >> 8), uint8(v)}, true
}

func lin(u uint8) float64 {
	c := float64(u) / 255
	if c <= 0.03928 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

// Luminance is the WCAG relative luminance.
func (c Colour) Luminance() float64 { return 0.2126*lin(c.R) + 0.7152*lin(c.G) + 0.0722*lin(c.B) }

// Ratio returns the WCAG contrast ratio of two colours, from 1 to 21.
func Ratio(a, b Colour) float64 {
	x, y := a.Luminance(), b.Luminance()
	if x < y {
		x, y = y, x
	}
	return (x + 0.05) / (y + 0.05)
}

// Terminal holds the terminal form's colours (M9).
type Terminal struct {
	Background, Text, Prompt Colour
	ANSI                     [16]Colour // the stock Tango palette unless the theme names all sixteen
	CustomANSI               bool
}

// Theme is a resolved theme: every slot holds a colour.
type Theme struct {
	Name, Brand string
	Background  Colour
	Text        Colour
	Heading     Colour
	Emphasis    Colour
	Muted       Colour
	Panel       Colour
	Rule        Colour
	Terminal    Terminal
	Margin      float64 // a fraction of the stage's width (horizontally) and height (vertically)
	Contrast    string  // low, normal or high
	Floor       float64 // the contrast ratio Contrast names
	Logo        string  // none or lockup
	Lockup      string  // the lockup's file, absolute, or "" when the brand has none or it fails to load
	Faces       Faces
	Digest      string // covers every resolved value and the files it names
	// Files names the files that the resolution read, for messages.
	Files []string
}

// Faces holds the font files of a brand's typefaces, absolute, or "" for the embedded DejaVu default (M5).
type Faces struct{ Heading, Body, Mono string }

// Warning is a problem with a motif file that does not stop a cut. File is the file, relative to the workspace.
type Warning struct{ File, Msg string }

func (w Warning) String() string { return w.File + ": " + w.Msg }

// Floors maps a `contrast` value to its ratio (M4: low means 3:1).
var Floors = map[string]float64{"low": 3, "normal": 4.5, "high": 7}

// Tango is the stock ANSI palette (M9).
var Tango = [16]string{"#2e3436", "#cc0000", "#4e9a06", "#c4a000", "#3465a4", "#75507b", "#06989a", "#d3d7cf",
	"#555753", "#ef2929", "#8ae234", "#fce94f", "#729fcf", "#ad7fa8", "#34e2e2", "#eeeeec"}

// ANSINames names the sixteen colours in order.
var ANSINames = [16]string{"black", "red", "green", "yellow", "blue", "magenta", "cyan", "white",
	"bright black", "bright red", "bright green", "bright yellow", "bright blue", "bright magenta", "bright cyan", "bright white"}

func mustColour(s string) Colour {
	c, ok := ParseColour(s)
	if !ok {
		panic("theme: bad built-in colour " + s)
	}
	return c
}

// Default returns the built-in theme: the proxy card's neutral dark colours. Every renderer has at least this.
func Default() *Theme {
	t := &Theme{
		Name: "default", Background: mustColour("#1e2430"), Text: mustColour("#f2f2f2"), Heading: mustColour("#ffffff"),
		Emphasis: mustColour("#8ab4f8"), Muted: mustColour("#a3abbd"), Panel: mustColour("#2a3242"), Rule: mustColour("#6b768c"),
		Margin: 0.05, Contrast: "normal", Logo: "none",
		Terminal: Terminal{Background: mustColour("#11151c"), Text: mustColour("#f2f2f2"), Prompt: mustColour("#8ab4f8")},
	}
	for i, s := range Tango {
		t.Terminal.ANSI[i] = mustColour(s)
	}
	t.Floor = Floors[t.Contrast]
	t.seal(nil)
	return t
}

// Inset returns the box inside the margin, measured from the stage.
func (t *Theme) Inset(stage image.Rectangle) image.Rectangle {
	dx := int(math.Round(t.Margin * float64(stage.Dx())))
	dy := int(math.Round(t.Margin * float64(stage.Dy())))
	return image.Rect(stage.Min.X+dx, stage.Min.Y+dy, stage.Max.X-dx, stage.Max.Y-dy)
}

// seal computes the digest from the values and the contents of the files the theme names.
func (t *Theme) seal(files []string) {
	h := sha256.New()
	put := func(k, v string) { fmt.Fprintf(h, "%s=%s\n", k, v) }
	put("version", "1")
	for _, s := range []struct {
		k string
		c Colour
	}{{"background", t.Background}, {"text", t.Text}, {"heading", t.Heading}, {"emphasis", t.Emphasis}, {"muted", t.Muted},
		{"panel", t.Panel}, {"rule", t.Rule}, {"term.background", t.Terminal.Background}, {"term.text", t.Terminal.Text},
		{"term.prompt", t.Terminal.Prompt}} {
		put(s.k, s.c.Hex())
	}
	for i, c := range t.Terminal.ANSI {
		put(fmt.Sprintf("ansi%d", i), c.Hex())
	}
	put("margin", strconv.FormatFloat(t.Margin, 'f', 6, 64))
	put("contrast", t.Contrast)
	put("logo", t.Logo)
	for _, f := range append([]string{t.Lockup, t.Faces.Heading, t.Faces.Body, t.Faces.Mono}, files...) {
		if f == "" {
			continue
		}
		b, err := os.ReadFile(f)
		sum := sha256.Sum256(b)
		if err != nil {
			put("file", "missing")
			continue
		}
		put("file", hex.EncodeToString(sum[:]))
	}
	t.Digest = hex.EncodeToString(h.Sum(nil))[:16]
}

// Pair is a text colour on a ground that the slots can form.
type Pair struct {
	Text, Ground string // slot names, such as "emphasis" and "panel"
	Ratio, Floor float64
}

// Pass reports whether the pair meets its floor.
func (p Pair) Pass() bool { return p.Ratio+1e-9 >= p.Floor }

// Pairs returns every pair of text and ground that the slots can form (M4), and the theme's own terminal pairs. The
// stock ANSI palette is exempt (M9); a palette the theme names itself is checked on the terminal's ground.
func (t *Theme) Pairs() []Pair {
	var out []Pair
	add := func(tn string, tc Colour, gn string, gc Colour) {
		out = append(out, Pair{Text: tn, Ground: gn, Ratio: Ratio(tc, gc), Floor: t.Floor})
	}
	for _, tx := range []struct {
		n string
		c Colour
	}{{"text", t.Text}, {"heading", t.Heading}, {"emphasis", t.Emphasis}, {"muted", t.Muted}} {
		add(tx.n, tx.c, "background", t.Background)
		add(tx.n, tx.c, "panel", t.Panel)
	}
	add("terminal.text", t.Terminal.Text, "terminal.background", t.Terminal.Background)
	add("terminal.prompt", t.Terminal.Prompt, "terminal.background", t.Terminal.Background)
	if t.Terminal.CustomANSI {
		for i, c := range t.Terminal.ANSI {
			add("ansi "+ANSINames[i], c, "terminal.background", t.Terminal.Background)
		}
	}
	return out
}

// CheckContrast returns one warning for each pair below the floor; the renderer draws the pair as chosen.
func (t *Theme) CheckContrast(file string) []Warning {
	var ws []Warning
	for _, p := range t.Pairs() {
		if !p.Pass() {
			ws = append(ws, Warning{file, fmt.Sprintf("%s on %s has contrast %.2f:1, below the %s floor of %g:1", p.Text, p.Ground, p.Ratio, t.Contrast, p.Floor)})
		}
	}
	return ws
}

// Brand is a parsed brand file.
type Brand struct {
	Name       string
	Colours    map[string]Colour
	Typefaces  map[string]string // name to absolute font file
	Lockup     string            // absolute, or ""
	LockupName string
}

type brandFile struct {
	Brand     string                       `yaml:"brand"`
	Logo      map[string]string            `yaml:"logo"`
	Colours   map[string]string            `yaml:"colours"`
	Typefaces map[string]map[string]string `yaml:"typefaces"` // name: {file, licence}
}

type themeFile struct {
	Theme      string            `yaml:"theme"`
	Brand      string            `yaml:"brand"`
	Background string            `yaml:"background"`
	Text       string            `yaml:"text"`
	Heading    string            `yaml:"heading"`
	Emphasis   string            `yaml:"emphasis"`
	Muted      string            `yaml:"muted"`
	Panel      string            `yaml:"panel"`
	Rule       string            `yaml:"rule"`
	Contrast   string            `yaml:"contrast"`
	Faces      map[string]string `yaml:"faces"`
	Framing    struct {
		Margin string `yaml:"margin"`
		Logo   string `yaml:"logo"`
	} `yaml:"framing"`
	Terminal struct {
		Background string   `yaml:"background"`
		Text       string   `yaml:"text"`
		Prompt     string   `yaml:"prompt"`
		ANSI       []string `yaml:"ansi"`
	} `yaml:"terminal"`
}

var themeKeys = set("theme", "brand", "background", "text", "heading", "emphasis", "muted", "panel", "rule", "contrast", "faces",
	"framing", "terminal")

func set(s ...string) map[string]bool {
	m := map[string]bool{}
	for _, x := range s {
		m[x] = true
	}
	return m
}

var nameRE = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*$`)

// Load resolves the theme `name` of the workspace at root against its brand. A missing or malformed file warns and
// the defaults stand in; Load returns an error for nothing, since a renderer always has a theme (M8). An empty name
// returns the defaults without a warning.
func Load(root, name string) (*Theme, []Warning) {
	if name == "" {
		return Default(), nil
	}
	var ws []Warning
	rel := func(p string) string {
		if r, err := filepath.Rel(root, p); err == nil {
			return r
		}
		return p
	}
	warn := func(f, format string, args ...any) { ws = append(ws, Warning{rel(f), fmt.Sprintf(format, args...)}) }
	dir := filepath.Join(root, "motifs")
	if !nameRE.MatchString(name) {
		warn(dir, "theme %q is not a plain name; the defaults apply", name)
		return Default(), ws
	}
	tpath := filepath.Join(dir, name+".theme.yaml")
	data, err := os.ReadFile(tpath)
	if err != nil {
		warn(tpath, "the theme file is unreadable (%v); the defaults apply", err)
		return Default(), ws
	}
	var tf themeFile
	if err := yaml.Unmarshal(data, &tf); err != nil {
		warn(tpath, "the theme file is malformed (%s); the defaults apply", strings.TrimPrefix(err.Error(), "yaml: "))
		return Default(), ws
	}
	var raw map[string]any
	_ = yaml.Unmarshal(data, &raw)
	var keys []string
	for k := range raw {
		if !themeKeys[k] {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)
	for _, k := range keys {
		warn(tpath, "unknown field %q ignored", k)
	}
	if tf.Theme != name {
		warn(tpath, "the file's `theme` is %q, not %q", tf.Theme, name)
	}
	t := Default()
	t.Name, t.Brand = name, tf.Brand
	files := []string{tpath}
	brand := Brand{Colours: map[string]Colour{}, Typefaces: map[string]string{}}
	if tf.Brand == "" || !nameRE.MatchString(tf.Brand) {
		warn(tpath, "the theme names no brand; every slot takes its default")
	} else {
		bpath := filepath.Join(dir, tf.Brand+".brand.yaml")
		files = append(files, bpath)
		var bw []Warning
		brand, bw = loadBrand(root, bpath)
		ws = append(ws, bw...)
	}
	slot := func(field, v string, dst *Colour) {
		if v == "" {
			return
		}
		if c, ok := brand.Colours[v]; ok {
			*dst = c
		} else {
			warn(tpath, "`%s` names %q, which brand %q lacks; the default stands", field, v, tf.Brand)
		}
	}
	slot("background", tf.Background, &t.Background)
	slot("text", tf.Text, &t.Text)
	slot("heading", tf.Heading, &t.Heading)
	slot("emphasis", tf.Emphasis, &t.Emphasis)
	slot("muted", tf.Muted, &t.Muted)
	slot("panel", tf.Panel, &t.Panel)
	slot("rule", tf.Rule, &t.Rule)
	slot("terminal.background", tf.Terminal.Background, &t.Terminal.Background)
	slot("terminal.text", tf.Terminal.Text, &t.Terminal.Text)
	slot("terminal.prompt", tf.Terminal.Prompt, &t.Terminal.Prompt)
	if a := tf.Terminal.ANSI; len(a) > 0 {
		if len(a) != 16 {
			warn(tpath, "`terminal.ansi` holds %d colours, not 16; the stock palette stands", len(a))
		} else {
			cur := t.Terminal.ANSI
			ok := true
			for i, n := range a {
				c, has := brand.Colours[n]
				if !has {
					warn(tpath, "`terminal.ansi[%d]` names %q, which brand %q lacks; the stock palette stands", i, n, tf.Brand)
					ok = false
					break
				}
				cur[i] = c
			}
			if ok {
				t.Terminal.ANSI, t.Terminal.CustomANSI = cur, true
			}
		}
	}
	if tf.Contrast != "" {
		if f, ok := Floors[tf.Contrast]; ok {
			t.Contrast, t.Floor = tf.Contrast, f
		} else {
			warn(tpath, "`contrast` is %q, not low, normal or high; %q stands", tf.Contrast, t.Contrast)
		}
	}
	if m := tf.Framing.Margin; m != "" {
		v, err := strconv.ParseFloat(strings.TrimSuffix(m, "%"), 64)
		if err != nil || !strings.HasSuffix(m, "%") || v < 0 || v >= 50 {
			warn(tpath, "`framing.margin` is %q, not a percentage under 50%%; %g%% stands", m, t.Margin*100)
		} else {
			t.Margin = v / 100
		}
	}
	switch tf.Framing.Logo {
	case "":
	case "none", "lockup":
		t.Logo = tf.Framing.Logo
	default:
		warn(tpath, "`framing.logo` is %q, not none or lockup; none stands", tf.Framing.Logo)
	}
	if t.Logo == "lockup" {
		if brand.Lockup == "" {
			warn(tpath, "the theme asks for the lockup, which brand %q does not provide; the card draws without it", tf.Brand)
		} else if _, err := os.Stat(brand.Lockup); err != nil {
			warn(brand.Lockup, "the lockup fails to load; the card draws without it")
		} else {
			t.Lockup = brand.Lockup
		}
	}
	for k, n := range tf.Faces {
		var dst *string
		switch k {
		case "heading":
			dst = &t.Faces.Heading
		case "body":
			dst = &t.Faces.Body
		case "mono":
			dst = &t.Faces.Mono
		default:
			warn(tpath, "unknown field %q in `faces` ignored", k)
			continue
		}
		if f, ok := brand.Typefaces[n]; ok {
			*dst = f
		} else {
			warn(tpath, "`faces.%s` names %q, which brand %q lacks; DejaVu stands", k, n, tf.Brand)
		}
	}
	t.seal(files)
	t.Files = files
	ws = append(ws, t.CheckContrast(rel(tpath))...)
	return t, ws
}

// loadBrand reads a brand file; a colour that fails to parse warns and is left out.
func loadBrand(root, path string) (Brand, []Warning) {
	b := Brand{Colours: map[string]Colour{}, Typefaces: map[string]string{}}
	rel, _ := filepath.Rel(root, path)
	var ws []Warning
	data, err := os.ReadFile(path)
	if err != nil {
		return b, []Warning{{rel, fmt.Sprintf("the brand file is unreadable (%v); every slot takes its default", err)}}
	}
	var bf brandFile
	if err := yaml.Unmarshal(data, &bf); err != nil {
		return b, []Warning{{rel, "the brand file is malformed (" + strings.TrimPrefix(err.Error(), "yaml: ") + "); every slot takes its default"}}
	}
	b.Name = bf.Brand
	for n, v := range bf.Colours {
		if c, ok := ParseColour(v); ok {
			b.Colours[n] = c
		} else {
			ws = append(ws, Warning{rel, fmt.Sprintf("colour %q is %q, not #rrggbb; it is left out", n, v)})
		}
	}
	for n, f := range bf.Typefaces {
		file, licence := f["file"], f["licence"]
		if file == "" || licence == "" {
			ws = append(ws, Warning{rel, fmt.Sprintf("typeface %q needs a `file` and its `licence`; DejaVu stands in", n)})
			continue
		}
		abs := filepath.Join(root, filepath.FromSlash(file))
		if _, err := os.Stat(abs); err != nil {
			ws = append(ws, Warning{rel, fmt.Sprintf("typeface %q: the file %s is missing; DejaVu stands in", n, file)})
			continue
		}
		b.Typefaces[n] = abs
	}
	if l := bf.Logo["lockup"]; l != "" {
		b.LockupName = l
		b.Lockup = filepath.Join(root, filepath.FromSlash(l))
	}
	return b, ws
}

// ThemeOfSeries returns the name that series/<series>.yaml gives its `theme` field (the field of 6d63's series
// schema), or "" when the series or the field is absent.
func ThemeOfSeries(root, series string) string {
	if series == "" || series != filepath.Base(series) {
		return ""
	}
	data, err := os.ReadFile(filepath.Join(root, "series", series+".yaml"))
	if err != nil {
		return ""
	}
	var f struct {
		Theme string `yaml:"theme"`
	}
	if yaml.Unmarshal(data, &f) != nil {
		return ""
	}
	return f.Theme
}

// ForSeries resolves the theme of a piece's series: the series' `theme`, else the defaults.
func ForSeries(root, series string) (*Theme, []Warning) {
	return Load(root, ThemeOfSeries(root, series))
}
