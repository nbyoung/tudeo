package theme

import (
	"os"
	"path/filepath"

	"github.com/nbyoung/tudeo/internal/yamlx"
)

// Warning is the prototype's finding, which the cut and tudeo theme still read until a214's step 4 and step 5.
type Warning struct{ File, Msg string }

func (w Warning) String() string { return w.File + ": " + w.Msg }

// ThemeOfSeries returns the name that series/<series>.yaml gives its `theme` field, or "".
func ThemeOfSeries(root, series string) string {
	if series == "" || series != filepath.Base(series) {
		return ""
	}
	data, err := os.ReadFile(filepath.Join(root, "series", series+".yaml"))
	if err != nil {
		return ""
	}
	d, _ := yamlx.Decode("", data)
	if d == nil {
		return ""
	}
	if n, _ := name(d.Root, "theme"); n != "" {
		return n
	}
	return ""
}

// ForSeries resolves the theme of a piece's series: the series' `theme`, else the defaults.
func ForSeries(root, series string) (*Theme, []Warning) {
	t, fs := Load(root, ThemeOfSeries(root, series), Ref{File: filepath.Join(root, "series", series+".yaml"), Line: 1, Col: 1})
	var ws []Warning
	for _, f := range fs {
		rel, err := filepath.Rel(root, f.File)
		if err != nil {
			rel = f.File
		}
		ws = append(ws, Warning{rel, f.Msg})
	}
	return t, ws
}
