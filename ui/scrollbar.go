package ui

// barDrag is a scrollbar thumb that is being dragged. Scrollbars are drawn
// by App.scrollbar; a widget that wants them to take the mouse keeps one of
// these, calls press on a press in barStrip, and at on each move until the
// button is up.
type barDrag struct {
	on   bool
	grab int32 // where in the thumb the press took hold
}

// barStrip is the width of the strip along a box's right edge that grabs the
// bar: wider than the thin bar drawn, so it can be hit.
func (a *App) barStrip() int32 { return a.scrollHit() }

// barThumb is the top and height of the thumb a.scrollbar draws.
func (a *App) barThumb(y, h int32, first, visible, total int) (ty, th int32) {
	th = max(a.thumbMinV(), h*int32(visible)/int32(max(total, 1)))
	return y + (h-th)*int32(first)/int32(max(1, total-visible)), th
}

// press starts a drag at py on the bar drawn for lines first.. of total in
// y, h: a press on the thumb holds it where it is, one on the track centres
// the thumb there. It returns the first line to show.
func (b *barDrag) press(a *App, y, h int32, first, visible, total int, py int32) int {
	ty, th := a.barThumb(y, h, first, visible, total)
	b.on, b.grab = true, th/2
	if py >= ty && py < ty+th {
		b.grab = py - ty
	}
	return b.at(a, y, h, visible, total, py)
}

// at is the first line to show with the pointer at py, not yet clamped to
// the widget's range beyond 0..total-visible.
func (b *barDrag) at(a *App, y, h int32, visible, total int, py int32) int {
	_, th := a.barThumb(y, h, 0, visible, total)
	span := h - th
	if span <= 0 || total <= visible {
		return 0
	}
	f := float64(py-b.grab-y) / float64(span)
	return max(0, min(int(f*float64(total-visible)+.5), total-visible))
}
