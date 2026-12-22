package audit

import (
	"bytes"
	"context"
	"embed"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strings"
	"text/template"

	"github.com/nbyoung/tudeo/internal/brief"
	"github.com/nbyoung/tudeo/internal/mirror"
	"github.com/nbyoung/tudeo/internal/piece"
	"github.com/nbyoung/tudeo/internal/yamlx"
	"gopkg.in/yaml.v3"
)

//go:embed prompt/audit-1.md
var promptFS embed.FS

var prompt = template.Must(template.ParseFS(promptFS, "prompt/audit-1.md"))

// The size of an inline diff, and of the list of commits that touch a path (D4).
const (
	inlineDiff = 80
	maxCommits = 20
)

// side is a path at one of the brief's commits.
type side struct {
	loc   string // the exported location, relative to the brief's directory; ""
	lines string // the count of lines, "skipped" or "—"
}

// row is one row of a source's table.
type row struct {
	path        string
	cited, read side
	change      string
}

type diffText struct {
	path, file, text string
	lines            int
}

type touching struct {
	path    string
	entries []mirror.LogEntry
	total   int
}

// briefSource is a source as the brief words it.
type briefSource struct {
	cite    Citation
	res     resolved
	url     string
	fetched bool
	age     string
	dates   map[string]mirror.LogEntry // cited and read
	rows    []row
	skipped []string
	touched []touching
	diffs   []diffText
	noPaths bool
}

func (s *briefSource) twoCommits() bool { return s.res.cited != "" }

func render(name string, data any) string {
	var b bytes.Buffer
	if err := prompt.ExecuteTemplate(&b, name, data); err != nil {
		panic(err) // the template is embedded and tested
	}
	return b.String()
}

func fenced(lang, text string) string {
	f := brief.Fence(text)
	return f + lang + "\n" + strings.TrimRight(text, "\n") + "\n" + f + "\n"
}

// visualText returns a visual block as YAML, one field to a line, as the piece writes it, without `describe` or
// comments.
func visualText(n *yaml.Node) (text, describe string) {
	if n == nil {
		return "", ""
	}
	var copyNode func(*yaml.Node, int) *yaml.Node
	copyNode = func(n *yaml.Node, depth int) *yaml.Node {
		n = yamlx.Resolve(n)
		c := &yaml.Node{Kind: n.Kind, Tag: n.Tag, Value: n.Value, Style: n.Style &^ yaml.FlowStyle}
		if depth > 16 {
			return c
		}
		switch n.Kind {
		case yaml.MappingNode:
			for _, f := range yamlx.Fields(n) {
				c.Content = append(c.Content, copyNode(f.Key, depth+1), copyNode(f.Value, depth+1))
			}
		default:
			for _, x := range n.Content {
				c.Content = append(c.Content, copyNode(x, depth+1))
			}
		}
		return c
	}
	v := copyNode(n, 0)
	var rest []*yaml.Node
	for i := 0; i+1 < len(v.Content); i += 2 {
		if v.Content[i].Value == "describe" {
			describe = collapse(v.Content[i+1].Value)
			continue
		}
		rest = append(rest, v.Content[i], v.Content[i+1])
	}
	v.Content = rest
	if len(rest) == 0 {
		return "", describe
	}
	var b bytes.Buffer
	enc := yaml.NewEncoder(&b)
	enc.SetIndent(2)
	if err := enc.Encode(v); err != nil {
		return "", describe
	}
	enc.Close()
	return b.String(), describe
}

// document is what the brief is composed from.
type document struct {
	o          Options
	pf         *pieceFile
	st         *state
	sources    []*briefSource
	findings   string // the findings file's path as the command names it
	pieceRel   string // from the workspace root
	programme  string
	previous   *previousAudit
	pieceFiles map[string]string // scene id → the exported location of its vector source
}

func (d *document) compose(ctx context.Context) []byte {
	var b strings.Builder
	w := func(format string, args ...any) { fmt.Fprintf(&b, format, args...) }
	p := d.pf.p
	title := d.pf.title
	if title == "" {
		title = p.Name
	}
	w("# Audit brief: %s, %q\n\n", p.Name, title)
	w("- Brief: `%s`, composed %s (UTC), prompt `%s`\n", d.st.Brief, d.st.Date, d.st.Prompt)
	w("- Piece file: `%s`\n", d.pieceRel)
	if d.programme != "" {
		w("- Programme: `%s`\n", d.programme)
	}
	w("- The paths below are relative to the directory of this brief.\n\n")
	w("%s\n", render("task", nil))

	w("## The piece\n\n`%s`", p.Name)
	if p.Series != "" {
		w(", series `%s`", p.Series)
	}
	w(", %s.\n\n", plural(len(p.Scenes), "scene"))
	if len(d.pf.open) > 0 {
		w("The piece's `open` list:\n\n%s\n", fenced("", "- "+strings.Join(d.pf.open, "\n- ")))
	} else {
		w("The piece's `open` list is empty.\n\n")
	}
	for i, s := range p.Scenes {
		sd := d.pf.scenes[s.ID]
		w("### %d. `%s` (%s)\n\n", i+1, s.ID, s.Form)
		if n := piece.Speech(s.Narration); n != "" {
			w("Narration:\n\n%s\n", fenced("", n))
		}
		text, describe := visualText(sd.visual)
		if text != "" {
			w("Visual:\n\n%s\n", fenced("yaml", text))
		}
		if describe != "" {
			w("Describe (the picture a rendered scene will show):\n\n%s\n", fenced("", describe))
		}
		if loc := d.pieceFiles[s.ID]; loc != "" {
			w("Source file of the diagram: `%s`\n\n", loc)
		}
		d.cites(&b, sd)
	}

	w("## The sources\n\n")
	for _, s := range d.sources {
		d.source(&b, s)
	}

	w("%s\n", render("findings", map[string]string{"Findings": d.findings, "Piece": d.pieceRel}))
	if d.previous != nil {
		d.previous.write(&b)
	}
	return []byte(strings.TrimRight(b.String(), "\n") + "\n")
}

