package audit

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/nbyoung/tudeo/internal/piece"
)

func hashOf(t *testing.T, dir, scene string) SceneHash {
	t.Helper()
	p, _, err := piece.Parse([]byte("piece: p\nscenes:\n"+scene), "p.yaml")
	if err != nil {
		t.Fatal(err)
	}
	return Hashes(p, dir)[0]
}

// T1: each field's digest changes with its text alone (D5, M7).
func TestHashes(t *testing.T) {
	dir := t.TempDir()
	base := "  - {id: a, form: text, narration: 'The gates open [[c]] once, then close.', visual: {heading: Head, points: [one, two], steps: [{run: ls}], line: x, describe: 'A card  here'}}\n"
	h := hashOf(t, dir, base)
	if h.Narration != piece.FoldDigest("The gates open once, then close.") || len(h.Visual) != 8 || len(h.Describe) != 8 {
		t.Fatalf("%+v", h)
	}
	type c struct {
		name, scene            string
		narr, visual, describe bool // whether each digest changes
	}
	sc := func(narr, visual string) string {
		return "  - {id: a, form: text, narration: " + narr + ", visual: {" + visual + "}}\n"
	}
	v := "heading: Head, points: [one, two], steps: [{run: ls}], line: x, describe: 'A card  here'"
	for _, x := range []c{
		{"a cue moved", sc("'[[c]] The gates open once, then close.'", v), false, false, false},
		{"case changed", sc("'the GATES open once, then close.'", v), false, false, false},
		{"edge punctuation moved", sc("'The gates open, once then close'", v), false, false, false},
		{"a line reflowed", sc("\"The gates\\n  open once, then close.\"", v), false, false, false},
		{"a word changed", sc("'The gates open twice, then close.'", v), true, false, false},
		{"a heading", sc("'The gates open once, then close.'", "heading: Tail, points: [one, two], steps: [{run: ls}], line: x, describe: 'A card here'"), false, true, false},
		{"a point", sc("'The gates open once, then close.'", "heading: Head, points: [one, three], steps: [{run: ls}], line: x, describe: 'A card here'"), false, true, false},
		{"a step", sc("'The gates open once, then close.'", "heading: Head, points: [one, two], steps: [{run: pwd}], line: x, describe: 'A card here'"), false, true, false},
		{"a line", sc("'The gates open once, then close.'", "heading: Head, points: [one, two], steps: [{run: ls}], line: y, describe: 'A card here'"), false, true, false},
		{"describe reflowed", sc("'The gates open once, then close.'", "heading: Head, points: [one, two], steps: [{run: ls}], line: x, describe: \"A card\\n here\""), false, false, false},
		{"describe reworded", sc("'The gates open once, then close.'", "heading: Head, points: [one, two], steps: [{run: ls}], line: x, describe: 'A new card'"), false, false, true},
	} {
		g := hashOf(t, dir, x.scene)
		if (g.Narration != h.Narration) != x.narr || (g.Visual != h.Visual) != x.visual || (g.Describe != h.Describe) != x.describe {
			t.Errorf("%s: %+v against %+v", x.name, g, h)
		}
	}
	// A vector source edited and missing.
	vec := "  - {id: a, form: vector, visual: {source: d.dot}}\n"
	missing := hashOf(t, dir, vec)
	os.WriteFile(filepath.Join(dir, "d.dot"), []byte("digraph{a}"), 0o644)
	one := hashOf(t, dir, vec)
	os.WriteFile(filepath.Join(dir, "d.dot"), []byte("digraph{b}"), 0o644)
	two := hashOf(t, dir, vec)
	if missing.Visual == "" || missing.Visual == one.Visual || one.Visual == two.Visual {
		t.Errorf("vector %s %s %s", missing.Visual, one.Visual, two.Visual)
	}
	// A silent scene, and a scene with no visual.
	silent := hashOf(t, dir, "  - {id: a, form: text, visual: {heading: H}}\n")
	bare := hashOf(t, dir, "  - {id: a, form: text, narration: Hi.}\n")
	if silent.Narration != "" || silent.Visual == "" || silent.Describe != "" || bare.Visual != "" || bare.Describe != "" || bare.Narration == "" {
		t.Errorf("%+v %+v", silent, bare)
	}
}
