// Package theme: the prototype's loader, which the resolver of D10 replaces (a214 steps 2 and 4).
package theme

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"
)

// Warning is a problem with a motif file that does not stop a cut. File is the file, relative to the workspace.
type Warning struct{ File, Msg string }

func (w Warning) String() string { return w.File + ": " + w.Msg }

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
				t.Terminal.ANSI, t.Terminal.Stock = cur, false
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
	t.seal()
	for _, p := range t.Pairs() {
		if !passes(p.Ratio, t.Floor) {
			ws = append(ws, Warning{rel(tpath), fmt.Sprintf("%s on %s has contrast %.2f:1, below the %s floor of %g:1", p.Text, p.Ground, p.Ratio, t.Contrast, t.Floor)})
		}
	}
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
