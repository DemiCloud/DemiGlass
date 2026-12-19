package ui

import (
	"image/color"
	"testing"
)

// px reads the frame's pixel at x, y.
func (p *softPainter) px(x, y int) color.NRGBA {
	i := (y*p.w + x) * 4
	return color.NRGBA{p.buf[i], p.buf[i+1], p.buf[i+2], p.buf[i+3]}
}

// soft makes a w x h frame cleared to c.
func soft(w, h int, c color.NRGBA) *softPainter {
	p := newSoftPainter()
	p.resize(w, h)
	p.clear(c)
	return p
}

// img makes an image of w x h from NRGBA pixels in row order.
func (p *softPainter) img(w, h int, px ...color.NRGBA) imageID {
	id := p.newImage(int32(w), int32(h))
	b := make([]byte, 0, len(px)*4)
	for _, c := range px {
		b = append(b, c.R, c.G, c.B, c.A)
	}
	p.update(id, b, w*4)
	return id
}

var (
	white = color.NRGBA{255, 255, 255, 255}
	black = color.NRGBA{0, 0, 0, 255}
	red   = color.NRGBA{255, 0, 0, 255}
	blue  = color.NRGBA{0, 0, 255, 255}
)

func TestSoftFill(t *testing.T) {
	tests := []struct {
		name string
		bg   color.NRGBA
		r    Rect
		c    color.NRGBA
		at   [2]int
		want color.NRGBA
	}{
		{"opaque inside", black, Rect{1, 1, 2, 2}, red, [2]int{2, 2}, red},
		{"opaque outside", black, Rect{1, 1, 2, 2}, red, [2]int{3, 3}, black},
		{"half alpha over white", white, Rect{0, 0, 4, 4}, color.NRGBA{0, 0, 0, 128}, [2]int{1, 1}, color.NRGBA{127, 127, 127, 255}},
		{"half alpha over blue", blue, Rect{0, 0, 4, 4}, color.NRGBA{255, 0, 0, 128}, [2]int{0, 0}, color.NRGBA{128, 0, 127, 255}},
		{"transparent", blue, Rect{0, 0, 4, 4}, color.NRGBA{255, 0, 0, 0}, [2]int{0, 0}, blue},
		{"off-screen rect", black, Rect{-5, -5, 7, 7}, red, [2]int{1, 1}, red},
		{"off-screen rect, untouched", black, Rect{-5, -5, 7, 7}, red, [2]int{2, 2}, black},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := soft(4, 4, tt.bg)
			p.fillRect(tt.r, tt.c)
			if got := p.px(tt.at[0], tt.at[1]); got != tt.want {
				t.Errorf("pixel %v = %v, want %v", tt.at, got, tt.want)
			}
		})
	}
}

func TestSoftClip(t *testing.T) {
	p := soft(8, 8, black)
	p.setClip(Rect{2, 2, 3, 3})
	p.fillRect(Rect{0, 0, 8, 8}, red)
	for _, tt := range []struct {
		x, y int
		want color.NRGBA
	}{{2, 2, red}, {4, 4, red}, {1, 2, black}, {5, 4, black}, {4, 5, black}} {
		if got := p.px(tt.x, tt.y); got != tt.want {
			t.Errorf("clipped (%d,%d) = %v, want %v", tt.x, tt.y, got, tt.want)
		}
	}
	p.noClip()
	p.fillRect(Rect{0, 0, 1, 1}, blue)
	if got := p.px(0, 0); got != blue {
		t.Errorf("after noClip (0,0) = %v, want %v", got, blue)
	}
	p.setClip(Rect{-10, -10, 100, 100}) // clamps to the frame
	p.fillRect(Rect{7, 7, 5, 5}, red)
	if got := p.px(7, 7); got != red {
		t.Errorf("oversized clip (7,7) = %v, want %v", got, red)
	}
}

func TestSoftDrawUnscaled(t *testing.T) {
	// A white glyph pixel, a half-transparent one, and a clear one.
	p := soft(4, 1, black)
	id := p.img(3, 1, white, color.NRGBA{255, 255, 255, 128}, color.NRGBA{255, 255, 255, 0})
	// Modulate to red at half alpha.
	p.draw(id, nil, Rect{0, 0, 3, 1}, color.NRGBA{255, 0, 0, 128}, false)
	tests := []struct {
		x    int
		want color.NRGBA
	}{
		{0, color.NRGBA{128, 0, 0, 255}}, // a=128 over black
		{1, color.NRGBA{64, 0, 0, 255}},  // a=128*128/255=64
		{2, black},
		{3, black},
	}
	for _, tt := range tests {
		if got := p.px(tt.x, 0); got != tt.want {
			t.Errorf("x=%d: %v, want %v", tt.x, got, tt.want)
		}
	}
	// A source rect picks the second pixel.
	p.clear(black)
	p.draw(id, &Rect{1, 0, 1, 1}, Rect{3, 0, 1, 1}, white, false)
	if got, want := p.px(3, 0), (color.NRGBA{128, 128, 128, 255}); got != want {
		t.Errorf("src rect: %v, want %v", got, want)
	}
}

