package audit

import (
	"fmt"
	"slices"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/nbyoung/tudeo/internal/lang"
	"github.com/nbyoung/tudeo/internal/piece"
	"github.com/nbyoung/tudeo/internal/yamlx"
)

// Rejected is a findings file that records nothing: each finding of it, errors among them, at its line (D8).
type Rejected struct{ Findings []lang.Finding }

func (r *Rejected) Error() string {
	n := 0
	for _, f := range r.Findings {
		if f.Sev == lang.Error {
			n++
		}
	}
	return plural(n, "error") + "; nothing was recorded"
}

// The parts of a findings file that --record reads, after it validates.
type findingsDoc struct {
	Model    string         `yaml:"model"`
	Sources  []headerSource `yaml:"sources"`
	Findings []newFinding   `yaml:"findings"`
	Previous []answer       `yaml:"previous"`
	Notes    string         `yaml:"notes"`
}

type headerSource struct {
	ID    string   `yaml:"id"`
	Paths []string `yaml:"paths"`
}

type newFinding struct {
	Where      any        `yaml:"where"`
	Kind       string     `yaml:"kind"`
	Claim      string     `yaml:"claim"`
	Evidence   []Evidence `yaml:"evidence"`
	Missing    string     `yaml:"missing"`
	Note       string     `yaml:"note"`
	Suggestion string     `yaml:"suggestion"`
	Replaces   []string   `yaml:"replaces"`
}

func (f newFinding) where() []string {
	switch t := f.Where.(type) {
	case string:
		return []string{t}
	case []any:
		var out []string
		for _, x := range t {
			out = append(out, fmt.Sprint(x))
		}
		return out
	}
	return nil
}

type answer struct {
	ID         string     `yaml:"id"`
	Answer     string     `yaml:"answer"`
	Claim      string     `yaml:"claim"`
	Evidence   []Evidence `yaml:"evidence"`
	Note       string     `yaml:"note"`
	Suggestion string     `yaml:"suggestion"`
	Reason     string     `yaml:"reason"`
}

// checker checks a findings file against the brief.
type checker struct {
	file     string
	dir      string // the audit directory, as the command names it
	st       *state
	baseline *Record
	scenes   comparison // the baseline's scenes against the brief's, for a renamed scene
	folds    map[string]string
	out      []lang.Finding
	read     map[string][]string // source → the paths its header lists
}

func (c *checker) add(n *yaml.Node, sev lang.Severity, format string, args ...any) {
	line, col := 1, 1
	if n != nil {
		line, col = n.Line, n.Column
	}
	c.out = append(c.out, lang.Finding{File: c.file, Line: line, Col: col, Sev: sev, Msg: fmt.Sprintf(format, args...)})
}

func (c *checker) errorf(n *yaml.Node, format string, args ...any) {
	c.add(n, lang.Error, format, args...)
}
func (c *checker) warnf(n *yaml.Node, format string, args ...any) {
	c.add(n, lang.Warning, format, args...)
}

// check validates data against the findings schema and the brief, collecting every problem (D8).
func (c *checker) check(data []byte) (*findingsDoc, []lang.Finding) {
	doc, issues := yamlx.Decode(c.file, data)
	for _, is := range issues {
		sev := lang.Warning
		if is.Fatal {
			sev = lang.Error
		}
		c.out = append(c.out, lang.Finding{File: c.file, Line: is.Line, Col: is.Col, Sev: sev, Msg: is.Msg})
	}
	if doc == nil {
		return nil, c.done()
	}
	for _, f := range lang.Validate(c.file, "findings", doc) {
		f.Sev = lang.Error // every violation is an error: the file exists only to be recorded
		f.Msg = strings.TrimSuffix(strings.TrimSuffix(f.Msg, "; it is ignored"), " ignored")
		c.out = append(c.out, f)
	}
	root := doc.Root
	if n := yamlx.Value(root, "piece"); n != nil && n.Kind == yaml.ScalarNode && n.Value != c.st.Piece {
		c.errorf(n, "the findings are for the piece %q, not %q", n.Value, c.st.Piece)
	}
	if n := yamlx.Value(root, "brief"); n != nil && n.Kind == yaml.ScalarNode && n.Value != c.st.Brief {
		c.errorf(n, "brief %s is not the brief in %s (%s); compose again or record that brief's findings", n.Value, c.dir, c.st.Brief)
	}
	c.header(root)
	answered := c.answers(root)
	c.findings(root, answered)
	var f findingsDoc
	if !c.failed() {
		if err := root.Decode(&f); err != nil {
			c.errorf(root, "%s", firstLine(err))
		}
	}
	return &f, c.done()
}

