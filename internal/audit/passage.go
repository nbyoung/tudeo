package audit

import (
	"context"
	"strconv"
	"strings"

	"github.com/nbyoung/tudeo/internal/mirror"
)

// parseLines reads `a`, or `a-b`, as a range.
func parseLines(s string) (a, b int, ok bool) {
	x, y, ranged := strings.Cut(s, "-")
	a, err := strconv.Atoi(x)
	if err != nil {
		return 0, 0, false
	}
	b = a
	if ranged {
		if b, err = strconv.Atoi(y); err != nil {
			return 0, 0, false
		}
	}
	return a, b, true
}

// trimmedLines splits a file into lines, each with its trailing whitespace trimmed.
func trimmedLines(b []byte) []string {
	if len(b) == 0 {
		return nil
	}
	ls := strings.Split(strings.TrimSuffix(string(b), "\n"), "\n")
	for i := range ls {
		ls[i] = strings.TrimRight(ls[i], " \t\r\f\v")
	}
	return ls
}

// passageHolds reports whether the lines a to b of old, trailing whitespace trimmed, occur as a contiguous run of
// lines of now (Q1).
func passageHolds(old []byte, a, b int, now []byte) bool {
	was := trimmedLines(old)
	if a < 1 || b < a || b > len(was) {
		return false
	}
	seg := was[a-1 : b]
	ls := trimmedLines(now)
next:
	for i := 0; i+len(seg) <= len(ls); i++ {
		for j, l := range seg {
			if ls[i+j] != l {
				continue next
			}
		}
		return true
	}
	return false
}

// evidenceChanged reports whether the passage of e, at its commit, no longer occurs in the file at read (Q1). A
// commit or a file that the mirror no longer holds counts as changed, since nothing proves otherwise.
func evidenceChanged(ctx context.Context, m *mirror.Mirror, e Evidence, read string) bool {
	a, b, ok := parseLines(e.Lines)
	if !ok {
		return true
	}
	old, ok := m.Blob(ctx, e.Commit, e.Path)
	if !ok {
		return true
	}
	now, ok := m.Blob(ctx, read, e.Path)
	if !ok {
		return true
	}
	return !passageHolds(old, a, b, now)
}

// advanced reports whether the piece's citation of a source now resolves to another commit than the record's (D10):
// the cited commit of a source that the record gives two, or, where it gives one, a citation of a commit other than
// the one the audit read.
func advanced(res resolved, rec *RecordSource) bool {
	if rec == nil || res.at == "" {
		return false
	}
	if rec.Cited != "" {
		return res.at != rec.Cited
	}
	return (res.kind == citeCommit || res.kind == citeTag) && res.at != rec.Read
}
