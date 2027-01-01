// Command mkico builds a Windows .ico file from PNG images.
package main

import (
	"bytes"
	"encoding/binary"
	"flag"
	"fmt"
	"image"
	"image/draw"
	"image/png"
	"os"
	"strconv"
	"strings"

	xdraw "golang.org/x/image/draw"
)

var standard = []int{16, 24, 32, 48, 64, 128, 256}

func main() {
	out := flag.String("o", "", "output .ico file")
	sizes := flag.String("sizes", "", "sizes for a single input (default 16,24,32,48,64,128,256)")
	flag.Usage = func() {
		w := flag.CommandLine.Output()
		_, _ = fmt.Fprintln(w, "mkico - build a Windows .ico from PNG images")
		_, _ = fmt.Fprintln(w, "usage: mkico -o out.ico [-sizes list] in.png [in.png ...]")
		flag.PrintDefaults()
	}
	flag.Parse()
	if *out == "" || flag.NArg() == 0 {
		flag.Usage()
		os.Exit(2)
	}
	list := standard
	if *sizes != "" {
		var err error
		if list, err = parseSizes(*sizes); err != nil {
			fatal(err)
		}
	}
	var imgs []image.Image
	for _, p := range flag.Args() {
		f, err := os.Open(p)
		if err != nil {
			fatal(err)
		}
		im, err := png.Decode(f)
		_ = f.Close()
		if err != nil {
			fatal(fmt.Errorf("%s: %w", p, err))
		}
		imgs = append(imgs, im)
	}
	var data []byte
	var err error
	if len(imgs) == 1 {
		data, err = Scaled(imgs[0], list)
	} else {
		data, err = Encode(imgs)
	}
	if err != nil {
		fatal(err)
	}
	if err := os.WriteFile(*out, data, 0o644); err != nil {
		fatal(err)
	}
}

func fatal(err error) {
	fmt.Fprintln(os.Stderr, "mkico:", err)
	os.Exit(1)
}

func parseSizes(s string) ([]int, error) {
	var out []int
	for _, f := range strings.Split(s, ",") {
		n, err := strconv.Atoi(strings.TrimSpace(f))
		if err != nil || n < 1 || n > 256 {
			return nil, fmt.Errorf("bad size %q (1-256)", f)
		}
		out = append(out, n)
	}
	return out, nil
}

// Scaled scales one image to each size (fitted and centred in a square)
// and encodes them.
func Scaled(src image.Image, sizes []int) ([]byte, error) {
	var imgs []image.Image
	b := src.Bounds()
	for _, n := range sizes {
		dst := image.NewNRGBA(image.Rect(0, 0, n, n))
		w, h := n, n
		if b.Dx() > b.Dy() {
			h = max(1, n*b.Dy()/b.Dx())
		} else if b.Dy() > b.Dx() {
			w = max(1, n*b.Dx()/b.Dy())
		}
		x, y := (n-w)/2, (n-h)/2
		xdraw.CatmullRom.Scale(dst, image.Rect(x, y, x+w, y+h), src, b, draw.Over, nil)
		imgs = append(imgs, dst)
	}
	return Encode(imgs)
}

// Encode writes one PNG-compressed icon entry per image (1-256 pixels a side).
func Encode(imgs []image.Image) ([]byte, error) {
	var bufs [][]byte
	for i, im := range imgs {
		b := im.Bounds()
		if b.Dx() < 1 || b.Dy() < 1 || b.Dx() > 256 || b.Dy() > 256 {
			return nil, fmt.Errorf("image %d is %dx%d; icons are 1-256 pixels", i+1, b.Dx(), b.Dy())
		}
		var buf bytes.Buffer
		if err := png.Encode(&buf, im); err != nil {
			return nil, err
		}
		bufs = append(bufs, buf.Bytes())
	}
	var out bytes.Buffer
	put := func(v any) error { return binary.Write(&out, binary.LittleEndian, v) }
	if err := put([3]uint16{0, 1, uint16(len(imgs))}); err != nil {
		return nil, err
	}
	off := uint32(6 + 16*len(imgs))
	dim := func(n int) uint8 { // 256 is stored as 0
		if n == 256 {
			return 0
		}
		return uint8(n)
	}
	for i, im := range imgs {
		b := im.Bounds()
		e := struct {
			W, H, Colors, Res uint8
			Planes, Bits      uint16
			Size, Off         uint32
		}{dim(b.Dx()), dim(b.Dy()), 0, 0, 1, 32, uint32(len(bufs[i])), off}
		if err := put(e); err != nil {
			return nil, err
		}
		off += uint32(len(bufs[i]))
	}
	for _, b := range bufs {
		if _, err := out.Write(b); err != nil {
			return nil, err
		}
	}
	return out.Bytes(), nil
}
