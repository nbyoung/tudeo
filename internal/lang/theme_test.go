package lang

import (
	"strings"
	"testing"
)

// T16: tudeo check over a workspace with one of each finding of a214 D5 to D10: each theme finding appears once, at its
// position, beside the reference findings, with no line twice.
func TestThemeFindings(t *testing.T) {
	dir := workspaceOf(t, map[string]string{
		"motifs/ws.brand.yaml": "brand: ws\ncolours: {ink: '#112233', bone: '#F4F1EA', odd: red}\ntypefaces:\n  f: {file: fonts/f.ttf, licence: fonts/L}\n",
		"fonts/f.ttf":          "x",
		"fonts/L":              "x",
		"motifs/s.theme.yaml": "theme: s\nbrand: ws\nbackground: bone\ntext: bone\nheading: nosuch\nemphasis: odd\n" +
			"framing: { margin: 30%, logo: lockup }\nfaces: { heading: f, body: absent }\n" +
			"terminal: { background: bone, text: ink, prompt: ink }\n",
	})
	got := noPos(lines(checkDir(t, dir, Options{}).Findings))
	for _, want := range []string{
		"motifs/s.theme.yaml: warning: heading: no colour nosuch in brand ws (motifs/ws.brand.yaml); the slot's default stands\n",
		"motifs/s.theme.yaml: warning: emphasis: colour odd of brand ws is not a colour; the slot's default stands\n",
		"motifs/s.theme.yaml: warning: framing.margin: \"30%\" is not from 0% to 20%; 6% stands\n",
		"motifs/s.theme.yaml: warning: framing.logo: brand ws names no lockup; title cards draw without it\n",
		"motifs/s.theme.yaml: warning: faces.heading: brand faces are not drawn yet; DejaVu Sans Bold stands\n",
		"motifs/s.theme.yaml: warning: faces.body: no typeface absent in brand ws (motifs/ws.brand.yaml); DejaVu stands\n",
		"motifs/s.theme.yaml: warning: terminal.background: bone (#f4f1ea) is a light ground, and the stock palette suits a dark one; some program output may be illegible\n",
		"motifs/s.theme.yaml: warning: text: text bone (#f4f1ea) on background bone (#f4f1ea) has contrast 1.00:1, below the normal floor of 4.5:1; it draws as chosen\n",
	} {
		if n := strings.Count(got, want); n != 1 {
			t.Errorf("%d times %q\n%s", n, want, got)
		}
	}
	seen := map[string]bool{}
	for _, l := range strings.Split(lines(checkDir(t, dir, Options{}).Findings), "\n") {
		if seen[l] && l != "" {
			t.Errorf("a line twice: %s", l)
		}
		seen[l] = true
	}
	// A reference finding stands beside them, once: the theme names a brand that lacks a file.
	dir = workspaceOf(t, map[string]string{"motifs/s.theme.yaml": "theme: s\nbrand: gone\nbackground: ink\n"})
	got = noPos(lines(checkDir(t, dir, Options{}).Findings))
	if n := strings.Count(got, "brand: no brand gone (motifs/gone.brand.yaml); every slot takes its default"); n != 1 {
		t.Errorf("%d times\n%s", n, got)
	}
	if strings.Contains(got, "no colour") {
		t.Errorf("a slot finding without a brand:\n%s", got)
	}
}
