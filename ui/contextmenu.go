package ui

// ContextMenu makes a right-click inside r open a menu of items() at the
// pointer. items is called when the menu opens, so it can reflect the app's
// state. Esc, or a click outside, closes the menu.
//
// Call it before drawing what is in r: a later-drawn widget's click area
// is on top of it.
func (c *Canvas) ContextMenu(r Rect, items func() []MenuItem) {
	a := c.a
	a.clipHit(r.X, r.Y, r.W, r.H, func(bool) {
		if !a.rightClicking || items == nil {
			return
		}
		a.menuAt = func() {
			if m := items(); len(m) > 0 {
				a.openItems(a.mx, a.my, m, nil)
				a.dirty = true
			}
		}
	})
}
