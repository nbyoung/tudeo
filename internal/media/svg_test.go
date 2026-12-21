package media

import (
	"context"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func svgDoc(attrs, body string) []byte {
	return []byte(`<?xml version="1.0"?><!-- c --><svg xmlns="http://www.w3.org/2000/svg" ` + attrs + `>` + body + `</svg>`)
}

// T8 (0ed2): SVGExtent.
func TestSVGExtent(t *testing.T) {
	for _, c := range []struct {
		name, attrs string
		x, y, w, h  float64
	}{
		{"viewBox", `viewBox="10 20 30 40" width="5mm"`, 10, 20, 30, 40},
		{"viewBox commas", `viewBox="0,0,100,50"`, 0, 0, 100, 50},
		{"unitless", `width="100" height="50"`, 0, 0, 100, 50},
		{"px", `width="100px" height="50px"`, 0, 0, 100, 50},
		{"pt", `width="75pt" height="30pt"`, 0, 0, 100, 40},
		{"mm", `width="25.4mm" height="50.8mm"`, 0, 0, 96, 192},
		{"in", `width="1in" height="2in"`, 0, 0, 96, 192},
	} {
		x, y, w, h, err := SVGExtent(svgDoc(c.attrs, ""))
		if err != nil || !near(x, c.x) || !near(y, c.y) || !near(w, c.w) || !near(h, c.h) {
			t.Errorf("%s: %v %v %v %v, %v", c.name, x, y, w, h, err)
		}
	}
	for name, doc := range map[string][]byte{
		"percent without viewBox": svgDoc(`width="100%" height="100%"`, ""),
		"no geometry":             svgDoc(``, ""),
		"no root":                 []byte(`<?xml version="1.0"?>`),
		"not svg":                 []byte(`not an svg`),
		"another root":            []byte(`<html/>`),
	} {
		if _, _, _, _, err := SVGExtent(doc); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}

func near(a, b float64) bool { d := a - b; return d < 1e-6 && d > -1e-6 }

func ffmpeg(t *testing.T) *FFmpeg {
	t.Helper()
	ff, err := Probe(context.Background())
	if err != nil {
		t.Skip("ffmpeg is absent")
	}
	return ff
}

func readPNG(t *testing.T, path string) image.Image {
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
	return img
}

func rgba8(img image.Image, x, y int) (r, g, b, a int) {
	R, G, B, A := img.At(x, y).RGBA()
	return int(R >> 8), int(G >> 8), int(B >> 8), int(A >> 8)
}

func abs(a int) int {
	if a < 0 {
		return -a
	}
	return a
}

// T16 (0ed2): DrawSVG.
func TestDrawSVG(t *testing.T) {
	ff := ffmpeg(t)
	ctx := context.Background()
	dir := t.TempDir()
	red := svgDoc(`viewBox="0 0 10 10"`, `<rect width="10" height="10" fill="#ff0000"/>`)
	if _, _, _, _, err := SVGExtent(red); err != nil {
		t.Fatal(err)
	}

	t.Run("ground", func(t *testing.T) {
		out := filepath.Join(dir, "g.png")
		s := SVG{Doc: red, Canvas: image.Pt(400, 300), At: image.Rect(50, 40, 350, 260), Ground: "#212326"}
		if err := ff.DrawSVG(ctx, s, out); err != nil {
			t.Fatal(err)
		}
		img := readPNG(t, out)
		if img.Bounds().Size() != s.Canvas {
			t.Fatalf("size %v", img.Bounds())
		}
		if _, _, _, a := rgba8(img, 0, 0); a != 255 {
			t.Errorf("not opaque: %d", a)
		}
		for _, p := range []image.Point{{0, 0}, {399, 299}, {10, 150}, {390, 150}, {200, 10}, {200, 290}, {49, 40}, {350, 259}} {
			if r, g, b, _ := rgba8(img, p.X, p.Y); r != 0x21 || g != 0x23 || b != 0x26 {
				t.Errorf("(%d,%d) = %d %d %d, want the ground", p.X, p.Y, r, g, b)
			}
		}
		// the drawing keeps its shape (10×10 in 300×220): it is 220 wide, centred in At, red inside.
		if r, g, b, _ := rgba8(img, 200, 150); r < 250 || g > 5 || b > 5 {
			t.Errorf("centre = %d %d %d", r, g, b)
		}
	})
	t.Run("transparent", func(t *testing.T) {
		out := filepath.Join(dir, "t.png")
		s := SVG{Doc: red, Canvas: image.Pt(400, 300), At: image.Rect(100, 50, 300, 250)}
		if err := ff.DrawSVG(ctx, s, out); err != nil {
			t.Fatal(err)
		}
		img := readPNG(t, out)
		if _, _, _, a := rgba8(img, 0, 0); a != 0 {
			t.Errorf("corner alpha %d", a)
		}
		if _, _, _, a := rgba8(img, 399, 299); a != 0 {
			t.Errorf("corner alpha %d", a)
		}
		if r, _, _, a := rgba8(img, 200, 150); a != 255 || r < 250 {
			t.Errorf("centre %d %d", r, a)
		}
	})
	t.Run("small document at a large size keeps a sharp edge", func(t *testing.T) {
		out := filepath.Join(dir, "s.png")
		half := svgDoc(`width="10" height="10"`, `<rect width="5" height="10" fill="#ff0000"/>`)
		if err := ff.DrawSVG(ctx, SVG{Doc: half, Canvas: image.Pt(300, 300), At: image.Rect(0, 0, 300, 300)}, out); err != nil {
			t.Fatal(err)
		}
		img := readPNG(t, out)
		soft := 0
		for x := 0; x < 300; x++ {
			if _, _, _, a := rgba8(img, x, 150); a != 0 && a != 255 {
				soft++
			}
		}
		if soft > 1 {
			t.Errorf("%d soft pixels across the edge", soft)
		}
		if _, _, _, a := rgba8(img, 100, 150); a != 255 {
			t.Errorf("left half alpha %d", a)
		}
		if _, _, _, a := rgba8(img, 200, 150); a != 0 {
			t.Errorf("right half alpha %d", a)
		}
	})
	t.Run("a translucent fill blends over the ground", func(t *testing.T) {
		doc := svgDoc(`viewBox="0 0 10 10"`, `<rect width="10" height="10" fill="#663d80" fill-opacity="0.31"/>`)
		out := filepath.Join(dir, "b.png")
		if err := ff.DrawSVG(ctx, SVG{Doc: doc, Canvas: image.Pt(100, 100), At: image.Rect(0, 0, 100, 100), Ground: "#212326"}, out); err != nil {
			t.Fatal(err)
		}
		r, g, b, _ := rgba8(readPNG(t, out), 50, 50)
		want := [3]int{54, 43, 66} // 0.31 of #663d80 over #212326
		if abs(r-want[0]) > 2 || abs(g-want[1]) > 2 || abs(b-want[2]) > 2 {
			t.Errorf("blend %d %d %d, want %v", r, g, b, want)
		}
	})
	t.Run("a self-closing root and a failure", func(t *testing.T) {
		out := filepath.Join(dir, "e.png")
		err := ff.DrawSVG(ctx, SVG{Doc: []byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 4 4"/>`), Canvas: image.Pt(8, 8), At: image.Rect(0, 0, 8, 8), Ground: "#000000"}, out)
		if err != nil {
			t.Fatal(err)
		}
		err = ff.DrawSVG(ctx, SVG{Doc: []byte("junk"), Canvas: image.Pt(8, 8), At: image.Rect(0, 0, 8, 8)}, out)
		if err == nil || !strings.Contains(err.Error(), "svg") {
			t.Errorf("err = %v", err)
		}
	})
}
