package brief

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/nbyoung/tudeo/internal/lang"
)

// Dir returns a brief's directory: <root>/cuts/<stage>/<piece>, or out when it is set.
func Dir(root, stage, piece, out string) string {
	if out != "" {
		return out
	}
	return filepath.Join(root, "cuts", stage, piece)
}

// Replaceable reports why a brief's directory must not be replaced, or nil: the directory is absent, empty, or holds
// a brief.md whose first line starts with first (D6).
func Replaceable(dir, first string) error {
	st, err := os.Stat(dir)
	switch {
	case os.IsNotExist(err):
		return nil
	case err != nil:
		return err
	case !st.IsDir():
		return fmt.Errorf("%s is a file; name a new or empty directory", dir)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	if len(entries) == 0 {
		return nil
	}
	data, err := os.ReadFile(filepath.Join(dir, "brief.md"))
	if err == nil && strings.HasPrefix(string(data), first) {
		return nil
	}
	kind := strings.ToLower(strings.TrimSuffix(strings.TrimPrefix(first, "# "), ":"))
	return fmt.Errorf("%s holds no %s; name a new or empty directory", dir, kind)
}

func suffix() string {
	b := make([]byte, 4)
	rand.Read(b)
	return hex.EncodeToString(b)
}

// Replace builds a brief's directory under a fresh name through fill, then swaps it into place by D6's rule. first
// is the line that a directory's brief.md must start with for Replace to replace it.
func Replace(dir, first string, fill func(tmp string) error) error {
	dir, err := filepath.Abs(dir)
	if err != nil {
		return err
	}
	if err := Replaceable(dir, first); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(dir), 0o755); err != nil {
		return err
	}
	tmp := dir + ".part-" + suffix()
	if err := os.Mkdir(tmp, 0o755); err != nil {
		return err
	}
	if err := fill(tmp); err != nil {
		os.RemoveAll(tmp)
		return err
	}
	old := ""
	if _, err := os.Stat(dir); err == nil {
		old = dir + ".old-" + suffix()
		if err := os.Rename(dir, old); err != nil {
			os.RemoveAll(tmp)
			return err
		}
	}
	if err := os.Rename(tmp, dir); err != nil {
		if old != "" {
			os.Rename(old, dir)
		}
		os.RemoveAll(tmp)
		return err
	}
	if old != "" {
		os.RemoveAll(old)
	}
	return nil
}

var tildeRe = regexp.MustCompile(`(?m)^[ \t]*(~+)`)

// Fence returns a fence of tildes that no line of text can close: at least three, and one more than the longest run
// of tildes that starts a line of text.
func Fence(text string) string {
	n := 2
	for _, m := range tildeRe.FindAllStringSubmatch(text, -1) {
		if len(m[1]) > n {
			n = len(m[1])
		}
	}
	return strings.Repeat("~", n+1)
}

// Style is the house style a brief carries.
type Style struct {
	File string // workspace-relative, as the field writes it
	Text string
	From string // "series" or "programme"
}

// HouseStyle resolves the house style of a series and its programme (M8): the series' `style` file, else the
// programme's, never both. A file that is missing or unreadable returns a finding, and no style.
func HouseStyle(root string, series, programme string) (*Style, *lang.Finding) {
	file, from := series, "series"
	if file == "" {
		file, from = programme, "programme"
	}
	if file == "" {
		return nil, nil
	}
	lacks := func(why string) (*Style, *lang.Finding) {
		return nil, &lang.Finding{Sev: lang.Warning,
			Msg: fmt.Sprintf("the %s's style file %s %s; the brief carries no house style", from, file, why)}
	}
	clean := filepath.ToSlash(filepath.Clean(file))
	if filepath.IsAbs(file) || clean == ".." || strings.HasPrefix(clean, "../") {
		return lacks("lies outside the workspace")
	}
	data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(clean)))
	if err != nil {
		if os.IsNotExist(err) {
			return lacks("does not exist")
		}
		return lacks("is unreadable (" + err.Error() + ")")
	}
	return &Style{File: file, Text: strings.TrimRight(string(data), "\n"), From: from}, nil
}
