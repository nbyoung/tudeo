// Package piece reads a piece's YAML into positioned scenes and warnings, and resolves the settings a cut needs.
package piece

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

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
	Pad       string // a valid duration, or ""
	Captions  Captions
	Scenes    []Scene
	Pos       Pos
}

// Scene is one scene.
type Scene struct {
	ID        string
	Form      string
	Fidelity  string // the field as written, "" when absent or invalid
	Narration string
	Voice     string
	Pad       string // a valid duration, or ""
	Captions  Captions
	Visual    map[string]any // the visual block as YAML decodes it; nil when absent
	Pos       Pos            // the scene's mapping
	NarrPos   Pos            // the narration's value, or the scene when absent

	visual *yaml.Node
}

var (
	pieceKnown = set("piece", "title", "series", "estimate", "sources", "voice", "pad", "captions", "scenes")
	sceneKnown = set("id", "form", "visual", "narration", "voice", "pad", "fidelity", "captions")
	forms      = set("text", "terminal-static", "terminal-interactive", "vector", "screen-capture", "photograph", "video")
	rungs      = set("proxy", "sketch", "rendered", "final")
	cueRe      = regexp.MustCompile(`\[\[[^\]]*\]\]`)
)

func set(keys ...string) map[string]bool {
	m := map[string]bool{}
	for _, k := range keys {
		m[k] = true
	}
	return m
}

// Load reads and parses a piece file.
func Load(path string) (*Piece, []Warning, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, nil, err
	}
	return Parse(data, path)
}

type parser struct {
	file  string
	warns []Warning
}

func (ps *parser) warn(n *yaml.Node, format string, args ...any) {
	ps.warns = append(ps.warns, Warning{File: ps.file, Pos: pos(n), Msg: fmt.Sprintf(format, args...)})
}

func (ps *parser) errorf(n *yaml.Node, format string, args ...any) error {
	p := pos(n)
	return fmt.Errorf("%s:%d:%d: %s", ps.file, p.Line, p.Col, fmt.Sprintf(format, args...))
}

func pos(n *yaml.Node) Pos {
	if n == nil {
		return Pos{1, 1}
	}
	return Pos{n.Line, n.Column}
}

