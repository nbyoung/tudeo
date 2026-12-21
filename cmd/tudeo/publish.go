package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/nbyoung/tudeo/internal/narrate"
	"github.com/nbyoung/tudeo/internal/piece"
	"github.com/nbyoung/tudeo/internal/takes"
	"github.com/nbyoung/tudeo/internal/workspace"
)

func runPublish(ctx context.Context, args []string, stdout, stderr io.Writer) error {
	fs := flag.NewFlagSet("publish", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	out := fs.String("out", "", "output directory, the one `tudeo cut` wrote to")
	var path string
	for len(args) > 0 {
		if err := fs.Parse(args); err != nil {
			return usageError{err.Error()}
		}
		args = fs.Args()
		if len(args) > 0 {
			if path != "" {
				return usageError{"more than one piece given"}
			}
			path, args = args[0], args[1:]
		}
	}
	if path == "" {
		return usageError{"no piece given"}
	}
	c, err := loadTakes(ctx, path, *out, stderr)
	if err != nil {
		return err
	}
	series, ws2 := c.ws.Series(c.p.Name, c.p.Series, workspace.Place{File: c.p.File, Pos: c.p.Pos, SeriesPos: c.p.SeriesPos})
	printWarnings(stderr, ws2)
	selector := c.source()
	cache := filepath.Join(c.out, ".cache", "narration")
	if err := os.MkdirAll(cache, 0o755); err != nil {
		return err
	}
	var scenes []takes.Timed
	var pads []time.Duration
	for _, sc := range c.p.Scenes {
		voice := c.p.ResolveVoice(sc, series.Voice, c.cfg.DefaultVoice)
		n := narrate.Narration{Piece: c.p.Name, Scene: sc.ID, Text: piece.Speech(sc.Narration), Voice: voice}
		src := selector(n, func(msg string) {
			fmt.Fprintf(stderr, "%s:%d:%d: warning: scene %q: %s\n", c.p.File, sc.Pos.Line, sc.Pos.Col, sc.ID, msg)
		})
		t := takes.Timed{ID: sc.ID, Spoken: n.Text, Synthetic: src.Synthetic()}
		if n.Text != "" {
			wav := filepath.Join(cache, src.Key(n)+".wav") // the cut's own cache entry, made if the cut has not
			if _, err := os.Stat(wav); err != nil {
				part := wav + ".part.wav"
				if err := src.Audio(ctx, n, part); err != nil {
					os.Remove(part)
					return err
				}
				if err := os.Rename(part, wav); err != nil {
					return err
				}
			}
			if t.Narration, err = c.ff.AudioDuration(ctx, wav); err != nil {
				return err
			}
		}
		scenes = append(scenes, t)
		pads = append(pads, c.p.ResolvePad(sc))
	}
	timed := takes.Layout(scenes, pads)
	last := timed[len(timed)-1]
	total := last.Start + last.Narration + pads[len(pads)-1]
	vtt := filepath.Join(c.out, c.p.Name+".vtt")
	md := filepath.Join(c.out, c.p.Name+".transcript.md")
	if err := os.WriteFile(vtt, []byte(takes.VTT(c.p.Name, timed)), 0o644); err != nil {
		return err
	}
	if err := os.WriteFile(md, []byte(takes.Transcript(c.p, timed, total)), 0o644); err != nil {
		return err
	}
	fmt.Fprintf(stdout, "%s\n%s\n", vtt, md)
	return nil
}
