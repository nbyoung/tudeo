package audit

import (
	"context"
	"strings"
	"testing"

	"github.com/nbyoung/tudeo/internal/lang"
)

// checkWorkspace returns what tudeo check finds, one finding to a line.
func checkWorkspace(t *testing.T, root string) string {
	t.Helper()
	rep, err := lang.Check(context.Background(), root, lang.Options{Offline: true})
	if err != nil {
		t.Fatal(err)
	}
	var b strings.Builder
	for _, f := range rep.Findings {
		b.WriteString(f.String() + "\n")
	}
	return b.String()
}
