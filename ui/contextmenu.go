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
// widget, if that lies in r. An r with nothing to focus in it, such as a
// drawing or a graph, is a Tab stop of its own, where Enter and Space open
// the menu too.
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
		a.contexts = append(a.contexts, contextArea{area, items, len(a.stops)})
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
	at    int // how many tab stops came before it
}

// areaStop is the tab stop of the nth context area with nothing to focus.
type areaStop int

// contextStops makes a tab stop of each context area, from the first'th on,
// that has no stop in it or around it, and returns where to go on next time.
func (a *App) contextStops(first int) int {
	var bare []contextArea
	for _, c := range a.contexts[first:] {
		if c.r.W > 0 && c.r.H > 0 && !slices.ContainsFunc(a.stops, func(s tabStop) bool {
			return c.r.has(s.r.X+s.r.W/2, s.r.Y+s.r.H/2) || s.r.has(c.r.X+c.r.W/2, c.r.Y+c.r.H/2)
		}) {
			bare = append(bare, c)
		}
	}
	// Last first, so that the places of the ones before stay right.
	for i := len(bare) - 1; i >= 0; i-- {
		c := bare[i]
		key := areaStop(a.bareAreas + i)
		open := func() {
			if m := c.items(); len(m) > 0 {
				a.openItems(c.r.X, c.r.Y, m, nil)
				a.dirty = true
			}
		}
		a.stops = slices.Insert(a.stops, c.at, tabStop{r: c.r, fn: open, menu: open, key: key})
		on := a.focusKey == any(key)
		if on {
			a.focusFrame(c.r, a.theme.Accent)
		}
		a.note(Node{Role: RoleButton, Name: "Context menu", R: c.r, Focused: on, Invoke: open, stop: key})
	}
	a.bareAreas += len(bare)
	return len(a.contexts)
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
	if open := a.stops[i].menu; open != nil {
		open()
		return true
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