func (c *checker) failed() bool {
	return slices.ContainsFunc(c.out, func(f lang.Finding) bool { return f.Sev == lang.Error })
}

func (c *checker) done() []lang.Finding {
	sort.SliceStable(c.out, func(i, j int) bool {
		a, b := c.out[i], c.out[j]
		switch {
		case a.File != b.File:
			return a.File < b.File
		case a.Line != b.Line:
			return a.Line < b.Line
		case a.Col != b.Col:
			return a.Col < b.Col
		case a.Sev != b.Sev:
			return a.Sev < b.Sev
		}
		return a.Msg < b.Msg
	})
	return c.out
}

func scalarNode(m *yaml.Node, key string) *yaml.Node {
	if v := yamlx.Value(m, key); v != nil && v.Kind == yaml.ScalarNode {
		return v
	}
	return nil
}

// header checks `sources` and records the paths that each lists as read.
func (c *checker) header(root *yaml.Node) {
	c.read = map[string][]string{}
	sn := yamlx.Value(root, "sources")
	if sn == nil || sn.Kind != yaml.SequenceNode {
		return
	}
	seen := map[string]bool{}
	for _, e := range yamlx.Items(sn) {
		idn := scalarNode(e, "id")
		if idn == nil {
			continue
		}
		s := c.st.source(idn.Value)
		if s == nil {
			c.errorf(idn, "the brief has no source %q", idn.Value)
			continue
		}
		if seen[s.ID] {
			c.errorf(idn, "source %s is listed twice", s.ID)
			continue
		}
		seen[s.ID] = true
		cn := scalarNode(e, "cited")
		switch {
		case s.Cited == "" && cn != nil:
			c.errorf(cn, "the brief gives source %s one commit, so it has no `cited`", s.ID)
		case s.Cited != "" && cn == nil:
			c.errorf(e, "source %s: missing `cited`, the brief's cited commit %s", s.ID, short(s.Cited))
		case cn != nil && !prefixOf(s.Cited, cn.Value):
			c.errorf(cn, "source %s: %s is not the brief's cited commit %s, of which it needs at least 7 digits", s.ID, cn.Value, short(s.Cited))
		}
		if rn := scalarNode(e, "read"); rn != nil && !prefixOf(s.Read, rn.Value) {
			c.errorf(rn, "source %s: %s is not the brief's read commit %s, of which it needs at least 7 digits", s.ID, rn.Value, short(s.Read))
		}
		pn := yamlx.Value(e, "paths")
		if pn == nil || pn.Kind != yaml.SequenceNode {
			continue
		}
		var listed []string
		for _, x := range yamlx.Items(pn) {
			if x.Kind != yaml.ScalarNode {
				continue
			}
			p := strings.TrimSuffix(x.Value, "/")
			if !s.exported(p) {
				c.errorf(x, "source %s: the brief exported no %s", s.ID, x.Value)
				continue
			}
			listed = append(listed, p)
		}
		c.read[s.ID] = listed
		for _, p := range s.unreadFiles(listed) {
			c.warnf(pn, "%s %s is not listed as read", s.ID, p)
		}
	}
	for _, s := range c.st.Sources {
		if !seen[s.ID] {
			c.errorf(sn, "the header omits the source %q", s.ID)
		}
	}
}

// exported reports whether p is a file the brief exported or skipped, or one of the source's paths.
func (s stateSource) exported(p string) bool {
	for _, f := range s.Files {
		if f.Path == p {
			return true
		}
	}
	return slices.ContainsFunc(s.Paths, func(x PathState) bool { return x.Path == p })
}

