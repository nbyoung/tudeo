// Package text renders the text form at rendered fidelity: a card (heading, subheading) or a list (heading,
// points), drawn in Go with the embedded DejaVu faces and written as a 1920×1080 PNG.
package text

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"os"
	"path/filepath"
	"sort"

	xfont "golang.org/x/image/font"
	"golang.org/x/image/math/fixed"

	"github.com/nbyoung/tudeo/internal/fonts"
	"github.com/nbyoung/tudeo/internal/scene"
)

func init() { scene.Register("text", scene.Rendered, Renderer{}) }

// Type sizes in pixels and their floor, as the second composite cut sets them.
const (
	cardHead, cardSub    = 112, 56
	listHead, listPoint  = 84, 60
	floor                = 24
	lockupSize           = 150
	lockupGap            = 70 // between the lockup and the heading
	bulletIndent         = 90 // the points' text sits this far right of the margin
	lineRatio            = 1.15
	subRatio, pointRatio = 1.9, 1.9
)

var known = map[string]bool{"heading": true, "subheading": true, "points": true}

// Renderer is the text form's renderer.
type Renderer struct{}

// Name returns "text/1".
func (Renderer) Name() string { return "text/1" }

// Check reports each field the form does not know. The form has no layout, kicker, cite or reveal field.
func (Renderer) Check(s scene.Scene) []string {
	var out []string
	for k := range s.Visual {
		if !known[k] {
			out = append(out, k)
		}
	}
	sort.Strings(out)
	return out
}

// bookend reports whether the scene is the piece's first or last and a card.
func bookend(s scene.Scene) bool {
	if s.Count == 0 || s.Index != 0 && s.Index != s.Count-1 {
		return false
	}
	_, list := s.Visual["points"]
	return !list
}

// Key names what outside the visual block changes the picture: the stand-in theme, and for a bookend card the
// lockup file's digest.
func (Renderer) Key(_ context.Context, s scene.Scene, _ scene.Env) (string, error) {
	th := standIn()
	k := fmt.Sprintf("theme=%v", th.withoutLockup())
	if bookend(s) {
		k += ";lockup=" + digestOf(th.Lockup)
	}
	return k, nil
}

func (t theme) withoutLockup() theme { t.Lockup = ""; return t }

func digestOf(path string) string {
	if path == "" {
		return "none"
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return "unreadable"
	}
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:8])
}

// Render draws the scene.
func (Renderer) Render(ctx context.Context, s scene.Scene, env scene.Env) (scene.Output, error) {
	th := standIn()
	fields := read(s, env)
	img := image.NewRGBA(scene.Stage)
	draw.Draw(img, img.Bounds(), image.NewUniform(th.Background), image.Point{}, draw.Src)
	mx, my := int(th.Margin*1920+0.5), int(th.Margin*1080+0.5)
	box := image.Rect(mx, my, 1920-mx, 1080-my)
	if fields.list {
		drawList(img, th, box, fields, env)
	} else {
		var mark image.Image
		if bookend(s) {
			mark = loadLockup(ctx, th, env)
		}
		drawCard(img, th, box, fields, mark, env)
	}
	if err := os.MkdirAll(env.Work, 0o755); err != nil {
		return scene.Output{}, err
	}
	path := filepath.Join(env.Work, "text.png")
	f, err := os.Create(path)
	if err != nil {
		return scene.Output{}, err
	}
	if err := png.Encode(f, img); err != nil {
		f.Close()
		return scene.Output{}, err
	}
	if err := f.Close(); err != nil {
		return scene.Output{}, err
	}
	return scene.Output{Path: path}, nil
}

type content struct {
	heading, sub string
	points       []string
	list         bool
}

// read takes the fields, warning on a field of the wrong shape. The fields present choose the layout (M1).
func read(s scene.Scene, env scene.Env) content {
	var c content
	str := func(key string) string {
		v, ok := s.Visual[key]
		if !ok || v == nil {
			return ""
		}
		switch v.(type) {
		case string, int, int64, uint64, float64, bool:
			return fmt.Sprint(v)
		}
		env.Warnf(key, "`%s` is not text; it is ignored", key)
		return ""
	}
	c.heading, c.sub = str("heading"), str("subheading")
	if c.heading == "" {
		env.Warnf("heading", "a text scene needs a `heading`")
	}
	if v, ok := s.Visual["points"]; ok && v != nil {
		items, isList := v.([]any)
		if !isList {
			env.Warnf("points", "`points` is not a list; it is ignored")
		}
		for i, it := range items {
			switch it.(type) {
			case string, int, int64, uint64, float64, bool:
				c.points = append(c.points, fmt.Sprint(it))
			default:
				env.Warnf(fmt.Sprintf("points[%d]", i), "`points[%d]` is not text; it is ignored", i)
			}
		}
		c.list = isList
		if c.list && c.sub != "" {
			env.Warnf("subheading", "a list has no `subheading`; it is ignored")
			c.sub = ""
		}
	}
	return c
}

// block is a run of lines at one size and face.
type block struct {
	face  fonts.Face
	size  int
	lines []string
}

func (b block) pitch() int { return int(float64(b.size)*lineRatio + 0.5) }

// height is the block's extent from its first baseline's ascent line to its last baseline, counted from the first
// baseline: a single line has height 0 below its baseline.
func (b block) extra() int {
	if len(b.lines) <= 1 {
		return 0
	}
	return (len(b.lines) - 1) * b.pitch()
}

