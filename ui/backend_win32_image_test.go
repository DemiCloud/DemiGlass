//go:build windows

package ui

import (
	"image"
	"image/color"
	"testing"
)

func TestDIBRoundTrip(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 3, 2))
	img.SetNRGBA(0, 0, color.NRGBA{1, 2, 3, 255})
	img.SetNRGBA(2, 1, color.NRGBA{9, 8, 7, 128})
	got, ok := decodeDIB(encodeDIB(img)).(*image.NRGBA)
	if !ok || got.Bounds() != img.Bounds() {
		t.Fatalf("decoded %v", got)
	}
	for _, p := range []image.Point{{0, 0}, {2, 1}, {1, 0}} {
		if got.NRGBAAt(p.X, p.Y) != img.NRGBAAt(p.X, p.Y) {
			t.Errorf("pixel %v = %v, want %v", p, got.NRGBAAt(p.X, p.Y), img.NRGBAAt(p.X, p.Y))
		}
	}
	if decodeDIB([]byte{1, 2, 3}) != nil {
		t.Error("garbage decoded")
	}
	opaque := encodeDIB(image.NewNRGBA(image.Rect(0, 0, 1, 1))) // all alpha 0: a DIB with none
	if c := decodeDIB(opaque).At(0, 0); c != (color.NRGBA{0, 0, 0, 255}) {
		t.Errorf("no-alpha DIB pixel = %v", c)
	}
}
