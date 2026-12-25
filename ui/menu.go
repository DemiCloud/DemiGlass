package ui

import (
	"strings"
	"unicode"
)

// mnemonic splits a label with an "&" hotkey marker: text without markers
// ("&&" is a literal "&"), the hotkey lowercased (0 for none) and its byte
// offset in text (-1 for none).
func mnemonic(label string) (text string, key rune, at int) {
	at = -1
	b := make([]byte, 0, len(label))
	for i := 0; i < len(label); i++ {
		if label[i] != '&' || i+1 >= len(label) {
			b = append(b, label[i])
			continue
		}
		i++
		if label[i] == '&' || at >= 0 {
			b = append(b, label[i])
			continue
		}
		at = len(b)
		b = append(b, label[i])
	}
	text = string(b)
	if at >= 0 {
		for _, r := range text[at:] {
			key = unicode.ToLower(r)
			break
		}
	}
	return
}

// scLetter is the letter (or digit) a scancode types, or 0.
func scLetter(sc int32) rune {
	switch {
	case sc >= scA && sc <= scA+25:
		return 'a' + rune(sc-scA)
	case sc >= sc1 && sc <= sc1+8:
		return '1' + rune(sc-sc1)
	case sc == sc1+9:
		return '0'
	}
	return 0
}

// fitMnemonic strips label's "&" marker, then shortens the text with fit, so
// the marker never counts toward the width or gets cut in half. at is -1 when
// the hotkey letter fell into the part fit replaced by an ellipsis.
func fitMnemonic(label string, fit func(string) string) (text string, at int) {
	text, _, at = mnemonic(label)
	if short := fit(text); short != text {
		if at >= len(short)-len("…") {
			at = -1
		}
		text = short
	}
	return text, at
}

// mnemonicStep is the item the hotkey r asks for after item from (+ 1), and
// whether it is the only one with that hotkey; 0 for none.
func (p *popup) mnemonicStep(from int, r rune) (int, bool) {
	var hits []int
	for i, it := range p.items {
		if it == "-" || p.off[i] {
			continue
		}
		label, _, _ := strings.Cut(it, "\t")
		if _, k, _ := mnemonic(label); k == r {
			hits = append(hits, i+1)
		}
	}
	for _, h := range hits {
		if h > from {
			return h, len(hits) == 1
		}
	}
	if len(hits) > 0 {
		return hits[0], len(hits) == 1
	}
	return 0, false
}

// MenuItem is one entry of a menu.
type MenuItem struct {
	Label, Shortcut string // Shortcut is shown right-aligned; it is not a key binding
	Separator       bool   // a line; the other fields are ignored
	Disabled        bool
	Checked         bool
	CheckedFn       func() bool // if set, asked on every draw instead of Checked: bind it to the app's own state
	Radio           bool        // Checked shows a dot, not a tick: one of a group, the app keeps the choice
	Dot             RGBA        // if A > 0, a dot in this colour in the check column (a status light); on a Checked item it colours the check mark (or radio dot) instead. Its meaning is the app's: also say it in the Label for those who cannot see colour
	KeepOpen        bool        // the menu stays open after the item is chosen (default: it closes); Esc or a click outside still closes it
	Sub             []MenuItem  // a submenu
	Do              func()      // called when the item is chosen (nil: choosing only closes the menu)
}

// openItems opens items as a menu at x, y; owner is the menu bar it
// belongs to, if any.
func (a *App) openItems(x, y int32, items []MenuItem, owner *MenuBar) {
	p := a.itemsPopup(items)
	p.x, p.y, p.owner = x, y, owner
	a.popup = p
}

