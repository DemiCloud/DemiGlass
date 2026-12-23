package ui

import "image"

// imageKey identifies an uploaded app image: the source and whether it was
// turned into a mask.
type imageKey struct {
	img  image.Image
	mask bool
}

// Image draws img scaled to fit a size by size square at x, y, keeping its
// aspect ratio. With a tint (non-zero alpha) the image is a mask: only its
// alpha channel is used and it is filled with tint, so one piece of art
// follows the theme in light and dark. A zero tint draws the image as it is.
//
// The image is uploaded on first use and kept until the app exits, so pass
// the same image.Image value each frame (do not decode it per frame). It must
// not change afterwards. A terminal shows a placeholder block, or the picture where it
// speaks Sixel; a tinted mask draws nothing there, so check Cells and fall
// back to text.
func (c *Canvas) Image(img image.Image, x, y, size int32, tint RGBA) {
	rn := &c.a.rd
	if img == nil || size <= 0 {
		return
	}
	if rn.cell {
		if pl, ok := rn.pnt.(interface{ placeImage(image.Image, Rect) }); ok && tint.A == 0 {
			pl.placeImage(img, Rect{X: x, Y: y, W: size, H: size})
		}
		return
	}
	k := imageKey{img, tint.A != 0}
	t, ok := rn.images[k]
	if !ok {
		src := toNRGBA(img)
		if k.mask {
			for i := 0; i < len(src.Pix); i += 4 {
				src.Pix[i], src.Pix[i+1], src.Pix[i+2] = 255, 255, 255
			}
		}
		t = rn.upload(src, true)
		if rn.images == nil {
			rn.images = map[imageKey]*texture{}
		}
		rn.images[k] = t
	}
	if t == nil {
		return
	}
	if k.mask {
		colorMod(t, tint)
		t.mod.A = tint.A
	}
	rn.image(t, x, y, size)
}
