package main

import (
	"bytes"
	"strings"
	"testing"
)

// 6e8c M2: with nothing on PATH, tudeo doctor reports ffmpeg missing and exits 1.
func TestDoctorExit(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	t.Setenv("TUDEO_CONFIG", t.TempDir()+"/absent.yaml")
	var out, errb bytes.Buffer
	if code := run([]string{"doctor"}, &out, &errb); code != 1 {
		t.Fatalf("exit %d\n%s%s", code, out.String(), errb.String())
	}
	if !strings.Contains(out.String(), "missing  ffmpeg") {
		t.Fatal(out.String())
	}
	if code := run([]string{"doctor", "x"}, &out, &errb); code != exitUsage {
		t.Fatalf("exit %d", code)
	}
}
