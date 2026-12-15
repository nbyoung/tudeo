package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestExitCodes(t *testing.T) {
	cases := []struct {
		args []string
		code int
		out  string
	}{
		{nil, 2, ""},
		{[]string{"help"}, 0, "usage: tudeo cut"},
		{[]string{"version"}, 0, "tudeo "},
		{[]string{"bogus"}, 2, ""},
		{[]string{"cut"}, 2, ""},
		{[]string{"cut", "a.yaml", "b.yaml"}, 2, ""},
		{[]string{"cut", "a.yaml", "--captions", "loud"}, 2, ""},
		{[]string{"cut", "a.yaml", "--nope"}, 2, ""},
		{[]string{"cut", "--jobs", "-1", "a.yaml"}, 2, ""},
		{[]string{"cut", "/nonexistent/piece.yaml"}, 1, ""},
	}
	for _, c := range cases {
		var out, errb bytes.Buffer
		if code := run(c.args, &out, &errb); code != c.code || !strings.Contains(out.String(), c.out) {
			t.Errorf("%v: code %d out %q err %q", c.args, code, out.String(), errb.String())
		}
	}
}
