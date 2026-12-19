package takes

import (
	"fmt"
	"strings"

	"github.com/nbyoung/tudeo/internal/piece"
)

// Status is what serves a scene's narration.
type Status struct {
	Scene   string
	Spoken  string // piece.Speech of the narration; "" for a silent scene
	Take    string // the bound take, or ""
	State   string // "placed", "stale", "unrecorded" or "silent"
	Next    string // the file name of the next attempt, without its extension
	Pinned  bool
	Attempt int // the highest attempt on disk, 0 for none
}

// Bind matches the takes on disk to the piece's scenes and returns the record to write (M2, M3). A scene binds to the
// highest attempt, or to the one `use` pins. A binding stays while its file is still the one that serves; a newer
// attempt binds afresh, to the scene's current words. A pinned binding stays until `use` names another attempt.
func Bind(p *piece.Piece, files map[string][]File, old Record, use map[string]int) (Record, []Status, error) {
	rec := Record{Piece: p.Name}
	var sts []Status
	for sc, n := range use {
		found := false
		for _, f := range files[sc] {
			found = found || f.N == n
		}
		if !found {
			return rec, nil, fmt.Errorf("--use %s.%d names no take in the takes directory", sc, n)
		}
	}
	for _, s := range p.Scenes {
		text := piece.Speech(s.Narration)
		st := Status{Scene: s.ID, Spoken: text, State: "unrecorded", Next: fmt.Sprintf("%s.1", s.ID)}
		fs := files[s.ID]
		if len(fs) > 0 {
			st.Attempt = fs[len(fs)-1].N
			st.Next = fmt.Sprintf("%s.%d", s.ID, st.Attempt+1)
		}
		if text == "" {
			st.State = "silent"
			sts = append(sts, st)
			continue
		}
		prev, had := old.Find(s.ID)
		var pick *File
		switch n, pinned := use[s.ID]; {
		case pinned:
			for i := range fs {
				if fs[i].N == n {
					pick = &fs[i]
				}
			}
			st.Pinned = true
		case had && prev.Pinned && has(fs, prev.Take):
			st.Pinned = true
			pick = byName(fs, prev.Take)
		case len(fs) > 0:
			pick = &fs[len(fs)-1]
		}
		if pick != nil {
			b := Binding{Scene: s.ID, Take: pick.Name, Text: text, Pinned: st.Pinned}
			if had && prev.Take == pick.Name {
				b.Text = prev.Text // the same file keeps its words; a changed script leaves it stale
			}
			rec.Bindings = append(rec.Bindings, b)
			st.Take, st.State = b.Take, "placed"
			if !b.Fits(text) {
				st.State = "stale"
			}
		}
		sts = append(sts, st)
	}
	return rec, sts, nil
}

func has(fs []File, name string) bool { return byName(fs, name) != nil }

func byName(fs []File, name string) *File {
	for i := range fs {
		if fs[i].Name == name {
			return &fs[i]
		}
	}
	return nil
}

// Script returns the recording script: each scene's spoken text, the cue marks, and the next attempt's file name (M7).
func Script(p *piece.Piece, title, dir string, sts []Status) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# Recording script: %s\n\n", title)
	fmt.Fprintf(&b, "Piece `%s`, %d scenes. Save each take in the takes directory under the name shown, in any audio format "+
		"that ffprobe reads. Record every take of a piece with the same microphone in the same room. Leave about half a "+
		"second of silence before and after the words: `tudeo` trims it and levels every take to the same loudness. "+
		"A later attempt takes the next number and serves in place of the earlier one.\n\n", p.Name, len(p.Scenes))
	fmt.Fprintf(&b, "Takes directory: `%s`\n\n", dir)
	b.WriteString("A ▸ marks a cue, where the picture changes; a short beat there helps.\n\n")
	for i, s := range p.Scenes {
		st := sts[i]
		if st.State == "silent" {
			fmt.Fprintf(&b, "## %d. %s\n\nThe scene has no narration.\n\n", i+1, s.ID)
			continue
		}
		read := strings.Join(strings.Fields(piece.CueRe().ReplaceAllString(s.Narration, " ▸ ")), " ")
		fmt.Fprintf(&b, "## %d. %s → `%s.<ext>`\n\n> %s\n\n", i+1, s.ID, st.Next, read)
		fmt.Fprintf(&b, "Words: %d. State: %s", len(strings.Fields(st.Spoken)), st.State)
		if st.Take != "" {
			fmt.Fprintf(&b, " (`%s`)", st.Take)
		}
		b.WriteString("\n\n")
	}
	return b.String()
}
