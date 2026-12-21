package fonts

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// T7: wrapping, a long word, Mono wrapping by characters, shrinking, the floor, truncation.
func TestFit(t *testing.T) {
	t.Run("wraps at words within the width", func(t *testing.T) {
		lines, used, trunc := Fit(Sans, []string{"one two three four five six seven eight nine ten"}, 34, 34, 300, 10000, 12)
		if trunc || used != 34 {
			t.Fatalf("used %d truncated %v", used, trunc)
		}
		if len(lines) < 2 {
			t.Fatalf("lines %q", lines)
		}
		for _, l := range lines {
			if w := Width(Sans, 34, l); w > 300 {
				t.Errorf("line %q is %d wide", l, w)
			}
		}
		if got := strings.Join(lines, " "); got != "one two three four five six seven eight nine ten" {
			t.Errorf("words changed: %q", got)
		}
	})
	t.Run("a blank paragraph is a blank line", func(t *testing.T) {
		lines, _, _ := Fit(Sans, []string{"a", "", "b"}, 34, 34, 1000, 10000, 12)
		if want := []string{"a", "", "b"}; !reflect.DeepEqual(lines, want) {
			t.Errorf("lines %q", lines)
		}
	})
	t.Run("a long word breaks at characters", func(t *testing.T) {
		word := strings.Repeat("W", 40)
		lines, _, _ := Fit(Sans, []string{word}, 34, 34, 200, 10000, 12)
		if len(lines) < 2 || strings.Join(lines, "") != word {
			t.Fatalf("lines %q", lines)
		}
		for _, l := range lines {
			if Width(Sans, 34, l) > 200 {
				t.Errorf("line %q overflows", l)
			}
		}
	})
	t.Run("mono wraps by characters", func(t *testing.T) {
		lines, _, _ := Fit(Mono, []string{"abcdefghij klmnopqrst"}, 20, 20, 12*20/2+1, 10000, 12)
		for _, l := range lines {
			if Width(Mono, 20, l) > 12*20/2+1 {
				t.Errorf("line %q overflows", l)
			}
		}
		if got := strings.Join(lines, ""); got != "abcdefghij klmnopqrst" {
			t.Errorf("text changed: %q", got)
		}
		if len(lines) < 2 {
			t.Errorf("lines %q", lines)
		}
	})
	t.Run("shrinks to fit", func(t *testing.T) {
		paras := []string{"alpha beta gamma delta epsilon zeta eta theta iota kappa lambda"}
		_, big, _ := Fit(Sans, paras, 64, 64, 400, 100000, 12)
		lines, used, trunc := Fit(Sans, paras, 64, 24, 400, 420, 12)
		if big != 64 || trunc || used >= 64 || used < 24 {
			t.Fatalf("used %d truncated %v lines %q", used, trunc, lines)
		}
		if h := textHeight(Sans, used, len(lines), 12); h > 420 {
			t.Errorf("height %d", h)
		}
	})
	t.Run("the floor holds and the text truncates", func(t *testing.T) {
		paras := []string{strings.Repeat("word ", 200)}
		lines, used, trunc := Fit(Sans, paras, 64, 24, 400, 200, 12)
		if used != 24 || !trunc {
			t.Fatalf("used %d truncated %v", used, trunc)
		}
		if !strings.HasSuffix(lines[len(lines)-1], "…") {
			t.Errorf("last line %q", lines[len(lines)-1])
		}
		if h := textHeight(Sans, used, len(lines), 12); h > 200 {
			t.Errorf("height %d", h)
		}
		if w := Width(Sans, used, lines[len(lines)-1]); w > 400 {
			t.Errorf("last line is %d wide", w)
		}
	})
	t.Run("the prototype's 88 characters can overflow the strip", func(t *testing.T) {
		if w := Width(Sans, 34, strings.Repeat("W", 88)); w <= 1800 {
			t.Errorf("88 W measure %d", w)
		}
	})
}

func TestInstall(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "fonts")
	s, err := Install(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range []Face{Sans, Mono} {
		if st, err := os.Stat(s.Path(f)); err != nil || st.Size() < 100000 {
			t.Errorf("face %d: %v", f, err)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, Digest()[:16]+"-LICENSE")); err != nil {
		t.Error(err)
	}
	if _, err := Install(dir); err != nil {
		t.Error(err)
	}
	if len(Digest()) != 64 {
		t.Error("digest")
	}
}

func TestNoBreakSpaceKeepsWordsTogether(t *testing.T) {
	text := "aaaa bbbb cccc dddd eeee ffff"
	lines, _, _ := Fit(Sans, []string{text}, 34, 34, Width(Sans, 34, "aaaa bbbb cccc")+5, 10000, 12)
	for _, l := range lines {
		if strings.Contains(l, "cccc") && !strings.Contains(l, "cccc dddd eeee") {
			t.Errorf("the protected words split: %q", lines)
		}
	}
}

// T11 (38b5): Missing finds the pushpin in a heading and nothing in Latin-1, Greek or Cyrillic text.
func TestMissing(t *testing.T) {
	if got := Missing(Bold, "Plan 📌 in 📌 Git ✂"); len(got) == 0 || got[0] != '📌' {
		t.Errorf("Missing = %U", got)
	}
	for _, s := range []string{"Café déjà vu ÿ ¿", "Ελληνικά αβγ", "Кириллица яюэ", "line\nbreak\ttab"} {
		if got := Missing(Sans, s); len(got) != 0 {
			t.Errorf("Missing(%q) = %U", s, got)
		}
	}
	if got := Missing(Sans, "📌📌📌"); len(got) != 1 {
		t.Errorf("distinct runes: %U", got)
	}
}
