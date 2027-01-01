package ui

import "slices"

// ContextMenu makes a right-click inside r open a menu of items() at the
// pointer. items is called when the menu opens, so it can reflect the app's
// state. Esc, or a click outside, closes the menu.
//
// Over selectable text the one menu has these items and, if text is
// selected, Copy.
//
// From the keyboard, the Menu key or Shift+F10 opens it under the focused
// widget, if that lies in r.
//
// Call it before drawing what is in r: a later-drawn widget's click area
// is on top of it.
func (c *Canvas) ContextMenu(r Rect, items func() []MenuItem) {
	a := c.a
	if items != nil && a.layer >= a.top() {
		area := r
		if n := len(a.clips); n > 0 {
			c := a.clips[n-1]
			x, y := max(r.X, c.X), max(r.Y, c.Y)
			area = Rect{x, y, min(r.X+r.W, c.X+c.W) - x, min(r.Y+r.H, c.Y+c.H) - y}
		}
		a.contexts = append(a.contexts, contextArea{area, items})
	}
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

// isMenuKey reports the Menu key or Shift+F10.
func isMenuKey(e Event) bool { return e.Key == KeyMenu || e.Key == scF10 && e.Shift }

// contextArea is one ContextMenu of the last frame.
type contextArea struct {
	r     Rect
	items func() []MenuItem
}

// contextKey opens the context menu under the focused widget, the one the
// Menu key asks for; false if there is none.
func (a *App) contextKey() bool {
	i := a.stopIndex()
	for j, s := range a.stops {
		if i < 0 && (a.focus != nil && s.fld == a.focus || a.focusArea != nil && s.area == a.focusArea) {
			i = j
		}
	}
	if i < 0 {
		return false
	}
	r := a.stops[i].r
	m := a.contextItems(r)
	if len(m) > 0 {
		a.openItems(r.X, r.Y+r.H, m, nil)
	}
	return len(m) > 0
}

// contextItems is the items of the topmost ContextMenu at the middle of r.
func (a *App) contextItems(r Rect) []MenuItem {
	x, y := r.X+r.W/2, r.Y+r.H/2
	for i := len(a.contexts) - 1; i >= 0; i-- {
		if c := a.contexts[i]; c.r.has(x, y) {
			if m := c.items(); len(m) > 0 {
				return m
			}
		}
	}
	return nil
}
