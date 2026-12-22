package audit

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/nbyoung/tudeo/internal/mirror"
)

// Composed is what Compose wrote.
type Composed struct {
	Brief    string   // the brief's id
	Dir      string   // the audit directory
	Lines    int      // the brief's lines
	Moved    string   // the findings file moved aside, or ""
	Warnings []string // each in fcb6 D12's form
}

// citedSource is a citation with the URL that names its mirror.
type citedSource struct {
	cite Citation
	url  string
}

// sourceError is a cited source that has no URL to read it from.
type sourceError struct {
	cite Citation
	msg  string
}

func (e *sourceError) Error() string { return "source " + e.cite.ID + e.msg }

// sourcesOf returns the sources of a piece in order: the first citation of each id, with the URL that programme.yaml
// gives it inside a workspace, or the piece's own outside one. A source without a URL is in missing.
func (o Options) sourcesOf(pf *pieceFile) (out []citedSource, missing []*sourceError, warns []string) {
	urls := programmeURLs(o.Root)
	seen := map[string]bool{}
	for _, c := range pf.sources {
		if seen[c.ID] {
			warns = append(warns, warning(pf.file, c.Pos.Line, c.Pos.Col, "source %s is cited twice; the first citation serves", c.ID))
			continue
		}
		seen[c.ID] = true
		url := c.URL
		if urls != nil {
			u, ok := urls[c.ID]
			switch {
			case !ok:
				missing = append(missing, &sourceError{c, ": programme.yaml declares no such source"})
				continue
			case c.URL != "" && u != "" && c.URL != u:
				warns = append(warns, warning(pf.file, c.Pos.Line, c.Pos.Col, "source %s: the piece's url differs from programme.yaml's, which serves", c.ID))
			}
			url = u
		}
		if url == "" {
			missing = append(missing, &sourceError{c, " has no url"})
			continue
		}
		out = append(out, citedSource{c, url})
	}
	return out, missing, warns
}

var briefLine = regexp.MustCompile(`(?m)^brief:[ \t]*["']?(b-[0-9a-f]{12})["']?[ \t]*(#.*)?$`)

