package takes

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/nbyoung/tudeo/internal/piece"
	"gopkg.in/yaml.v3"
)

// Stamps maps each next attempt's stem, <scene>.<n>, to the spoken text the last recording script showed for it.
type Stamps map[string]string

func stampsPath(cache, pieceName string) string {
	return filepath.Join(cache, "takes", pieceName+".stamps.yaml")
}

// LoadStamps reads the piece's stamps from the cache (<out>/.cache); a missing or malformed file gives none.
func LoadStamps(cache, pieceName string) Stamps {
	data, err := os.ReadFile(stampsPath(cache, pieceName))
	if err != nil {
		return nil
	}
	var s Stamps
	if yaml.Unmarshal(data, &s) != nil {
		return nil
	}
	return s
}

// Save writes the stamps through a .part file and a rename.
func (s Stamps) Save(cache, pieceName string) error {
	path := stampsPath(cache, pieceName)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	data, err := yaml.Marshal(map[string]string(s))
	if err != nil {
		return err
	}
	return writeAtomic(path, data)
}

// State is what serves a scene's narration.
type State int

const (
	Silent     State = iota // the scene has no narration
	Unrecorded              // no take; the synthetic voice reads
	Placed                  // a take whose words fit
	Rebound                 // a take that --rebind kept after its words changed; it fits the words it was rebound to
	Stale                   // a take whose words no longer fit; the synthetic voice reads, with a warning
)

// Status is one scene's state, as tudeo voice reports it and the recording script shows it.
type Status struct {
	Scene  string
	Spoken string // Speech of the narration; "" for a silent scene
	State  State
	Take   string       // the bound take, or ""
	Final  bool         // the narration is final, and the acceptance still holds
	Next   string       // the next attempt's stem, <scene>.<n>, one above the highest attempt on disk
	Unused []string     // newer attempts that a pin passes over
	Level  *Measurement // the bound take's levelling, when it is known (D8)
	Voice  string       // the scene's resolved voice
}

// Decisions are the options of one tudeo voice run.
type Decisions struct {
	Use    map[string]int // --use: scene to attempt
	Rebind []string       // --rebind: scenes, or "all"
	Accept []string       // --accept: scenes, or "all"
}

// UsageError is a decision that the piece cannot take; tudeo voice exits 2 with it.
type UsageError struct{ Msg string }

func (e UsageError) Error() string { return e.Msg }

func usage(format string, args ...any) error { return UsageError{fmt.Sprintf(format, args...)} }

