package ui

import "strconv"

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
	h := a.uy(a.metrics().ProgressH)
	if p.Label != "" {
		h = a.uy(a.metrics().ProgressLH)
	}
	v := p.Value
	if !(v > 0) { // also NaN
		v = 0
	}
	if v > 1 {
		v = 1
	}
	name := p.Label
	a.note(Node{Role: RoleProgress, Name: name, Value: strconv.Itoa(int(v*100+.5)) + "%", R: Rect{x, y, w, h}})
	a.progress(Rect{x, y, w, h}, v, th.Surface, th.Accent)
	fw := int32(v*float64(w) + .5)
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
