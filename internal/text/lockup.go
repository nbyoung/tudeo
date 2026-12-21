package text

import (
	"context"
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"

	"github.com/nbyoung/tudeo/internal/media"
	"github.com/nbyoung/tudeo/internal/scene"
	"github.com/nbyoung/tudeo/internal/theme"
)

// lockup is a brand's lockup read for a card: the document and its shape.
type lockup struct {
	doc  []byte
	mark float64 // width over height
}

// readLockup reads the theme's lockup file and its extent (D10). Every failure is an error whose text says why.
func readLockup(path string) (*lockup, error) {
	doc, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, fmt.Errorf("no such file")
		}
		return nil, err
	}
	_, _, w, h, err := media.SVGExtent(doc)
	if err != nil {
		return nil, err
	}
	return &lockup{doc, w / h}, nil
}

// drawLockup draws the lockup at the final size of box with ffmpeg's SVG decoder, on the theme's ground, and reads
// the PNG back (D10, D11).
func drawLockup(ctx context.Context, lk *lockup, box image.Rectangle, th *theme.Theme, env scene.Env) (image.Image, error) {
	if env.FFmpeg == nil {
		return nil, fmt.Errorf("ffmpeg is not available")
	}
	out := filepath.Join(env.Work, "lockup.png")
	s := media.SVG{Doc: lk.doc, Canvas: box.Size(), At: image.Rectangle{Max: box.Size()}, Ground: th.Background.Hex()}
	if err := env.FFmpeg.DrawSVG(ctx, s, out); err != nil {
		return nil, err
	}
	f, err := os.Open(out)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	img, err := png.Decode(f)
	if err != nil {
		return nil, err
	}
	if img.Bounds().Size() != box.Size() {
		return nil, fmt.Errorf("ffmpeg drew %v, not %v", img.Bounds().Size(), box.Size())
	}
	return img, nil
}
