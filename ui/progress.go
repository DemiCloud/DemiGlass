package ui

// Progress is a bar showing how far along something is. Value runs from 0 to
// 1. Label is drawn centred on the bar; with no Label the bar is a thin line.
//
// Call Draw from the View's Draw. It takes no input and is not a Tab stop.
type Progress struct {
	Value float64
	Label string
}

// Draw draws the bar at x, y, w wide and returns its height.
func (p *Progress) Draw(c *Canvas, x, y, w int32) int32 {
	a := c.a
	th := a.theme
	h := a.px(8)
	if p.Label != "" {
		h = a.px(20)
	}
	v := p.Value
	if !(v > 0) { // also NaN
		v = 0
	}
	if v > 1 {
		v = 1
	}
	a.outline(x, y, w, h, h/2, a.px(1), th.Line, th.Surface)
	fw := int32(v*float64(w) + .5)
	if fw > 0 {
		c.PushClip(Rect{x, y, fw, h})
		c.Round(Rect{x, y, w, h}, h/2, th.Accent)
		c.PopClip()
	}
	if p.Label != "" {
		s := c.Ellipsize(p.Label, w-a.px(12), 12, false)
		tx := x + (w-c.TextWidth(s, 12, false))/2
		ty := y + (h-c.LineHeight(12, false))/2
		// white over the fill, the normal text colour over the track
		c.PushClip(Rect{x, y, fw, h})
		c.Text(s, tx, ty, 12, false, RGBA{255, 255, 255, 255})
		c.PopClip()
		c.PushClip(Rect{x + fw, y, w - fw, h})
		c.Text(s, tx, ty, 12, false, th.Text)
		c.PopClip()
	}
	return h
}