// Parse parses piece YAML; file names it in positions. A warning never stops a cut; an error leaves no piece.
func Parse(data []byte, file string) (*Piece, []Warning, error) {
	ps := &parser{file: file}
	var doc yaml.Node
	if err := yaml.NewDecoder(bytes.NewReader(data)).Decode(&doc); err != nil {
		if errors.Is(err, io.EOF) {
			return nil, nil, fmt.Errorf("%s:1:1: the file is empty, not a mapping", file)
		}
		return nil, nil, fmt.Errorf("%s: %w", file, err)
	}
	root := doc.Content[0]
	if root.Kind != yaml.MappingNode {
		return nil, nil, ps.errorf(root, "the piece is not a mapping")
	}
	p := &Piece{File: file, Pos: pos(root)}
	fields := mapping(root)
	var scenesKey, scenesVal *yaml.Node
	for _, f := range fields {
		k, v := f.key, f.val
		if !pieceKnown[k.Value] {
			ps.warn(k, "unknown field %q ignored", k.Value)
			continue
		}
		switch k.Value {
		case "piece":
			p.Name = ps.text(v, k.Value)
		case "series":
			p.Series = ps.text(v, k.Value)
			p.SeriesPos = pos(v)
		case "voice":
			p.Voice = ps.text(v, k.Value)
		case "pad":
			p.Pad = ps.pad(v)
		case "captions":
			p.Captions = ps.captions(v)
		case "scenes":
			scenesKey, scenesVal = k, v
		}
	}
	switch {
	case p.Name == "":
		base := filepath.Base(file)
		p.Name = strings.TrimSuffix(base, filepath.Ext(base))
		ps.warn(root, "the piece has no `piece` name; %q names the cut", p.Name)
	case strings.ContainsAny(p.Name, `/\`) || strings.HasPrefix(p.Name, "."):
		return nil, nil, ps.errorf(valueOf(root, "piece"), "the piece name %q holds a path separator or starts with a dot", p.Name)
	}
	if scenesVal == nil {
		return nil, nil, ps.errorf(root, "the piece has no `scenes`")
	}
	if scenesVal.Kind != yaml.SequenceNode {
		return nil, nil, ps.errorf(scenesVal, "`scenes` is not a list")
	}
	if len(scenesVal.Content) == 0 {
		return nil, nil, ps.errorf(scenesKey, "`scenes` is empty")
	}
	seen := map[string]Pos{}
	for _, sn := range scenesVal.Content {
		s, err := ps.scene(sn)
		if err != nil {
			return nil, nil, err
		}
		if first, dup := seen[s.ID]; dup {
			return nil, nil, ps.errorf(sn, "scene id %q repeats the scene at %s:%d:%d", s.ID, file, first.Line, first.Col)
		}
		seen[s.ID] = s.Pos
		p.Scenes = append(p.Scenes, s)
	}
	sort.SliceStable(ps.warns, func(i, j int) bool {
		a, b := ps.warns[i], ps.warns[j]
		return a.Line < b.Line || a.Line == b.Line && a.Col < b.Col
	})
	return p, ps.warns, nil
}

type field struct{ key, val *yaml.Node }

func mapping(n *yaml.Node) []field {
	var fs []field
	for i := 0; i+1 < len(n.Content); i += 2 {
		fs = append(fs, field{n.Content[i], n.Content[i+1]})
	}
	return fs
}

func valueOf(n *yaml.Node, key string) *yaml.Node {
	for _, f := range mapping(n) {
		if f.key.Value == key {
			return f.val
		}
	}
	return n
}

func (ps *parser) scene(n *yaml.Node) (Scene, error) {
	if n.Kind != yaml.MappingNode {
		return Scene{}, ps.errorf(n, "a scene is not a mapping")
	}
	s := Scene{Pos: pos(n), NarrPos: pos(n)}
	var id *yaml.Node
	for _, f := range mapping(n) {
		k, v := f.key, f.val
		if !sceneKnown[k.Value] {
			ps.warn(k, "unknown field %q ignored", k.Value)
			continue
		}
		switch k.Value {
		case "id":
			id = v
			if v.Kind == yaml.ScalarNode {
				s.ID = v.Value
			}
		case "form":
			s.Form = ps.text(v, k.Value)
		case "fidelity":
			s.Fidelity = ps.text(v, k.Value)
			if s.Fidelity != "" && !rungs[s.Fidelity] {
				ps.warn(v, "fidelity %q is not proxy, sketch, rendered or final; proxy applies", s.Fidelity)
				s.Fidelity = ""
			}
		case "narration":
			s.Narration = ps.text(v, k.Value)
			s.NarrPos = pos(v)
		case "voice":
			s.Voice = ps.text(v, k.Value)
		case "pad":
			s.Pad = ps.pad(v)
		case "captions":
			s.Captions = ps.captions(v)
		case "visual":
			switch {
			case isNull(v):
			case v.Kind != yaml.MappingNode:
				ps.warn(v, "`visual` is not a mapping; it is ignored")
			default:
				s.visual = v
				if err := v.Decode(&s.Visual); err != nil {
					ps.warn(v, "`visual` does not decode (%v); it is ignored", err)
					s.visual, s.Visual = nil, nil
				}
			}
		}
	}
	if id == nil || id.Kind != yaml.ScalarNode || id.Value == "" {
		return s, ps.errorf(n, "a scene has no `id`")
	}
	switch {
	case s.Form == "":
		ps.warn(n, "scene %q has no `form`; the generic proxy card shows it", s.ID)
	case !forms[s.Form]:
		ps.warn(valueOf(n, "form"), "scene %q: %q is not a known form; the generic proxy card shows it", s.ID, s.Form)
	}
	if len(strings.Fields(Speech(s.Narration))) == 0 {
		ps.warn(narrNode(n), "scene %q has no narration to speak; it is silent and holds for its pad", s.ID)
	}
	return s, nil
}

func narrNode(n *yaml.Node) *yaml.Node { return valueOf(n, "narration") }

func isNull(n *yaml.Node) bool { return n.Kind == yaml.ScalarNode && n.Tag == "!!null" }

// text returns a scalar's text; a mapping or a list warns and reads as empty.
func (ps *parser) text(n *yaml.Node, name string) string {
	switch {
	case isNull(n):
		return ""
	case n.Kind != yaml.ScalarNode:
		ps.warn(n, "`%s` is not text; it is ignored", name)
		return ""
	}
	return n.Value
}

func (ps *parser) pad(n *yaml.Node) string {
	s := ps.text(n, "pad")
	if s == "" {
		return ""
	}
	if _, err := parsePad(s); err != nil {
		ps.warn(n, "pad %q is not a non-negative duration such as 0.6s; the next level's pad applies", s)
		return ""
	}
	return s
}

func (ps *parser) captions(n *yaml.Node) Captions {
	s := ps.text(n, "captions")
	c, err := ParseCaptions(s)
	if err != nil {
		ps.warn(n, "captions %q is not auto, on or off; the next level's setting applies", s)
		return CaptionsUnset
	}
	return c
}

func parsePad(s string) (time.Duration, error) {
	d, err := time.ParseDuration(s)
	if err == nil && d < 0 {
		err = errors.New("negative")
	}
	return d, err
}

// Captions is a burned-in caption mode.
type Captions int

const (
	CaptionsUnset Captions = iota // the field is absent; the next level applies
	CaptionsAuto                  // a caption while the narration is synthetic
	CaptionsOn                    // a caption always
	CaptionsOff                   // no caption
)

// ParseCaptions reads a `captions` field or the --captions flag; "" means CaptionsUnset.
func ParseCaptions(s string) (Captions, error) {
	switch s {
	case "":
		return CaptionsUnset, nil
	case "auto":
		return CaptionsAuto, nil
	case "on":
		return CaptionsOn, nil
	case "off":
		return CaptionsOff, nil
	}
	return CaptionsUnset, fmt.Errorf("captions %q is not auto, on or off", s)
}

// String returns the setting's spelling; "" for CaptionsUnset.
func (c Captions) String() string {
	return [...]string{"", "auto", "on", "off"}[c]
}

// ResolveCaptions returns the scene's mode: the override, then the scene, then the piece, then the series,
// then CaptionsAuto.
func (p *Piece) ResolveCaptions(s Scene, series, override Captions) Captions {
	for _, c := range []Captions{override, s.Captions, p.Captions, series} {
		if c != CaptionsUnset {
			return c
		}
	}
	return CaptionsAuto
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

// Caption returns the narration as the caption strip shows it: cues kept as literal markers (M3).
func Caption(narration string) string {
	return strings.Join(strings.Fields(narration), " ")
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