// Compose writes the audit directory of a piece: the exported sources, the brief, the findings template and, last,
// the state that --record reads (D2 to D6).
func Compose(ctx context.Context, o Options) (*Composed, error) {
	pf, err := loadPiece(o.Piece)
	if err != nil {
		return nil, err
	}
	p := pf.p
	if len(pf.sources) == 0 {
		return nil, fmt.Errorf("%s cites no sources; nothing to audit against", p.Name)
	}
	c := &Composed{Warnings: append([]string(nil), pf.warns...)}
	warnAt := func(line, col int, format string, args ...any) {
		c.Warnings = append(c.Warnings, warning(pf.file, line, col, format, args...))
	}
	cited, missing, warns := o.sourcesOf(pf)
	c.Warnings = append(c.Warnings, warns...)
	if len(missing) > 0 {
		errs := make([]error, len(missing))
		for i, e := range missing {
			errs[i] = e
		}
		return nil, errors.Join(errs...)
	}
	for _, s := range p.Scenes {
		for _, x := range pf.scenes[s.ID].cites {
			known := false
			for _, q := range pf.sources {
				known = known || q.ID == x.id
			}
			if !known {
				warnAt(x.line, x.column, "scene %s: cites %q, but the piece has no source %s; it is left out", s.ID, x.raw, x.id)
			}
		}
	}
	dir, err := o.Dir(p.Name)
	if err != nil {
		return nil, err
	}
	c.Dir = dir
	unlock, err := lockDir(dir)
	if err != nil {
		return nil, err
	}
	defer unlock()
	recordFile := RecordPath(o.Piece, p.Name)
	record, recordData, err := readRecord(recordFile, p.Name)
	if err != nil {
		return nil, err
	}
	if err := os.Remove(stateFile(dir)); err != nil && !os.IsNotExist(err) {
		return nil, err
	}
	var urls []string
	for _, s := range cited {
		urls = append(urls, s.url)
	}
	ms, err := o.mirrors(ctx, urls)
	if err != nil {
		return nil, err
	}
	now := o.now()
	st := &state{Date: now.Format("2006-01-02"), Prompt: Prompt, Piece: p.Name, Scenes: Hashes(p, filepath.Dir(o.Piece))}
	if record != nil {
		sum := sha256.Sum256(recordData)
		st.Baseline = hex.EncodeToString(sum[:])
	}
	for _, sub := range []string{"sources", "diffs", "piece", "baseline.audit.yaml"} {
		if err := os.RemoveAll(filepath.Join(dir, sub)); err != nil {
			return nil, err
		}
	}
	var sources []*briefSource
	objects := map[string][]string{}
	for _, s := range cited {
		f := ms[s.url]
		bs := &briefSource{cite: s.cite, url: s.url, fetched: f.now, dates: map[string]mirror.LogEntry{}}
		if at, ok := f.age(); ok {
			bs.age = ageText(now, at)
		} else {
			reason := "no mirror; run without --offline once"
			if f.err != nil {
				reason = firstLine(f.err)
			}
			return nil, fmt.Errorf("source %s: %s", s.cite.ID, reason)
		}
		if f.err != nil {
			warnAt(s.cite.Pos.Line, s.cite.Pos.Col, "source %s: cannot fetch %s (%s); reading the mirror as fetched %s ago",
				s.cite.ID, mirror.Redact(s.url), firstLine(f.err), bs.age)
		}
		res, err := resolveCitation(ctx, f, s.cite.ID, s.cite.Commit, now)
		if err != nil {
			return nil, err
		}
		bs.res = res
		for _, w := range res.warns {
			warnAt(s.cite.CommitPos.Line, s.cite.CommitPos.Col, "source %s: %s", s.cite.ID, w)
		}
		for _, commit := range bs.commitsOf() {
			if err := f.m.Pin(ctx, commit); err != nil {
				return nil, err
			}
			info, err := f.m.Info(ctx, commit)
			if err != nil {
				return nil, err
			}
			bs.dates[commit] = info
		}
		paths, pwarns := pf.sourcePaths(s.cite)
		c.Warnings = append(c.Warnings, pwarns...)
		if len(paths) == 0 {
			bs.noPaths = true
			warnAt(s.cite.Pos.Line, s.cite.Pos.Col, "source %s names no paths and no scene cites it", s.cite.ID)
		}
		ss := stateSource{ID: s.cite.ID, URL: s.url, Ref: res.ref, Kind: res.kind, Cited: res.cited, Read: res.read}
		ex := &exporter{ctx: ctx, m: f.m, dir: dir, src: bs, st: &ss, objects: map[string]string{}}
		for i := 0; i < len(paths); i++ {
			renamed, err := ex.path(paths[i])
			if err != nil {
				return nil, err
			}
			if ex.absent {
				warnAt(s.cite.Pos.Line, s.cite.Pos.Col, "source %s: %s is absent at every commit of the brief", s.cite.ID, paths[i])
			}
			if renamed != "" && !covered(paths, renamed) {
				paths = append(paths, renamed)
			}
		}
		for _, x := range paths {
			obj, _, _ := f.m.Object(ctx, res.read, x)
			ss.Paths = append(ss.Paths, PathState{Path: x, Object: obj})
			citedObj := ""
			if res.cited != "" {
				citedObj, _, _ = f.m.Object(ctx, res.cited, x)
			}
			objects[s.cite.ID] = append(objects[s.cite.ID], x, citedObj, obj)
		}
		st.Sources = append(st.Sources, ss)
		sources = append(sources, bs)
	}

	d := &document{o: o, pf: pf, st: st, sources: sources, pieceFiles: map[string]string{}}
	d.pieceRel = relSlash(o.root(), o.Piece)
	d.findings = relSlash(o.root(), filepath.Join(dir, "findings.yaml"))
	d.programme = programmeName(o.Root)
	if record != nil {
		prev, err := o.previousAudit(ctx, ms, pf, st, sources, record, dir)
		if err != nil {
			return nil, err
		}
		d.previous = prev
	}
	if err := d.copyPieceFiles(warnAt); err != nil {
		return nil, err
	}
	st.Brief = st.id(objects)
	brief := d.compose(ctx)
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	c.Brief, c.Lines = st.Brief, strings.Count(string(brief), "\n")
	if err := os.WriteFile(filepath.Join(dir, "brief.md"), brief, 0o644); err != nil {
		return nil, err
	}
	if c.Moved, err = writeTemplate(dir, st, record); err != nil {
		return nil, err
	}
	if record != nil {
		if err := os.WriteFile(filepath.Join(dir, "baseline.audit.yaml"), recordData, 0o644); err != nil {
			return nil, err
		}
	}
	b, err := yaml.Marshal(st)
	if err != nil {
		return nil, err
	}
	return c, writeAtomic(ctx, stateFile(dir), b)
}

