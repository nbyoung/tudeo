package audit

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

// Record is `pieces/<piece>.audit.yaml`: the latest audit and the id counter (M4).
type Record struct {
	Piece    string        `yaml:"piece"`
	Next     int           `yaml:"next"`
	Audit    RecordedAudit `yaml:"audit"`
	Scenes   []SceneDigest `yaml:"scenes"`
	Findings []Finding     `yaml:"findings"`
	Notes    string        `yaml:"notes,omitempty"`
}

// RecordedAudit is the audit's date, recorder and the commits it read.
type RecordedAudit struct {
	Date     string           `yaml:"date"`
	Brief    string           `yaml:"brief"`
	Recorder string           `yaml:"recorder"`
	Model    string           `yaml:"model"`
	Sources  []RecordedSource `yaml:"sources"`
}

// RecordedSource is a source as the audit read it.
type RecordedSource struct {
	ID    string   `yaml:"id"`
	URL   string   `yaml:"url"`
	Trunk string   `yaml:"trunk"`
	Paths []string `yaml:"paths"`
	Cited string   `yaml:"cited"`
	Read  string   `yaml:"read"`
}

// Finding is one recorded finding. The author edits Disposition.
type Finding struct {
	ID          string   `yaml:"id"`
	Where       []string `yaml:"where,flow"`
	Kind        string   `yaml:"kind"`
	Claim       string   `yaml:"claim"`
	Evidence    []string `yaml:"evidence,omitempty"`
	Note        string   `yaml:"note,omitempty"`
	Suggestion  string   `yaml:"suggestion,omitempty"`
	Disposition string   `yaml:"disposition"`
}

// LoadRecord reads a record file.
func LoadRecord(file string) (*Record, error) {
	b, err := os.ReadFile(file)
	if err != nil {
		return nil, err
	}
	var r Record
	if err := yaml.Unmarshal(b, &r); err != nil {
		return nil, fmt.Errorf("%s: %w", file, err)
	}
	return &r, nil
}

type problems struct {
	file string
	list []string
}

func (p *problems) at(n *yaml.Node, format string, args ...any) {
	line, col := 1, 1
	if n != nil {
		line, col = n.Line, n.Column
	}
	p.list = append(p.list, fmt.Sprintf("%s:%d:%d: %s", p.file, line, col, fmt.Sprintf(format, args...)))
}

func (p *problems) err() error {
	if len(p.list) == 0 {
		return nil
	}
	return errors.New(strings.Join(p.list, "\n"))
}

func mapping(p *problems, n *yaml.Node, what string, known ...string) map[string]*yaml.Node {
	if n.Kind != yaml.MappingNode {
		p.at(n, "%s is not a mapping", what)
		return nil
	}
	ok := map[string]bool{}
	for _, k := range known {
		ok[k] = true
	}
	m := map[string]*yaml.Node{}
	for i := 0; i+1 < len(n.Content); i += 2 {
		k := n.Content[i]
		if !ok[k.Value] {
			p.at(k, "unknown field %q in %s (known: %s)", k.Value, what, strings.Join(known, ", "))
			continue
		}
		m[k.Value] = n.Content[i+1]
	}
	return m
}

func scalar(p *problems, m map[string]*yaml.Node, parent *yaml.Node, key string, required bool) (string, *yaml.Node) {
	n, ok := m[key]
	if !ok {
		if required {
			p.at(parent, "missing %q", key)
		}
		return "", parent
	}
	if n.Kind != yaml.ScalarNode || strings.TrimSpace(n.Value) == "" {
		p.at(n, "%q is not a non-empty string", key)
		return "", n
	}
	return n.Value, n
}

func stringList(p *problems, n *yaml.Node, what string) []string {
	if n.Kind == yaml.ScalarNode {
		return []string{n.Value}
	}
	if n.Kind != yaml.SequenceNode {
		p.at(n, "%s is neither a string nor a list of strings", what)
		return nil
	}
	var out []string
	for _, c := range n.Content {
		if c.Kind != yaml.ScalarNode {
			p.at(c, "%s holds a non-string", what)
			continue
		}
		out = append(out, c.Value)
	}
	return out
}

var linesRe = regexp.MustCompile(`^(\d+)(?:-(\d+))?$`)

func prefixOf(full, given string) bool {
	given = strings.ToLower(given)
	return len(given) >= 7 && strings.HasPrefix(full, given)
}

