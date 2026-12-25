package ui

import (
	"image"
	"image/color"
	"testing"
)

func solid(w, h int, c color.NRGBA) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.SetNRGBA(x, y, c)
		}
	}
	return img
}

func TestDragIconBGRA(t *testing.T) {
	red := color.NRGBA{255, 0, 0, 255}
	tests := []struct {
		name string
		img  image.Image
		size int
		w, h int
		px   []byte // every pixel, nil to skip
	}{
		{"nil", nil, 8, 0, 0, nil},
		{"zero size", solid(2, 2, red), 0, 0, 0, nil},
		{"empty bounds", image.NewNRGBA(image.Rect(0, 0, 0, 0)), 8, 0, 0, nil},
		{"red scaled up", solid(2, 2, red), 4, 4, 4, []byte{0, 0, 255, 255}},
		{"wide", solid(4, 2, red), 2, 2, 1, []byte{0, 0, 255, 255}},
		{"tall", solid(2, 4, red), 2, 1, 2, []byte{0, 0, 255, 255}},
		{"half alpha premultiplied", solid(1, 1, color.NRGBA{255, 255, 255, 128}), 1, 1, 1, []byte{128, 128, 128, 128}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			pix, w, h := dragIconBGRA(tt.img, tt.size)
			if w != tt.w || h != tt.h || len(pix) != w*h*4 {
				t.Fatalf("got %dx%d with %d bytes, want %dx%d", w, h, len(pix), tt.w, tt.h)
			}
			for i := 0; tt.px != nil && i < len(pix); i += 4 {
				if string(pix[i:i+4]) != string(tt.px) {
					t.Fatalf("pixel %d = %v, want %v", i/4, pix[i:i+4], tt.px)
				}
			}
		})
	}
}