func covered(paths []string, p string) bool {
	for _, d := range paths {
		if covers(d, p) {
			return true
		}
	}
	return false
}

// relSlash names a file from root when it lies beneath it, else as an absolute path.
func relSlash(root, file string) string {
	abs, err := filepath.Abs(file)
	if err != nil {
		return filepath.ToSlash(file)
	}
	root, err = filepath.Abs(root)
	if err != nil {
		return filepath.ToSlash(abs)
	}
	r, err := filepath.Rel(root, abs)
	if err != nil || r == ".." || strings.HasPrefix(r, "../") {
		return filepath.ToSlash(abs)
	}
	return filepath.ToSlash(r)
}

func programmeName(root string) string {
	if root == "" {
		return ""
	}
	data, err := os.ReadFile(filepath.Join(root, "programme.yaml"))
	if err != nil {
		return ""
	}
	var v struct {
		Programme string `yaml:"programme"`
	}
	if yaml.Unmarshal(data, &v) != nil {
		return ""
	}
	return v.Programme
}

// exporter exports one source's paths into the audit directory and words their rows.
type exporter struct {
	ctx     context.Context
	m       *mirror.Mirror
	dir     string
	src     *briefSource
	st      *stateSource
	objects map[string]string
	absent  bool // the last path was at no commit of the brief
}

// at exports path at commit, once, and returns its files by path.
func (ex *exporter) at(commit, p string) (map[string]Exported, bool, error) {
	files, ok, err := export(ex.ctx, ex.m, commit, p, filepath.Join(ex.dir, "sources", ex.src.cite.ID, short(commit)))
	if err != nil || !ok {
		return nil, ok, err
	}
	out := map[string]Exported{}
	for _, f := range files {
		out[f.Path] = f
		if ex.st.file(commit, f.Path) == nil {
			ex.st.Files = append(ex.st.Files, exportedFile{Commit: commit, Path: f.Path, Lines: f.Lines, Skipped: f.Skipped})
			if f.Skipped != "" {
				ex.src.skipped = append(ex.src.skipped, fmt.Sprintf("`%s` at %s: %s", f.Path, short(commit), f.Skipped))
			}
		}
	}
	return out, true, nil
}

func (s *stateSource) file(commit, p string) *exportedFile {
	for i := range s.Files {
		if s.Files[i].Commit == commit && s.Files[i].Path == p {
			return &s.Files[i]
		}
	}
	return nil
}

