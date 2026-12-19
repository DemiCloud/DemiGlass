package ui

// MenuItem is one entry of a menu.
type MenuItem struct {
	Label, Shortcut string // Shortcut is shown right-aligned; it is not a key binding
	Separator       bool   // a line; the other fields are ignored
	Disabled        bool
	Checked         bool
	Sub             []MenuItem // a submenu
	Do              func()
}

// openItems opens items as a menu at x, y; owner is the menu bar it
// belongs to, if any.
func (a *App) openItems(x, y int32, items []MenuItem, owner *MenuBar) {
	p := a.itemsPopup(items)
	p.x, p.y, p.owner = x, y, owner
	a.popup = p
}

func (a *App) itemsPopup(items []MenuItem) *popup {
	p := &popup{w: a.px(200), current: -1, childOf: -1, items: make([]string, len(items)),
		off: map[int]bool{}, checked: map[int]bool{}}
	subs := make([]*popup, len(items))
	for i, it := range items {
		switch {
		case it.Separator:
			p.items[i] = "-"
		case it.Shortcut != "":
			p.items[i] = it.Label + "\t" + it.Shortcut
		default:
			p.items[i] = it.Label
		}
		p.off[i], p.checked[i] = it.Disabled, it.Checked
	}
	p.pick = func(i int) {
		if d := items[i].Do; d != nil {
			d()
		}
	}
	p.sub = func(i int) *popup {
		if len(items[i].Sub) == 0 {
			return nil
		}
		if subs[i] == nil {
			subs[i] = a.itemsPopup(items[i].Sub)
		}
		return subs[i]
	}
	return p
}

// step is the item after (d = 1) or before (d = -1) item from (+ 1) that the
// keyboard can choose, wrapping, + 1; 0 for none.
func (p *popup) step(from, d int) int {
	n := len(p.items)
	for k := 1; k <= n; k++ {
		i := ((from-1+d*k)%n + n) % n
		if p.items[i] != "-" && !p.off[i] {
			return i + 1
		}
	}
	return 0
}

// popupKey handles a key while a menu is open: Up, Down, Left, Right,
// Enter, Esc and F10.
func (a *App) popupKey(sc int32) {
	var par *popup
	p := a.popup
	for p.child != nil {
		par, p = p, p.child
	}
	top := a.popup
	switch sc {
	case scF10:
		a.popup = nil
	case scEscape:
		if par != nil {
			par.child, par.childOf = nil, -1
		} else {
			a.popup = nil
		}
	case scDown:
		p.kb = p.step(p.kb, 1)
	case scUp:
		if p.kb == 0 {
			p.kb = p.step(1, -1)
		} else {
			p.kb = p.step(p.kb, -1)
		}
	case scReturn, scKPEnter, scRight:
		if p.kb > 0 && p.sub != nil && p.sub(p.kb-1) != nil {
			p.wantSub = true
		} else if sc == scRight && top.owner != nil {
			top.owner.step(1)
		} else if sc != scRight && p.kb > 0 {
			i := p.kb - 1
			a.popup = nil
			p.pick(i)
		}
	case scLeft:
		if par != nil {
			par.child, par.childOf = nil, -1
		} else if top.owner != nil {
			top.owner.step(-1)
		}
	}
}

// Menu is one drop-down of a MenuBar.
type Menu struct {
	Label string
	Items []MenuItem
}

// MenuBar is a row of menus. Draw it where it belongs and pass it the
// events: it opens a menu on a click, switches menus as the pointer moves
// over the bar while one is open, and opens the first on F10 or a tap of
// Alt; Left and Right then move between menus.
type MenuBar struct {
	Menus []Menu

	a       *App
	rects   []Rect
	r       Rect
	altDown bool
}

// Draw draws the bar in r (a row, ControlH or so high).
func (b *MenuBar) Draw(c *Canvas, r Rect) {
	a := c.a
	b.a, b.r = a, r
	b.rects = b.rects[:0]
	a.fill(r.X, r.Y, r.W, r.H, a.theme.MenuBar)
	cur := -1
	if a.popup != nil && a.popup.owner == b {
		cur = a.popup.bar - 1
	}
	x := r.X + a.px(6)
	lh := a.lineHeight(13, false)
	for i, m := range b.Menus {
		lr := Rect{x, r.Y, a.textWidth(m.Label, 13, false) + a.px(20), r.H}
		b.rects = append(b.rects, lr)
		x += lr.W
		if cur >= 0 && i != cur && a.mx >= lr.X && a.mx < lr.X+lr.W && a.my >= lr.Y && a.my < lr.Y+lr.H {
			b.show(i) // hover-switch: the bar's menu is open, so the pointer picks
			cur = i
		}
		switch {
		case i == cur: // a tab the open menu hangs from; the popup covers its foot
			t, rad, bw := b.tab(lr), a.px(4), max(a.px(1), 1)
			a.round(t.X, t.Y, t.W, t.H+rad, rad, a.theme.Line)
			a.round(t.X+bw, t.Y+bw, t.W-2*bw, t.H+rad, rad, a.theme.Popup)
		case cur < 0 && c.Hovered(lr):
			a.round(lr.X+a.px(2), lr.Y+a.px(3), lr.W-a.px(4), lr.H-a.px(6), a.px(3), a.theme.Highlight)
		}
		a.text(m.Label, lr.X+a.px(10), lr.Y+(lr.H-lh)/2, 13, false, a.theme.Text)
		i := i
		a.clipHit(lr.X, lr.Y, lr.W, lr.H, func(bool) { b.show(i) })
	}
}

// show opens menu i, under its label.
func (b *MenuBar) show(i int) {
	if b.a == nil || i < 0 || i >= len(b.rects) {
		return
	}
	lr := b.rects[i]
	t := b.tab(lr)
	b.a.openItems(t.X+max(b.a.px(1), 1), lr.Y+lr.H, b.Menus[i].Items, b) // its border lines up with the tab's
	b.a.popup.bar, b.a.popup.tab = i+1, t
}

// tab is the part of label rect lr drawn joined to its open menu.
func (b *MenuBar) tab(lr Rect) Rect {
	m := b.a.px(2)
	return Rect{lr.X + m, lr.Y + b.a.px(3), lr.W - 2*m, lr.H - b.a.px(3)}
}

// step opens the menu d places after the one open.
func (b *MenuBar) step(d int) {
	if n := len(b.Menus); n > 0 && b.a.popup != nil {
		b.show((b.a.popup.bar - 1 + d + n) % n)
	}
}

// Event handles F10 and Alt; true if it used the event.
func (b *MenuBar) Event(e Event) bool {
	switch e.Kind {
	case EventKey:
		switch e.Key {
		case KeyF10:
			b.show(0)
			return true
		case KeyLAlt, KeyRAlt:
			b.altDown = !e.Repeat
		default:
			b.altDown = false
		}
	case EventMouseDown:
		b.altDown = false
	case EventKeyUp:
		if (e.Key == KeyLAlt || e.Key == KeyRAlt) && b.altDown {
			b.altDown = false
			b.show(0)
			return true
		}
	}
	return false
}
