package audit

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/nbyoung/tudeo/internal/mirror"
)

// Status reports whether the piece's sources have moved since its last audit, and which scenes no audit has read
// (M6, M7), and suggests an audit on that basis. The report never fails the command: only an unreadable input does.
func Status(ctx context.Context, o Options) (string, error) {
	p, err := LoadPiece(filepath.Join(o.Root, o.PieceRel))
	if err != nil {
		return "", err
	}
	var b strings.Builder
	w := func(format string, args ...any) { fmt.Fprintf(&b, format, args...) }
	rel := filepath.ToSlash(o.PieceRel)
	rec, err := LoadRecord(o.RecordFile())
	if err != nil {
		if !os.IsNotExist(err) {
			return "", err
		}
		w("%s: no audit recorded.\nsuggest: tudeo audit %s\n", o.stem(), rel)
		return b.String(), nil
	}
	cache, err := o.cache()
	if err != nil {
		return "", err
	}
	w("%s: audited %s (brief %s), %d findings recorded by %s", o.stem(), rec.Audit.Date, rec.Audit.Brief,
		len(rec.Findings), rec.Audit.Recorder)
	if rec.Audit.Model != "" {
		w(" on %s", rec.Audit.Model)
	}
	w("\n")
	suggest := false
	for _, s := range rec.Audit.Sources {
		m := mirror.Open(cache, s.URL)
		if err := o.sync(ctx, m); err != nil {
			w("source %s: unreadable: %v\n", s.ID, firstLine(err))
			suggest = true
			continue
		}
		tip, err := m.Tip(ctx)
		if err != nil {
			return "", err
		}
		fetched := "never fetched"
		if t, ok := m.Fetched(); ok {
			fetched = "mirror fetched " + t.UTC().Format(time.RFC3339)
		}
		w("source %s: read %s, tip %s (%s)\n", s.ID, short(s.Read), short(tip), fetched)
		var moved, same []string
		for _, pth := range s.Paths {
			if objectID(ctx, m, s.Read, pth) != objectID(ctx, m, tip, pth) {
				moved = append(moved, pth)
			} else {
				same = append(same, pth)
			}
		}
		if len(moved) > 0 {
			suggest = true
			w("  moved: %s\n", strings.Join(moved, ", "))
		}
		if len(same) > 0 {
			w("  unchanged: %s\n", strings.Join(same, ", "))
		}
	}
	audited := map[string]string{}
	for _, s := range rec.Scenes {
		audited[s.ID] = s.Digest
	}
	var unaudited []string
	for _, sc := range p.Scenes {
		d, ok := audited[sc.ID]
		switch {
		case !ok:
			unaudited = append(unaudited, sc.ID+" (new)")
		case d != sc.Digest():
			unaudited = append(unaudited, sc.ID+" (text changed)")
		}
	}
	if len(unaudited) > 0 {
		suggest = true
		w("unaudited scenes: %s\n", strings.Join(unaudited, ", "))
	} else {
		w("every scene's text is the text the audit read\n")
	}
	if suggest {
		w("suggest: tudeo audit %s\n", rel)
	} else {
		w("no audit suggested\n")
	}
	return b.String(), nil
}

func short(c string) string {
	if len(c) > 7 {
		return c[:7]
	}
	return c
}