// path exports one path of the source at each commit of the brief and words its rows. It returns the name a path
// that the read commit lacks was renamed to.
func (ex *exporter) path(p string) (renamed string, err error) {
	ex.absent = false
	s := ex.src
	cited, read := s.res.cited, s.res.read
	var (
		citedFiles, readFiles map[string]Exported
		okC, okR              bool
		objC, objR            string
		dirC, dirR            bool
	)
	if cited != "" {
		objC, dirC, _ = ex.m.Object(ex.ctx, cited, p)
		if citedFiles, okC, err = ex.at(cited, p); err != nil {
			return "", err
		}
	}
	objR, dirR, _ = ex.m.Object(ex.ctx, read, p)
	if readFiles, okR, err = ex.at(read, p); err != nil {
		return "", err
	}
	isDir := dirC || dirR
	if cited != "" && okC && !okR && !dirC {
		if to, ok := ex.m.Renamed(ex.ctx, cited, read, p); ok && plainPath(to) {
			renamed = to
		}
	}
	if renamed != "" {
		if readFiles, _, err = ex.at(read, renamed); err != nil {
			return "", err
		}
	}
	if !okC && !okR {
		ex.absent = true
		s.rows = append(s.rows, row{path: p, cited: side{"", "—"}, read: side{"", "—"}, change: ex.absentText()})
		return "", ex.ctx.Err()
	}
	id := s.cite.ID
	lines := func(f Exported) string {
		if f.Skipped != "" {
			return "skipped"
		}
		return fmt.Sprint(f.Lines)
	}
	sideOf := func(files map[string]Exported, commit, name string) side {
		f, ok := files[name]
		if !ok {
			return side{"", "—"}
		}
		if f.Skipped != "" {
			return side{"", "skipped"}
		}
		return side{location(id, commit, name), lines(f)}
	}
	change := func(name string, a, b string, to string) (string, error) {
		if cited == "" {
			return "", nil
		}
		switch {
		case a != "" && a == b:
			return "unchanged", nil
		case a != "" && b != "":
			entries, total, err := ex.m.Log(ex.ctx, cited, read, name, maxCommits)
			if err != nil || len(entries) == 0 {
				return "changed", err
			}
			return fmt.Sprintf("changed in %s, last %s (%s)", plural(total, "commit"), short(entries[0].ID), entries[0].Date.Format("2006-01-02")), nil
		case a == "":
			return "added since the cited commit", nil
		}
		entries, total, err := ex.m.Log(ex.ctx, cited, read, name, 1)
		if err != nil {
			return "", err
		}
		if to != "" {
			return fmt.Sprintf("renamed to `%s` in %s", to, plural(total, "commit")), nil
		}
		if len(entries) > 0 {
			return fmt.Sprintf("gone from %s, removed in %s (%s)", s.res.ref, short(entries[0].ID), entries[0].Date.Format("2006-01-02")), nil
		}
		return "absent at the read commit", nil
	}
	// The row of the path itself: the file, or the directory's.
	if isDir {
		ch, err := change(p, objC, objR, "")
		if err != nil {
			return "", err
		}
		count := func(files map[string]Exported, commit string, ok bool) side {
			if !ok {
				return side{"", "—"}
			}
			return side{location(id, commit, p), plural(len(files), "file")}
		}
		x := row{path: p + "/", read: count(readFiles, read, okR), change: ch}
		if cited != "" {
			x.cited = count(citedFiles, cited, okC)
		}
		s.rows = append(s.rows, x)
	}
	// One row per file.
	names := map[string]bool{}
	for n := range citedFiles {
		names[n] = true
	}
	for n := range readFiles {
		if n != renamed {
			names[n] = true
		}
	}
	for _, name := range sortedNames(names) {
		if ex.hasRow(name) {
			continue
		}
		a, b := "", ""
		if f, ok := citedFiles[name]; ok {
			a = f.Object
		}
		if f, ok := readFiles[name]; ok {
			b = f.Object
		}
		to := ""
		if renamed != "" && name == p {
			to = renamed
		} else if cited != "" && a != "" && b == "" {
			if x, ok := ex.m.Renamed(ex.ctx, cited, read, name); ok && plainPath(x) {
				to = x
				if _, have := readFiles[x]; !have {
					if _, _, err := ex.at(read, x); err != nil {
						return "", err
					}
				}
			}
		}
		ch, err := change(name, a, b, to)
		if err != nil {
			return "", err
		}
		x := row{path: name, read: sideOf(readFiles, read, name), change: ch}
		if cited != "" {
			x.cited = sideOf(citedFiles, cited, name)
		}
		if to != "" {
			after := ex.st.file(read, to)
			if after != nil && after.Skipped == "" {
				x.read = side{location(id, read, to), fmt.Sprint(after.Lines)}
			}
		}
		s.rows = append(s.rows, x)
		if cited != "" && a != b {
			if err := ex.history(name, to, a, b); err != nil {
				return "", err
			}
		}
	}
	return renamed, ex.ctx.Err()
}

