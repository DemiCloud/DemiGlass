package ui

import "image"

// TitleBar is the title row of a borderless window (Config.Borderless): an
// optional Icon, the Menu bar and the minimize, maximize and close buttons on
// one line, with the empty space between them dragging the window. Draw it
// where the title bar goes and set Config.HitTest to its HitTest; the toolkit
// adds the resize edges itself.
//
// The menu bar's events are still the app's to route: pass them to
// Menu.Event as usual. In a terminal the row is just the menu bar, since the
// terminal has its own title bar and controls.
type TitleBar struct {
	Icon image.Image // drawn before the menus; nil for none
	Tip  string      // shown over the icon after a pause; empty for none (with a Tip the icon no longer drags the window, since the OS takes a drag area's pointer motion)
	Menu *MenuBar    // nil for a bar of icon and buttons only
	Text string      // the window title, centred in the space the menus leave; empty for none (not shown in a terminal)

	bar     Rect // where it was drawn, in pixels
	iconR   Rect // the icon's own square, empty for none
	menuX0  int32
	menuX1  int32
	capX    int32
	icon    *texture
	iconSrc image.Image
}

// Draw draws the title bar in r, a row about ControlH high.
func (t *TitleBar) Draw(c *Canvas, r Rect) {
	t.bar = r
	t.iconR = Rect{}
	c.Fill(r, c.Theme().MenuBar)
	x, end := r.X, r.X+r.W
	if !c.Cells() {
		end = c.CaptionButtons(r)
		if t.Icon != nil {
			size := r.H / 2
			x += size / 2
			if t.iconSrc != t.Icon || t.icon == nil {
				t.iconSrc = t.Icon
				t.icon = c.a.upload(toNRGBA(t.Icon), true)
			}
			c.a.image(t.icon, x, r.Y+(r.H-size)/2, size)
			t.iconR = Rect{x, r.Y, size, r.H}
			c.Tooltip(t.iconR, t.Tip)
			x += size + size/2
		}
	}
	t.capX, t.menuX0, t.menuX1 = end, x, x
	if t.Menu != nil {
		t.Menu.Draw(c, Rect{x, r.Y, max(end-x, 0), r.H})
		t.menuX1 = max(t.Menu.EndX(), x)
	}
	if t.Text != "" && !c.Cells() {
		pad := c.a.padX()
		room := end - t.menuX1 - 2*pad
		if room > 0 {
			txt := c.Ellipsize(t.Text, room, 13, false)
			tx := t.menuX1 + pad + (room-c.TextWidth(txt, 13, false))/2
			c.Text(txt, tx, r.Y+(r.H-c.LineHeight(13, false))/2, 13, false, c.Theme().Muted)
		}
	}
}

// HitTest is Config.HitTest for a window whose title row is this bar: the
// bar's empty space (and its icon, unless it has a Tip) moves the window; menus
// and buttons do not. A drag area gets no pointer motion from the OS, so the
// icon with a Tip is HitNormal for its hover text to show.
func (t *TitleBar) HitTest(x, y int32) HitRegion {
	b := t.bar
	if b.W == 0 || y < b.Y || y >= b.Y+b.H || x < b.X || x >= t.capX {
		return HitNormal
	}
	if x >= t.menuX0 && x < t.menuX1 {
		return HitNormal
	}
	if t.Tip != "" && x >= t.iconR.X && x < t.iconR.X+t.iconR.W {
		return HitNormal
	}
	return HitDrag
}

// toNRGBA converts img to non-premultiplied RGBA pixels.
func toNRGBA(img image.Image) *image.NRGBA {
	b := img.Bounds()
	out := image.NewNRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	for y := 0; y < b.Dy(); y++ {
		for x := 0; x < b.Dx(); x++ {
			out.Set(x, y, img.At(b.Min.X+x, b.Min.Y+y))
		}
	}
	return out
}