// parseFindings validates the findings file against the brief's state and returns its findings, notes and model.
func parseFindings(data []byte, file string, st *State) (fs []Finding, notes, model string, err error) {
	p := &problems{file: file}
	var doc yaml.Node
	if err := yaml.Unmarshal(data, &doc); err != nil {
		return nil, "", "", fmt.Errorf("%s: %w", file, err)
	}
	if doc.Kind != yaml.DocumentNode || len(doc.Content) == 0 {
		return nil, "", "", fmt.Errorf("%s:1:1: the file is empty", file)
	}
	top := doc.Content[0]
	m := mapping(p, top, "the findings file", "piece", "brief", "model", "sources", "findings", "notes")
	if m == nil {
		return nil, "", "", p.err()
	}
	if v, n := scalar(p, m, top, "piece", true); v != "" && v != st.Piece {
		p.at(n, "the findings are for the piece %q, not %q", v, st.Piece)
	}
	if v, n := scalar(p, m, top, "brief", true); v != "" && v != st.Brief {
		p.at(n, "the findings are for the brief %s, and the latest brief is %s", v, st.Brief)
	}
	model, _ = scalar(p, m, top, "model", true)
	byID := map[string]*Resolved{}
	for i := range st.Sources {
		byID[st.Sources[i].ID] = &st.Sources[i]
	}
	if sn, ok := m["sources"]; ok {
		seen := map[string]bool{}
		if sn.Kind != yaml.SequenceNode {
			p.at(sn, "sources is not a list")
		} else {
			for _, e := range sn.Content {
				em := mapping(p, e, "a source", "id", "cited", "read", "paths")
				if em == nil {
					continue
				}
				id, idn := scalar(p, em, e, "id", true)
				r := byID[id]
				if id != "" && r == nil {
					p.at(idn, "the brief has no source %q", id)
					continue
				}
				seen[id] = true
				if r == nil {
					continue
				}
				if v, n := scalar(p, em, e, "cited", true); v != "" && !prefixOf(r.Cited, v) {
					p.at(n, "source %s was cited at %s, not %s", id, r.Cited[:12], v)
				}
				if v, n := scalar(p, em, e, "read", true); v != "" && !prefixOf(r.Read, v) {
					p.at(n, "the brief gave source %s at the tip %s, not %s", id, r.Read[:12], v)
				}
				if pn, ok := em["paths"]; !ok {
					p.at(e, "missing \"paths\"")
				} else {
					read := map[string]bool{}
					for _, x := range stringList(p, pn, "paths") {
						read[x] = true
					}
					for _, x := range r.Paths {
						if !read[x] {
							p.at(pn, "source %s: the path %s is not listed as read in full", id, x)
						}
					}
				}
			}
		}
		for _, r := range st.Sources {
			if !seen[r.ID] {
				p.at(sn, "the header omits the source %q", r.ID)
			}
		}
	}
	scenes := map[string]bool{}
	for _, s := range st.Scenes {
		scenes[s.ID] = true
	}
	fn, ok := m["findings"]
	switch {
	case !ok:
	case fn.Kind != yaml.SequenceNode:
		p.at(fn, "findings is not a list")
	default:
		for _, e := range fn.Content {
			fm := mapping(p, e, "a finding", "where", "kind", "claim", "evidence", "note", "suggestion")
			if fm == nil {
				continue
			}
			f := Finding{Disposition: "open"}
			if wn, ok := fm["where"]; !ok {
				p.at(e, "missing \"where\"")
			} else {
				f.Where = stringList(p, wn, "where")
				if len(f.Where) == 0 {
					p.at(wn, "where names no scene")
				}
				for _, w := range f.Where {
					if !scenes[w] {
						p.at(wn, "where names the scene %q, which the piece lacks", w)
					}
				}
			}
			kind, kn := scalar(p, fm, e, "kind", true)
			valid := false
			for _, k := range Kinds {
				valid = valid || k == kind
			}
			if kind != "" && !valid {
				p.at(kn, "kind %q is none of %s", kind, strings.Join(Kinds, ", "))
			}
			f.Kind = kind
			f.Claim, _ = scalar(p, fm, e, "claim", true)
			f.Note, _ = scalar(p, fm, e, "note", false)
			f.Suggestion, _ = scalar(p, fm, e, "suggestion", false)
			needs := valid && kind != "unsupported" && kind != "uncited"
			if en, ok := fm["evidence"]; ok {
				f.Evidence = evidence(p, en, byID)
				if needs && en.Kind == yaml.SequenceNode && len(en.Content) == 0 {
					p.at(en, "a %s finding needs evidence", kind)
				}
			} else if needs {
				p.at(e, "a %s finding needs evidence", kind)
			}
			fs = append(fs, f)
		}
	}
	if nn, ok := m["notes"]; ok {
		if nn.Kind != yaml.ScalarNode {
			p.at(nn, "notes is not a string")
		}
		notes = strings.TrimSpace(nn.Value)
	}
	if err := p.err(); err != nil {
		return nil, "", "", err
	}
	return fs, notes, model, nil
}

