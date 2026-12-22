package main

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"testing"
)

func TestScaledDirectory(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 300, 300))
	draw.Draw(src, src.Bounds(), image.NewUniform(color.NRGBA{200, 30, 30, 255}), image.Point{}, draw.Src)
	data, err := Scaled(src, []int{16, 32, 256})
	if err != nil {
		t.Fatal(err)
	}
	if binary.LittleEndian.Uint16(data[2:]) != 1 || binary.LittleEndian.Uint16(data[4:]) != 3 {
		t.Fatalf("bad header % x", data[:6])
	}
	want := []byte{16, 32, 0} // 256 is stored as 0
	for i, w := range want {
		e := data[6+16*i:]
		if e[0] != w || e[1] != w {
			t.Fatalf("entry %d is %dx%d, want %d", i, e[0], e[1], w)
		}
		size := binary.LittleEndian.Uint32(e[8:])
		off := binary.LittleEndian.Uint32(e[12:])
		im, err := png.Decode(bytes.NewReader(data[off : off+size]))
		if err != nil {
			t.Fatalf("entry %d: %v", i, err)
		}
		if im.Bounds().Dx() != im.Bounds().Dy() {
			t.Fatalf("entry %d not square", i)
		}
	}
}

func TestEncodeRejectsHuge(t *testing.T) {
	if _, err := Encode([]image.Image{image.NewNRGBA(image.Rect(0, 0, 257, 10))}); err == nil {
		t.Fatal("257 wide accepted")
	}
}
