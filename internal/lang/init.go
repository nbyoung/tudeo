package lang

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// Source is a programme's source, as init's `--source id=url` states it.
type Source struct{ ID, URL string }

// InitOptions holds what init needs; it asks nothing (M5).
type InitOptions struct {
	Dir       string // the workspace directory; "" is the current directory
	Programme string // default: the directory's base name
	Title     string // default: the programme
	Series    string // default: the programme
	Sources   []Source
}

// Entry is one path init treats.
type Entry struct {
	Path   string // slash path from the workspace root
	Note   string // what the file holds
	Kept   bool   // the file existed and init left it
	Detail string
}

var nameRe = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*$`)

// Init writes the skeleton of a production workspace, in which every reference resolves (M5). It writes only files
// that do not exist, refuses where programme.yaml exists or a workspace lies above, fetches nothing and runs neither
// `git` nor `tabloio`.
func Init(o InitOptions) (programme string, entries []Entry, err error) {
	dir := o.Dir
	if dir == "" {
		dir = "."
	}
	abs, err := filepath.Abs(dir)
	if err != nil {
		return "", nil, err
	}
	if _, err := os.Stat(filepath.Join(abs, "programme.yaml")); err == nil {
		return "", nil, fmt.Errorf("programme.yaml exists in %s already; init changes nothing", dir)
	}
	if up, ok := FindRoot(filepath.Dir(abs)); ok {
		return "", nil, fmt.Errorf("%s lies inside the workspace at %s; init creates no nested workspace", dir, up)
	}
	prog := o.Programme
	if prog == "" {
		prog = filepath.Base(abs)
	}
	title := o.Title
	if title == "" {
		title = prog
	}
	series := o.Series
	if series == "" {
		series = prog
	}
	for what, n := range map[string]string{"programme": prog, "series": series} {
		if !nameRe.MatchString(n) {
			return "", nil, fmt.Errorf("the %s name %q is not lower-case letters, digits and hyphens", what, n)
		}
	}
	for _, s := range o.Sources {
		if !nameRe.MatchString(s.ID) || s.URL == "" {
			return "", nil, fmt.Errorf("the source %q needs a name and a URL: --source id=url", s.ID)
		}
	}
	const schemaURL = "# yaml-language-server: $schema=https://raw.githubusercontent.com/nbyoung/tudeo/main/schemas/1/%s.schema.json\n"
	var sb strings.Builder
	fmt.Fprintf(&sb, schemaURL, "programme")
	fmt.Fprintf(&sb, "programme: %s\nlanguage: %d\ntitle: %s\nbrand: %s\n", prog, Version, yamlText(title), prog)
	if len(o.Sources) > 0 {
		sb.WriteString("sources:\n")
		for _, s := range o.Sources {
			fmt.Fprintf(&sb, "  - id: %s\n    url: %s\n", s.ID, yamlText(s.URL))
		}
	}
	fmt.Fprintf(&sb, "series:\n  - %s\n", series)
	progYAML := sb.String()

	brandRel := "motifs/" + prog + ".brand.yaml"
	_, brandErr := os.Stat(filepath.Join(abs, brandRel))
	brandKept := brandErr == nil
	brandYAML := fmt.Sprintf(schemaURL, "brand") + fmt.Sprintf(`# The placeholder brand that tudeo init writes: the proxy card's colours and the embedded DejaVu faces.
# The programme's own brand replaces it.
brand: %s
title: %s (placeholder)
colours:
  slate: '#1E2430'
  paper: '#F2F2F2'
  steel: '#8A93A6'
  mist: '#C9D1E0'
  night: '#11151D'
typefaces:
  sans: DejaVu Sans
  mono: DejaVu Sans Mono
`, prog, title)
	themeYAML := fmt.Sprintf(schemaURL, "theme") + fmt.Sprintf(`theme: %s
brand: %s
background: slate
text: paper
emphasis: mist
muted: steel
faces: { heading: sans, body: sans }
terminal: { palette: dark, font: mono }
`, series, prog)
	if brandKept {
		themeYAML = fmt.Sprintf(schemaURL, "theme") + fmt.Sprintf("# Fill the slots from the colours and typefaces of brand %s.\ntheme: %s\nbrand: %s\n", prog, series, prog)
	}
	seriesYAML := fmt.Sprintf(schemaURL, "series") + fmt.Sprintf("series: %s\ntitle: %s\ntheme: %s\npieces: []\n", series, yamlText(series), series)

	plan := []struct{ rel, body, note string }{
		{"programme.yaml", progYAML, fmt.Sprintf("programme %s, language %d, %s, 1 series", prog, Version, plural(len(o.Sources), "source"))},
		{brandRel, brandYAML, "a placeholder brand: the proxy card's colours, the DejaVu faces"},
		{"motifs/" + series + ".theme.yaml", themeYAML, "a theme on brand " + prog},
		{"series/" + series + ".yaml", seriesYAML, "no pieces yet"},
		{"pieces/", "", "empty"},
		{".gitignore", "cuts/\n", "cuts/"},
	}
	for _, p := range plan {
		full := filepath.Join(abs, filepath.FromSlash(p.rel))
		if strings.HasSuffix(p.rel, "/") { // a directory
			if err := os.MkdirAll(full, 0o755); err != nil {
				return prog, entries, err
			}
			entries = append(entries, Entry{Path: p.rel, Note: p.note})
			continue
		}
		if _, err := os.Stat(full); err == nil {
			entries = append(entries, Entry{Path: p.rel, Note: "exists; kept", Kept: true})
			continue
		}
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			return prog, entries, err
		}
		if err := os.WriteFile(full, []byte(p.body), 0o644); err != nil {
			return prog, entries, err
		}
		entries = append(entries, Entry{Path: p.rel, Note: p.note})
	}
	return prog, entries, nil
}

func plural(n int, w string) string {
	switch n {
	case 0:
		return "no " + w + "s"
	case 1:
		return "1 " + w
	}
	return fmt.Sprintf("%d %ss", n, w)
}

// yamlText quotes a scalar when plain YAML would misread it.
func yamlText(s string) string {
	if s == "" || strings.Contains(s, ": ") || strings.Contains(s, " #") || strings.HasSuffix(s, ":") ||
		strings.ContainsAny(s[:1], "[]{}&*!|>'\"%@`-#,?") || strings.TrimSpace(s) != s {
		return "'" + strings.ReplaceAll(s, "'", "''") + "'"
	}
	return s
}
