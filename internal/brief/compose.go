package brief

import (
	"bytes"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"fmt"
	"strings"
	"text/template"
	"time"
)

// Extract is the extraction prompt's version, which the brief's header names and the piece's `prompt` records (M8).
const Extract = "extract/2"

//go:embed prompt
var promptFS embed.FS

// promptFile returns the name of the file that holds the prompt of a version, such as extract-2.md.
func promptFile(version string) string {
	return "extract-" + strings.TrimPrefix(version, "extract/") + ".md"
}

// PromptDigest returns the digest of a prompt's files: the prompt and the partials it includes, concatenated (D10).
func PromptDigest(prompt, common []byte) string {
	sum := sha256.Sum256(append(append([]byte{}, prompt...), common...))
	return hex.EncodeToString(sum[:])
}

// view is what the extraction template reads. Every input reaches the template as a value, never as template text.
type view struct {
	Piece, Title, StubFile, Programme, Prompt, Tool string
	Date                                            string
	SourcesDir                                      string
	Keys                                            []string
	HasOpen, HasPrompt, StubSources                 bool
	Goals                                           Goals
	HasGoals                                        bool
	Estimate                                        string
	EstimateText                                    string
	Style                                           *Style
	StyleFence                                      string
	Series                                          *seriesView
	Sources                                         []srcView
	AnyPinned                                       bool
	Reads                                           []ReadRef
	Budget                                          Budget
	Voice                                           string
	Measured                                        bool
}

type seriesView struct {
	Name, Title, Audience, Thread string
	Listed                        bool
	Index, Count                  int
	Rows                          []Row
	Previous                      *Previous
	PrevFence                     string
}

type srcView struct {
	ID, URL, Ref, Commit, Why string
	Mirror                    string
	Dir                       string
	Files                     int
	LeftOut                   []Skip
}

func templates(rec *[]named) (*template.Template, error) {
	funcs := template.FuncMap{
		"inc":  func(i int) int { return i + 1 },
		"join": strings.Join,
		"cell": cell,
		"field": func(schema, path, guide string) (string, error) {
			if rec != nil {
				*rec = append(*rec, named{schema, path, guide})
			}
			return fieldRow(schema, path, guide)
		},
	}
	t := template.New("brief").Funcs(funcs)
	for _, f := range []string{"common.md", promptFile(Extract)} {
		b, err := promptFS.ReadFile("prompt/" + f)
		if err != nil {
			return nil, err
		}
		if _, err := t.New(f).Parse(string(b)); err != nil {
			return nil, fmt.Errorf("%s: %w", f, err)
		}
	}
	return t, nil
}

// compose renders the extraction brief.
func compose(v *view, rec *[]named) ([]byte, error) {
	t, err := templates(rec)
	if err != nil {
		return nil, err
	}
	var b bytes.Buffer
	if err := t.ExecuteTemplate(&b, promptFile(Extract), v); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}

func ageNote(fetched bool, age, now time.Time, agoText func(time.Duration) string) string {
	switch {
	case fetched:
		return "fetched by this run"
	case age.IsZero():
		return "no mirror"
	}
	return "as fetched " + agoText(now.Sub(age)) + " ago"
}

// ChangedMessage is the failure of the version guard when a prompt's wording changes without its version rising (D10).
const changedMessage = "the extraction prompt changed: raise Extract and its file's name, then run go test ./internal/brief -run TestPromptVersion -update"

// Versions holds one line per prompt, `<version> <digest>`, in prompt/versions.txt (D10).
func checkVersions(read func(name string) ([]byte, error)) error {
	common, err := read("common.md")
	if err != nil {
		return err
	}
	list, err := read("versions.txt")
	if err != nil {
		return err
	}
	seen := false
	for _, line := range strings.Split(strings.TrimSpace(string(list)), "\n") {
		version, digest, ok := strings.Cut(strings.TrimSpace(line), " ")
		kind, n, ok2 := strings.Cut(version, "/")
		if !ok || !ok2 {
			return fmt.Errorf("versions.txt: %q is no line of the form `<kind>/<n> <digest>`", line)
		}
		if version == Extract {
			seen = true
		}
		body, err := read(kind + "-" + n + ".md")
		if err != nil {
			return fmt.Errorf("versions.txt names %s, but its file %s-%s.md is missing: %w", version, kind, n, err)
		}
		if PromptDigest(body, common) != digest {
			return fmt.Errorf("%s", changedMessage)
		}
	}
	if !seen {
		return fmt.Errorf("versions.txt holds no line for %s; %s", Extract, changedMessage)
	}
	if _, err := read(promptFile(Extract)); err != nil {
		return fmt.Errorf("the constant Extract is %s, but its file is missing: %w", Extract, err)
	}
	return nil
}
