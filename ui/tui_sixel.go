package ui

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/color/palette"
	"image/draw"
	"strconv"

	xdraw "golang.org/x/image/draw"
)

// imagePlace is an app image the cell painter reserved cells for. The cells
// hold a placeholder; a terminal with Sixel draws the picture over them.
type imagePlace struct {
	img            image.Image
	c0, r0, c1, r1 int
}

// placeholderRune fills the cells of an image: what shows without Sixel.
const placeholderRune = '▒'

// placeImage reserves the cells r covers for img and fills them with a
// placeholder. It is recorded for the backend only when every cell is visible.
func (p *cellPainter) placeImage(img image.Image, r Rect) {
	c0, r0, c1, r1 := p.span(r)
	whole := true
	for y := r0; y < r1; y++ {
		for x := c0; x < c1; x++ {
			k := p.at(x, y)
			if k == nil {
				whole = false
				continue
			}
			k.r, k.attr = placeholderRune, 0
			k.fg = blend(k.bg, color.NRGBA{128, 128, 128, 255}, 90)
		}
	}
	if whole {
		p.places = append(p.places, imagePlace{img, c0, r0, c1, r1})
	}
}

// intact reports whether every cell of pl still shows its placeholder, and a
// signature of them: a popup or a repaint over the picture changes either.
func (p *cellPainter) intact(pl imagePlace) (sig uint64, ok bool) {
	sig = 14695981039346656037
	mix := func(v uint64) { sig = (sig ^ v) * 1099511628211 }
	for y := pl.r0; y < pl.r1; y++ {
		for x := pl.c0; x < pl.c1; x++ {
			if x >= p.cols || y >= p.rows {
				return 0, false
			}
			k := p.cells[y*p.cols+x]
			if k.r != placeholderRune {
				return 0, false
			}
			mix(uint64(k.bg.R)<<16 | uint64(k.bg.G)<<8 | uint64(k.bg.B))
		}
	}
	return sig, true
}

// sixel encodes img fitted in w x h pixels, centred and aspect-kept, as a
// Sixel image with a transparent background. The palette is the 256-colour
// Plan 9 one with error diffusion, so every terminal takes it as is.
func sixel(img image.Image, w, h int) []byte {
	b := img.Bounds()
	if w <= 0 || h <= 0 || b.Empty() {
		return nil
	}
	dw, dh := w, b.Dy()*w/b.Dx()
	if dh > h {
		dw, dh = b.Dx()*h/b.Dy(), h
	}
	dw, dh = max(dw, 1), max(dh, 1)
	px := image.NewNRGBA(image.Rect(0, 0, dw, dh))
	xdraw.ApproxBiLinear.Scale(px, px.Bounds(), img, b, xdraw.Src, nil)
	pal := image.NewPaletted(px.Bounds(), palette.Plan9)
	draw.FloydSteinberg.Draw(pal, pal.Bounds(), px, image.Point{})

	var out bytes.Buffer
	fmt.Fprintf(&out, "\x1bP0;1;0q\"1;1;%d;%d", dw, dh)
	used := [256]bool{}
	for y := 0; y < dh; y++ {
		for x := 0; x < dw; x++ {
			if px.NRGBAAt(x, y).A >= 128 {
				used[pal.ColorIndexAt(x, y)] = true
			}
		}
	}
	for i, u := range used {
		if u {
			r, g, bl, _ := palette.Plan9[i].RGBA()
			fmt.Fprintf(&out, "#%d;2;%d;%d;%d", i, r*100/65535, g*100/65535, bl*100/65535)
		}
	}
	for y0 := 0; y0 < dh; y0 += 6 {
		first := true
		for ci, u := range used {
			if !u {
				continue
			}
			any := false
			line := make([]byte, dw)
			for x := 0; x < dw; x++ {
				var bits byte
				for dy := 0; dy < 6 && y0+dy < dh; dy++ {
					if px.NRGBAAt(x, y0+dy).A >= 128 && int(pal.ColorIndexAt(x, y0+dy)) == ci {
						bits |= 1 << dy
					}
				}
				if bits != 0 {
					any = true
				}
				line[x] = bits + 63
			}
			if !any {
				continue
			}
			if !first {
				out.WriteByte('$')
			}
			first = false
			out.WriteString("#" + strconv.Itoa(ci))
			sixelRuns(&out, line)
		}
		out.WriteByte('-')
	}
	out.WriteString("\x1b\\")
	return out.Bytes()
}

// sixelRuns writes line run-length encoded, trailing blanks dropped.
func sixelRuns(out *bytes.Buffer, line []byte) {
	for len(line) > 0 && line[len(line)-1] == 63 {
		line = line[:len(line)-1]
	}
	for i := 0; i < len(line); {
		j := i
		for j < len(line) && line[j] == line[i] {
			j++
		}
		if n := j - i; n > 3 {
			out.WriteString("!" + strconv.Itoa(n))
			out.WriteByte(line[i])
		} else {
			out.Write(bytes.Repeat(line[i:i+1], n))
		}
		i = j
	}
}
