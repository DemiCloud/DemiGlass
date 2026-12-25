package ui

import "image"

// imageClip is an optional driver method set: an image on the clipboard,
// carried as PNG. The terminal driver has none.
type imageClip interface {
	setClipboardImage(img image.Image)
	clipboardImage() image.Image
}

// ClipboardImage is the clipboard's image, or nil if it holds none or the
// platform has no image clipboard (a terminal). Call it after Run has started.
func (a *App) ClipboardImage() image.Image {
	if c, ok := sys.(imageClip); ok {
		return c.clipboardImage()
	}
	return nil
}

// SetClipboardImage puts img on the clipboard, replacing any text. Call it
// after Run has started.
func (a *App) SetClipboardImage(img image.Image) {
	if c, ok := sys.(imageClip); ok && img != nil {
		c.setClipboardImage(img)
	}
}
