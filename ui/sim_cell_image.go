package ui

import (
	"image"
	"image/color"
	"image/png"
	"os"

	"golang.org/x/image/draw"
	"golang.org/x/image/font"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/font/sfnt"
	"golang.org/x/image/math/fixed"
)

// Fg is the foreground colour of the cell col, row.
func (s *CellSim) Fg(col, row int) RGBA { return RGBA(s.cellAt(col, row).fg) }

// Bold reports whether the cell col, row is bold.
func (s *CellSim) Bold(col, row int) bool { return s.cellAt(col, row).attr&attrBold != 0 }

// Dim reports whether the cell col, row is dim.
func (s *CellSim) Dim(col, row int) bool { return s.cellAt(col, row).attr&attrDim != 0 }

// Image renders the grid as a terminal would show it: colours, bold, dim,
// underline, strike, reverse, box-drawing, block and braille glyphs, and app
// images.
// Each cell is 8 x 16 pixels.
func (s *CellSim) Image() image.Image {
	p := s.p
	img := image.NewNRGBA(image.Rect(0, 0, p.cols*cellW, p.rows*cellH))
	face, err := opentype.NewFace(monoFont, &opentype.FaceOptions{Size: 40.0 / 3, DPI: 72, Hinting: font.HintingFull})
	if err != nil {
		panic(err) // the embedded Go fonts always parse
	}
	defer func() { _ = face.Close() }()
	var buf sfnt.Buffer
	for row := 0; row < p.rows; row++ {
		for col := 0; col < p.cols; col++ {
			k := p.cells[row*p.cols+col]
			fg, bg := k.fg, k.bg
			if k.attr&attrRev != 0 {
				fg, bg = bg, fg
			}
			if k.attr&attrDim != 0 {
				fg = blend(bg, fg, 128)
			}
			x0, y0 := col*cellW, row*cellH
			w := cellW
			if col+1 < p.cols && p.cells[row*p.cols+col+1].r == -1 {
				w = 2 * cellW
			}
			cellRect := image.Rect(x0, y0, x0+w, y0+cellH)
			if k.r != -1 {
				draw.Draw(img, cellRect, image.NewUniform(bg), image.Point{}, draw.Src)
			}
			if k.r > ' ' {
				if !drawCellShape(img, k.r, x0, y0, fg) && k.r != placeholderRune {
					d := font.Drawer{Dst: img, Src: image.NewUniform(fg), Face: face}
					if gi, _ := monoFont.GlyphIndex(&buf, k.r); gi != 0 {
						d.Dot = fixed.P(x0, y0+12)
						d.DrawString(string(k.r))
						if k.attr&attrBold != 0 {
							d.Dot = fixed.P(x0+1, y0+12)
							d.DrawString(string(k.r))
						}
					}
				}
			}
			if k.attr&attrUnder != 0 {
				draw.Draw(img, image.Rect(x0, y0+14, x0+w, y0+15), image.NewUniform(fg), image.Point{}, draw.Src)
			}
			if k.attr&attrStrike != 0 {
				draw.Draw(img, image.Rect(x0, y0+8, x0+w, y0+9), image.NewUniform(fg), image.Point{}, draw.Src)
			}
		}
	}
	for _, pl := range p.places {
		if _, ok := p.intact(pl); ok {
			r := image.Rect(pl.c0*cellW, pl.r0*cellH, pl.c1*cellW, pl.r1*cellH)
			draw.CatmullRom.Scale(img, r, pl.img, pl.img.Bounds(), draw.Over, nil)
		}
	}
	return img
}

// PNG writes Image to the file path.
func (s *CellSim) PNG(path string) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	if err := png.Encode(f, s.Image()); err != nil {
		_ = f.Close()
		return err
	}
	return f.Close()
}

