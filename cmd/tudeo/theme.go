package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/nbyoung/tudeo/internal/fonts"
	"github.com/nbyoung/tudeo/internal/media"
	"github.com/nbyoung/tudeo/internal/theme"
	"github.com/nbyoung/tudeo/internal/theme/swatch"
	"github.com/nbyoung/tudeo/internal/yamlx"
	"gopkg.in/yaml.v3"
)

// runTheme resolves a workspace's theme, prints its slots and checked pairs, and with --swatch draws them.
func runTheme(ctx context.Context, args []string, stdout, stderr io.Writer) error {
	fs := flag.NewFlagSet("theme", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	name := fs.String("theme", "", "the theme to resolve")
	series := fs.String("series", "", "the series whose theme to resolve")
	out := fs.String("swatch", "", "write a 1920×1080 swatch PNG here")
	var root string
	for len(args) > 0 {
		if err := fs.Parse(args); err != nil {
			return usageError{err.Error()}
		}
		args = fs.Args()
		if len(args) > 0 {
			if root != "" {
				return usageError{"more than one workspace given"}
			}
			root, args = args[0], args[1:]
		}
	}
	if root == "" {
		return usageError{"no workspace given"}
	}
	if *name == "" {
		*name = seriesTheme(root, *series)
	}
	t, ws := theme.Load(root, *name, theme.Ref{File: root, Line: 1, Col: 1})
	for _, w := range ws {
		fmt.Fprintln(stderr, w)
	}
	fmt.Fprintf(stdout, "theme %s (brand %s) digest %s contrast %s margin %g%% logo %s\n", t.Name, t.Brand, t.Digest, t.Contrast, t.Margin*100, t.Logo)
	for _, s := range []struct {
		n string
		c theme.Colour
	}{{"background", t.Background}, {"panel", t.Panel}, {"text", t.Text}, {"heading", t.Heading}, {"emphasis", t.Emphasis},
		{"muted", t.Muted}, {"rule", t.Rule}, {"terminal.background", t.Terminal.Background}, {"terminal.text", t.Terminal.Text},
		{"terminal.prompt", t.Terminal.Prompt}} {
		fmt.Fprintf(stdout, "  %-20s %s\n", s.n, s.c.Hex())
	}
	for _, p := range t.Pairs() {
		v := "pass"
		if p.Ratio+1e-9 < t.Floor {
			v = "BELOW"
		}
		fmt.Fprintf(stdout, "  pair %-16s on %-20s %6.2f:1 %s\n", p.Text, p.Ground, p.Ratio, v)
	}
	if *out == "" {
		return nil
	}
	ff, err := media.Probe(ctx)
	if err != nil {
		return err
	}
	tmp, err := os.MkdirTemp("", "tudeo-theme-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	f, err := fonts.Install(filepath.Join(tmp, "fonts"))
	if err != nil {
		return err
	}
	abs, err := filepath.Abs(*out)
	if err != nil {
		return err
	}
	return swatch.Draw(ctx, ff, f, t, "Theme swatch", tmp, abs)
}

// seriesTheme returns the `theme` of series/<series>.yaml, or "" (a helper of the command that step 5 of a214 removes).
func seriesTheme(root, series string) string {
	if series == "" || series != filepath.Base(series) {
		return ""
	}
	data, err := os.ReadFile(filepath.Join(root, "series", series+".yaml"))
	if err != nil {
		return ""
	}
	d, _ := yamlx.Decode("", data)
	if d == nil {
		return ""
	}
	if v := yamlx.Value(d.Root, "theme"); v != nil && v.Kind == yaml.ScalarNode {
		return v.Value
	}
	return ""
}