// Bind matches the listing to the piece's scenes, applies the decisions, and returns the record to write, each
// scene's status, and notes for the author (D5, D6). A note begins "scene <id>: ". voices holds each scene's resolved
// voice (fcb6 M7). A decision that names no scene, an attempt that does not exist, or a scene the decision cannot
// apply to, is a UsageError, and Bind then returns no record.
func Bind(p *piece.Piece, l Listing, old *Record, d Decisions, voices map[string]string, st Stamps) (*Record, []Status, []string, error) {
	if old == nil {
		old = &Record{Piece: p.Name}
	}
	scenes := map[string]piece.Scene{}
	for _, s := range p.Scenes {
		scenes[s.ID] = s
	}
	narrated := func(id string) bool { return piece.Speech(scenes[id].Narration) != "" }
	// The decisions' scenes first, so that a usage error leaves nothing written.
	for id, n := range d.Use {
		s, ok := scenes[id]
		switch {
		case !ok:
			return nil, nil, nil, usage("--use %s.%d: the piece has no scene %q", id, n, id)
		case !narrated(id):
			return nil, nil, nil, usage("--use %s.%d: scene %q has no narration", id, n, id)
		}
		if _, ok := l.file2(s.ID, n); !ok {
			return nil, nil, nil, usage("--use %s.%d names no take in the takes directory", id, n)
		}
	}
	expand := func(flag string, names []string) (all bool, set map[string]bool, err error) {
		set = map[string]bool{}
		for _, n := range names {
			if n == "all" {
				all = true
				continue
			}
			if _, ok := scenes[n]; !ok {
				return false, nil, usage("--%s %s: the piece has no scene %q", flag, n, n)
			}
			set[n] = true
		}
		return all, set, nil
	}
	rebindAll, rebind, err := expand("rebind", d.Rebind)
	if err != nil {
		return nil, nil, nil, err
	}
	acceptAll, accept, err := expand("accept", d.Accept)
	if err != nil {
		return nil, nil, nil, err
	}

	var notes []string
	note := func(id, format string, args ...any) {
		notes = append(notes, fmt.Sprintf("scene %s: %s", id, fmt.Sprintf(format, args...)))
	}
	rec := &Record{File: old.File, Piece: p.Name}
	var sts []Status
	for _, e := range old.Entries {
		if _, ok := scenes[e.Scene]; !ok {
			notes = append(notes, fmt.Sprintf("scene %s: the record's entry names no scene of the piece; it is dropped", e.Scene))
		}
	}
	for _, s := range p.Scenes {
		spoken := piece.Speech(s.Narration)
		status := Status{Scene: s.ID, Spoken: spoken, Voice: voices[s.ID], Next: fmt.Sprintf("%s.%d", s.ID, l.highest(s.ID)+1)}
		prev, had := old.Entry(s.ID)
		if spoken == "" {
			status.State = Silent
			if rebind[s.ID] {
				return nil, nil, nil, usage("--rebind %s: scene %q has no narration, so no take", s.ID, s.ID)
			}
			if accept[s.ID] {
				return nil, nil, nil, usage("--accept %s: scene %q has no narration", s.ID, s.ID)
			}
			sts = append(sts, status)
			continue
		}
		var cur Entry
		fs := l.Takes[s.ID]
		// Binding (D5).
		var pick *File
		pinned := false
		switch n, use := d.Use[s.ID]; {
		case use:
			f, _ := l.file2(s.ID, n)
			pick, pinned = &f, true
		case had && prev.Take != "" && prev.Pinned:
			if f, ok := l.file(s.ID, prev.Take); ok {
				pick, pinned = &f, true
			}
		}
		if pick == nil && len(fs) > 0 {
			pick = &fs[len(fs)-1]
		}
		if had && prev.Take != "" {
			if _, ok := l.file(s.ID, prev.Take); !ok {
				if pick != nil {
					note(s.ID, "the bound take %s is gone; %s serves instead", prev.Take, pick.Name)
				} else {
					note(s.ID, "the bound take %s is gone and no attempt remains; the synthetic voice reads the scene", prev.Take)
				}
			}
		}
		switch {
		case pick == nil:
			cur = Entry{Scene: s.ID, Pos: prev.Pos}
			if had && prev.Take == "" && prev.Final { // a synthetic acceptance, which withdrawal may still end
				cur = prev
			}
		case had && prev.Take == pick.Name:
			cur = prev
			cur.Pinned = pinned
		default:
			text := spoken
			if t, ok := st[fmt.Sprintf("%s.%d", s.ID, pick.N)]; ok {
				text = t
			}
			cur = Entry{Scene: s.ID, Take: pick.Name, Text: text, Pinned: pinned, Pos: prev.Pos}
			if had && prev.Final {
				note(s.ID, "the new take %s withdraws the earlier acceptance", pick.Name)
			}
		}
		if pick != nil && pick.N < l.highest(s.ID) {
			for _, f := range fs {
				if f.N > pick.N {
					status.Unused = append(status.Unused, f.Name)
				}
			}
		}
		// Withdrawal of an acceptance that no longer holds (D6).
		fits := cur.Text != "" && piece.Fold(cur.Text) == piece.Fold(spoken)
		if cur.Final {
			switch {
			case cur.Take != "" && !fits:
				cur.Final = false
				note(s.ID, "the acceptance is withdrawn: the words changed since the take %s was bound", cur.Take)
			case cur.Take == "" && (!fits || cur.Voice != voices[s.ID]):
				note(s.ID, "the acceptance of the synthetic voice is withdrawn: the words or the voice changed")
				cur = Entry{Scene: s.ID, Pos: cur.Pos}
			}
		}
		// --rebind (D6).
		if rebind[s.ID] || rebindAll {
			switch {
			case cur.Take == "":
				if rebind[s.ID] {
					return nil, nil, nil, usage("--rebind %s: scene %q has no take", s.ID, s.ID)
				}
			case fits:
				if rebind[s.ID] {
					note(s.ID, "the take %s already fits the words; nothing to rebind", cur.Take)
				}
			default:
				cur.Text, cur.Rebound, cur.Final = spoken, true, false
				fits = true
			}
		}
		// The state.
		switch {
		case cur.Take == "":
			status.State = Unrecorded
		case !fits:
			status.State = Stale
		case cur.Rebound:
			status.State = Rebound
		default:
			status.State = Placed
		}
		// --accept (D6).
		if accept[s.ID] || acceptAll {
			switch {
			case status.State == Stale:
				if accept[s.ID] {
					return nil, nil, nil, usage("--accept %s: the take %s no longer fits scene %q; record a new take or keep it with --rebind %s", s.ID, cur.Take, s.ID, s.ID)
				}
				note(s.ID, "passed over by --accept all: the take %s no longer fits the words", cur.Take)
			case cur.Take != "":
				cur.Final = true
			default:
				cur = Entry{Scene: s.ID, Text: spoken, Final: true, Voice: voices[s.ID], Pos: cur.Pos}
			}
		}
		status.Take, status.Final = cur.Take, cur.Final
		if cur.Take != "" || cur.Final {
			rec.Entries = append(rec.Entries, cur)
		}
		sts = append(sts, status)
	}
	return rec, sts, notes, nil
}

// file2 returns the file holding the scene's attempt n.
func (l Listing) file2(scene string, n int) (File, bool) {
	for _, f := range l.Takes[scene] {
		if f.N == n {
			return f, true
		}
	}
	return File{}, false
}
