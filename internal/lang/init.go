package lang

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/nbyoung/tudeo/internal/theme"
	"github.com/nbyoung/tudeo/internal/workspace"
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
	Path string // slash path from the workspace root
	Note string // what the file holds, or `exists; kept`
	Kept bool   // the file existed and init left it
}

// UsageError is an init input that no workspace can follow: a name outside the pattern, a malformed source or a
// repeated source id (D20). The command exits with status 2 for it.
type UsageError struct{ Msg string }

func (e UsageError) Error() string { return e.Msg }

var nameRe = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,62}$`)

// initSlots lists the theme slots that name a brand colour, with the names the placeholder brand gives them: each
// slot's own name, with `.` as `-` (D20).
var initSlots = []struct {
	slot   string
	colour func(*theme.Theme) theme.Colour
}{
	{"background", func(t *theme.Theme) theme.Colour { return t.Background }},
	{"text", func(t *theme.Theme) theme.Colour { return t.Text }},
	{"heading", func(t *theme.Theme) theme.Colour { return t.Heading }},
	{"emphasis", func(t *theme.Theme) theme.Colour { return t.Emphasis }},
	{"muted", func(t *theme.Theme) theme.Colour { return t.Muted }},
	{"panel", func(t *theme.Theme) theme.Colour { return t.Panel }},
	{"rule", func(t *theme.Theme) theme.Colour { return t.Rule }},
	{"terminal.background", func(t *theme.Theme) theme.Colour { return t.Terminal.Background }},
	{"terminal.text", func(t *theme.Theme) theme.Colour { return t.Terminal.Text }},
	{"terminal.prompt", func(t *theme.Theme) theme.Colour { return t.Terminal.Prompt }},
}

func schemaLine(name string) string {
	return "# yaml-language-server: $schema=" + SchemaID(name) + "\n"
}

// SchemaID returns the `$id` of a schema, which a file's modeline names (D1).
func SchemaID(name string) string {
	return "https://raw.githubusercontent.com/nbyoung/tudeo/main/schemas/" + strconv.Itoa(Version) + "/" + name + ".schema.json"
}

// Init writes the skeleton of a production workspace, in which every reference resolves (M5, D20). It writes only
// files that do not exist, refuses where programme.yaml exists or a workspace lies above, fetches nothing and runs
// neither `git` nor `tabloio`. A UsageError reports an input that no workspace can follow.
func Init(o InitOptions) (programme string, entries []Entry, err error) {
	dir := o.Dir
	if dir == "" {
		dir = "."
	}
	abs, err := filepath.Abs(dir)
	if err != nil {
		return "", nil, err
	}
	prog := o.Programme
	if prog == "" {
		prog = filepath.Base(abs)
		if !nameRe.MatchString(prog) {
			return "", nil, UsageError{fmt.Sprintf("the directory's name %q is not a name of lower-case letters, digits and hyphens; pass --programme", prog)}
		}
	}
	series := o.Series
	if series == "" {
		series = prog
	}
	for what, n := range map[string]string{"programme": prog, "series": series} {
		if !nameRe.MatchString(n) {
			return "", nil, UsageError{fmt.Sprintf("the %s name %q is not a name of lower-case letters, digits and hyphens", what, n)}
		}
	}
	seen := map[string]bool{}
	for _, s := range o.Sources {
		switch {
		case !nameRe.MatchString(s.ID) || s.URL == "":
			return "", nil, UsageError{fmt.Sprintf("the source %q needs a name and a URL: --source ID=URL", s.ID+"="+s.URL)}
		case seen[s.ID]:
			return "", nil, UsageError{fmt.Sprintf("the source id %q repeats", s.ID)}
		}
		seen[s.ID] = true
	}
	title := o.Title
	if title == "" {
		title = prog
	}
	if _, err := os.Stat(filepath.Join(abs, "programme.yaml")); err == nil {
		return "", nil, fmt.Errorf("programme.yaml exists in %s already; init changes nothing", dir)
	}
	if up, ok := workspace.FindRoot(filepath.Dir(abs)); ok {
		return "", nil, fmt.Errorf("%s lies inside the workspace at %s; init creates no nested workspace", dir, filepath.Base(up))
	}

	var sb strings.Builder
	sb.WriteString(schemaLine("programme"))
	fmt.Fprintf(&sb, "programme: %s\nlanguage: %d\ntitle: %s\nbrand: %s\n", prog, Version, yamlText(title), prog)
	if len(o.Sources) > 0 {
		sb.WriteString("sources:\n")
		for _, s := range o.Sources {
			fmt.Fprintf(&sb, "  - id: %s\n    url: %s\n", s.ID, yamlText(s.URL))
		}
	}
	fmt.Fprintf(&sb, "series: [%s]\n", series)
	progYAML := sb.String()

	def := theme.Default()
	colourName := func(slot string) string { return strings.ReplaceAll(slot, ".", "-") }
	brandRel := "motifs/" + prog + ".brand.yaml"
	_, brandErr := os.Stat(filepath.Join(abs, brandRel))
	brandKept := brandErr == nil
	sb.Reset()
	sb.WriteString(schemaLine("brand"))
	fmt.Fprintf(&sb, "# The placeholder brand that tudeo init writes: the default theme's colours, and no typefaces or logo.\n"+
		"# The programme's own brand replaces it.\nbrand: %s\ntitle: %s\ncolours:\n", prog, yamlText(title+" (placeholder)"))
	for _, c := range initSlots {
		fmt.Fprintf(&sb, "  %s: '%s'\n", colourName(c.slot), strings.ToUpper(c.colour(def).Hex()))
	}
	brandYAML := sb.String()

	sb.Reset()
	sb.WriteString(schemaLine("theme"))
	if brandKept {
		fmt.Fprintf(&sb, "# Fill the slots from the colours of brand %s.\ntheme: %s\nbrand: %s\n", prog, series, prog)
	} else {
		fmt.Fprintf(&sb, "theme: %s\nbrand: %s\n", series, prog)
		for _, c := range initSlots {
			if !strings.Contains(c.slot, ".") {
				fmt.Fprintf(&sb, "%s: %s\n", c.slot, colourName(c.slot))
			}
		}
		fmt.Fprintf(&sb, "contrast: %s\nframing:\n  margin: %s%%\n  logo: none\nterminal:\n", def.Contrast, strconv.FormatFloat(def.Margin*100, 'f', -1, 64))
		for _, c := range initSlots {
			if rest, ok := strings.CutPrefix(c.slot, "terminal."); ok {
				fmt.Fprintf(&sb, "  %s: %s\n", rest, colourName(c.slot))
			}
		}
	}
	themeYAML := sb.String()
	seriesYAML := schemaLine("series") + fmt.Sprintf("series: %s\ntitle: %s\ntheme: %s\npieces: []\n", series, yamlText(series), series)

	plan := []struct{ rel, body, note string }{
		{"programme.yaml", progYAML, fmt.Sprintf("programme %s, language %d, %s, 1 series", prog, Version, plural(len(o.Sources), "source"))},
		{brandRel, brandYAML, "a placeholder brand: the default theme's colours"},
		{"motifs/" + series + ".theme.yaml", themeYAML, "a theme on brand " + prog},
		{"series/" + series + ".yaml", seriesYAML, "no pieces yet"},
		{"pieces/", "", "empty"},
		{".gitignore", "cuts/\n", "cuts/"},
	}
	for _, p := range plan {
		full := filepath.Join(abs, filepath.FromSlash(p.rel))
		switch {
		case strings.HasSuffix(p.rel, "/"):
			if err := os.MkdirAll(full, 0o755); err != nil {
				return prog, entries, err
			}
			entries = append(entries, Entry{Path: p.rel, Note: p.note})
			continue
		case p.rel == ".gitignore":
			if old, err := os.ReadFile(full); err == nil {
				if hasLine(string(old), "cuts/") {
					entries = append(entries, Entry{Path: p.rel, Note: "exists; kept", Kept: true})
					continue
				}
				add := "cuts/\n"
				if !strings.HasSuffix(string(old), "\n") && len(old) > 0 {
					add = "\n" + add
				}
				f, err := os.OpenFile(full, os.O_APPEND|os.O_WRONLY, 0o644)
				if err == nil {
					_, err = f.WriteString(add)
					if cerr := f.Close(); err == nil {
						err = cerr
					}
				}
				if err != nil {
					return prog, entries, err
				}
				entries = append(entries, Entry{Path: p.rel, Note: "exists; line cuts/ appended"})
				continue
			}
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

func hasLine(text, line string) bool {
	for _, l := range strings.Split(text, "\n") {
		if strings.TrimSpace(l) == line {
			return true
		}
	}
	return false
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
		strings.ContainsAny(s[:1], "[]{}&*!|>'\"%@`-#,?") || strings.TrimSpace(s) != s || looksTyped(s) {
		return "'" + strings.ReplaceAll(s, "'", "''") + "'"
	}
	return s
}

// looksTyped reports whether plain YAML would read s as a number, a Boolean or null.
func looksTyped(s string) bool {
	switch strings.ToLower(s) {
	case "true", "false", "null", "~", "yes", "no", "on", "off":
		return true
	}
	_, err := strconv.ParseFloat(s, 64)
	return err == nil
}
