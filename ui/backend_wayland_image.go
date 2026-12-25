//go:build linux

package ui

import (
	"bytes"
	"image"
	"image/png"
)

const wlPNG = "image/png"

// setClipboardImage puts img on the clipboard as image/png.
func (b *waylandBackend) setClipboardImage(img image.Image) {
	var buf bytes.Buffer
	if png.Encode(&buf, img) != nil {
		return
	}
	b.clipText, b.clipPNG = "", buf.Bytes()
	b.ownSelection([]string{wlPNG})
}

// clipboardImage is the clipboard's image, or nil if it holds none.
func (b *waylandBackend) clipboardImage() image.Image {
	if b.conn == nil {
		return nil
	}
	data := b.clipPNG
	if !b.clipOwn {
		if b.sel == nil || !b.sel.has(wlPNG) {
			return nil
		}
		data = b.readOfferData(b.sel, wlPNG)
	}
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		return nil
	}
	return img
}

var _ imageClip = (*waylandBackend)(nil)
