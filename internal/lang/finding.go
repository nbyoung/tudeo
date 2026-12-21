package lang

import (
	"fmt"
	"sort"

	"github.com/nbyoung/tudeo/internal/piece"
)

// Severity is the kind of a finding (M3).
type Severity int

// The kinds of finding, in the order that the output sorts them.
const (
	Error   Severity = iota // the cut refuses the file, or the file means nothing
	Warning                 // the cut proceeds, with a proxy card, a default, or the field ignored
	Drift                   // a cited path changed on its source's trunk since the cited commit (D18)
	Note                    // information that asks nothing, such as a stub
)

// String returns error, warning, drift or note.
func (s Severity) String() string {
	switch s {
	case Error:
		return "error"
	case Warning:
		return "warning"
	case Drift:
		return "drift"
	case Note:
		return "note"
	}
	return fmt.Sprintf("severity(%d)", int(s))
}

// Finding is one finding at a position in a file.
type Finding struct {
	File      string // as displayed
	Line, Col int    // from 1
	Sev       Severity
	Msg       string
	Loc       []string // the instance location, such as ["scenes", "2", "visual"]; nil for the file
}

// String returns `<file>:<line>:<column>: <kind>: <message>`, the form of the cut's warnings (fcb6 D12).
func (f Finding) String() string {
	return fmt.Sprintf("%s:%d:%d: %s: %s", f.File, f.Line, f.Col, f.Sev, f.Msg)
}

// Warning returns a warning finding as the cut's piece.Warning.
func (f Finding) Warning() piece.Warning {
	return piece.Warning{File: f.File, Pos: piece.Pos{Line: f.Line, Col: f.Col}, Msg: f.Msg}
}

// sortFindings orders findings by file path, then line, column and severity in the order of the constants, then
// message (D12).
func sortFindings(fs []Finding) {
	sort.SliceStable(fs, func(i, j int) bool {
		a, b := fs[i], fs[j]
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
}
