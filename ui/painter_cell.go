package ui

// A cell-grid painter for terminals. Widgets keep drawing in pixels on a
// virtual grid where one terminal cell is cellW x cellH virtual pixels; the
// painter quantizes every call to cells. Fills set the background colour of
// the cells whose centre they cover; fills too thin to cover a centre become
// box-drawing lines; text is placed as runes at the nearest cell; images
// degrade to a placeholder rune.

import (
	"image"
	"image/color"

	"github.com/rivo/uniseg"
	"golang.org/x/image/font"
	"golang.org/x/image/math/fixed"
)

// The virtual size of one terminal cell, in pixels.
const (
	cellW = 8
	cellH = 16
)

// textPainter is a painter that wants the text itself, not glyph images. App
// then measures with cellFace and hands each string over whole.
type textPainter interface {
	text(s string, x, y int32, c color.NRGBA)
}

// cellFace is the fake font: every rune is as wide as the cells it takes.
type cellFace struct{}

func runeCells(r rune) int { return uniseg.StringWidth(string(r)) }

func (cellFace) Close() error { return nil }
func (f cellFace) Glyph(dot fixed.Point26_6, r rune) (image.Rectangle, image.Image, image.Point, fixed.Int26_6, bool) {
	adv, _ := f.GlyphAdvance(r)
	return image.Rectangle{}, nil, image.Point{}, adv, true // nothing to draw: text goes to the grid whole
}
func (cellFace) Metrics() font.Metrics {
	return font.Metrics{Height: cellH << 6, Ascent: 12 << 6, Descent: 4 << 6, XHeight: 8 << 6, CapHeight: 10 << 6}
}
func (cellFace) GlyphAdvance(r rune) (fixed.Int26_6, bool) {
	return fixed.Int26_6(runeCells(r) * cellW << 6), true
}
func (f cellFace) GlyphBounds(r rune) (fixed.Rectangle26_6, fixed.Int26_6, bool) {
	adv, _ := f.GlyphAdvance(r)
	return fixed.Rectangle26_6{Min: fixed.Point26_6{Y: -12 << 6}, Max: fixed.Point26_6{X: adv, Y: 4 << 6}}, adv, true
}
func (cellFace) Kern(r0, r1 rune) fixed.Int26_6 { return 0 }

// cell is one terminal cell. r is 0 for blank and -1 for the right half of a
// wide rune.
type cell struct {
	r      rune
	fg, bg color.NRGBA
}

type cellImage struct {
	w, h int
	pix  []byte // NRGBA, tight rows
}

type cellPainter struct {
	cols, rows int
	cells      []cell
	clip       Rect
	imgs       map[imageID]*cellImage
	nextImg    imageID
}

func newCellPainter() *cellPainter {
	return &cellPainter{imgs: map[imageID]*cellImage{}}
}

// resize makes the grid cols x rows cells; contents are undefined afterwards.
func (p *cellPainter) resize(cols, rows int) {
	cols, rows = max(cols, 0), max(rows, 0)
	if cols != p.cols || rows != p.rows || p.cells == nil {
		p.cols, p.rows = cols, rows
		p.cells = make([]cell, cols*rows)
	}
	p.noClip()
}

func blend(dst, src color.NRGBA, a uint8) color.NRGBA {
	if a == 255 {
		return color.NRGBA{src.R, src.G, src.B, 255}
	}
	m := func(d, s uint8) uint8 { return uint8(div255(uint32(s)*uint32(a) + uint32(d)*uint32(255-a))) }
	return color.NRGBA{m(dst.R, src.R), m(dst.G, src.G), m(dst.B, src.B), 255}
}

func (p *cellPainter) clear(c color.NRGBA) {
	c.A = 255
	for i := range p.cells {
		p.cells[i] = cell{bg: c}
	}
}

func (p *cellPainter) setClip(r Rect) { p.clip = r }
func (p *cellPainter) noClip()        { p.clip = Rect{0, 0, int32(p.cols * cellW), int32(p.rows * cellH)} }

func inRect(r Rect, x, y int32) bool { return x >= r.X && x < r.X+r.W && y >= r.Y && y < r.Y+r.H }

// centreIn reports whether the centre of cell cx, cy is inside r and the clip.
func (p *cellPainter) centreIn(r Rect, cx, cy int) bool {
	x, y := int32(cx*cellW+cellW/2), int32(cy*cellH+cellH/2)
	return inRect(r, x, y) && inRect(p.clip, x, y)
}

// each calls fn for every cell whose centre r covers, inside the clip, and
// returns how many that was.
func (p *cellPainter) each(r Rect, fn func(c *cell)) int {
	if r.W <= 0 || r.H <= 0 {
		return 0
	}
	x0, x1 := max(int(r.X)/cellW-1, 0), min(int(r.X+r.W)/cellW+1, p.cols-1)
	y0, y1 := max(int(r.Y)/cellH-1, 0), min(int(r.Y+r.H)/cellH+1, p.rows-1)
	n := 0
	for cy := y0; cy <= y1; cy++ {
		for cx := x0; cx <= x1; cx++ {
			if p.centreIn(r, cx, cy) {
				fn(&p.cells[cy*p.cols+cx])
				n++
			}
		}
	}
	return n
}

