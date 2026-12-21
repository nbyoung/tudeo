package text

import (
	"image"
	"math"

	"github.com/nbyoung/tudeo/internal/fonts"
)

// Type sizes in pixels, as the second composite cut sets them (D6), and the spacing of D7.
const (
	cardHead, cardHeadWrap = 112, 80
	cardSub, cardSubWrap   = 56, 40
	listHead, listHeadWrap = 84, 60
	point, pointWrap       = 60, 40
	pointFloor             = 24 // the type floor (D8)
	step                   = 2  // each shrinking step, in pixels
	lockupHeight           = 150
	lockupGap              = 70 // between the lockup and the heading
	bulletIndent           = 90 // the points' text sits this far right of the margin
	rightSlack             = 8  // kept clear of the box's right edge for ink that overhangs an advance
	lineRatio              = 1.15
	subRatio, pointRatio   = 1.9, 1.9
	headDropRatio          = 0.9
	bulletRatio            = 0.42
	bulletRise             = 0.36
	bulletInset            = 4
	ellipsis               = "…"
)

// Layout is a frame before drawing: every line, bullet and the lockup's box, in frame pixels.
type Layout struct {
	Lines   []Line
	Bullets []image.Rectangle // drawn in Emphasis
	Lockup  image.Rectangle   // empty when the card draws no lockup
	Shown   int               // the points shown, whole or cut short; len(Points) when all fit
	Cut     bool              // some text did not fit and is cut short (D8)
}

// Line is one line of text at one face, size and colour.
type Line struct {
	Face    fonts.Face
	Size    int // pixels
	X, Base int // the pen's start and the baseline
	Text    string
	Slot    string // "heading", "emphasis" or "text": the theme slot that colours it
}

func pitch(size int) int             { return int(float64(size)*lineRatio + 0.5) }
func scaled(size int, r float64) int { return int(float64(size)*r + 0.5) }

func widest(f fonts.Face, size int, ls []string) int {
	w := 0
	for _, l := range ls {
		w = max(w, fonts.Width(f, size, l))
	}
	return w
}

// wrap wraps each line at word boundaries to width, breaking a word wider than width at characters.
func wrap(f fonts.Face, size int, ls []string, width int) []string {
	out, _, _ := fonts.Fit(f, ls, size, size, width, 1<<24, 0)
	return out
}

// fitEl shrinks an element from start by step pixels while its widest line is wider than width, down to wrapSize,
// then wraps what is still too wide (D8 step 1).
func fitEl(f fonts.Face, ls []string, start, wrapSize, width int) (int, []string) {
	size := start
	for size > wrapSize && widest(f, size, ls) > width {
		size -= step
	}
	if widest(f, size, ls) > width {
		return size, wrap(f, size, ls, width)
	}
	return size, append([]string(nil), ls...)
}

// ellipsise ends a line with "…", cutting runes from it until the whole fits width.
func ellipsise(f fonts.Face, size int, line string, width int) string {
	r := []rune(line)
	for len(r) > 0 {
		t := string(r) + ellipsis
		if fonts.Width(f, size, t) <= width {
			return t
		}
		r = r[:len(r)-1]
		for len(r) > 0 && r[len(r)-1] == ' ' {
			r = r[:len(r)-1]
		}
	}
	return ellipsis
}

// pen returns the pen's start for a line whose ink starts at x: a heading's ink meets x, and any other line's ink
// never lies left of it (D7).
func pen(f fonts.Face, size int, text string, x int, heading bool) int {
	for _, r := range text {
		b, _, ok := fonts.Open(f, size).GlyphBounds(r)
		if !ok {
			break
		}
		lsb := b.Min.X.Floor()
		if heading || lsb < 0 {
			return x - lsb
		}
		break
	}
	return x
}

func descent(f fonts.Face, size int) int { return fonts.Open(f, size).Metrics().Descent.Ceil() }

// Lay lays c out inside box. mark is the lockup's width over its height, or 0 when the card draws no lockup; a list
// ignores it. Lay reads no file and runs no tool.
func Lay(c Content, box image.Rectangle, mark float64) Layout {
	width := box.Dx() - rightSlack
	if c.List() {
		return layList(c, box, width)
	}
	return layCard(c, box, width, mark)
}

// place centres a block of the given extent (its top to its last baseline) in box, and reports whether it fits: the
// last line's descent stays inside box too.
func place(box image.Rectangle, extent int, f fonts.Face, size int) (y0 int, fits bool) {
	y0 = box.Min.Y + (box.Dy()-extent)/2
	return y0, extent <= box.Dy() && y0+extent+descent(f, size) <= box.Max.Y
}

