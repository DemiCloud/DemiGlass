//go:build linux

package ui

import (
	"image"
	"image/color"
	"testing"
)

func TestWaylandClipboardImage(t *testing.T) {
	b := &waylandBackend{conn: &wlConn{}} // no data device: kept locally
	img := image.NewNRGBA(image.Rect(0, 0, 2, 1))
	img.SetNRGBA(0, 0, color.NRGBA{255, 0, 0, 255})
	img.SetNRGBA(1, 0, color.NRGBA{0, 0, 255, 128})
	b.setClipboardImage(img)
	got := b.clipboardImage()
	if got == nil || got.Bounds() != img.Bounds() {
		t.Fatalf("image = %v", got)
	}
	r, _, _, a := got.At(0, 0).RGBA()
	if r>>8 != 255 || a>>8 != 255 {
		t.Errorf("pixel 0 = %v", got.At(0, 0))
	}
	if s := b.clipboard(); s != "" {
		t.Errorf("text with an image held = %q", s)
	}
	b.setClipboard("text")
	if b.clipboardImage() != nil {
		t.Error("image still there after text")
	}
}
