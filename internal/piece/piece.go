// Package piece reads a piece's YAML into positioned scenes and warnings, and resolves the settings a cut needs.
package piece

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/nbyoung/tudeo/internal/yamlx"
	"gopkg.in/yaml.v3"
)

// DefaultPad is the pad a scene holds after its narration when nothing states one (M2).
const DefaultPad = 600 * time.Millisecond

// Pos is a position in a file, counted from 1.
type Pos struct{ Line, Col int }

// Warning is a problem that does not stop a cut. Its text names the file, the line and the column.
type Warning struct {
	File string
	Pos
	Msg string
}

// String returns `<file>:<line>:<column>: warning: <message>`.
func (w Warning) String() string {
	return fmt.Sprintf("%s:%d:%d: warning: %s", w.File, w.Line, w.Col, w.Msg)
}

// Piece is a parsed piece file.
type Piece struct {
	File      string // the path the piece was read from, as given
	Name      string
	Series    string // the `series` field, or ""
	SeriesPos Pos
	Voice     string
	Media     string // the `media` field: a directory beneath the machine's media root (S6), or ""
	Pad       string // a valid duration, or ""
	Scenes    []Scene
	Pos       Pos
	// Ignored lists the instance location, such as "/scenes/2/fidelity", of every field that the decoder does not act on:
	// an unknown field, and a field of the wrong shape, which the decoder drops or replaces with its default. It serves
	// the agreement of the decoder with the schemas (D13); a scene's visual block is the schemas' alone.
	Ignored []string
}

// Scene is one scene.
type Scene struct {
	ID        string
	Form      string
	Fidelity  string // the field as written, "" when absent or invalid
	Narration string
	Voice     string
	Pad       string         // a valid duration, or ""
	Visual    map[string]any // the visual block as YAML decodes it; nil when absent
	Pos       Pos            // the scene's mapping
	NarrPos   Pos            // the narration's value, or the scene when absent

	visual *yaml.Node
}

var (
	cueRe = regexp.MustCompile(`\[\[[^\]]*\]\]`)

	// The shapes of the piece schema's definitions (schemas/1/common.schema.yaml); T5 and T6 keep them equal.
	nameRe     = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,62}$`)
	durationRe = regexp.MustCompile(`^([0-9]+(\.[0-9]+)?(ms|s|m|h))+$`)
	commitRe   = regexp.MustCompile(`^[0-9a-f]{7,40}$`)
	pathRe     = regexp.MustCompile(`^[^/#*?\[][^#*?\[]*$`)
	citeRe     = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*:[^/#*?\[][^#*?\[]*(#.*)?$`)
	promptRe   = regexp.MustCompile(`^[a-z]+/[0-9]+$`)

	forms = map[string]bool{"text": true, "terminal-static": true, "terminal-interactive": true, "vector": true,
		"screen-capture": true, "photograph": true, "video": true}
	rungs = map[string]bool{"proxy": true, "sketch": true, "rendered": true, "final": true}
)

// Load reads and parses a piece file.
func Load(path string) (*Piece, []Warning, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, nil, err
	}
	return Parse(data, path)
}

// Error is an error of fcb6 D12 at a position: a file that cannot be read as a piece, or a scene that cannot be
// told apart. Loc is the instance location of the value that the error rejects.
type Error struct {
	Pos
	Msg   string
	Loc   []string // the instance location, such as ["scenes", "2"]
	Whole bool     // the error rejects the whole value at Loc, so nothing inside it is reported
}

// Errors is every error of a piece, in document order. A piece with an error is no piece: the decoder returns none,
// and the cut prints every error before it stops (D12).
type Errors struct {
	File string
	List []Error
}

// Error returns one `file:line:col: message` line per error.
func (e *Errors) Error() string {
	var lines []string
	for _, x := range e.List {
		lines = append(lines, fmt.Sprintf("%s:%d:%d: %s", e.File, x.Line, x.Col, x.Msg))
	}
	return strings.Join(lines, "\n")
}