func TestSoftDrawNearest2x(t *testing.T) {
	p := soft(4, 2, black)
	id := p.img(2, 1, red, blue)
	p.draw(id, nil, Rect{0, 0, 4, 2}, white, false)
	want := []color.NRGBA{red, red, blue, blue}
	for y := 0; y < 2; y++ {
		for x, w := range want {
			if got := p.px(x, y); got != w {
				t.Errorf("(%d,%d) = %v, want %v", x, y, got, w)
			}
		}
	}
}

func TestSoftDrawBilinear(t *testing.T) {
	p := soft(4, 1, white)
	id := p.img(2, 1, black, white)
	p.draw(id, nil, Rect{0, 0, 4, 1}, white, true)
	// Destination centres sit at 0.25, 0.75, 1.25, 1.75 source pixels, so
	// the ends clamp to the edge pixels and the middle two are 1/4 and 3/4
	// of the way between black and white.
	want := []uint8{0, 64, 191, 255}
	for x, w := range want {
		got := p.px(x, 0)
		if d := int(got.R) - int(w); d < -1 || d > 1 || got.G != got.R || got.B != got.R {
			t.Errorf("x=%d: %v, want gray %d", x, got, w)
		}
	}
	// The exact midpoint: 3 destination pixels over 2 source pixels.
	p = soft(3, 1, white)
	id = p.img(2, 1, black, white)
	p.draw(id, nil, Rect{0, 0, 3, 1}, white, true)
	if got := p.px(1, 0); got.R < 126 || got.R > 129 {
		t.Errorf("midpoint = %v, want about 127", got)
	}
}

func TestSoftDrawOffScreen(t *testing.T) {
	p := soft(4, 4, black)
	id := p.img(2, 2, red, blue, blue, red)
	// Unscaled, hanging off the top left: only the lower right pixel shows.
	p.draw(id, nil, Rect{-1, -1, 2, 2}, white, false)
	if got := p.px(0, 0); got != red {
		t.Errorf("(0,0) = %v, want %v", got, red)
	}
	// Scaled 2x, hanging off the right: shows the left halves.
	p.clear(black)
	p.draw(id, nil, Rect{3, 0, 4, 4}, white, false)
	if got := p.px(3, 0); got != red {
		t.Errorf("scaled (3,0) = %v, want %v", got, red)
	}
	if got := p.px(3, 3); got != blue {
		t.Errorf("scaled (3,3) = %v, want %v", got, blue)
	}
	// Entirely outside: no panic, no change.
	p.clear(black)
	p.draw(id, nil, Rect{10, 10, 2, 2}, white, true)
	p.draw(id, nil, Rect{-10, -10, 2, 2}, white, false)
	if got := p.px(0, 0); got != black {
		t.Errorf("(0,0) = %v, want black", got)
	}
}

func TestSoftImages(t *testing.T) {
	p := soft(2, 2, black)
	a := p.img(1, 1, red)
	p.free(a)
	b := p.img(1, 1, blue)
	if b != a {
		t.Errorf("freed id not reused: %d, %d", a, b)
	}
	p.draw(a, nil, Rect{0, 0, 1, 1}, white, false)
	if got := p.px(0, 0); got != blue {
		t.Errorf("(0,0) = %v, want blue", got)
	}
	p.free(0) // harmless
	p.draw(0, nil, Rect{0, 0, 1, 1}, white, false)
}

func BenchmarkSoftFill1080p(b *testing.B) {
	p := soft(1920, 1080, black)
	b.SetBytes(1920 * 1080 * 4)
	for i := 0; i < b.N; i++ {
		p.clear(white)
		p.fillRect(Rect{0, 0, 1920, 1080}, color.NRGBA{10, 20, 30, 128})
	}
}

func BenchmarkSoftGlyphs(b *testing.B) {
	p := soft(1920, 1080, black)
	pix := make([]byte, 16*16*4)
	for i := 0; i < len(pix); i += 4 {
		pix[i], pix[i+1], pix[i+2], pix[i+3] = 255, 255, 255, uint8(i)
	}
	id := p.newImage(16, 16)
	p.update(id, pix, 16*4)
	mod := color.NRGBA{200, 200, 200, 255}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		for n := 0; n < 2000; n++ {
			p.draw(id, nil, Rect{int32(n%100) * 18, int32(n/100) * 18, 16, 16}, mod, false)
		}
	}
}