// fit sets a text at the largest size from start down to the floor, in steps of two pixels, at which its widest
// line fits width. A text that still overflows at the floor wraps at word boundaries.
func fit(f fonts.Face, paras []string, start, width int) block {
	size := start
	for size > floor && widest(f, size, paras) > width {
		size -= 2
	}
	if size < floor {
		size = floor
	}
	if widest(f, size, paras) <= width {
		return block{f, size, paras}
	}
	lines, _, _ := fonts.Fit(f, paras, size, size, width, 1<<20, 0)
	return block{f, size, lines}
}

func widest(f fonts.Face, size int, paras []string) int {
	w := 0
	for _, p := range paras {
		w = max(w, fonts.Width(f, size, p))
	}
	return w
}

func drawText(img *image.RGBA, f fonts.Face, size int, col color.RGBA, x, baseline int, text string) {
	d := xfont.Drawer{Dst: img, Src: image.NewUniform(col), Face: fonts.Open(f, size), Dot: fixed.P(x, baseline)}
	d.DrawString(text)
}

func drawBlock(img *image.RGBA, b block, col color.RGBA, x, baseline int) {
	for i, l := range b.lines {
		drawText(img, b.face, b.size, col, x, baseline+i*b.pitch(), l)
	}
}

func drawCard(img *image.RGBA, th theme, box image.Rectangle, c content, mark image.Image, env scene.Env) {
	w, h := box.Dx(), box.Dy()
	head := fit(fonts.Bold, []string{c.heading}, cardHead, w)
	sub := block{fonts.Sans, 0, nil}
	if c.sub != "" {
		sub = fit(fonts.Sans, []string{c.sub}, cardSub, w)
	}
	markH := 0
	if mark != nil {
		markH = lockupSize + lockupGap
	}
	total := markH + head.size + head.extra()
	if len(sub.lines) > 0 {
		total += int(float64(sub.size)*subRatio+0.5) + sub.extra()
	}
	if total > h {
		env.Warnf("", "the text does not fit the frame's margin")
	}
	y := box.Min.Y + (h-total)/2
	if mark != nil {
		draw.Draw(img, image.Rect(box.Min.X, y, box.Min.X+lockupSize, y+lockupSize), mark, mark.Bounds().Min, draw.Over)
	}
	y += markH + head.size
	drawBlock(img, head, th.Heading, box.Min.X-6, y)
	if len(sub.lines) > 0 {
		y += head.extra() + int(float64(sub.size)*subRatio+0.5)
		drawBlock(img, sub, th.Emphasis, box.Min.X, y)
	}
}

func drawList(img *image.RGBA, th theme, box image.Rectangle, c content, env scene.Env) {
	w, h := box.Dx(), box.Dy()
	head := fit(fonts.Bold, []string{c.heading}, listHead, w)
	headDrop := int(float64(head.size)*0.9 + 0.5)
	// All points share one size: the largest, from 60 px down, at which the longest fits the width and the whole
	// list fits the height. A point that is still too wide at the floor wraps.
	var pts []block
	var gap, total int
	for start := listPoint; ; start -= 2 {
		size := fit(fonts.Sans, c.points, start, w-bulletIndent).size
		gap = int(float64(size)*pointRatio + 0.5)
		pts = pts[:0]
		total = head.size + head.extra() + headDrop + gap*len(c.points)
		for _, p := range c.points {
			b := fit(fonts.Sans, []string{p}, size, w-bulletIndent)
			pts = append(pts, b)
			total += b.extra()
		}
		if total <= h || size <= floor {
			break
		}
	}
	if total > h {
		env.Warnf("points", "the points do not fit the frame's margin")
	}
	y := box.Min.Y + (h-total)/2 + head.size
	drawBlock(img, head, th.Heading, box.Min.X, y)
	y += head.extra() + headDrop
	for _, b := range pts {
		y += gap
		sq := int(float64(b.size)*0.42 + 0.5)
		top := y - int(float64(b.size)*0.36+0.5) - sq/2
		draw.Draw(img, image.Rect(box.Min.X+4, top, box.Min.X+4+sq, top+sq), image.NewUniform(th.Emphasis), image.Point{}, draw.Src)
		drawBlock(img, b, th.Text, box.Min.X+bulletIndent, y)
		y += b.extra()
	}
}

// loadLockup rasterises the theme's lockup (an SVG) with ffmpeg's SVG decoder. A lockup that does not load warns
// and returns nil, and the card draws without it.
func loadLockup(ctx context.Context, th theme, env scene.Env) image.Image {
	if th.Lockup == "" {
		env.Warnf("", "the theme names no lockup; the card draws without it")
		return nil
	}
	if env.FFmpeg == nil {
		env.Warnf("", "no ffmpeg to load the lockup %s; the card draws without it", filepath.Base(th.Lockup))
		return nil
	}
	out := filepath.Join(env.Work, "lockup.png")
	err := os.MkdirAll(env.Work, 0o755)
	if err == nil {
		err = env.FFmpeg.Run(ctx, "-y", "-i", th.Lockup, "-vf",
			fmt.Sprintf("scale=%d:%d:flags=lanczos,format=rgba", lockupSize, lockupSize), "-frames:v", "1", out)
	}
	var img image.Image
	if err == nil {
		var f *os.File
		if f, err = os.Open(out); err == nil {
			img, err = png.Decode(f)
			f.Close()
		}
	}
	if err != nil {
		env.Warnf("", "the lockup %s does not load (%v); the card draws without it", filepath.Base(th.Lockup), err)
		return nil
	}
	return img
}