func (a *App) itemsPopup(items []MenuItem) *popup {
	p := &popup{w: a.ux(a.metrics().PopupW), current: -1, childOf: -1, items: make([]string, len(items)),
		off: map[int]bool{}, checked: map[int]bool{}, radio: map[int]bool{}, keep: map[int]bool{}, checkFn: map[int]func() bool{}, dot: map[int]RGBA{}, mn: true}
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
		p.off[i], p.checked[i], p.radio[i], p.checkFn[i] = it.Disabled, it.Checked, it.Radio, it.CheckedFn
		if it.Dot.A > 0 {
			p.dot[i] = it.Dot
		}
		p.keep[i] = it.KeepOpen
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

// choose runs item i of p and closes the menu, unless the item has KeepOpen.
func (a *App) choose(p *popup, i int) {
	if !p.keep[i] {
		a.popup = nil
	}
	p.pick(i)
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
// Enter, Esc and F10, and a letter, as a hotkey (with alt, one of the bar).
func (a *App) popupKey(sc int32, alt bool) {
	if a.popup.cal != nil {
		a.popup.cal.key(a, sc)
		return
	}
	if a.popup.onKey != nil && a.popup.onKey(sc) {
		return
	}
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
			a.choose(p, p.kb-1)
		}
	default:
		r := scLetter(sc)
		if r == 0 {
			break
		}
		if alt { // Alt+letter is the bar's: switch to that menu, never pick an item
			if top.owner != nil {
				top.owner.Event(Event{Kind: EventKey, Key: sc, Alt: true})
			}
			break
		}
		i, only := p.mnemonicStep(p.kb, r)
		if i == 0 {
			break
		}
		p.kb = i
		if p.sub != nil && p.sub(i-1) != nil {
			p.wantSub = true
		} else if only {
			a.choose(p, i-1)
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
	a.note(Node{Role: RoleMenuBar, R: r})
	cur := -1
	if a.popup != nil && a.popup.owner == b {
		cur = a.popup.bar - 1
	}
	mt := a.metrics()
	x := r.X + a.ux(mt.BarPad)
	lh := a.lineHeight(13, false)
	under := b.altDown || cur >= 0
	for i, m := range b.Menus {
		label, _, at := mnemonic(m.Label)
		lr := Rect{x, r.Y, a.textWidth(label, 13, false) + a.ux(2*mt.LabelPad), r.H}
		b.rects = append(b.rects, lr)
		x += lr.W
		if cur >= 0 && i != cur && a.mx >= lr.X && a.mx < lr.X+lr.W && a.my >= lr.Y && a.my < lr.Y+lr.H {
			b.show(i) // hover-switch: the bar's menu is open, so the pointer picks
			cur = i
		}
		switch {
		case i == cur: // a tab the open menu hangs from; the popup covers its foot
			t, rad, bw := b.tab(lr), a.deco(4), a.hair()
			a.round(t.X, t.Y, t.W, t.H+rad, rad, a.theme.Line)
			a.round(t.X+bw, t.Y+bw, t.W-2*bw, t.H+rad, rad, a.theme.Popup)
		case cur < 0 && c.Hovered(lr):
			a.highlight(lr.X+a.deco(2), lr.Y+a.deco(3), lr.W-a.deco(4), lr.H-a.deco(6), a.deco(3), a.theme.Highlight)
		}
		a.mnText(label, at, under, lr.X+a.ux(mt.LabelPad), lr.Y+(lr.H-lh)/2, a.theme.Text)
		i := i
		a.note(Node{Role: RoleMenuItem, Name: label, Pos: i + 1, Of: len(b.Menus), R: lr, Focused: i == cur, Invoke: func() { b.show(i) }})
		a.clipHit(lr.X, lr.Y, lr.W, lr.H, func(bool) { b.show(i) })
	}
}

// EndX is the x where the bar's last label ends, as of the last Draw (the
// bar's own start before any).
func (b *MenuBar) EndX() int32 {
	if n := len(b.rects); n > 0 {
		return b.rects[n-1].X + b.rects[n-1].W
	}
	return b.r.X
}

// show opens menu i, under its label.
func (b *MenuBar) show(i int) {
	if b.a == nil || i < 0 || i >= len(b.rects) {
		return
	}
	lr := b.rects[i]
	t := b.tab(lr)
	b.a.openItems(t.X+b.a.hair(), lr.Y+lr.H, b.Menus[i].Items, b) // its border lines up with the tab's
	b.a.popup.bar, b.a.popup.tab = i+1, t
}

// tab is the part of label rect lr drawn joined to its open menu.
func (b *MenuBar) tab(lr Rect) Rect {
	m, top := b.a.deco(2), b.a.deco(3)
	return Rect{lr.X + m, lr.Y + top, lr.W - 2*m, lr.H - top}
}

// step opens the menu d places after the one open.
func (b *MenuBar) step(d int) {
	if n := len(b.Menus); n > 0 && b.a.popup != nil {
		b.show((b.a.popup.bar - 1 + d + n) % n)
	}
}

// menuKey is the key that opens the first menu: Config.MenuKey, else F10.
func (b *MenuBar) menuKey() int32 {
	if b.a != nil && b.a.cfg.MenuKey != 0 {
		return b.a.cfg.MenuKey
	}
	return KeyF10
}

// Event handles the menu key (F10) and Alt; true if it used the event.
func (b *MenuBar) Event(e Event) bool {
	switch e.Kind {
	case EventKey:
		if e.Key == b.menuKey() && !e.Ctrl && !e.Alt && !e.Shift {
			b.show(0)
			return true
		}
		switch e.Key {
		case KeyLeftAlt, KeyRightAlt:
			b.altDown = !e.Repeat
		default:
			if r := scLetter(e.Key); e.Alt && r != 0 {
				for i, m := range b.Menus {
					if _, k, _ := mnemonic(m.Label); k == r {
						b.altDown = false
						b.show(i)
						return true
					}
				}
			}
			b.altDown = false
		}
	case EventMouseDown:
		b.altDown = false
	case EventKeyUp:
		if (e.Key == KeyLeftAlt || e.Key == KeyRightAlt) && b.altDown {
			b.altDown = false
			b.show(0)
			return true
		}
	}
	return false
}
