package ui

// primarySel is an optional driver method set: the X11 and Wayland PRIMARY
// selection, where selecting text copies it and a middle click pastes it.
type primarySel interface {
	setPrimary(s string)
	primary() string
}

// pasteHit is a region a middle click pastes into.
type pasteHit struct {
	x, y, w, h int32
	layer      int
	fn         func(s string)
}

// pasteRegion registers fn for a middle click in the rectangle, clipped like
// a click is.
func (a *App) pasteRegion(x, y, w, h int32, fn func(s string)) {
	if n := len(a.clips); n > 0 {
		c := a.clips[n-1]
		x0, y0 := max(x, c.X), max(y, c.Y)
		x1, y1 := min(x+w, c.X+c.W), min(y+h, c.Y+c.H)
		if x1 <= x0 || y1 <= y0 {
			return
		}
		x, y, w, h = x0, y0, x1-x0, y1-y0
	}
	a.pastes = append(a.pastes, pasteHit{x, y, w, h, a.layer, fn})
}

// middleClick pastes the primary selection into the editor under the mouse.
func (a *App) middleClick() {
	p, ok := sys.(primarySel)
	if !ok || a.popup != nil {
		return
	}
	top := a.top()
	for i := len(a.pastes) - 1; i >= 0; i-- {
		h := a.pastes[i]
		if h.layer < top {
			break
		}
		if a.mx >= h.x && a.mx < h.x+h.w && a.my >= h.y && a.my < h.y+h.h {
			h.fn(p.primary())
			a.dirty = true
			return
		}
	}
}

// publishPrimary makes the selection a mouse drag just finished the primary
// selection.
func (a *App) publishPrimary() {
	p, ok := sys.(primarySel)
	if !ok {
		return
	}
	s := ""
	switch {
	case a.dragFld != nil:
		if !a.dragFld.Password {
			lo, hi := a.dragFld.span()
			s = a.dragFld.Text[lo:hi]
		}
	case a.dragArea != nil:
		s = a.dragArea.selected()
	case a.tsel.drag:
		s = a.selected_()
	}
	if s != "" {
		p.setPrimary(s)
	}
}

// publishKeySel makes a selection the keyboard just made (Shift with a caret
// key, or Ctrl+A) the primary selection.
func (a *App) publishKeySel(sc int32, ctrl, shift bool) {
	p, ok := sys.(primarySel)
	if !ok || a.popup != nil {
		return
	}
	switch sc {
	case scLeft, scRight, scUp, scDown, scHome, scEnd, scPageUp, scPageDown:
		if !shift {
			return
		}
	case scA:
		if !ctrl {
			return
		}
	default:
		return
	}
	s := ""
	switch {
	case a.focus != nil:
		if f := a.focus; !f.Password {
			lo, hi := f.span()
			s = f.Text[lo:hi]
		}
	case a.focusArea != nil:
		s = a.focusArea.selected()
	}
	if s != "" {
		p.setPrimary(s)
	}
}

// pasteAt puts s in at the point clicked.
func (f *Field) pasteAt(a *App, s string) {
	if f.Disabled || f.ReadOnly || s == "" {
		return
	}
	a.focus, a.focusArea = f, nil
	edit(f, editOther, "", func() {
		f.cur = f.colAt(a, a.mx)
		f.anchor, f.on = pos{0, f.cur}, false
		f.insert(s)
	})
}

// pasteAt puts s in at the point clicked.
func (t *TextArea) pasteAt(a *App, s string) {
	if t.Disabled || t.ReadOnly || s == "" {
		return
	}
	a.focusArea, a.focus = t, nil
	edit(t, editOther, "", func() {
		t.row, t.col = t.at(a.mx, a.my)
		t.anchor, t.on = pos{t.row, t.col}, false
		t.insert(s)
	})
}
