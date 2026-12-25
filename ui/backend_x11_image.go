//go:build linux

package ui

import (
	"bytes"
	"image"
	"image/png"

	"github.com/jezek/xgb/xproto"
)

var _ imageClip = (*x11Backend)(nil)

// setClipboardImage puts img on the clipboard as image/png.
func (b *x11Backend) setClipboardImage(img image.Image) {
	var buf bytes.Buffer
	if b.win == 0 || png.Encode(&buf, img) != nil {
		return
	}
	b.clipText, b.clipPNG, b.clipOwn = "", buf.Bytes(), true
	xproto.SetSelectionOwner(b.c, b.win, b.a.clipboard, b.lastTime)
}

// clipboardImage is the clipboard's image, or nil if it holds none.
func (b *x11Backend) clipboardImage() image.Image {
	if b.win == 0 {
		return nil
	}
	data := b.clipPNG
	if !b.clipOwn {
		var ok bool
		if data, ok = b.convert(b.a.clipboard, b.a.imagePNG); !ok {
			return nil
		}
	}
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		return nil
	}
	return img
}