// cites words a scene's cited paths with their exported locations; the anchor is a hint that nothing resolves.
func (d *document) cites(b *strings.Builder, sd sceneDoc) {
	if len(sd.cites) == 0 {
		b.WriteString("Cites: none. Judge this scene against all the piece's sources.\n\n")
		return
	}
	b.WriteString("Cites:\n\n")
	for _, c := range sd.cites {
		name := c.id + ":" + c.path
		if c.anchor != "" {
			name += " (hint: #" + c.anchor + ")"
		}
		p := path.Clean(strings.TrimSuffix(c.path, "/"))
		var locs []string
		for _, s := range d.sources {
			if s.cite.ID != c.id {
				continue
			}
			for _, commit := range s.commitsOf() {
				if s.holds(commit, p) {
					locs = append(locs, "`"+location(c.id, commit, p)+"`")
				}
			}
		}
		if len(locs) == 0 {
			fmt.Fprintf(b, "- `%s`: no exported file\n", name)
		} else {
			fmt.Fprintf(b, "- `%s`: %s\n", name, strings.Join(locs, ", "))
		}
	}
	b.WriteString("\n")
}

func (s *briefSource) commitsOf() []string {
	if s.res.cited == "" {
		return []string{s.res.read}
	}
	return []string{s.res.cited, s.res.read}
}

// holds reports whether the export wrote path, or a file beneath it, at commit.
func (s *briefSource) holds(commit, p string) bool {
	for _, r := range s.rows {
		sd := r.read
		if commit == s.res.cited {
			sd = r.cited
		}
		if covers(p, r.path) && sd.loc != "" {
			return true
		}
	}
	return false
}

func location(id, commit, p string) string { return path.Join("sources", id, short(commit), p) }

func (d *document) source(b *strings.Builder, s *briefSource) {
	w := func(format string, args ...any) { fmt.Fprintf(b, format, args...) }
	r := s.res
	w("### `%s`: %s\n\n", s.cite.ID, mirror.Redact(s.url))
	if r.ref != "" {
		w("- Ref measured: `%s`\n", r.ref)
	} else {
		w("- Ref measured: none, since the source has no trunk\n")
	}
	date := func(c string) string { return s.dates[c].Date.Format("2006-01-02") }
	if s.twoCommits() {
		w("- Cited commit: `%s` (%s)\n", short(r.cited), date(r.cited))
		w("- Read commit: `%s` (%s)\n", short(r.read), date(r.read))
		if r.why != "" {
			w("- %s\n", r.why)
		}
		if r.off {
			w("- (%s is not on %s)\n", short(r.cited), r.ref)
		}
	} else {
		w("- One commit: `%s` (%s), since %s\n", short(r.read), date(r.read), r.why)
	}
	if !s.fetched {
		w("- The mirror was not fetched in this run; it was last fetched %s ago\n", s.age)
	}
	if s.noPaths {
		w("- The piece names no paths of this source and no scene cites one.\n\n")
		return
	}
	w("\n")
	if s.twoCommits() {
		w("| Path | At the cited commit | Lines | At the read commit | Lines | Change |\n|---|---|---|---|---|---|\n")
		for _, x := range s.rows {
			w("| `%s` | %s | %s | %s | %s | %s |\n", x.path, code(x.cited.loc), x.cited.lines, code(x.read.loc), x.read.lines, x.change)
		}
	} else {
		w("| Path | Exported | Lines | Note |\n|---|---|---|---|\n")
		for _, x := range s.rows {
			w("| `%s` | %s | %s | %s |\n", x.path, code(x.read.loc), x.read.lines, x.change)
		}
	}
	w("\n")
	if len(s.skipped) > 0 {
		w("Not exported, so you cannot read them:\n\n")
		for _, x := range s.skipped {
			w("- %s\n", x)
		}
		w("\n")
	}
	for _, t := range s.touched {
		var lines []string
		for _, e := range t.entries {
			lines = append(lines, fmt.Sprintf("%s %s %s", short(e.ID), e.Date.Format("2006-01-02"), e.Subject))
		}
		if t.total > len(t.entries) {
			lines = append(lines, fmt.Sprintf("and %d more", t.total-len(t.entries)))
		}
		w("Commits that touch `%s`, newest first:\n\n%s\n", t.path, fenced("", strings.Join(lines, "\n")))
	}
	for _, x := range s.diffs {
		if x.lines <= inlineDiff {
			w("Diff of `%s`:\n\n%s\n", x.path, fenced("diff", x.text))
		} else {
			w("Diff of `%s`: `%s`, %d lines.\n\n", x.path, x.file, x.lines)
		}
	}
}

func code(s string) string {
	if s == "" {
		return "—"
	}
	return "`" + s + "`"
}

func copyFile(src, dst string) error {
	data, err := os.ReadFile(src)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	return os.WriteFile(dst, data, 0o644)
}
