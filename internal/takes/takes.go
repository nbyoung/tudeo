// Package takes places recorded narration in place of the synthetic voice (043c): it finds a piece's takes, reads and
// writes the takes record, chooses the narration source of each scene, and writes the recording script, the captions
// and the transcript.
package takes

import (
	"context"
	"crypto/sha256"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"

	"github.com/nbyoung/tudeo/internal/cut"
	"github.com/nbyoung/tudeo/internal/media"
	"github.com/nbyoung/tudeo/internal/narrate"
	"github.com/nbyoung/tudeo/internal/piece"
	"gopkg.in/yaml.v3"
)

// Dir returns a piece's takes directory, <media_root>/<media>/takes/<piece>/ (S6, S14). The media directory is the
// piece's `media` field, else the name of the workspace's directory, which stands in for the programme's name.
func Dir(mediaRoot string, p *piece.Piece, wsRoot string) (string, error) {
	if mediaRoot == "" {
		return "", fmt.Errorf("the configuration states no media_root, so tudeo cannot find the takes")
	}
	m := p.Media
	if m == "" {
		m = filepath.Base(wsRoot)
	}
	return filepath.Join(mediaRoot, m, "takes", p.Name), nil
}

// A File is one take on disk: <scene>.<n>.<ext> (M2).
type File struct {
	Scene string
	N     int
	Name  string // the file name
}

var nameRe = regexp.MustCompile(`^(.+)\.([0-9]+)\.([A-Za-z0-9]+)$`)

// List returns the files of dir named like takes, by scene, each scene's attempts in rising order. A missing
// directory holds none.
func List(dir string) (map[string][]File, error) {
	entries, err := os.ReadDir(dir)
	if os.IsNotExist(err) {
		return nil, nil
	} else if err != nil {
		return nil, err
	}
	out := map[string][]File{}
	for _, e := range entries {
		if m := nameRe.FindStringSubmatch(e.Name()); m != nil && !e.IsDir() {
			n, _ := strconv.Atoi(m[2])
			out[m[1]] = append(out[m[1]], File{Scene: m[1], N: n, Name: e.Name()})
		}
	}
	for _, fs := range out {
		sort.Slice(fs, func(i, j int) bool { return fs[i].N < fs[j].N })
	}
	return out, nil
}

// Binding records which take serves a scene and the words it stands for (M3).
type Binding struct {
	Scene  string `yaml:"scene"`
	Take   string `yaml:"take"`
	Text   string `yaml:"text"`             // the spoken text when the take was bound
	Pinned bool   `yaml:"pinned,omitempty"` // `tudeo voice --use` pinned it
}

// Record is pieces/<piece>.takes.yaml.
type Record struct {
	Piece    string    `yaml:"piece"`
	Bindings []Binding `yaml:"takes"`
}

// RecordPath returns the takes record beside the piece file.
func RecordPath(p *piece.Piece) string {
	return filepath.Join(filepath.Dir(p.File), p.Name+".takes.yaml")
}

// LoadRecord reads the record; a missing file gives an empty one.
func LoadRecord(p *piece.Piece) (Record, error) {
	r := Record{Piece: p.Name}
	data, err := os.ReadFile(RecordPath(p))
	if os.IsNotExist(err) {
		return r, nil
	} else if err != nil {
		return r, err
	}
	if err := yaml.Unmarshal(data, &r); err != nil {
		return r, fmt.Errorf("%s: %w", RecordPath(p), err)
	}
	return r, nil
}

// Save writes the record, bindings in the piece's scene order.
func (r Record) Save(p *piece.Piece) error {
	order := map[string]int{}
	for i, s := range p.Scenes {
		order[s.ID] = i
	}
	sort.SliceStable(r.Bindings, func(i, j int) bool { return order[r.Bindings[i].Scene] < order[r.Bindings[j].Scene] })
	data, err := yaml.Marshal(r)
	if err != nil {
		return err
	}
	head := "# Written by `tudeo voice`; the author commits it with the piece. The takes themselves stay outside Git.\n"
	return os.WriteFile(RecordPath(p), append([]byte(head), data...), 0o644)
}

// Find returns the scene's binding.
func (r Record) Find(scene string) (Binding, bool) {
	for _, b := range r.Bindings {
		if b.Scene == scene {
			return b, true
		}
	}
	return Binding{}, false
}

// Fits reports whether the binding's words still match the narration, folding case and punctuation at word edges
// and ignoring cues (M4).
func (b Binding) Fits(narration string) bool { return piece.Fold(b.Text) == piece.Fold(narration) }

// Digest returns the first 16 hex digits of the SHA-256 of a file's content.
func Digest(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return fmt.Sprintf("%x", h.Sum(nil))[:16], nil
}

// Take is a narrate.Source for one recorded take (fcb6 A5). Its key holds the file's digest, the levelling target and
// the algorithm's version (M6); the take file stays untouched.
type Take struct {
	Path, Digest string
	FFmpeg       *media.FFmpeg
}

// Key returns the digest, the target and the algorithm's version.
func (t Take) Key(narrate.Narration) string {
	return fmt.Sprintf("%x", sha256.Sum256([]byte(fmt.Sprintf("take %s %.1f %.1f %.2f %s", t.Digest, TargetLUFS, CeilingDBTP, Margin, Algorithm))))[:16]
}

// Synthetic returns false.
func (Take) Synthetic() bool { return false }

// Audio writes the trimmed and levelled take to out.
func (t Take) Audio(ctx context.Context, n narrate.Narration, out string) error {
	if _, err := t.FFmpeg.AudioDuration(ctx, t.Path); err != nil {
		return fmt.Errorf("scene %s: the take %s: %w", n.Scene, filepath.Base(t.Path), err)
	}
	return Level(ctx, t.Path, out)
}

// Selector returns the cut's narration source function (D9, S10). A scene with a binding whose words still fit, and
// whose file exists and holds audio, takes its take; any other scene takes fallback, and a stale or missing take
// warns. A take file without a binding warns that it is not yet placed.
func Selector(ff *media.FFmpeg, dir string, rec Record, fallback narrate.Source) cut.SourceFunc {
	files, _ := List(dir)
	return func(n narrate.Narration, warn func(string)) narrate.Source {
		b, ok := rec.Find(n.Scene)
		if !ok {
			if len(files[n.Scene]) > 0 {
				warn("a take exists but no binding places it; run `tudeo voice` to place it. The synthetic voice reads the scene")
			}
			return fallback
		}
		if !b.Fits(n.Text) {
			warn(fmt.Sprintf("the words changed since the take %s was bound; the synthetic voice reads the scene", b.Take))
			return fallback
		}
		path := filepath.Join(dir, b.Take)
		d, err := Digest(path)
		if err != nil {
			warn(fmt.Sprintf("the take %s cannot be read (%v); the synthetic voice reads the scene", b.Take, err))
			return fallback
		}
		return Take{Path: path, Digest: d, FFmpeg: ff}
	}
}
