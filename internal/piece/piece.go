// Package piece reads a piece's YAML: the minimum the walking skeleton needs.
package piece

import (
	"fmt"
	"os"
	"regexp"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

// DefaultPad is the pad a scene holds after its narration when nothing states one (M2).
const DefaultPad = 600 * time.Millisecond

// Piece is the part of a piece's YAML that the cut acts on.
type Piece struct {
	Name   string
	Voice  string
	Pad    string
	Scenes []Scene
}

// Scene is one scene. Raw holds the scene's whole content for the cache key.
type Scene struct {
	ID        string
	Form      string
	Narration string
	Voice     string
	Pad       string
	Visual    map[string]any
	Raw       map[string]any
}

var (
	pieceKnown = set("piece", "title", "series", "estimate", "sources", "voice", "pad", "scenes")
	sceneKnown = set("id", "form", "visual", "narration", "voice", "pad", "fidelity")
	// Union of the visual fields the proxy cards read, plus the sketch's `source`.
	visualKnown = set("heading", "subheading", "points", "lines", "steps", "describe", "source")
	cueRe       = regexp.MustCompile(`\[\[[^\]]*\]\]`)
)

func set(keys ...string) map[string]bool {
	m := map[string]bool{}
	for _, k := range keys {
		m[k] = true
	}
	return m
}

// Load parses a piece file. It returns the piece and any warnings; a warning never stops a cut.
func Load(path string) (*Piece, []string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, nil, err
	}
	return Parse(data)
}

// Parse parses piece YAML.
func Parse(data []byte) (*Piece, []string, error) {
	var root map[string]any
	if err := yaml.Unmarshal(data, &root); err != nil {
		return nil, nil, err
	}
	var warns []string
	p := &Piece{}
	p.Name, _ = root["piece"].(string)
	if p.Name == "" {
		return nil, nil, fmt.Errorf("the piece has no `piece` name")
	}
	p.Voice, _ = root["voice"].(string)
	p.Pad, _ = root["pad"].(string)
	warns = append(warns, unknown("piece", root, pieceKnown)...)
	scenes, _ := root["scenes"].([]any)
	if len(scenes) == 0 {
		return nil, nil, fmt.Errorf("the piece has no scenes")
	}
	for i, raw := range scenes {
		m, ok := raw.(map[string]any)
		if !ok {
			return nil, nil, fmt.Errorf("scene %d is not a mapping", i+1)
		}
		s := Scene{Raw: m}
		s.ID, _ = m["id"].(string)
		s.Form, _ = m["form"].(string)
		s.Narration, _ = m["narration"].(string)
		s.Voice, _ = m["voice"].(string)
		s.Pad, _ = m["pad"].(string)
		s.Visual, _ = m["visual"].(map[string]any)
		if s.ID == "" || s.Form == "" {
			return nil, nil, fmt.Errorf("scene %d lacks an id or a form", i+1)
		}
		warns = append(warns, unknown("scene "+s.ID, m, sceneKnown)...)
		warns = append(warns, unknown("scene "+s.ID+" visual", s.Visual, visualKnown)...)
		p.Scenes = append(p.Scenes, s)
	}
	return p, warns, nil
}

func unknown(where string, m map[string]any, known map[string]bool) []string {
	var out []string
	for k := range m {
		if !known[k] {
			out = append(out, fmt.Sprintf("%s: unknown field %q ignored", where, k))
		}
	}
	sortStrings(out)
	return out
}

func sortStrings(s []string) {
	for i := 1; i < len(s); i++ {
		for j := i; j > 0 && s[j] < s[j-1]; j-- {
			s[j], s[j-1] = s[j-1], s[j]
		}
	}
}

// Voice resolves a scene's voice: the scene, then the piece, then the configured default (M7).
// The series level arrives with series files.
func (p *Piece) ResolveVoice(s Scene, configDefault string) string {
	return first(s.Voice, p.Voice, configDefault)
}

// ResolvePad resolves a scene's pad: the scene, then the piece, then the default (M2).
func (p *Piece) ResolvePad(s Scene) (time.Duration, error) {
	for _, v := range []string{s.Pad, p.Pad} {
		if v != "" {
			d, err := time.ParseDuration(v)
			if err != nil || d < 0 {
				return 0, fmt.Errorf("scene %s: pad %q is not a duration such as 0.6s", s.ID, v)
			}
			return d, nil
		}
	}
	return DefaultPad, nil
}

func first(vs ...string) string {
	for _, v := range vs {
		if v != "" {
			return v
		}
	}
	return ""
}

// Speech returns the narration as the synthesiser hears it: cue markers removed, whitespace collapsed (M3).
func Speech(narration string) string {
	return strings.Join(strings.Fields(cueRe.ReplaceAllString(narration, "")), " ")
}

// Caption returns the narration as the caption strip shows it: cues kept as literal markers (M3).
func Caption(narration string) string {
	return strings.Join(strings.Fields(narration), " ")
}