type parser struct {
	file    string
	warns   []Warning
	errs    []Error
	ignored []string
}

func (ps *parser) warn(n *yaml.Node, format string, args ...any) {
	ps.warns = append(ps.warns, Warning{File: ps.file, Pos: pos(n), Msg: fmt.Sprintf(format, args...)})
}

func (ps *parser) errorf(n *yaml.Node, loc []string, whole bool, format string, args ...any) {
	ps.errs = append(ps.errs, Error{Pos: pos(n), Msg: fmt.Sprintf(format, args...), Loc: loc, Whole: whole})
}

// ignore records the location of a field that the decoder does not act on.
func (ps *parser) ignore(loc []string) {
	ps.ignored = append(ps.ignored, "/"+strings.Join(loc, "/"))
}

func pos(n *yaml.Node) Pos {
	if n == nil {
		return Pos{1, 1}
	}
	return Pos{n.Line, n.Column}
}

func at(loc []string, more ...string) []string {
	return append(append([]string(nil), loc...), more...)
}

// Parse decodes a piece. It returns every error of fcb6 D12 and the warning that no schema can state, and records in
// Ignored the instance location of every field it does not act on, read without effect or dropped as invalid, for the
// agreement test (T5). It reads every field the piece schema names, and nothing else (D13).
func Parse(data []byte, file string) (*Piece, []Warning, error) {
	ps := &parser{file: file}
	doc, issues := yamlx.Decode(file, data)
	for _, is := range issues {
		if is.Fatal {
			ps.errs = append(ps.errs, Error{Pos: Pos(is.Pos), Msg: is.Msg, Whole: true})
			continue
		}
		ps.warns = append(ps.warns, Warning{File: file, Pos: Pos(is.Pos), Msg: is.Msg})
	}
	if doc == nil {
		return nil, ps.warns, &Errors{File: file, List: ps.errs}
	}
	root := doc.Root
	p := &Piece{File: file, Pos: pos(root)}
	base := filepath.Base(file)
	p.Name = strings.TrimSuffix(base, filepath.Ext(base))
	var scenesKey, scenesVal *yaml.Node
	for _, f := range yamlx.Fields(root) {
		k, v := f.Key, yamlx.Resolve(f.Value)
		if k.Kind != yaml.ScalarNode {
			continue
		}
		loc := []string{k.Value}
		switch k.Value {
		case "piece":
			switch {
			case isString(v) && (strings.ContainsAny(v.Value, `/\`) || strings.HasPrefix(v.Value, ".")):
				ps.errorf(v, loc, false, "the piece name %q holds a path separator or starts with a dot", v.Value)
				ps.ignore(loc)
			case ps.name(v, loc):
				p.Name = v.Value
			}
		case "series":
			if ps.name(v, loc) {
				p.Series, p.SeriesPos = v.Value, pos(v)
			}
		case "voice":
			if ps.voice(v, loc) {
				p.Voice = v.Value
			}
		case "media":
			if ps.name(v, loc) {
				p.Media = v.Value
			}
		case "pad":
			if ps.duration(v, loc) {
				p.Pad = v.Value
			}
		case "title":
			ps.text(v, loc)
		case "estimate":
			ps.duration(v, loc)
		case "prompt":
			ps.match(v, loc, promptRe)
		case "goals":
			ps.goals(v, loc)
		case "open":
			ps.texts(v, loc)
		case "sources":
			ps.sources(v, loc)
		case "scenes":
			scenesKey, scenesVal = k, v
		default:
			if !strings.HasPrefix(k.Value, "x-") {
				ps.ignore(loc)
			}
		}
	}
	switch {
	case scenesVal == nil:
		ps.errorf(root, []string{"scenes"}, false, "the piece has no `scenes`")
	case scenesVal.Kind != yaml.SequenceNode:
		ps.errorf(scenesVal, []string{"scenes"}, true, "`scenes` is not a list")
		ps.ignore([]string{"scenes"})
	case len(scenesVal.Content) == 0:
		ps.errorf(scenesKey, []string{"scenes"}, false, "`scenes` is empty")
	default:
		seen := map[string]Pos{}
		for i, sn := range scenesVal.Content {
			s, ok := ps.scene(sn, []string{"scenes", strconv.Itoa(i)})
			if !ok {
				continue
			}
			if first, dup := seen[s.ID]; dup {
				idn := yamlx.Value(yamlx.Resolve(sn), "id")
				ps.errorf(idn, []string{"scenes", strconv.Itoa(i), "id"}, false, "scene id %q repeats the scene at %s:%d:%d", s.ID, file, first.Line, first.Col)
				continue
			}
			seen[s.ID] = s.Pos
			p.Scenes = append(p.Scenes, s)
		}
	}
	sort.SliceStable(ps.warns, func(i, j int) bool {
		a, b := ps.warns[i], ps.warns[j]
		return a.Line < b.Line || a.Line == b.Line && a.Col < b.Col
	})
	sort.SliceStable(ps.errs, func(i, j int) bool {
		a, b := ps.errs[i], ps.errs[j]
		return a.Line < b.Line || a.Line == b.Line && a.Col < b.Col
	})
	if len(ps.errs) > 0 {
		return nil, ps.warns, &Errors{File: file, List: ps.errs}
	}
	p.Ignored = ps.ignored
	return p, ps.warns, nil
}

// isString reports whether a node is a scalar that YAML reads as text: not a number, a Boolean or null.
func isString(n *yaml.Node) bool {
	if n.Kind != yaml.ScalarNode {
		return false
	}
	switch n.ShortTag() {
	case "!!int", "!!float", "!!bool", "!!null":
		return false
	}
	return true
}

// match checks a string against a definition's pattern.
func (ps *parser) match(n *yaml.Node, loc []string, re *regexp.Regexp) bool {
	if isString(n) && re.MatchString(n.Value) {
		return true
	}
	ps.ignore(loc)
	return false
}

func (ps *parser) name(n *yaml.Node, loc []string) bool { return ps.match(n, loc, nameRe) }

func (ps *parser) duration(n *yaml.Node, loc []string) bool {
	if !ps.match(n, loc, durationRe) {
		return false
	}
	if _, err := time.ParseDuration(n.Value); err != nil {
		ps.ignore(loc)
		return false
	}
	return true
}

func (ps *parser) voice(n *yaml.Node, loc []string) bool {
	if isString(n) && n.Value != "" {
		return true
	}
	ps.ignore(loc)
	return false
}

// text accepts any scalar but null: the cut reads a number or a Boolean as its text (fcb6 D4).
func (ps *parser) text(n *yaml.Node, loc []string) bool {
	if n.Kind == yaml.ScalarNode && n.ShortTag() != "!!null" {
		return true
	}
	ps.ignore(loc)
	return false
}

func (ps *parser) texts(n *yaml.Node, loc []string) {
	if n.Kind != yaml.SequenceNode {
		ps.ignore(loc)
		return
	}
	for i, c := range n.Content {
		ps.text(yamlx.Resolve(c), at(loc, strconv.Itoa(i)))
	}
}

func (ps *parser) goals(n *yaml.Node, loc []string) {
	if n.Kind != yaml.MappingNode {
		ps.ignore(loc)
		return
	}
	for _, f := range yamlx.Fields(n) {
		k, v := f.Key, yamlx.Resolve(f.Value)
		l := at(loc, k.Value)
		switch k.Value {
		case "aim":
			ps.text(v, l)
		case "takeaways", "show", "avoid":
			ps.texts(v, l)
		case "read":
			ps.list(v, l, func(c *yaml.Node, cl []string) { ps.match(c, cl, citeRe) })
		default:
			ps.ignore(l)
		}
	}
}

func (ps *parser) list(n *yaml.Node, loc []string, each func(*yaml.Node, []string)) {
	if n.Kind != yaml.SequenceNode {
		ps.ignore(loc)
		return
	}
	for i, c := range n.Content {
		each(yamlx.Resolve(c), at(loc, strconv.Itoa(i)))
	}
}

func (ps *parser) sources(n *yaml.Node, loc []string) {
	ps.list(n, loc, func(s *yaml.Node, sl []string) {
		if s.Kind != yaml.MappingNode {
			ps.ignore(sl)
			return
		}
		for _, f := range yamlx.Fields(s) {
			k, v := f.Key, yamlx.Resolve(f.Value)
			l := at(sl, k.Value)
			switch k.Value {
			case "id":
				ps.name(v, l)
			case "url":
				if !isString(v) {
					ps.ignore(l)
				}
			case "commit":
				ps.match(v, l, commitRe)
			case "paths":
				ps.list(v, l, func(c *yaml.Node, cl []string) { ps.match(c, cl, pathRe) })
			default:
				ps.ignore(l)
			}
		}
	})
}

// scene reads one scene. A scene that is no mapping, or has no id, is an error and skipped, so that parsing goes on.
func (ps *parser) scene(n *yaml.Node, loc []string) (Scene, bool) {
	n = yamlx.Resolve(n)
	if n.Kind != yaml.MappingNode {
		ps.errorf(n, loc, true, "a scene is not a mapping")
		return Scene{}, false
	}
	s := Scene{Pos: pos(n), NarrPos: pos(n)}
	var id *yaml.Node
	for _, f := range yamlx.Fields(n) {
		k, v := f.Key, yamlx.Resolve(f.Value)
		if k.Kind != yaml.ScalarNode {
			continue
		}
		l := at(loc, k.Value)
		switch k.Value {
		case "id":
			id = v
			if v.Kind == yaml.ScalarNode {
				s.ID = v.Value
			}
			if v.Kind == yaml.ScalarNode && v.Value != "" && !(isString(v) && nameRe.MatchString(v.Value)) {
				ps.ignore(l)
			}
		case "form":
			if isString(v) && forms[v.Value] {
				s.Form = v.Value
			} else {
				ps.ignore(l)
				if isString(v) {
					s.Form = v.Value
				}
			}
		case "fidelity":
			if isString(v) && rungs[v.Value] {
				s.Fidelity = v.Value
			} else {
				ps.ignore(l)
			}
		case "prompt":
			ps.match(v, l, promptRe)
		case "narration":
			if ps.text(v, l) {
				s.Narration = v.Value
				s.NarrPos = pos(v)
			}
		case "voice":
			if ps.voice(v, l) {
				s.Voice = v.Value
			}
		case "pad":
			if ps.duration(v, l) {
				s.Pad = v.Value
			}
		case "cites":
			ps.list(v, l, func(c *yaml.Node, cl []string) { ps.match(c, cl, citeRe) })
		case "visual":
			if v.Kind != yaml.MappingNode {
				ps.ignore(l)
				break
			}
			s.visual = v
			if err := v.Decode(&s.Visual); err != nil {
				ps.ignore(l)
				s.visual, s.Visual = nil, nil
			}
		default:
			ps.ignore(l)
		}
	}
	if id == nil || id.Kind != yaml.ScalarNode || id.Value == "" {
		ps.errorf(n, loc, true, "a scene has no `id`")
		return s, false
	}
	if len(strings.Fields(Speech(s.Narration))) == 0 {
		ps.warn(nodeOr(yamlx.Value(n, "narration"), n), "scene %s: no narration to speak; it is silent and holds for its pad", s.ID)
	}
	return s, true
}

func nodeOr(n, def *yaml.Node) *yaml.Node {
	if n == nil {
		return def
	}
	return n
}

func parsePad(s string) (time.Duration, error) {
	d, err := time.ParseDuration(s)
	if err == nil && d < 0 {
		err = errors.New("negative")
	}
	return d, err
}

// ResolveVoice resolves a scene's voice: the scene, then the piece, then the series, then the configured
// default (M7). An empty result means no voice.
func (p *Piece) ResolveVoice(s Scene, series, configDefault string) string {
	for _, v := range []string{s.Voice, p.Voice, series, configDefault} {
		if v != "" {
			return v
		}
	}
	return ""
}

// ResolvePad resolves a scene's pad: the scene, then the piece, then the default (M2). The parser already
// dropped an invalid pad with a warning, so the next level applies.
func (p *Piece) ResolvePad(s Scene) time.Duration {
	for _, v := range []string{s.Pad, p.Pad} {
		if v != "" {
			if d, err := parsePad(v); err == nil {
				return d
			}
		}
	}
	return DefaultPad
}

// Speech returns the narration as the synthesiser hears it: cue markers removed, whitespace collapsed (M3).
func Speech(narration string) string {
	return strings.Join(strings.Fields(cueRe.ReplaceAllString(narration, "")), " ")
}

// Fold returns the narration's spoken words for comparison (043c M4). It takes Speech, maps the typographic
// apostrophes U+2018, U+2019 and U+02BC to U+0027 (Q1), lower-cases each word with strings.ToLower, strips from both
// edges of each word every rune that is neither a letter nor a digit (unicode.IsLetter, unicode.IsDigit), drops a
// word that nothing remains of, and joins the words with single spaces. Inner punctuation stays: "don't", "v0.5.0"
// and "dot-tableaux" keep theirs. The take binding and the audit's scene digest compare narration through Fold alone.
func Fold(narration string) string {
	apostrophes := strings.NewReplacer("\u2018", "'", "\u2019", "'", "\u02bc", "'")
	var words []string
	for _, w := range strings.Fields(apostrophes.Replace(Speech(narration))) {
		w = strings.TrimFunc(strings.ToLower(w), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
		if w != "" {
			words = append(words, w)
		}
	}
	return strings.Join(words, " ")
}

// FoldDigest returns the first 8 hexadecimal digits of the SHA-256 of Fold(narration): the stamp that the recording
// script and tudeo voice print beside a scene's words, so the author can match a printed script to its binding.
func FoldDigest(narration string) string {
	return fmt.Sprintf("%x", sha256.Sum256([]byte(Fold(narration))))[:8]
}

// VisualPos returns the position, in the piece file, of a field of the scene's visual block, named by a path such
// as "steps[1].pause". It falls back to the nearest enclosing node, and to the scene itself.
func (s Scene) VisualPos(path string) Pos {
	n := s.visual
	if n == nil {
		return s.Pos
	}
	segs := splitPath(path)
	for i, seg := range segs {
		var next *yaml.Node
		if idx, err := strconv.Atoi(seg); err == nil && n.Kind == yaml.SequenceNode {
			if idx >= 0 && idx < len(n.Content) {
				next = n.Content[idx]
			}
		} else if n.Kind == yaml.MappingNode {
			for _, f := range mapping(n) {
				if f.key.Value == seg {
					if i == len(segs)-1 {
						return pos(f.key) // the key serves an unknown field
					}
					next = f.val
				}
			}
		}
		if next == nil {
			break
		}
		n = next
	}
	return pos(n)
}

// splitPath turns "steps[1].pause" into steps, 1, pause.
func splitPath(path string) []string {
	var segs []string
	for _, part := range strings.Split(path, ".") {
		for part != "" {
			i := strings.Index(part, "[")
			if i < 0 {
				segs = append(segs, part)
				break
			}
			if i > 0 {
				segs = append(segs, part[:i])
			}
			j := strings.Index(part, "]")
			if j < 0 {
				break
			}
			segs = append(segs, part[i+1:j])
			part = part[j+1:]
		}
	}
	return segs
}

// CueRe returns the expression that matches a `[[cue]]` marker.
func CueRe() *regexp.Regexp { return cueRe }

type field struct{ key, val *yaml.Node }

// mapping returns a mapping's effective entries, merge keys applied.
func mapping(n *yaml.Node) []field {
	var fs []field
	for _, f := range yamlx.Fields(n) {
		fs = append(fs, field{f.Key, yamlx.Resolve(f.Value)})
	}
	return fs
}
