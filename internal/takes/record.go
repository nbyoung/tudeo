package takes

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/nbyoung/tudeo/internal/piece"
	"github.com/nbyoung/tudeo/internal/yamlx"
	"gopkg.in/yaml.v3"
)

// Entry is one scene's binding and decisions (M3, M5).
type Entry struct {
	Scene   string
	Take    string    // the bound file's name; "" for a scene whose synthetic voice is accepted
	Text    string    // Speech of the words the take stands for, or of the words --accept accepted
	Pinned  bool      // --use chose the attempt
	Rebound bool      // --rebind kept the take after its words changed
	Final   bool      // --accept raised the narration to final
	Voice   string    // for an accepted synthetic scene, the voice accepted; "" otherwise
	Pos     piece.Pos // the entry's position in the record, for warnings
}

// Record is pieces/<piece>.takes.yaml.
type Record struct {
	File    string
	Piece   string
	Entries []Entry
}

// RecordPath returns the record beside the piece file: <piece file's directory>/<piece>.takes.yaml.
func RecordPath(p *piece.Piece) string {
	return filepath.Join(filepath.Dir(p.File), p.Name+".takes.yaml")
}

// FormatError says that the record's YAML is malformed or no mapping; a read error is any other error.
type FormatError struct{ File, Msg string }

func (e *FormatError) Error() string { return e.File + ": " + e.Msg }

const recordHeader = "# Written by `tudeo voice`; commit it with the piece. The takes stay outside Git, in the takes directory.\n"

// LoadRecord reads the record through yaml.Node, keeping positions. A missing file gives an empty record. Malformed
// YAML, or a top level that is no mapping, is a *FormatError. An unknown field, a field of the wrong shape, an entry
// that breaks a rule of D4's table, or a `piece` that differs from the piece's name, is a warning, and the entry or
// field is ignored; a record of another piece is ignored whole.
func LoadRecord(p *piece.Piece) (*Record, []piece.Warning, error) {
	path := RecordPath(p)
	r := &Record{File: path, Piece: p.Name}
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return r, nil, nil
	} else if err != nil {
		return nil, nil, err
	}
	doc, issues := yamlx.Decode(path, data)
	if doc == nil {
		msg := "the file is empty"
		if len(issues) > 0 {
			msg = issues[0].Msg
		}
		if len(bytes.TrimSpace(data)) == 0 {
			return r, nil, nil
		}
		return nil, nil, &FormatError{File: path, Msg: msg}
	}
	var warns []piece.Warning
	warn := func(n *yaml.Node, format string, args ...any) {
		warns = append(warns, piece.Warning{File: path, Pos: piece.Pos{Line: n.Line, Col: n.Column}, Msg: fmt.Sprintf(format, args...)})
	}
	for _, is := range issues {
		warns = append(warns, piece.Warning{File: path, Pos: piece.Pos(is.Pos), Msg: is.Msg})
	}
	var scenes *yaml.Node
	for _, f := range yamlx.Fields(doc.Root) {
		switch f.Key.Value {
		case "piece":
			if f.Value.Kind != yaml.ScalarNode || f.Value.Value != p.Name {
				warn(f.Value, "the record belongs to piece %q, not %q; it is ignored", scalarText(f.Value), p.Name)
				return r, warns, nil
			}
		case "scenes":
			scenes = f.Value
		default:
			warn(f.Key, "unknown field %q is ignored", f.Key.Value)
		}
	}
	if yamlx.Value(doc.Root, "piece") == nil {
		warn(doc.Root, "the record names no `piece`; it is ignored")
		return r, warns, nil
	}
	if scenes == nil {
		return r, warns, nil
	}
	if scenes.Kind != yaml.MappingNode {
		warn(scenes, "`scenes` is not a mapping from scene ids to entries; it is ignored")
		return r, warns, nil
	}
	have := map[string]bool{}
	for _, s := range p.Scenes {
		have[s.ID] = true
	}
	for _, f := range yamlx.Fields(scenes) {
		id := f.Key.Value
		if e, ok := readEntry(id, f, warn); ok {
			if !have[id] {
				warn(f.Key, "the piece has no scene %q; `tudeo voice` drops the entry", id)
			}
			r.Entries = append(r.Entries, e)
		}
	}
	return r, warns, nil
}

func scalarText(n *yaml.Node) string {
	if n.Kind == yaml.ScalarNode {
		return n.Value
	}
	return "?"
}