// unreadFiles returns the files that the brief wrote and no listed path covers, in the order of the export.
func (s stateSource) unreadFiles(listed []string) []string {
	var out []string
	for _, f := range s.Files {
		if f.Skipped != "" || slices.Contains(out, f.Path) || slices.ContainsFunc(listed, func(d string) bool { return covers(d, f.Path) }) {
			continue
		}
		out = append(out, f.Path)
	}
	return out
}

func prefixOf(full, given string) bool {
	given = strings.ToLower(given)
	return full != "" && len(given) >= 7 && strings.HasPrefix(full, given)
}

// evidence checks the evidence items of a list and returns, per item that names one, the source and whether it cites
// the cited or the read commit of a source with two.
func (c *checker) evidence(n *yaml.Node) (atCited, atRead bool) {
	if n == nil || n.Kind != yaml.SequenceNode {
		return false, false
	}
	for _, e := range yamlx.Items(n) {
		sn, cn, pn, ln := scalarNode(e, "source"), scalarNode(e, "commit"), scalarNode(e, "path"), scalarNode(e, "lines")
		if sn == nil || cn == nil || pn == nil || ln == nil {
			continue
		}
		s := c.st.source(sn.Value)
		if s == nil {
			c.errorf(sn, "the brief has no source %q", sn.Value)
			continue
		}
		var matches []string
		for _, x := range s.commits() {
			if prefixOf(x, cn.Value) {
				matches = append(matches, x)
			}
		}
		if len(matches) != 1 {
			names := make([]string, 0, 2)
			for _, x := range s.commits() {
				names = append(names, short(x))
			}
			what := "is no commit of this brief for"
			if len(matches) > 1 {
				what = "names two commits of this brief for"
			}
			c.errorf(cn, "commit %s %s %s, which has %s; give at least 7 digits of one", cn.Value, what, s.ID, strings.Join(names, " and "))
			continue
		}
		commit := matches[0]
		if s.Cited != "" {
			atCited = atCited || commit == s.Cited
			atRead = atRead || commit == s.Read
		}
		f := s.file(commit, pn.Value)
		if f == nil || f.Skipped != "" {
			c.errorf(pn, "source %s: %s was not exported at %s", s.ID, pn.Value, short(commit))
			continue
		}
		if !slices.ContainsFunc(c.read[s.ID], func(d string) bool { return covers(d, pn.Value) }) {
			c.errorf(pn, "source %s: the header does not list %s as read, and evidence rests on what was read", s.ID, pn.Value)
		}
		a, b, ok := parseLines(ln.Value)
		if ok && (a < 1 || b < a || b > f.Lines) {
			c.errorf(ln, "lines %s lie outside %s at %s, which has %s", ln.Value, pn.Value, short(commit), plural(f.Lines, "line"))
		}
	}
	return atCited, atRead
}

// kindRule checks the rule of D7 that needs the brief: changed and tip-only need evidence at the cited or the read
// commit of a source with two commits. The schema states the rest.
func (c *checker) kindRule(n *yaml.Node, kind string, atCited, atRead bool) {
	switch {
	case kind == "changed" && !atCited:
		c.errorf(n, "a changed finding needs evidence at the cited commit of a source that the brief gives at two commits")
	case kind == "tip-only" && !atRead:
		c.errorf(n, "a tip-only finding needs evidence at the read commit of a source that the brief gives at two commits")
	}
}

func (c *checker) quoteWarning(n *yaml.Node, claim string, where []string) {
	for _, w := range where {
		if _, ok := c.folds[w]; ok && !quotes(c.folds[w], claim) {
			c.warnf(n, "the claim does not quote scene %s; Tudeo cannot tell later whether it still reads so", w)
		}
	}
}

