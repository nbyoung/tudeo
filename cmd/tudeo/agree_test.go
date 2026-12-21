package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// findingLines returns the lines of a command's output that are findings of the kinds that both commands report.
func findingLines(out string) []string {
	var ls []string
	for _, l := range strings.Split(out, "\n") {
		switch {
		case strings.Contains(l, "no workspace declares the source"), strings.Contains(l, "no workspace holds series"):
			// Only check reports what the workspace holds.
		case strings.Contains(l, ": error: `scenes` is empty"), strings.Contains(l, ": error: the piece has no `scenes`"):
			// A stub is an error to the cut and a note to check (T13).
		case strings.Contains(l, ": warning: ") || strings.Contains(l, ": error: "):
			ls = append(ls, l)
		}
	}
	return ls
}

// T14: for each fixture piece, the lines that `tudeo cut` prints before it stops on an empty PATH equal the lines that
// `tudeo check` prints for that file, less the kinds the cut does not report.
func TestCutAndCheckPrintTheSameLines(t *testing.T) {
	t.Setenv("TUDEO_CONFIG", filepath.Join(t.TempDir(), "none.yaml"))
	files, _ := filepath.Glob("../../testdata/pieces/cases/*.yaml")
	if len(files) < 15 {
		t.Fatalf("found %d fixtures", len(files))
	}
	work := t.TempDir()
	for _, f := range files {
		name := filepath.Base(f)
		data, _ := os.ReadFile(f)
		os.WriteFile(filepath.Join(work, name), data, 0o644)
	}
	t.Chdir(work)
	for _, f := range files {
		name := filepath.Base(f)
		t.Run(name, func(t *testing.T) {
			var cutOut, cutErr, checkOut, checkErr bytes.Buffer
			t.Setenv("PATH", "")
			run([]string{"cut", name}, &cutOut, &cutErr)
			run([]string{"check", name}, &checkOut, &checkErr)
			got, want := findingLines(cutErr.String()), findingLines(checkOut.String())
			if strings.Join(got, "\n") != strings.Join(want, "\n") {
				t.Errorf("the cut prints\n%s\ncheck prints\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
			}
		})
	}
}
