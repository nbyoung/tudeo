package audit

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/nbyoung/tudeo/internal/lang"
	"github.com/nbyoung/tudeo/internal/yamlx"
)

// Record is pieces/<piece>.audit.yaml: the latest audit and the id counter (D9). The fields are in the order that
// the file writes them.
type Record struct {
	Piece    string     `yaml:"piece"`
	Next     int        `yaml:"next"`
	Audit    Audit      `yaml:"audit"`
	Findings []Finding  `yaml:"findings"`
	Previous []Previous `yaml:"previous,omitempty"`
	Notes    string     `yaml:"notes,omitempty"`
}

// Audit is what the latest audit read.
type Audit struct {
	Date    string         `yaml:"date"`
	Brief   string         `yaml:"brief"`
	Prompt  string         `yaml:"prompt"`
	Model   string         `yaml:"model"`
	Sources []RecordSource `yaml:"sources,omitempty"`
	Scenes  []SceneHash    `yaml:"scenes,omitempty"`
}

// RecordSource is a source as the audit read it.
type RecordSource struct {
	ID    string      `yaml:"id"`
	URL   string      `yaml:"url"`
	Ref   string      `yaml:"ref"`
	Cited string      `yaml:"cited,omitempty"`
	Read  string      `yaml:"read"`
	Paths []PathState `yaml:"paths,omitempty"`
}

// PathState is a source's path with its object at the read commit; Object is "" when the commit lacks it.
type PathState struct {
	Path   string `yaml:"path"`
	Object string `yaml:"object,omitempty"`
	Unread bool   `yaml:"unread,omitempty"`
}

// Finding is one finding that stands. The author edits Disposition and Reason.
type Finding struct {
	ID          string     `yaml:"id"`
	Where       []string   `yaml:"where,flow"`
	Kind        string     `yaml:"kind"`
	Claim       string     `yaml:"claim"`
	Evidence    []Evidence `yaml:"evidence,omitempty"`
	Missing     string     `yaml:"missing,omitempty"`
	Note        string     `yaml:"note,omitempty"`
	Suggestion  string     `yaml:"suggestion,omitempty"`
	Disposition string     `yaml:"disposition,omitempty"`
	Reason      string     `yaml:"reason,omitempty"`
}

// Evidence is a passage of an exported file.
type Evidence struct {
	Source string `yaml:"source"`
	Commit string `yaml:"commit"`
	Path   string `yaml:"path"`
	Lines  string `yaml:"lines"`
}

// MarshalYAML writes an evidence item on one line.
func (e Evidence) MarshalYAML() (any, error) {
	type plain Evidence
	var n yaml.Node
	if err := n.Encode(plain(e)); err != nil {
		return nil, err
	}
	n.Style = yaml.FlowStyle
	return &n, nil
}

// Previous is this audit's answer to one finding of the record before it (D10).
type Previous struct {
	ID          string   `yaml:"id"`
	Answer      string   `yaml:"answer"`
	Reason      string   `yaml:"reason,omitempty"`
	Cause       []string `yaml:"cause,omitempty,flow"`
	Disposition string   `yaml:"disposition,omitempty"`
	By          string   `yaml:"by,omitempty"`
}

const recordHeader = "# Written by tudeo audit --record; commit it beside the piece. Set each finding's disposition here: open, fixed,\n" +
	"# or dismissed with a reason. Tudeo copies dispositions forward and writes none.\n"

// encode writes the record with its header comment.
func (r *Record) encode() ([]byte, error) {
	var b bytes.Buffer
	b.WriteString(recordHeader)
	enc := yaml.NewEncoder(&b)
	enc.SetIndent(2)
	if err := enc.Encode(r); err != nil {
		return nil, err
	}
	if err := enc.Close(); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}

func (r *Record) finding(id string) *Finding {
	if r == nil {
		return nil
	}
	for i := range r.Findings {
		if r.Findings[i].ID == id {
			return &r.Findings[i]
		}
	}
	return nil
}

func (r *Record) previous(id string) *Previous {
	if r == nil {
		return nil
	}
	for i := range r.Previous {
		if r.Previous[i].ID == id {
			return &r.Previous[i]
		}
	}
	return nil
}

func (r *Record) source(id string) *RecordSource {
	if r == nil {
		return nil
	}
	for i := range r.Audit.Sources {
		if r.Audit.Sources[i].ID == id {
			return &r.Audit.Sources[i]
		}
	}
	return nil
}

// number returns the number of an id such as F7.
func number(id string) int {
	n, _ := strconv.Atoi(strings.TrimPrefix(id, "F"))
	return n
}

// parseRecord reads a record's bytes, with the schema's findings on it as warnings.
func parseRecord(file string, data []byte) (*Record, []lang.Finding, error) {
	doc, issues := yamlx.Decode(file, data)
	if doc == nil {
		msg := "the file is empty"
		if len(issues) > 0 {
			msg = fmt.Sprintf("line %d: %s", issues[len(issues)-1].Line, issues[len(issues)-1].Msg)
		}
		return nil, nil, errors.New(msg)
	}
	found := lang.Validate(file, "audit", doc)
	var r Record
	if err := doc.Root.Decode(&r); err != nil {
		return nil, found, errors.New(firstLine(err))
	}
	if r.Piece == "" || r.Audit.Brief == "" {
		return nil, found, errors.New("it states no `piece` or no `audit`")
	}
	return &r, found, nil
}

// LoadRecord reads a record, with the schema's findings on it as warnings (D9). A missing record gives nil and no
// error.
func LoadRecord(file string) (*Record, []lang.Finding, error) {
	data, err := os.ReadFile(file)
	if os.IsNotExist(err) {
		return nil, nil, nil
	}
	if err != nil {
		return nil, nil, err
	}
	return parseRecord(file, data)
}

// RecordError is a record that composing, recording and the status cannot use: it is malformed, or names another
// piece.
type RecordError struct {
	Piece, File, Reason string
}

func (e *RecordError) Error() string { return e.File + ": " + e.Reason }

// readRecord loads the record of a piece for composing and recording, where a malformed record, or one of another
// piece, is an error that names it.
func readRecord(file, piece string) (*Record, []byte, error) {
	data, err := os.ReadFile(file)
	if os.IsNotExist(err) {
		return nil, nil, nil
	}
	if err != nil {
		return nil, nil, err
	}
	r, _, err := parseRecord(file, data)
	if err != nil {
		return nil, nil, &RecordError{piece, file, "the record cannot be read: " + err.Error()}
	}
	if r.Piece != piece {
		return nil, nil, &RecordError{piece, file, fmt.Sprintf("the record names the piece %q, not %q", r.Piece, piece)}
	}
	return r, data, nil
}