// readEntry reads one entry and checks it against D4's table.
func readEntry(id string, f yamlx.Field, warn func(*yaml.Node, string, ...any)) (Entry, bool) {
	e := Entry{Scene: id, Pos: piece.Pos{Line: f.Key.Line, Col: f.Key.Column}}
	if f.Value.Kind != yaml.MappingNode {
		warn(f.Key, "the entry for scene %q is not a mapping; it is ignored", id)
		return e, false
	}
	ok := true
	var hasTake, hasText, hasVoice, hasFinal bool
	text := func(n *yaml.Node, what string) (string, bool) {
		if n.Kind != yaml.ScalarNode || n.ShortTag() != "!!str" {
			warn(n, "%s of scene %q is not text; the entry is ignored", what, id)
			return "", false
		}
		return n.Value, true
	}
	flag := func(n *yaml.Node, what string) (bool, bool) {
		var b bool
		if n.Kind != yaml.ScalarNode || n.ShortTag() != "!!bool" || n.Decode(&b) != nil {
			warn(n, "%s of scene %q is not true or false; the entry is ignored", what, id)
			return false, false
		}
		return b, true
	}
	for _, fld := range yamlx.Fields(f.Value) {
		var good bool
		switch fld.Key.Value {
		case "take":
			if e.Take, good = text(fld.Value, "`take`"); good {
				hasTake = true
				m := nameRe.FindStringSubmatch(e.Take)
				if m == nil || m[1] != id || strings.ContainsAny(e.Take, `/\`) {
					warn(fld.Value, "the take %q is not named <%s>.<n>.<ext>; the entry is ignored", e.Take, id)
					good = false
				}
			}
		case "text":
			if e.Text, good = text(fld.Value, "`text`"); good {
				hasText = true
			}
		case "voice":
			if e.Voice, good = text(fld.Value, "`voice`"); good {
				hasVoice = true
			}
		case "pinned":
			e.Pinned, good = flag(fld.Value, "`pinned`")
		case "rebound":
			e.Rebound, good = flag(fld.Value, "`rebound`")
		case "final":
			if e.Final, good = flag(fld.Value, "`final`"); good {
				hasFinal = true
			}
		default:
			warn(fld.Key, "unknown field %q of scene %q is ignored", fld.Key.Value, id)
			continue
		}
		ok = ok && good
	}
	rule := func(bad bool, msg string) {
		if ok && bad {
			warn(f.Key, "the entry for scene %q %s; it is ignored", id, msg)
			ok = false
		}
	}
	rule((e.Pinned || e.Rebound) && !hasTake, "marks `pinned` or `rebound` without a `take`")
	rule(hasVoice && (!e.Final || hasTake), "names a `voice` without `final: true` or beside a `take`")
	rule(e.Final && !hasTake && !hasVoice, "is final without a `take` or a `voice`")
	rule((hasTake || hasFinal) && !hasText, "needs `text`")
	rule(hasText && !hasTake && !hasFinal, "has `text` without a `take` or `final`")
	return e, ok
}

// Entry returns the scene's entry.
func (r *Record) Entry(scene string) (Entry, bool) {
	for _, e := range r.Entries {
		if e.Scene == scene {
			return e, true
		}
	}
	return Entry{}, false
}

// Save writes the record through a .part file and a rename: the header comment, `piece`, then `scenes` in the piece's
// scene order, each entry's fields in the order of D4's table, false marks omitted.
func (r *Record) Save(p *piece.Piece) error {
	root := &yaml.Node{Kind: yaml.MappingNode}
	add := func(m *yaml.Node, key string, v *yaml.Node) {
		m.Content = append(m.Content, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: key}, v)
	}
	str := func(s string) *yaml.Node { return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: s} }
	yes := &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!bool", Value: "true"}
	add(root, "piece", str(p.Name))
	scenes := &yaml.Node{Kind: yaml.MappingNode}
	for _, s := range p.Scenes {
		e, ok := r.Entry(s.ID)
		if !ok {
			continue
		}
		m := &yaml.Node{Kind: yaml.MappingNode}
		if e.Take != "" {
			add(m, "take", str(e.Take))
		}
		if e.Text != "" {
			add(m, "text", str(e.Text))
		}
		if e.Pinned {
			add(m, "pinned", yes)
		}
		if e.Rebound {
			add(m, "rebound", yes)
		}
		if e.Final {
			add(m, "final", yes)
		}
		if e.Voice != "" {
			add(m, "voice", str(e.Voice))
		}
		if len(m.Content) > 0 {
			add(scenes, s.ID, m)
		}
	}
	if len(scenes.Content) > 0 {
		add(root, "scenes", scenes)
	}
	var buf bytes.Buffer
	buf.WriteString(recordHeader)
	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(2)
	if err := enc.Encode(root); err != nil {
		return err
	}
	if err := enc.Close(); err != nil {
		return err
	}
	return writeAtomic(RecordPath(p), buf.Bytes())
}

// writeAtomic writes through a .part name and a rename.
func writeAtomic(path string, data []byte) error {
	part := path + ".part"
	if err := os.WriteFile(part, data, 0o644); err != nil {
		return err
	}
	if err := os.Rename(part, path); err != nil {
		os.Remove(part)
		return err
	}
	return nil
}
