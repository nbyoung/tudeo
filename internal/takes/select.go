package takes

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/nbyoung/tudeo/internal/config"
	"github.com/nbyoung/tudeo/internal/cut"
	"github.com/nbyoung/tudeo/internal/media"
	"github.com/nbyoung/tudeo/internal/narrate"
	"github.com/nbyoung/tudeo/internal/piece"
	"github.com/nbyoung/tudeo/internal/workspace"
)

// Set is what the cut and publish read of a piece's takes: the record, the directory and its listing.
type Set struct {
	Record *Record
	Dir    string // "" when no takes directory resolves
	List   Listing
	Cache  string // the narration cache, <out>/.cache/narration
	Piece  *piece.Piece
}

// Load resolves the piece's takes for a cut. It returns warnings, each at the record's position, for a record that
// binds takes when no media root, no media directory or no takes directory exists; a record and no media root together
// draw one warning, and neither draws none. Load fails only on an unreadable directory or record file.
func Load(cfg config.Config, ws workspace.Workspace, p *piece.Piece, s workspace.Series, cache string) (*Set, []piece.Warning, error) {
	set := &Set{Cache: cache, Piece: p, List: Listing{Takes: map[string][]File{}}}
	warns := append([]piece.Warning(nil), ws.Warnings...)
	rec, rw, err := LoadRecord(p)
	var fe *FormatError
	switch {
	case errors.As(err, &fe):
		warns = append(warns, piece.Warning{File: fe.File, Pos: piece.Pos{Line: 1, Col: 1}, Msg: fe.Msg + "; the synthetic voice reads every scene"})
		rec = &Record{File: RecordPath(p), Piece: p.Name}
	case err != nil:
		return nil, nil, err
	}
	warns = append(warns, rw...)
	set.Record = rec
	binds := 0
	for _, e := range rec.Entries {
		if e.Take != "" {
			binds++
		}
	}
	here := func(msg string) {
		if binds > 0 {
			warns = append(warns, piece.Warning{File: RecordPath(p), Pos: piece.Pos{Line: 1, Col: 1}, Msg: msg})
		}
	}
	mediaDir, err := ws.MediaDir(cfg.MediaRoot, p, s)
	switch {
	case errors.Is(err, workspace.ErrNoMediaRoot):
		here("the configuration states no media_root, so no take serves; the synthetic voice reads every scene")
		return set, warns, nil
	case err != nil:
		here("no media name resolves, so no take serves; state `media` in the piece, the series or programme.yaml")
		return set, warns, nil
	}
	if _, err := os.Stat(mediaDir); err != nil {
		here(fmt.Sprintf("the media directory %s does not exist, so no take serves; the synthetic voice reads every scene", mediaDir))
		return set, warns, nil
	}
	dir := Dir(mediaDir, p)
	l, err := List(dir, p)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		here(fmt.Sprintf("the takes directory %s does not exist, so no take serves; the synthetic voice reads every scene", dir))
		return set, warns, nil
	case err != nil:
		return nil, nil, err
	}
	set.Dir, set.List = dir, l
	return set, warns, nil
}

// Fallback is the synthetic voice standing in for a take. Its Key and Synthetic are synth's. Its Audio returns synth's
// error wrapped with the take, the reason and both remedies, so that with no synthesiser a stale take is an error
// (M4).
type Fallback struct {
	narrate.Source
	Take, Reason, Remedy string
}

// Audio runs the synthesiser, and names the take, the reason and the remedies when it fails.
func (f Fallback) Audio(ctx context.Context, n narrate.Narration, out string) error {
	err := f.Source.Audio(ctx, n, out)
	if err != nil && ctx.Err() == nil {
		return fmt.Errorf("scene %s: the take %s %s, and the synthesiser failed (%v); %s", n.Scene, f.Take, f.Reason, err, f.Remedy)
	}
	return err
}

// Selector returns the cut's narration source function. For a scene whose binding fits, or is rebound, and whose file
// holds audio, it returns a Take. For every other narrated scene it returns synth, wrapped in a Fallback where a take
// was meant to serve, with one warning through warn when the words changed since the take was bound, or the take's
// file is gone or holds no audio. Where no takes directory resolves, Load's one warning stands for every scene and the
// selector adds none. A take file without a binding warns that `tudeo voice` has not placed it.
func (s *Set) Selector(ff *media.FFmpeg, synth narrate.Source) cut.SourceFunc {
	return func(n narrate.Narration, warn func(string)) narrate.Source {
		e, bound := s.Record.Entry(n.Scene)
		bound = bound && e.Take != ""
		if s.Dir == "" {
			return synth
		}
		if !bound {
			if len(s.List.Takes[n.Scene]) > 0 {
				warn(fmt.Sprintf("the take %s is not placed; run `tudeo voice` to place it. The synthetic voice reads the scene", s.List.Takes[n.Scene][len(s.List.Takes[n.Scene])-1].Name))
			}
			return synth
		}
		remedy := fmt.Sprintf("record %s.%d, or keep the take with `tudeo voice --rebind %s`", n.Scene, s.List.highest(n.Scene)+1, n.Scene)
		fall := func(reason, why string) narrate.Source {
			warn(why + "; the synthetic voice reads the scene")
			return Fallback{Source: synth, Take: e.Take, Reason: reason, Remedy: remedy}
		}
		if piece.Fold(e.Text) != piece.Fold(n.Text) {
			return fall("no longer fits the scene's words",
				fmt.Sprintf("the words changed since the take %s was bound", e.Take))
		}
		path := filepath.Join(s.Dir, e.Take)
		digest, err := Digest(path)
		if err != nil {
			return fall("is gone", fmt.Sprintf("the take %s cannot be read (%v)", e.Take, err))
		}
		take := Take{Path: path, Digest: digest, Cache: s.Cache, FFmpeg: ff}
		if _, err := os.Stat(filepath.Join(s.Cache, take.Key(n)+".wav")); err != nil {
			if _, err := ff.AudioDuration(context.Background(), path); err != nil {
				return fall("holds no audio", fmt.Sprintf("the take %s holds no audio", e.Take))
			}
		}
		return take
	}
}