func layCard(c Content, box image.Rectangle, width int, mark float64) Layout {
	var l Layout
	hs, head := fitEl(fonts.Bold, c.Heading, cardHead, cardHeadWrap, width)
	ss, sub := fitEl(fonts.Sans, c.Subheading, cardSub, cardSubWrap, width)
	var lockW, lockH, top int // the lockup's size, and the block's offset to the heading's top
	if mark > 0 {
		lockH, lockW = lockupHeight, int(float64(lockupHeight)*mark+0.5)
		if lockW > box.Dx() {
			lockW, lockH = box.Dx(), int(math.Ceil(float64(box.Dx())/mark))
		}
		top = lockH + lockupGap
	}
	extent := func() (e int, f fonts.Face, size int) {
		e = top + hs + (len(head)-1)*pitch(hs)
		f, size = fonts.Bold, hs
		if len(sub) > 0 {
			e += scaled(ss, subRatio) + (len(sub)-1)*pitch(ss)
			f, size = fonts.Sans, ss
		}
		return
	}
	for {
		e, f, size := extent()
		if _, ok := place(box, e, f, size); ok {
			break
		}
		if len(sub) > 0 {
			sub = sub[:len(sub)-1]
		} else if len(head) > 1 {
			head = head[:len(head)-1]
		} else {
			break
		}
		l.Cut = true
	}
	if l.Cut {
		if len(sub) > 0 {
			sub[len(sub)-1] = ellipsise(fonts.Sans, ss, sub[len(sub)-1], width)
		} else {
			head[len(head)-1] = ellipsise(fonts.Bold, hs, head[len(head)-1], width)
		}
	}
	e, f, size := extent()
	y0, _ := place(box, e, f, size)
	if mark > 0 {
		l.Lockup = image.Rect(box.Min.X, y0, box.Min.X+lockW, y0+lockH)
	}
	base := y0 + top + hs
	for i, t := range head {
		l.Lines = append(l.Lines, Line{fonts.Bold, hs, pen(fonts.Bold, hs, t, box.Min.X, true), base + i*pitch(hs), t, "heading"})
	}
	if len(sub) > 0 {
		base += (len(head)-1)*pitch(hs) + scaled(ss, subRatio)
		for i, t := range sub {
			l.Lines = append(l.Lines, Line{fonts.Sans, ss, pen(fonts.Sans, ss, t, box.Min.X, false), base + i*pitch(ss), t, "emphasis"})
		}
	}
	return l
}

func layList(c Content, box image.Rectangle, width int) Layout {
	var l Layout
	hs, head := fitEl(fonts.Bold, c.Heading, listHead, listHeadWrap, width)
	pw := width - bulletIndent
	// The points' shared size: the largest from the start at which every point fits the width and the whole list the
	// height; at the wrap size and below the points wrap (D8).
	wrapAll := func(size int) [][]string {
		out := make([][]string, len(c.Points))
		for i, p := range c.Points {
			out[i] = append([]string(nil), p...)
			if widest(fonts.Sans, size, p) > pw {
				out[i] = wrap(fonts.Sans, size, p, pw)
			}
		}
		return out
	}
	// build lays the block out from a top at y0; its last baseline's offset from the top is the block's extent.
	build := func(y0, size int, pts [][]string) (ls []Line, bullets []image.Rectangle, last int) {
		base := y0
		if len(head) > 0 {
			base += hs
			for i, t := range head {
				ls = append(ls, Line{fonts.Bold, hs, pen(fonts.Bold, hs, t, box.Min.X, true), base + i*pitch(hs), t, "heading"})
			}
			base += (len(head)-1)*pitch(hs) + scaled(hs, headDropRatio)
		} else {
			base -= scaled(size, pointRatio) - size // the first point's baseline lies one size below the top
		}
		for _, p := range pts {
			base += scaled(size, pointRatio)
			sq := scaled(size, bulletRatio)
			cy := base - scaled(size, bulletRise)
			x := box.Min.X + bulletInset
			bullets = append(bullets, image.Rect(x, cy-sq/2, x+sq, cy-sq/2+sq))
			for i, t := range p {
				ls = append(ls, Line{fonts.Sans, size, pen(fonts.Sans, size, t, box.Min.X+bulletIndent, false), base + i*pitch(size), t, "text"})
			}
			base += (len(p) - 1) * pitch(size)
		}
		return ls, bullets, base
	}
	extent := func(size int, pts [][]string) int { _, _, e := build(0, size, pts); return e }
	size := point
	var pts [][]string
	for ; ; size -= step {
		pts = wrapAll(size)
		wide := false
		for _, p := range c.Points {
			wide = wide || widest(fonts.Sans, size, p) > pw
		}
		if size > pointWrap && wide {
			continue
		}
		if _, ok := place(box, extent(size, pts), fonts.Sans, size); ok || size <= pointFloor {
			break
		}
	}
	for {
		if _, ok := place(box, extent(size, pts), fonts.Sans, size); ok {
			break
		}
		if len(pts) > 1 {
			pts = pts[:len(pts)-1]
		} else if len(pts[0]) > 1 {
			pts[0] = pts[0][:len(pts[0])-1]
		} else if len(head) > 1 {
			head = head[:len(head)-1]
		} else {
			break
		}
		l.Cut = true
	}
	if l.Cut {
		last := pts[len(pts)-1]
		last[len(last)-1] = ellipsise(fonts.Sans, size, last[len(last)-1], pw)
	}
	l.Shown = len(pts)
	y0, _ := place(box, extent(size, pts), fonts.Sans, size)
	l.Lines, l.Bullets, _ = build(y0, size, pts)
	return l
}
