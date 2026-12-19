package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestAuditUsage(t *testing.T) {
	var out, errb bytes.Buffer
	if code := run([]string{"audit"}, &out, &errb); code != exitUsage || !strings.Contains(errb.String(), "no piece given") {
		t.Fatalf("code %d, stderr %q", code, errb.String())
	}
	errb.Reset()
	if code := run([]string{"brief", "audit", "p.yaml", "--record", "f.yaml"}, &out, &errb); code != exitUsage {
		t.Fatalf("code %d, stderr %q", code, errb.String())
	}
}