func (ex *exporter) hasRow(name string) bool {
	for _, r := range ex.src.rows {
		if r.path == name {
			return true
		}
	}
	return false
}

func (ex *exporter) absentText() string {
	if ex.src.res.cited == "" {
		return "absent at the commit"
	}
	return "absent at both commits"
}

// history records the commits that touch a changed, added or renamed file, and its diff (D4).
func (ex *exporter) history(name, to, a, b string) error {
	s := ex.src
	cited, read := s.res.cited, s.res.read
	added, renamed := a == "" && b != "", to != ""
	changed := a != "" && b != ""
	if !added && !renamed && !changed {
		return nil // gone: the row names the commit that removed it
	}
	entries, total, err := ex.m.Log(ex.ctx, cited, read, name, maxCommits)
	if err != nil {
		return err
	}
	s.touched = append(s.touched, touching{name, entries, total})
	if added {
		return nil
	}
	var more []string
	if renamed {
		more = append(more, to)
	}
	text, err := ex.m.Diff(ex.ctx, cited, read, name, more...)
	if err != nil {
		return err
	}
	if text == "" {
		return nil
	}
	rel := path.Join("diffs", s.cite.ID, name+".diff")
	dst := filepath.Join(ex.dir, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(dst, []byte(text), 0o644); err != nil {
		return err
	}
	s.diffs = append(s.diffs, diffText{path: name, file: rel, text: text, lines: countLines([]byte(text))})
	return nil
}

// copyPieceFiles exports each vector scene's source, as the workspace holds it, to piece/<path from the root> (D4).
func (d *document) copyPieceFiles(warnAt func(int, int, string, ...any)) error {
	root, err := filepath.EvalSymlinks(d.o.root())
	if err != nil {
		return err
	}
	dir, err := d.o.Dir(d.pf.p.Name)
	if err != nil {
		return err
	}
	for _, s := range d.pf.p.Scenes {
		src := vectorSource(s, filepath.Dir(d.o.Piece))
		if src == "" {
			continue
		}
		pos := s.VisualPos("source")
		real, err := filepath.EvalSymlinks(src)
		var st os.FileInfo
		if err == nil {
			st, err = os.Stat(real)
		}
		if err != nil || !st.Mode().IsRegular() {
			warnAt(pos.Line, pos.Col, "scene %s: no file %s; nothing of the diagram is exported", s.ID, s.Visual["source"])
			continue
		}
		abs, err := filepath.Abs(real)
		if err != nil {
			return err
		}
		rootAbs, _ := filepath.Abs(root)
		rel, err := filepath.Rel(rootAbs, abs)
		if err != nil || rel == ".." || strings.HasPrefix(rel, "../") {
			warnAt(pos.Line, pos.Col, "scene %s: %s lies outside the workspace; nothing of the diagram is exported", s.ID, s.Visual["source"])
			continue
		}
		loc := path.Join("piece", filepath.ToSlash(rel))
		if err := copyFile(abs, filepath.Join(dir, filepath.FromSlash(loc))); err != nil {
			return err
		}
		d.pieceFiles[s.ID] = loc
	}
	return nil
}
