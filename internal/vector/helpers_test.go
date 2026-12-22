package vector

import (
	"context"
	"image"
	"image/png"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/nbyoung/tudeo/internal/fonts"
	"github.com/nbyoung/tudeo/internal/media"
	"github.com/nbyoung/tudeo/internal/scene"
	"github.com/nbyoung/tudeo/internal/theme"
)

func needDot(t *testing.T) {
	t.Helper()
	if _, err := exec.LookPath("dot"); err != nil {
		t.Skip("dot is not on PATH")
	}
}

// needSVG returns ffmpeg, and skips when it is absent or decodes no SVG.
func needSVG(t *testing.T) *media.FFmpeg {
	t.Helper()
	ff, err := media.Probe(context.Background())
	if err != nil {
		t.Skip(err)
	}
	err = ff.DrawSVG(context.Background(), media.SVG{Doc: []byte(tinySVG), Canvas: image.Pt(8, 8), At: image.Rect(0, 0, 8, 8)},
		filepath.Join(t.TempDir(), "p.png"))
	if err != nil {
		t.Skip("ffmpeg has no SVG decoder: ", err)
	}
	return ff
}

func installed(t *testing.T) *fonts.Set {
	t.Helper()
	set, err := fonts.Install(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return set
}

func calm(t *testing.T) *theme.Theme {
	t.Helper()
	th, findings := theme.Load("../../testdata/theme", "calm", theme.Ref{})
	if th.Name != "calm" {
		t.Fatalf("the calm theme does not load: %v", findings)
	}
	return th
}

type warnings struct {
	mu   sync.Mutex
	list []string
}

func (w *warnings) add(path, msg string) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.list = append(w.list, path+": "+msg)
}

func (w *warnings) has(sub string) bool {
	for _, l := range w.list {
		if strings.Contains(l, sub) {
			return true
		}
	}
	return false
}

func renderEnv(t *testing.T, th *theme.Theme) (scene.Env, *warnings) {
	t.Helper()
	w := &warnings{}
	return scene.Env{Fonts: installed(t), FFmpeg: needSVG(t), Work: t.TempDir(), Theme: th, Warn: w.add}, w
}

// workspace copies testdata into a temporary directory and returns it.
func fixture(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	err := filepath.WalkDir("testdata", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		data, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel("testdata", p)
		write(t, root, rel, string(data))
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return root
}

func write(t *testing.T, dir, name, text string) {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func read(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func vscene(dir, source string) scene.Scene {
	return scene.Scene{ID: "d", Form: "vector", Fidelity: scene.Rendered, Dir: dir,
		Visual: map[string]any{"source": source, "describe": "d"}}
}

type pixels struct{ img image.Image }

func still(t *testing.T, path string) pixels {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	img, err := png.Decode(f)
	if err != nil {
		t.Fatal(err)
	}
	if img.Bounds().Dx() != 1920 || img.Bounds().Dy() != 1080 {
		t.Fatalf("the still is %v", img.Bounds())
	}
	return pixels{img}
}

func (p pixels) at(x, y int) theme.Colour {
	r, g, b, _ := p.img.At(x, y).RGBA()
	return theme.Colour{R: uint8(r >> 8), G: uint8(g >> 8), B: uint8(b >> 8)}
}

// drawn returns the bounds of the pixels that differ from the ground, and how many pixels hold c.
func (p pixels) drawn(ground, c theme.Colour) (bounds image.Rectangle, n int) {
	for y := 0; y < 1080; y++ {
		for x := 0; x < 1920; x++ {
			got := p.at(x, y)
			if got != ground {
				bounds = bounds.Union(image.Rect(x, y, x+1, y+1))
			}
			if got == c {
				n++
			}
		}
	}
	return bounds, n
}

// fake puts a directory of shell scripts, alone, on PATH.
func fake(t *testing.T, scripts map[string]string) {
	t.Helper()
	dir := t.TempDir()
	for name, body := range scripts {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("#!/bin/sh\n"+body+"\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", dir)
}
