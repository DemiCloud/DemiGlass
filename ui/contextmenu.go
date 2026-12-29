package ui

import "slices"

// ContextMenu makes a right-click inside r open a menu of items() at the
// pointer. items is called when the menu opens, so it can reflect the app's
// state. Esc, or a click outside, closes the menu.
//
// Over selectable text the one menu has these items and, if text is
// selected, Copy.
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
			m := items()
			if len(a.menuMore) > 0 {
				if len(m) > 0 {
					m = append(slices.Clip(m), MenuItem{Separator: true})
				}
				m = append(slices.Clip(m), a.menuMore...)
			}
			if len(m) > 0 {
				a.openItems(a.mx, a.my, m, nil)
				a.dirty = true
			}
		}
	})
}