func (p *cellPainter) fillRect(r Rect, c color.NRGBA) {
	if c.A == 0 {
		return
	}
	n := p.each(r, func(k *cell) {
		if c.A == 255 {
			k.bg, k.r = c, 0
			return
		}
		k.bg = blend(k.bg, c, c.A)
		k.fg = blend(k.fg, c, c.A)
	})
	if n > 0 {
		return
	}
	// Too thin to cover a cell centre: a line, drawn as a box character.
	switch {
	case r.H < cellH/2 && r.W >= cellW/2:
		row := int(r.Y+r.H/2) / cellH
		band := Rect{r.X, int32(row * cellH), r.W, cellH}
		p.each(band, func(k *cell) { k.r, k.fg = '─', blend(k.bg, c, c.A) })
	case r.W < cellW/2 && r.H >= cellH/2:
		col := int(r.X+r.W/2) / cellW
		band := Rect{int32(col * cellW), r.Y, cellW, r.H}
		p.each(band, func(k *cell) { k.r, k.fg = '│', blend(k.bg, c, c.A) })
	}
}

// text puts s at the cell nearest x, y.
func (p *cellPainter) text(s string, x, y int32, c color.NRGBA) {
	row, col := int(y+cellH/2)/cellH, int(x+cellW/2)/cellW
	if y+cellH/2 < 0 || x+cellW/2 < 0 || row >= p.rows {
		return
	}
	for _, r := range s {
		w := runeCells(r)
		if w == 0 {
			continue
		}
		if col+w > p.cols {
			break
		}
		if col >= 0 && p.centreIn(p.clip, col, row) {
			k := &p.cells[row*p.cols+col]
			k.r, k.fg = r, blend(k.bg, c, c.A)
			if w == 2 {
				p.cells[row*p.cols+col+1].r = -1
			}
		}
		col += w
	}
}

func (p *cellPainter) newImage(w, h int32) imageID {
	if w <= 0 || h <= 0 {
		return 0
	}
	p.nextImg++
	p.imgs[p.nextImg] = &cellImage{int(w), int(h), make([]byte, int(w)*int(h)*4)}
	return p.nextImg
}

func (p *cellPainter) update(id imageID, pix []byte, stride int) {
	if im := p.imgs[id]; im != nil {
		for y := 0; y < im.h; y++ {
			copy(im.pix[y*im.w*4:(y+1)*im.w*4], pix[y*stride:])
		}
	}
}

func (p *cellPainter) free(id imageID) { delete(p.imgs, id) }

// draw degrades an image: mostly opaque ones fill their cells, the others
// (check marks, icons, glyph-like shapes) leave one placeholder rune at their
// centre.
func (p *cellPainter) draw(id imageID, src *Rect, dst Rect, mod color.NRGBA, smooth bool) {
	im := p.imgs[id]
	if im == nil || dst.W <= 0 || dst.H <= 0 || mod.A == 0 {
		return
	}
	s := Rect{0, 0, int32(im.w), int32(im.h)}
	if src != nil {
		s = *src
	}
	var sum, n int
	for y := max(s.Y, 0); y < min(s.Y+s.H, int32(im.h)); y++ {
		for x := max(s.X, 0); x < min(s.X+s.W, int32(im.w)); x++ {
			sum += int(im.pix[(int(y)*im.w+int(x))*4+3])
			n++
		}
	}
	if n == 0 || sum*100/(n*255) < 3 {
		return
	}
	c := color.NRGBA{mod.R, mod.G, mod.B, mod.A}
	if sum*100/(n*255) >= 60 {
		p.fillRect(dst, c)
		return
	}
	r := '▪'
	if sum*100/(n*255) < 30 {
		r = '✓'
	}
	cx, cy := int(dst.X+dst.W/2)/cellW, int(dst.Y+dst.H/2)/cellH
	if cx >= 0 && cy >= 0 && cx < p.cols && cy < p.rows && p.centreIn(p.clip, cx, cy) {
		k := &p.cells[cy*p.cols+cx]
		k.r, k.fg = r, blend(k.bg, c, c.A)
	}
}

// dump is the grid as text, one line per row, trailing blanks trimmed.
func (p *cellPainter) dump() string {
	var out []rune
	for y := 0; y < p.rows; y++ {
		line := []rune{}
		for x := 0; x < p.cols; x++ {
			switch r := p.cells[y*p.cols+x].r; {
			case r == -1:
			case r == 0:
				line = append(line, ' ')
			default:
				line = append(line, r)
			}
		}
		for len(line) > 0 && line[len(line)-1] == ' ' {
			line = line[:len(line)-1]
		}
		out = append(append(out, line...), '\n')
	}
	return string(out)
}
