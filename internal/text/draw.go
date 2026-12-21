package text

import (
	"image"
	"image/color"
	"image/draw"

	xfont "golang.org/x/image/font"
	"golang.org/x/image/math/fixed"

	"github.com/nbyoung/tudeo/internal/fonts"
	"github.com/nbyoung/tudeo/internal/theme"
)

// Draw paints l on a frame of the theme's ground, with the lockup's image in l.Lockup when it is not empty. It paints
// only what l says: each line in the colour of its slot, each bullet in Emphasis.
func Draw(l Layout, th *theme.Theme, lockup image.Image) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, 1920, 1080))
	draw.Draw(img, img.Bounds(), image.NewUniform(th.Background.RGBA()), image.Point{}, draw.Src)
	if lockup != nil && !l.Lockup.Empty() {
		draw.Draw(img, l.Lockup, lockup, lockup.Bounds().Min, draw.Over)
	}
	for _, b := range l.Bullets {
		draw.Draw(img, b, image.NewUniform(th.Emphasis.RGBA()), image.Point{}, draw.Src)
	}
	for _, ln := range l.Lines {
		var c color.RGBA
		switch ln.Slot {
		case "heading":
			c = th.Heading.RGBA()
		case "emphasis":
			c = th.Emphasis.RGBA()
		default:
			c = th.Text.RGBA()
		}
		d := xfont.Drawer{Dst: img, Src: image.NewUniform(c), Face: fonts.Open(ln.Face, ln.Size), Dot: fixed.P(ln.X, ln.Base)}
		d.DrawString(ln.Text)
	}
	return img
}
