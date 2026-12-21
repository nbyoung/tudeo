// Package takes places recorded narration in place of the synthetic voice (043c): it finds a piece's takes, reads and
// writes the takes record, binds takes to scenes, levels them, chooses the narration source of each scene, and writes
// the recording script. The captions and the transcript live in internal/publish.
package takes

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/nbyoung/tudeo/internal/media"
	"github.com/nbyoung/tudeo/internal/piece"
)

// Dir returns the piece's takes directory, <media dir>/takes/<piece> (S14).
func Dir(mediaDir string, p *piece.Piece) string {
	return filepath.Join(mediaDir, "takes", p.Name)
}

// A File is one narration take: <scene>.<n>.<ext> in the takes directory (M2).
type File struct {
	Scene string
	N     int    // the attempt, from 1
	Name  string // the file name
}

// Listing is what a takes directory holds for a piece.
type Listing struct {
	Takes  map[string][]File // each narrated scene's attempts, in rising order of N
	Strays []Stray           // files that serve no scene, each with the reason
}

// A Stray is a file in the takes directory that serves no scene.
type Stray struct{ Name, Reason string }

var nameRe = regexp.MustCompile(`^([a-z0-9][a-z0-9-]*)\.([0-9]+)\.([A-Za-z0-9]+)$`)

// List reads dir against the piece. A missing directory returns an empty listing and an error that satisfies
// errors.Is(err, fs.ErrNotExist).
func List(dir string, p *piece.Piece) (Listing, error) {
	l := Listing{Takes: map[string][]File{}}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return l, err
	}
	narrated := map[string]bool{}
	known := map[string]bool{}
	for _, s := range p.Scenes {
		known[s.ID] = true
		narrated[s.ID] = piece.Speech(s.Narration) != ""
	}
	type key struct {
		scene string
		n     int
	}
	byAttempt := map[key][]File{}
	for _, e := range entries {
		name := e.Name()
		if strings.HasPrefix(name, ".") || e.IsDir() {
			continue
		}
		m := nameRe.FindStringSubmatch(name)
		if m == nil {
			l.Strays = append(l.Strays, Stray{name, "the name is not <scene>.<n>.<ext>"})
			continue
		}
		n, _ := strconv.Atoi(m[2])
		switch {
		case !known[m[1]]:
			l.Strays = append(l.Strays, Stray{name, fmt.Sprintf("the piece has no scene %q", m[1])})
		case !narrated[m[1]]:
			l.Strays = append(l.Strays, Stray{name, fmt.Sprintf("scene %q has no narration", m[1])})
		case n < 1:
			l.Strays = append(l.Strays, Stray{name, "attempts count from 1"})
		default:
			k := key{m[1], n}
			byAttempt[k] = append(byAttempt[k], File{Scene: m[1], N: n, Name: name})
		}
	}
	for k, fs := range byAttempt {
		if len(fs) > 1 { // both are set aside, so the next lower attempt serves
			for _, f := range fs {
				l.Strays = append(l.Strays, Stray{f.Name, fmt.Sprintf("another file also holds attempt %d of scene %q", k.n, k.scene)})
			}
			continue
		}
		l.Takes[k.scene] = append(l.Takes[k.scene], fs[0])
	}
	for _, fs := range l.Takes {
		sort.Slice(fs, func(i, j int) bool { return fs[i].N < fs[j].N })
	}
	sort.Slice(l.Strays, func(i, j int) bool { return l.Strays[i].Name < l.Strays[j].Name })
	return l, nil
}

// Audible returns the listing without the files that ffprobe finds to hold no audio; each becomes a stray. It serves
// tudeo voice, which never binds such a file (D10, D16).
func Audible(ctx context.Context, ff *media.FFmpeg, dir string, l Listing) (Listing, error) {
	out := Listing{Takes: map[string][]File{}, Strays: append([]Stray(nil), l.Strays...)}
	for scene, fs := range l.Takes {
		for _, f := range fs {
			if _, err := ff.AudioDuration(ctx, filepath.Join(dir, f.Name)); err != nil {
				if ctx.Err() != nil {
					return l, ctx.Err()
				}
				out.Strays = append(out.Strays, Stray{f.Name, "ffprobe finds no audio in it"})
				continue
			}
			out.Takes[scene] = append(out.Takes[scene], f)
		}
	}
	sort.Slice(out.Strays, func(i, j int) bool { return out.Strays[i].Name < out.Strays[j].Name })
	return out, nil
}

// highest returns the highest attempt on disk for the scene, or 0.
func (l Listing) highest(scene string) int {
	fs := l.Takes[scene]
	if len(fs) == 0 {
		return 0
	}
	return fs[len(fs)-1].N
}

func (l Listing) file(scene, name string) (File, bool) {
	for _, f := range l.Takes[scene] {
		if f.Name == name {
			return f, true
		}
	}
	return File{}, false
}
