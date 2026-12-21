package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/nbyoung/tudeo/internal/audit"
	"github.com/nbyoung/tudeo/internal/cut"
	"github.com/nbyoung/tudeo/internal/piece"
	"github.com/nbyoung/tudeo/internal/publish"
	"github.com/nbyoung/tudeo/internal/takes"
	"github.com/nbyoung/tudeo/internal/yamlx"
	"gopkg.in/yaml.v3"
)

func runPublish(ctx context.Context, args []string, stdout, stderr io.Writer) error {
	fs := flag.NewFlagSet("publish", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	out := fs.String("out", "", "the cuts directory, as for `tudeo cut`")
	jobs := fs.Int("jobs", 0, "scenes rendered at once")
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
	if *jobs < 0 {
		return usageError{"--jobs is negative"}
	}
	// 1. The configuration, the piece, the workspace and the takes.
	c, err := loadTakesContext(ctx, path, *out, stderr)
	if err != nil {
		return err
	}
	set, warns, err := takes.Load(c.cfg, c.ws, c.p, c.series, c.narrationCache())
	if err != nil {
		return err
	}
	printWarnings(stderr, warns)
	// 2. The audit suggestion, with each cited source fetched.
	printAuditSuggestion(stdout, c, true)
	// 3. The cut, afresh.
	res, err := cut.Run(ctx, c.p, c.ws, cut.Options{Out: c.out, Fresh: true, Jobs: *jobs, Config: c.cfg, Log: stdout, Source: set.Selector(c.ff, c.synth)})
	printWarnings(stderr, res.Warnings)
	if err != nil {
		return err
	}
	// 4. The three files.
	dir := filepath.Join(c.out, "publish", c.p.Name)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	var scenes []publish.Scene
	narrated, final, synthetic := 0, 0, 0
	for i, s := range c.p.Scenes {
		spoken := piece.Speech(s.Narration)
		pl := res.Scenes[i]
		ps := publish.Scene{ID: s.ID, Spoken: spoken, Start: pl.Start, Narration: pl.Narration, Synthetic: pl.Synthetic}
		if spoken != "" {
			narrated++
			e, ok := set.Record.Entry(s.ID)
			if !pl.Synthetic {
				ps.Rebound = ok && e.Rebound
			} else {
				synthetic++
			}
			if ok && e.Final && piece.Fold(e.Text) == piece.Fold(spoken) &&
				(e.Take != "" && !pl.Synthetic || e.Take == "" && e.Voice == c.p.ResolveVoice(s, c.series.Voice, c.cfg.DefaultVoice)) {
				final++
			}
		}
		scenes = append(scenes, ps)
	}
	base := filepath.Join(dir, c.p.Name)
	mp4 := base + ".mp4"
	if err := linkOrCopy(res.Path, mp4); err != nil {
		return err
	}
	title, sources := c.transcriptSources()
	if err := writeFileAtomic(base+".vtt", []byte(publish.VTT(c.p.Name, scenes))); err != nil {
		return err
	}
	if err := writeFileAtomic(base+".transcript.md", []byte(publish.Transcript(title, c.p.Name, res.Duration, scenes, sources))); err != nil {
		return err
	}
	// 5. The report.
	fmt.Fprintf(stdout, "%s\n%s\n%s\n", mp4, base+".vtt", base+".transcript.md")
	fmt.Fprintf(stdout, "length %s\n", res.Duration.Round(100*time.Millisecond))
	fmt.Fprintf(stdout, "narration final in %d of %d; a synthetic voice reads %d\n", final, narrated, synthetic)
	return nil
}

// linkOrCopy makes dst a hard link to src, or a copy where the link fails, through a .part name and a rename.
func linkOrCopy(src, dst string) error {
	part := dst + ".part"
	os.Remove(part)
	if err := os.Link(src, part); err != nil {
		in, err := os.Open(src)
		if err != nil {
			return err
		}
		defer in.Close()
		f, err := os.Create(part)
		if err != nil {
			return err
		}
		if _, err := io.Copy(f, in); err != nil {
			f.Close()
			os.Remove(part)
			return err
		}
		if err := f.Close(); err != nil {
			os.Remove(part)
			return err
		}
	}
	if err := os.Rename(part, dst); err != nil {
		os.Remove(part)
		return err
	}
	return nil
}

// transcriptSources returns the piece's title and its sources as the transcript lists them: the URL that programme.yaml
// gives each id, or the source's own url outside a workspace (D14). The commit the last audit read waits for 3fac.
func (c *takesContext) transcriptSources() (string, []publish.Source) {
	ap, err := audit.LoadPiece(c.p.File)
	if err != nil {
		return "", nil
	}
	urls := map[string]string{}
	if c.ws.Programme {
		file := filepath.Join(c.ws.Root, "programme.yaml")
		if data, err := os.ReadFile(file); err == nil {
			if doc, _ := yamlx.Decode(file, data); doc != nil {
				for _, it := range yamlx.Items(yamlx.Value(doc.Root, "sources")) {
					id, url := yamlx.Value(it, "id"), yamlx.Value(it, "url")
					if id != nil && url != nil && id.Kind == yaml.ScalarNode && url.Kind == yaml.ScalarNode {
						urls[id.Value] = url.Value
					}
				}
			}
		}
	}
	var out []publish.Source
	for _, s := range ap.Sources {
		url := s.URL
		if u, ok := urls[s.ID]; ok {
			url = u
		}
		out = append(out, publish.Source{ID: s.ID, URL: url, Commit: s.Commit, Paths: s.Paths})
	}
	return ap.Title, out
}