// answers checks `previous` against the baseline and returns each id's answer.
func (c *checker) answers(root *yaml.Node) map[string]string {
	answered := map[string]string{}
	pn := yamlx.Value(root, "previous")
	for _, e := range yamlx.Items(pn) {
		idn := scalarNode(e, "id")
		if idn == nil {
			continue
		}
		f := c.baseline.finding(idn.Value)
		if f == nil {
			c.errorf(idn, "no earlier finding has the id %s", idn.Value)
			continue
		}
		if _, dup := answered[f.ID]; dup {
			c.errorf(idn, "%s has two answers", f.ID)
			continue
		}
		a := scalarNode(e, "answer")
		if a == nil {
			answered[f.ID] = ""
			continue
		}
		answered[f.ID] = a.Value
		if a.Value != "stands" {
			continue
		}
		atCited, atRead := c.evidence(yamlx.Value(e, "evidence"))
		ev := yamlx.Items(yamlx.Value(e, "evidence"))
		switch {
		case f.Kind == "unsupported" && len(ev) > 0:
			c.errorf(yamlx.Value(e, "evidence"), "%s is unsupported, so it takes no evidence", f.ID)
		case (f.Kind == "contradicted" || f.Kind == "imprecise" || f.Kind == "changed" || f.Kind == "tip-only") && len(ev) == 0:
			c.errorf(e, "%s stands as %s, which needs evidence at this brief's commits", f.ID, f.Kind)
		default:
			c.kindRule(e, f.Kind, atCited, atRead)
		}
		if cn := scalarNode(e, "claim"); cn != nil {
			c.quoteWarning(cn, cn.Value, c.scenes.rename(f.Where))
		}
	}
	if c.baseline != nil {
		at := pn
		if at == nil {
			at = root
		}
		for _, f := range c.baseline.Findings {
			if _, ok := answered[f.ID]; !ok {
				c.errorf(at, "%s has no answer in `previous`", f.ID)
			}
		}
	}
	return answered
}

// findings checks the new findings, their `replaces` and the answers that need one.
func (c *checker) findings(root *yaml.Node, answered map[string]string) {
	brief := map[string]bool{}
	for _, s := range c.st.Scenes {
		brief[s.ID] = true
	}
	replaced := map[string]bool{}
	for _, e := range yamlx.Items(yamlx.Value(root, "findings")) {
		if e.Kind != yaml.MappingNode {
			continue
		}
		var where []string
		wn := yamlx.Value(e, "where")
		if wn != nil {
			switch wn.Kind {
			case yaml.ScalarNode:
				where = []string{wn.Value}
				if !brief[wn.Value] {
					c.errorf(wn, "the brief has no scene %q", wn.Value)
				}
			case yaml.SequenceNode:
				for _, x := range yamlx.Items(wn) {
					where = append(where, x.Value)
					if x.Kind == yaml.ScalarNode && !brief[x.Value] {
						c.errorf(x, "the brief has no scene %q", x.Value)
					}
				}
			}
		}
		kind := ""
		if n := scalarNode(e, "kind"); n != nil {
			kind = n.Value
		}
		ev := yamlx.Value(e, "evidence")
		atCited, atRead := c.evidence(ev)
		if len(yamlx.Items(ev)) > 0 {
			c.kindRule(e, kind, atCited, atRead)
		}
		cn := scalarNode(e, "claim")
		if cn != nil {
			c.quoteWarning(cn, cn.Value, where)
			if c.baseline != nil {
				for _, f := range c.baseline.Findings {
					if f.Kind == kind && piece.Fold(f.Claim) == piece.Fold(cn.Value) {
						c.warnf(e, "it repeats %s; answer %s `stands` instead", f.ID, f.ID)
						break
					}
				}
			}
		}
		for _, x := range yamlx.Items(yamlx.Value(e, "replaces")) {
			switch {
			case c.baseline.finding(x.Value) == nil:
				c.errorf(x, "no earlier finding has the id %s", x.Value)
			case answered[x.Value] == "stands":
				c.errorf(x, "%s is answered `stands`, so nothing replaces it", x.Value)
			default:
				replaced[x.Value] = true
			}
		}
	}
	for _, e := range yamlx.Items(yamlx.Value(root, "previous")) {
		idn, a := scalarNode(e, "id"), scalarNode(e, "answer")
		if idn == nil || a == nil || a.Value != "gone" || c.baseline.finding(idn.Value) == nil {
			continue
		}
		if r := scalarNode(e, "reason"); (r == nil || strings.TrimSpace(r.Value) == "") && !replaced[idn.Value] {
			c.errorf(e, "%s is `gone` with no reason, and no new finding replaces it", idn.Value)
		}
	}
}