// evidence validates a finding's evidence and returns each item as `<source> <commit> <path>:<lines>`.
func evidence(p *problems, n *yaml.Node, byID map[string]*Resolved) []string {
	if n.Kind != yaml.SequenceNode {
		p.at(n, "evidence is not a list")
		return nil
	}
	var out []string
	for _, e := range n.Content {
		em := mapping(p, e, "an evidence item", "source", "commit", "path", "lines")
		if em == nil {
			continue
		}
		id, idn := scalar(p, em, e, "source", true)
		cm, cn := scalar(p, em, e, "commit", true)
		pth, pn := scalar(p, em, e, "path", true)
		ln, lnn := scalar(p, em, e, "lines", true)
		if lnn != nil && lnn.Kind == yaml.ScalarNode && ln == "" {
			ln = lnn.Value
		}
		r := byID[id]
		if id == "" || cm == "" || pth == "" || ln == "" {
			continue
		}
		if r == nil {
			p.at(idn, "the brief has no source %q", id)
			continue
		}
		commit, tip := "", false
		switch {
		case prefixOf(r.Read, cm):
			commit, tip = r.Read, true
		case prefixOf(r.Cited, cm):
			commit = r.Cited
		default:
			p.at(cn, "commit %s is neither the cited commit %s nor the tip %s", cm, r.Cited[:12], r.Read[:12])
			continue
		}
		var fi *FileInfo
		for i := range r.Files {
			if r.Files[i].Path == pth {
				fi = &r.Files[i]
			}
		}
		if fi == nil {
			p.at(pn, "source %s has no path %s in the brief", id, pth)
			continue
		}
		total := fi.CitedLines
		if tip {
			total = fi.TipLines
		}
		if total < 0 {
			p.at(pn, "%s does not exist at %s", pth, commit[:12])
			continue
		}
		g := linesRe.FindStringSubmatch(ln)
		if g == nil {
			p.at(lnn, "lines %q is not a range such as 12-18", ln)
			continue
		}
		a, _ := strconv.Atoi(g[1])
		z := a
		if g[2] != "" {
			z, _ = strconv.Atoi(g[2])
		}
		if a < 1 || z < a || z > total {
			p.at(lnn, "lines %s lie outside %s at %s, which has %d lines", ln, pth, commit[:12], total)
			continue
		}
		out = append(out, fmt.Sprintf("%s %s %s:%s", id, commit[:12], pth, ln))
	}
	return out
}

// RecordResult says what --record wrote and what the author may paste.
type RecordResult struct {
	File      string
	Count     int
	Citations []string // lines for the piece's `sources`, one per source whose citation differs from the tip read (M8)
}

// RecordFindings validates the findings file against the latest brief and writes `pieces/<piece>.audit.yaml`. It never edits
// the piece.
func RecordFindings(o Options, findingsFile string) (*RecordResult, error) {
	st, err := loadState(o.Dir())
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(findingsFile)
	if err != nil {
		return nil, err
	}
	fs, notes, model, err := parseFindings(data, findingsFile, st)
	if err != nil {
		return nil, err
	}
	p, err := LoadPiece(filepath.Join(o.Root, o.PieceRel))
	if err != nil {
		return nil, err
	}
	if st.Piece != o.stem() {
		return nil, fmt.Errorf("the latest brief is for %s", st.Piece)
	}
	next := 1
	if old, err := LoadRecord(o.RecordFile()); err == nil && old.Next > 0 {
		next = old.Next
	}
	rec := Record{Piece: st.Piece, Notes: notes}
	now := o.Now
	if now.IsZero() {
		now = time.Now()
	}
	rec.Audit = RecordedAudit{Date: now.UTC().Format("2006-01-02"), Brief: st.Brief, Recorder: recorder(o.Root), Model: model}
	res := &RecordResult{File: o.RecordFile(), Count: len(fs)}
	cited := map[string]Source{}
	for _, s := range p.Sources {
		cited[s.ID] = s
	}
	for _, r := range st.Sources {
		rec.Audit.Sources = append(rec.Audit.Sources, RecordedSource{ID: r.ID, URL: r.URL, Trunk: r.Trunk,
			Paths: r.Paths, Cited: r.Cited, Read: r.Read})
		if r.Cited != r.Read {
			res.Citations = append(res.Citations, fmt.Sprintf("{ id: %s, url: %s, commit: %s, paths: [%s] }",
				r.ID, r.URL, r.Read, strings.Join(cited[r.ID].Paths, ", ")))
		}
	}
	rec.Scenes = st.Scenes
	for _, f := range fs {
		f.ID = fmt.Sprintf("F%d", next)
		next++
		rec.Findings = append(rec.Findings, f)
	}
	rec.Next = next
	var buf bytes.Buffer
	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(2)
	if err := enc.Encode(&rec); err != nil {
		return nil, err
	}
	out := buf.Bytes()
	head := "# tudeo audit --record wrote this file; it holds the latest audit only, and Git keeps the earlier ones.\n" +
		"# The author sets each finding's disposition (open, fixed, dismissed with a reason); tudeo writes every other field.\n"
	if err := os.MkdirAll(filepath.Dir(res.File), 0o755); err != nil {
		return nil, err
	}
	return res, os.WriteFile(res.File, append([]byte(head), out...), 0o644)
}

func recorder(root string) string {
	out, err := exec.Command("git", "-C", root, "config", "user.email").Output()
	if err != nil || strings.TrimSpace(string(out)) == "" {
		return "unknown"
	}
	return strings.TrimSpace(string(out))
}