// drawCellShape draws box-drawing (U+2500-257F), block (U+2580-259F) and
// braille (U+2800-28FF) runes as lines, fills and dots, so they join between
// cells and show whatever the font holds. It reports whether r was one of them.
func drawCellShape(img *image.NRGBA, r rune, x0, y0 int, c color.NRGBA) bool {
	fill := func(x, y, w, h int) {
		draw.Draw(img, image.Rect(x0+x, y0+y, x0+x+w, y0+y+h), image.NewUniform(c), image.Point{}, draw.Src)
	}
	shade := func(a uint8) {
		bg := img.NRGBAAt(x0, y0)
		draw.Draw(img, image.Rect(x0, y0, x0+cellW, y0+cellH), image.NewUniform(blend(bg, c, a)), image.Point{}, draw.Src)
	}
	switch {
	case r >= 0x2800 && r <= 0x28FF:
		for y, row := range gBraille {
			for x, bit := range row {
				if (r-0x2800)&bit != 0 {
					fill(x*cellW/2+1, y*cellH/4+1, 2, 2)
				}
			}
		}
		return true
	case r >= 0x2580 && r <= 0x259F:
		switch {
		case r == 0x2580:
			fill(0, 0, cellW, cellH/2)
		case r >= 0x2581 && r <= 0x2588:
			h := int(r-0x2580) * cellH / 8
			fill(0, cellH-h, cellW, h)
		case r >= 0x2589 && r <= 0x258F:
			fill(0, 0, int(0x2590-r)*cellW/8, cellH)
		case r == 0x2590:
			fill(cellW/2, 0, cellW/2, cellH)
		case r == 0x2591:
			shade(64)
		case r == 0x2592:
			shade(128)
		case r == 0x2593:
			shade(192)
		case r == 0x2594:
			fill(0, 0, cellW, cellH/8)
		case r == 0x2595:
			fill(cellW-cellW/8, 0, cellW/8, cellH)
		default: // quadrants 2596-259F: bits are UL, UR, LL, LR
			q := [...]uint8{0b0010, 0b0001, 0b1000, 0b1011, 0b1001, 0b1110, 0b1101, 0b0100, 0b0110, 0b0111}[r-0x2596]
			for i := 0; i < 4; i++ {
				if q&(8>>i) != 0 {
					fill(i%2*cellW/2, i/2*cellH/2, cellW/2, cellH/2)
				}
			}
		}
		return true
	case r >= 0x2500 && r <= 0x257F:
		l, rt, u, d := boxArms(r)
		cx, cy := cellW/2-1, cellH/2-1
		arm := func(n int, x, y, w, h int) {
			switch n {
			case 1:
				fill(x, y, w, h)
			case 2: // heavy and double: two pixels thick
				if w > h {
					fill(x, y-1, w, 3)
				} else {
					fill(x-1, y, 3, h)
				}
			}
		}
		arm(l, 0, cy, cx+2, 1)
		arm(rt, cx, cy, cellW-cx, 1)
		arm(u, cx, 0, 1, cy+2)
		arm(d, cx, cy, 1, cellH-cy)
		return l|rt|u|d != 0
	}
	return false
}

// boxArms is the weight (0 none, 1 light, 2 heavy or double) of the left,
// right, up and down arms of the box-drawing rune r; unlisted runes draw as
// nothing and fall back to the font.
func boxArms(r rune) (l, rt, u, d int) {
	switch r {
	case '─', '╌', '┄', '┈':
		return 1, 1, 0, 0
	case '━', '═', '╍', '┅', '┉':
		return 2, 2, 0, 0
	case '│', '╎', '┆', '┊':
		return 0, 0, 1, 1
	case '┃', '║', '╏', '┇', '┋':
		return 0, 0, 2, 2
	case '┌', '╭':
		return 0, 1, 0, 1
	case '┐', '╮':
		return 1, 0, 0, 1
	case '└', '╰':
		return 0, 1, 1, 0
	case '┘', '╯':
		return 1, 0, 1, 0
	case '┏', '╔':
		return 0, 2, 0, 2
	case '┓', '╗':
		return 2, 0, 0, 2
	case '┗', '╚':
		return 0, 2, 2, 0
	case '┛', '╝':
		return 2, 0, 2, 0
	case '├':
		return 0, 1, 1, 1
	case '┤':
		return 1, 0, 1, 1
	case '┬':
		return 1, 1, 0, 1
	case '┴':
		return 1, 1, 1, 0
	case '┼':
		return 1, 1, 1, 1
	case '┣', '╠':
		return 0, 2, 2, 2
	case '┫', '╣':
		return 2, 0, 2, 2
	case '┳', '╦':
		return 2, 2, 0, 2
	case '┻', '╩':
		return 2, 2, 2, 0
	case '╋', '╬':
		return 2, 2, 2, 2
	}
	return
}
