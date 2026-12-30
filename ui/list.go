package ui

// List is a scrolling list of text rows with one chosen. Selected is -1 when
// none is.
//
// Call Draw from the View's Draw and Event from its Event. A click chooses a
// row and a double click (or Enter) activates it. Once the list has the
// keyboard, Up, Down, PageUp, PageDown, Home and End move the choice, and
// typing the start of a row's text chooses it.
//
// With OnMove set, each row starts with a grip and rows are reordered by
// dragging, or with Alt+Up and Alt+Down. With OnEdit set, each row has a
// pencil; with OnRemove set, it ends in an X, and Delete removes the chosen
// row. With OnMenu set, each row ends in a ⋮ button for its menu, which a
// right click and Shift+F10 or the Menu key open too.
//
// With OnAdd set, the list ends in a "+" row, framed if AddOutline says so. It is not an item: it is never
// Selected, moved or removed. Down from the last row reaches it, and a click,
// Enter or Space calls OnAdd.
//
// Rows are dragged to another list named in DragTo, if that list has OnReceive.
// Such a drag has no key of its own: offer the same move in OnMenu.
//
// With Cells set, the items are the first of several columns, sized by Widths.
// Give every row as many cells, or a width for each column, so they line up.
//
// Edit turns a row's item into a text field. Enter, or the field losing the keyboard,
// offers the text to OnRename; Escape drops it and calls OnCancel.
type List struct {
	Items      []string
	Selected   int         // the chosen row; -1 for none (the zero value is row 0)
	OnChange   func(i int) // the user (or Select) chose row i
	OnActivate func(i int) // double click, or Enter on the chosen row
	// OnMove asks for row from to end up at index to: reorder Items there.
	// Selected has already followed its row.
	OnMove func(from, to int)
	// OnRemove asks to remove row i. The list changes nothing itself, so it
	// can be confirmed first; then update Items and Selected.
	OnRemove func(i int)
	// OnEdit asks to edit row i.
	OnEdit func(i int)
	// OnMenu gives the menu of row i, or of the empty space (-1).
	OnMenu func(i int) []MenuItem
	// OnAdd asks for a new item. To name it in place, append a blank item and
	// Edit it.
	OnAdd    func()
	AddLabel string // names the add row and is its tooltip; "Add" if empty
	// AddOutline frames the add row's plus; OutlineNone unless set.
	AddOutline Outline
	// Cells gives the columns of row i after its item.
	Cells func(i int) []ListCell
	// Widths are the column widths in logical pixels, the item's first. A
	// column with 0, or none given, shares what is left. Lists of one width
	// with the same buttons line up.
	Widths []float64
	// OnRename takes the text typed for row i: update Items there. False
	// refuses it, and the row stays a field.
	OnRename func(i int, text string) bool
	// OnCancel reports that Escape dropped the edit of row i.
	OnCancel func(i int)
	// DragTo is the lists a row can be dragged to; it gives the rows a grip
	// whether or not OnMove is set.
	DragTo []*List
	// OnReceive takes row i of from, dropped here to be row to (0 to
	// len(Items)): move it between the two Items there.
	OnReceive func(from *List, i, to int)
	// Borderless draws the rows with no border or background behind them.
	Borderless bool

	app     *App
	rect    Rect
	rowH    int32
	top     int // first visible row
	focused bool
	kbOn    bool // had the Tab focus last frame
	bar     barDrag
	ta      typeahead

	held          bool  // a row is pressed and may be dragged
	moving        bool  // it has moved far enough to be a drag
	from          int   // the pressed row
	pressY, dragY int32 // where it was pressed, and the pointer now
	grab          int32 // how far below the pressed row's top it was held
	outside       bool  // the pointer is beside the list: releasing drops nothing
	btnRow        int   // 1 + the row whose button is pressed
	btn           int   // which button that is: listEdit, listRemove, ...
	onAdd         bool  // the keys are on the add row,
	addSel        int   // while Selected is still this
	spaceTyped    bool  // Space pressed the add row: its text is not typing
	ed            *listRename

	pressX, grabX int32 // where the held row was pressed, and how far into it
	over          *List // the list the held row would be dropped on,
	overAt        int   // at this index
	incoming      *List // the list whose held row is over this one
	frame, layer  int   // when and where it was last drawn
}

// listRename is the text field laid over the row being renamed.
type listRename struct {
	row     int
	orig    string // the item's text, to notice that Items changed under it
	f       Field
	pending bool // the next Draw gives it the keyboard
	had     bool // it had the keyboard when last drawn
}

const (
	listEdit = iota + 1
	listRemove
	listMenu
	listAdd
)

// Select chooses row i, scrolls it into view, and reports it to OnChange.
func (l *List) Select(i int) {
	if i < 0 || i >= len(l.Items) {
		return
	}
	l.onAdd = false
	l.reveal(i)
	if i == l.Selected {
		return
	}
	l.Selected = i
	if l.OnChange != nil {
		l.OnChange(i)
	}
	if l.app != nil {
		l.app.dirty = true
	}
}

// Edit chooses row i and turns it into a text field holding text, selected.
// An edit already open is committed first; false if that was refused, or there
// is no row i.
func (l *List) Edit(i int, text string) bool {
	if !l.commit() {
		if l.ed != nil && l.app != nil {
			l.takeEdit() // the refused one stays in front of the user
		}
		return false
	}
	if i < 0 || i >= len(l.Items) {
		return false
	}
	l.Select(i)
	l.onAdd = false
	l.ed = &listRename{row: i, orig: l.Items[i], f: Field{Text: text, Placeholder: "Name"}, pending: true}
	l.ed.f.anchor, l.ed.f.cur, l.ed.f.on = pos{0, 0}, len(text), true
	if l.app != nil {
		l.reveal(i)
		l.takeEdit()
		l.app.dirty = true
	}
	return true
}

// Editing is the row being renamed, or -1.
func (l *List) Editing() int {
	if l.ed == nil {
		return -1
	}
	return l.ed.row
}

// takeEdit gives the keyboard to the row's field.
func (l *List) takeEdit() {
	a := l.app
	a.focus, a.focusArea, a.focusKey = &l.ed.f, nil, nil
	a.inline = l
}

// typing reports whether the row's field has the keyboard.
func (l *List) typing() bool {
	return l.ed != nil && l.app != nil && l.app.focus == &l.ed.f
}

// endEdit closes the field and returns it, or nil when none is open.
func (l *List) endEdit() *listRename {
	e := l.ed
	if e == nil {
		return nil
	}
	l.ed = nil
	if a := l.app; a != nil {
		if a.focus == &e.f {
			a.focus = nil
		}
		if a.inline == inlineEditor(l) {
			a.inline = nil
		}
		a.dirty = true
	}
	return e
}

// commit offers the typed text to OnRename and reports whether no field is
// left open for it. An edit whose item has gone or changed is just dropped.
func (l *List) commit() bool {
	e := l.endEdit()
	if e == nil || e.row >= len(l.Items) || l.Items[e.row] != e.orig || l.OnRename == nil || l.OnRename(e.row, e.f.Text) {
		return true
	}
	if l.ed == nil {
		e.had = false
		l.ed = e
		if l.app != nil {
			l.app.inline = l
		}
	}
	return false
}

// cancel drops the edit.
func (l *List) cancel() {
	if e := l.endEdit(); e != nil && l.OnCancel != nil {
		l.OnCancel(e.row)
	}
}

// keysBack returns the keyboard to the list after a key ended an edit.
func (l *List) keysBack() {
	l.app.focusKey, l.focused = l, true
}

// editKey handles the keys that end a rename.
func (l *List) editKey(sc int32, ctrl, alt bool) bool {
	a := l.app
	if !l.typing() || a.popup != nil || ctrl || alt {
		return false
	}
	switch sc {
	case scReturn, scKPEnter:
		if l.commit() {
			l.keysBack()
		} else if l.ed != nil {
			l.takeEdit()
		}
	case scEscape:
		l.keysBack()
		l.cancel()
	case scTab: // commit, and let Tab go on from the list
		if !l.commit() {
			l.takeEdit()
			return true
		}
		l.keysBack()
		return false
	default:
		return false
	}
	return true
}

// move asks for row from to end up at to.
func (l *List) move(from, to int) {
	if from < 0 || from >= len(l.Items) || to < 0 || to >= len(l.Items) || to == from {
		return
	}
	switch sel := l.Selected; {
	case sel == from:
		l.Selected = to
		l.reveal(to)
	case from < sel && sel <= to:
		l.Selected--
	case to <= sel && sel < from:
		l.Selected++
	}
	l.OnMove(from, to)
	l.app.dirty = true
}

// draggable reports whether rows can be picked up.
func (l *List) draggable() bool { return l.OnMove != nil || len(l.DragTo) > 0 }

// receiving reports whether a row from another list is over this one.
func (l *List) receiving() bool {
	s := l.incoming
	return s != nil && s.moving && s.over == l && s.frame >= l.app.rd.frame-1
}

// away reports whether the held row is out of its list and follows the pointer:
// once outside it, or from the start where it cannot be reordered.
func (l *List) away() bool {
	return l.moving && len(l.DragTo) > 0 && l.from < len(l.Items) &&
		(l.OnMove == nil || !l.inRect(l.app.mx, l.app.my))
}

// dropList is the list in DragTo that takes a drop at x, y, or nil.
func (l *List) dropList(x, y int32) *List {
	a := l.app
	if l.inRect(x, y) {
		return nil
	}
	for _, t := range l.DragTo {
		// Only a list on screen now, and not one under a dialog.
		if t != l && t.OnReceive != nil && t.app == a && t.frame == a.rd.frame && t.layer >= a.top() && t.inRect(x, y) {
			return t
		}
	}
	return nil
}

// hover shows where the row held by from would land at height y.
func (l *List) hover(from *List, y int32) {
	l.incoming, from.over = from, l
	in := l.inner()
	if y < in.Y+l.rowH/2 {
		l.top--
	} else if y >= in.Y+in.H-l.rowH/2 {
		l.top++
	}
	l.clamp()
	from.overAt = max(0, min(l.top+int((y-in.Y)/l.rowH), len(l.Items)))
}

// send drops row i on t.
func (l *List) send(i int, t *List, to int) {
	n, m := len(l.Items), len(t.Items)
	t.incoming = nil
	t.OnReceive(l, i, min(to, m))
	if len(l.Items) < n && (l.Selected > i || l.Selected >= len(l.Items)) {
		l.Selected--
	}
	if len(t.Items) > m {
		t.Selected = min(to, len(t.Items)-1)
		t.reveal(t.Selected)
	}
}

// drawLifted draws the held row at the pointer, away from its list.
func (l *List) drawLifted(c *Canvas) {
	a := c.a
	if !l.away() {
		return
	}
	row := l.rowRect(l.top)
	row.X, row.Y = a.mx-l.grabX, a.my-l.grab
	if a.rd.cell {
		row.Y = a.my
	}
	th := a.theme
	a.dropShadow(row.X, row.Y, row.W, row.H, 0)
	c.Outline(row, 0, 1, th.Accent, th.Field)
	x := row.X + a.padX()
	if !a.rd.cell {
		r := l.gripRect(row)
		l.drawIcon(c, r, "≡", th.Muted)
		x = r.X + r.W
	}
	s := c.Ellipsize(l.Items[l.from], row.X+row.W-x-a.padX(), 13, false)
	c.Text(s, x, row.Y+(l.rowH-c.LineHeight(13, false))/2, 13, false, th.Text)
}

// rows counts the rows shown: the items, the add row and the gap for a row
// coming in.
func (l *List) rows() int {
	n := len(l.Items)
	if l.OnAdd != nil {
		n++
	}
	if l.app != nil && l.receiving() {
		n++
	}
	return n
}

// atAdd reports whether the keys are on the add row.
func (l *List) atAdd() bool {
	return l.OnAdd != nil && (len(l.Items) == 0 || l.onAdd && l.Selected == l.addSel)
}

// toAdd puts the keys on the add row.
func (l *List) toAdd() {
	l.onAdd, l.addSel = true, l.Selected
	l.reveal(len(l.Items))
	l.app.dirty = true
}

// add calls OnAdd.
func (l *List) add() {
	l.OnAdd()
	l.app.dirty = true
}

func (l *List) addLabel() string {
	if l.AddLabel == "" {
		return "Add"
	}
	return l.AddLabel
}

// Outline is a kind of frame.
type Outline int

const (
	OutlineNone Outline = iota
	OutlineDashed
	OutlineSolid
)

// drawAdd draws the add row: a plus, framed as AddOutline says.
func (l *List) drawAdd(c *Canvas, row Rect) {
	a := c.a
	th := a.theme
	ink := th.Muted
	on := l.focused && l.atAdd()
	if on || c.Hovered(row) && !l.moving {
		ink = th.Text
		c.Fill(row, th.SurfaceHover)
	}
	if on {
		a.rowFocus(row, th.Accent)
	}
	a.note(Node{Role: RoleButton, Name: l.addLabel(), R: row, Focused: l.kbOn && l.atAdd(), Invoke: l.add})
	if !l.moving {
		c.Tooltip(row, l.addLabel())
	}
	glyph := "+"
	switch {
	case l.AddOutline == OutlineNone:
	case a.rd.cell: // a row is one line: the frame is its two ends
		glyph = "╌╌ + ╌╌"
		if l.AddOutline == OutlineSolid {
			glyph = "── + ──"
		}
	default:
		u := max(l.rowH/22, 1)
		box := Rect{row.X + 3*u, row.Y + 2*u, row.W - 6*u, row.H - 4*u}
		dash, step := 4*u, 7*u
		if l.AddOutline == OutlineSolid {
			dash, step = max(box.W, box.H), max(box.W, box.H)
		}
		for x := box.X; x < box.X+box.W; x += step {
			w := min(dash, box.X+box.W-x)
			c.Fill(Rect{x, box.Y, w, u}, ink)
			c.Fill(Rect{x, box.Y + box.H - u, w, u}, ink)
		}
		for y := box.Y; y < box.Y+box.H; y += step {
			h := min(dash, box.Y+box.H-y)
			c.Fill(Rect{box.X, y, u, h}, ink)
			c.Fill(Rect{box.X + box.W - u, y, u, h}, ink)
		}
	}
	c.Text(glyph, row.X+(row.W-c.TextWidth(glyph, 13, false))/2, row.Y+(l.rowH-c.LineHeight(13, false))/2, 13, false, ink)
}

// liftY is where the top of the dragged row is.
func (l *List) liftY() int32 {
	in := l.inner()
	return max(in.Y, min(l.dragY-l.grab, in.Y+in.H-l.rowH))
}

// target is the index the dragged row would end up at.
func (l *List) target() int {
	in, n := l.inner(), len(l.Items)
	y := l.liftY() + l.rowH/2
	if l.app.rd.cell { // a row is one cell: the row under the pointer is the place
		y = l.dragY
	}
	return max(0, min(l.top+int((y-in.Y)/l.rowH), n-1))
}

// rowRect is where row i sits, clear of the scrollbar.
func (l *List) rowRect(i int) Rect {
	in := l.inner()
	r := Rect{in.X, in.Y + int32(i-l.top)*l.rowH, in.W, l.rowH}
	if l.rows() > l.pageRows() {
		r.W -= l.app.scrollOff() + l.app.scrollW()
	}
	return r
}

// buttonW is the width of a row's button.
func (l *List) buttonW(row Rect) int32 {
	if l.app.rd.cell {
		return l.app.ux(3)
	}
	return row.H
}

// gripRect is the grip's place at the start of row.
func (l *List) gripRect(row Rect) Rect {
	return Rect{row.X, row.Y, l.buttonW(row), row.H}
}

// buttonRect is the place of button which at the end of row; it is empty when
// the list does not have that button.
func (l *List) buttonRect(row Rect, which int) Rect {
	w, x := l.buttonW(row), row.X+row.W
	if l.OnMenu != nil {
		x -= w
		if which == listMenu {
			return Rect{x, row.Y, w, row.H}
		}
	}
	if l.OnRemove != nil {
		x -= w
		if which == listRemove {
			return Rect{x, row.Y, w, row.H}
		}
	}
	if which == listEdit && l.OnEdit != nil {
		return Rect{x - w, row.Y, w, row.H}
	}
	return Rect{}
}

// openMenu shows row i's menu at x, y.
func (l *List) openMenu(i int, x, y int32) {
	if items := l.OnMenu(i); len(items) > 0 {
		l.app.openItems(x, y, items, nil)
		l.app.dirty = true
	}
}

// rowMenu opens row i's menu under its ⋮ button.
func (l *List) rowMenu(i int) {
	r := l.buttonRect(l.rowRect(i), listMenu)
	l.openMenu(i, r.X, r.Y+r.H)
}

// drawRow draws what row shows of item i, over its background.
func (l *List) drawRow(c *Canvas, i int, row Rect, room int32, cells []ListCell) {
	a := c.a
	x := row.X + a.padX()
	if l.draggable() {
		r := l.gripRect(row)
		a.note(Node{Role: RoleButton, Name: "Move " + l.Items[i], R: r, Invoke: func() { l.Select(i) }})
		if !l.moving {
			c.Tooltip(r, "Move")
		}
		l.drawIcon(c, r, "≡", a.theme.Muted)
		room -= r.X + r.W - x
		x = r.X + r.W
	}
	e := l.ed
	editing := e != nil && e.row == i
	if editing && l.Cells == nil {
		a.drawFieldIn(&e.f, x, row.Y, row.X+row.W-x, l.rowH, false)
		return
	}
	end := row.X + row.W // where the buttons start
	for _, b := range [...]struct {
		which       int
		name, glyph string
		do          func(int)
	}{{listEdit, "Edit", "✎", l.OnEdit}, {listRemove, "Remove", "×", l.OnRemove}, {listMenu, "More", "⋮", l.rowMenu}} {
		r := l.buttonRect(row, b.which)
		if r.W == 0 {
			continue
		}
		room -= r.W
		end = min(end, r.X)
		if editing {
			continue
		}
		ink := a.theme.Muted
		if c.Hovered(r) && !l.moving {
			ink = a.theme.Text
			c.Fill(r, a.theme.SurfaceHover)
		}
		a.note(Node{Role: RoleButton, Name: b.name + " " + l.Items[i], R: r, Invoke: func() { b.do(i) }})
		if !l.moving {
			c.Tooltip(r, b.name)
		}
		l.drawIcon(c, r, b.glyph, ink)
	}
	if l.Cells == nil {
		s := c.Ellipsize(l.Items[i], room, 13, false)
		c.Text(s, x, row.Y+(l.rowH-c.LineHeight(13, false))/2, 13, false, a.theme.Text)
		return
	}
	cols := l.columns(x, max(0, min(room, end-x)), max(len(cells), len(l.Widths)-1))
	if editing {
		a.drawFieldIn(&e.f, cols[0].X, row.Y, cols[0].W, l.rowH, false)
	} else {
		l.drawCell(c, cols[0], row, ListCell{Text: l.Items[i]})
	}
	for k, cell := range cells {
		l.drawCell(c, cols[k+1], row, cell)
	}
}

// drawIcon draws a row's icon in r: the glyph itself on a terminal, else a
// drawing of it, which looks the same whatever fonts there are.
func (l *List) drawIcon(c *Canvas, r Rect, glyph string, ink RGBA) {
	if c.a.rd.cell {
		c.Text(glyph, r.X+(r.W-c.TextWidth(glyph, 13, false))/2, r.Y, 13, false, ink)
		return
	}
	u := max(l.rowH/22, 1)
	x, y := r.X+r.W/2, r.Y+r.H/2
	switch glyph {
	case "⋮":
		for k := int32(-1); k <= 1; k++ {
			c.Fill(Rect{x - u, y + 5*u*k - u, 2 * u, 2 * u}, ink)
		}
	case "≡":
		for k := int32(-1); k <= 1; k++ {
			c.Fill(Rect{x - 5*u, y + 4*u*k - u/2, 11 * u, u}, ink)
		}
	case "×":
		for k := -4 * u; k <= 4*u; k++ {
			c.Fill(Rect{x + k, y + k, u + 1, u + 1}, ink)
			c.Fill(Rect{x + k, y - k, u + 1, u + 1}, ink)
		}
	case "✎": // in outline: two long sides, the far end and the point
		line := func(x0, y0, dx, dy, n int32) {
			for k := int32(0); k <= n*u; k++ {
				c.Fill(Rect{x + x0*u + dx*k, y + y0*u + dy*k, u, u}, ink)
			}
		}
		line(-5, 2, 1, -1, 8) // upper side
		line(-2, 5, 1, -1, 8) // lower side
		line(3, -6, 1, 1, 3)  // far end
		line(1, -4, 1, 1, 3)  // the band below it
		line(-5, 2, 0, 1, 3)  // point
		line(-5, 5, 1, 0, 3)
	}
}

// inner is the area the rows use, inside the border if there is one.
func (l *List) inner() Rect {
	if l.Borderless {
		return l.rect
	}
	return Rect{l.rect.X + 1, l.rect.Y + 1, max(l.rect.W-2, 0), max(l.rect.H-2, 0)}
}

func (l *List) pageRows() int {
	if l.rowH <= 0 {
		return 1
	}
	return max(1, int(l.inner().H/l.rowH))
}

func (l *List) clamp() {
	l.top = max(0, min(l.top, l.rows()-l.pageRows()))
}

func (l *List) reveal(i int) {
	if i < l.top {
		l.top = i
	} else if p := l.pageRows(); i >= l.top+p {
		l.top = i - p + 1
	}
	l.clamp()
}

// Draw draws the list in r.
func (l *List) Draw(c *Canvas, r Rect) {
	a := c.a
	l.app, l.rect = a, r
	th := a.theme
	l.rowH = a.uy(a.metrics().ControlH)
	l.frame, l.layer = a.rd.frame, a.layer
	if !l.receiving() {
		l.incoming = nil
	}
	if l.away() {
		a.rowDrag = l
	}
	if !(l.Selected < len(l.Items)) {
		l.Selected = len(l.Items) - 1
	}
	l.clamp()
	if e := l.ed; e != nil {
		switch {
		case e.row >= len(l.Items) || l.Items[e.row] != e.orig:
			l.endEdit()
		case e.pending:
			e.pending, e.had = false, true
			l.reveal(e.row)
			l.takeEdit()
		case a.behindModal(): // a dialog has the keyboard for now
		case a.focus == &e.f:
			e.had, a.inline = true, l
		case e.had:
			l.commit()
		}
	}
	if l.typing() {
		a.focusSeen = true // also when its row is scrolled out of view
	}
	if l.rows() > 0 {
		a.kbStop(l, r, nil, &l.focused, &l.kbOn)
	}
	border := a.controlLine()
	if l.focused || l.incoming != nil {
		border = th.Accent
	}
	if !l.Borderless {
		a.panel(r.X, r.Y, r.W, r.H, 0, 1, border, th.Field)
	}
	in := l.inner()
	a.note(Node{Role: RoleList, R: r})
	c.PushClip(in)
	room := in.W - 2*a.padX()
	if l.rows() > l.pageRows() {
		room -= a.padX()
	}
	away := l.away()
	dragging := !away && l.moving && !l.outside && l.from < len(l.Items)
	to := 0
	if dragging {
		to = l.target()
	}
	gap := -1 // where a row from another list would land
	if l.incoming != nil {
		gap = l.incoming.overAt
	}
	last := len(l.Items)
	if gap >= 0 {
		last++
	}
	if away {
		last--
	}
	item := func(i int, row Rect) {
		var cells []ListCell
		if l.Cells != nil {
			cells = l.Cells(i)
		}
		a.note(Node{Role: RoleListItem, Name: l.Items[i], Value: cellValue(cells), Pos: i + 1, Of: len(l.Items), R: row, Focused: l.kbOn && i == l.Selected && !l.atAdd(), Selected: i == l.Selected, Invoke: func() { l.Select(i) }})
		l.drawRow(c, i, row, room, cells)
	}
	for k := l.top; k < last; k++ {
		i := k // the item shown at place k
		if gap >= 0 && k > gap {
			i--
		}
		if away && i >= l.from {
			i++
		}
		if dragging {
			// The other rows close up and open a gap where the row will land.
			if k == to {
				i = l.from
			} else {
				if k > to {
					i--
				}
				if i >= l.from {
					i++
				}
			}
		}
		row := l.rowRect(k)
		if row.Y >= in.Y+in.H {
			break
		}
		if k == gap {
			c.Fill(row, th.SurfaceHover)
			c.Fill(Rect{row.X, row.Y, row.W, max(l.rowH/12, 1)}, th.Accent)
			continue
		}
		if dragging && k == to && !a.rd.cell {
			c.Fill(row, th.SurfaceHover)
			continue
		}
		switch {
		case i == l.Selected:
			c.Fill(row, th.Selection)
			if l.focused && !l.atAdd() {
				a.rowFocus(row, th.Accent)
			}
		case c.Hovered(row) && !l.moving:
			c.Fill(row, th.SurfaceHover)
		}
		item(i, row)
	}
	if l.OnAdd != nil && last >= l.top {
		if row := l.rowRect(last); row.Y < in.Y+in.H {
			l.drawAdd(c, row)
		}
	}
	if dragging && !a.rd.cell { // the lifted row follows the pointer
		row := l.rowRect(l.top)
		row.Y = l.liftY()
		a.dropShadow(row.X, row.Y, row.W, row.H, 0)
		c.Outline(row, 0, 1, th.Accent, th.Field)
		if l.from == l.Selected {
			c.Fill(Rect{row.X + 1, row.Y + 1, row.W - 2, row.H - 2}, th.Selection)
		}
		item(l.from, row)
	}
	c.Scrollbar(in.X+in.W-a.scrollOff(), in.Y, in.H, l.top, l.pageRows(), l.rows())
	c.PopClip()
	if l.incoming != nil && l.Borderless && !a.rd.cell { // no panel to colour
		t := max(l.rowH/24, 1)
		c.Fill(Rect{r.X, r.Y, r.W, t}, th.Accent)
		c.Fill(Rect{r.X, r.Y + r.H - t, r.W, t}, th.Accent)
		c.Fill(Rect{r.X, r.Y, t, r.H}, th.Accent)
		c.Fill(Rect{r.X + r.W - t, r.Y, t, r.H}, th.Accent)
	}
}

func (l *List) inRect(x, y int32) bool {
	r := l.rect
	return x >= r.X && x < r.X+r.W && y >= r.Y && y < r.Y+r.H
}

// Event handles clicks, the wheel and the keys; it reports whether it used
// the event.
func (l *List) Event(e Event) bool {
	a := l.app
	if a == nil || l.rowH == 0 {
		return false
	}
	switch e.Kind {
	case EventMouseDown:
		l.spaceTyped = false
		if a.popup != nil {
			return false
		}
		if ed := l.ed; ed != nil {
			if l.typing() {
				return l.inRect(e.X, e.Y) // the press was the field's
			}
			// The press took the keyboard from the field: finish the edit
			// before the rows can move.
			if ed.had && l.inRect(e.X, e.Y) && !l.commit() {
				l.takeEdit()
				return true
			}
		}
		l.held, l.moving, l.btnRow = false, false, 0
		in := l.inRect(e.X, e.Y)
		l.focused = in
		if in && e.Button == 3 && l.OnMenu != nil {
			i := l.top + int((e.Y-l.inner().Y)/l.rowH)
			if e.Y < l.inner().Y || i >= len(l.Items) {
				i = -1
			} else {
				l.Select(i)
			}
			l.openMenu(i, e.X, e.Y)
			return true
		}
		if !in || e.Button != 1 {
			return false
		}
		if box := l.inner(); l.rows() > l.pageRows() && e.X >= box.X+box.W-a.barStrip() {
			l.top = l.bar.press(a, box.Y, box.H, l.top, l.pageRows(), l.rows(), e.Y)
			return true
		}
		if i := l.top + int((e.Y-l.inner().Y)/l.rowH); e.Y >= l.inner().Y && i < len(l.Items) {
			for _, which := range [...]int{listEdit, listRemove, listMenu} {
				if l.buttonRect(l.rowRect(i), which).has(e.X, e.Y) {
					l.btnRow, l.btn = i+1, which
					return true
				}
			}
			grab := (e.Y - l.inner().Y) % l.rowH
			l.Select(i)
			if e.Clicks >= 2 && l.OnActivate != nil {
				l.OnActivate(i)
			} else if l.draggable() {
				l.held, l.from, l.pressY, l.dragY, l.grab, l.outside = true, i, e.Y, e.Y, grab, false
				l.pressX, l.grabX, l.over = e.X, e.X-l.rowRect(i).X, nil
			}
		}
		if n := len(l.Items); l.OnAdd != nil && l.rowRect(n).has(e.X, e.Y) && l.inner().has(e.X, e.Y) {
			l.toAdd()
			l.btnRow, l.btn = n+1, listAdd
		}
		return true
	case EventMouseMove:
		if l.held {
			// The threshold keeps a shaky click from reordering.
			slop := l.rowH / 4
			l.moving = l.moving || e.Y-l.pressY > slop || l.pressY-e.Y > slop ||
				len(l.DragTo) > 0 && (e.X-l.pressX > slop || l.pressX-e.X > slop)
			if l.moving {
				a.dirty = true
				l.over = nil
				if t := l.dropList(e.X, e.Y); t != nil {
					l.dragY, l.outside = e.Y, true
					t.hover(l, e.Y)
					return true
				}
				box := l.inner()
				l.dragY, l.outside = e.Y, e.X < l.rect.X || e.X >= l.rect.X+l.rect.W
				if e.Y < box.Y {
					l.top--
				} else if e.Y >= box.Y+box.H {
					l.top++
				}
				l.clamp()
			}
			return true
		}
		if !l.bar.on {
			return false
		}
		box := l.inner()
		l.top = l.bar.at(a, box.Y, box.H, l.pageRows(), l.rows(), e.Y)
		return true
	case EventMouseUp:
		if i := l.btnRow - 1; i >= 0 {
			l.btnRow = 0
			// Like a button, it acts on a release over where it was pressed.
			if l.btn == listAdd {
				if l.OnAdd != nil && l.rowRect(len(l.Items)).has(e.X, e.Y) {
					l.add()
				}
				return true
			}
			if i < len(l.Items) && l.buttonRect(l.rowRect(i), l.btn).has(e.X, e.Y) {
				switch l.btn {
				case listEdit:
					l.OnEdit(i)
				case listRemove:
					l.OnRemove(i)
				default:
					l.rowMenu(i)
				}
			}
			return true
		}
		if l.held {
			drop := l.moving && !l.outside && l.from < len(l.Items) && l.OnMove != nil
			var t *List
			if l.moving && l.over != nil && l.from < len(l.Items) && l.dropList(e.X, e.Y) == l.over {
				t = l.over
			}
			l.held, l.moving, l.over = false, false, nil
			if t != nil {
				l.send(l.from, t, l.overAt)
			} else if drop {
				l.dragY = e.Y
				l.move(l.from, l.target())
			}
			a.dirty = true
			return true
		}
		was := l.bar.on
		l.bar.on = false
		return was
	case EventWheel:
		if !l.inRect(e.X, e.Y) || a.popup != nil {
			return false
		}
		l.top -= int(e.Wheel) * 3
		l.clamp()
		return true
	case EventText:
		if l.spaceTyped && e.Text == " " {
			l.spaceTyped = false
			return true
		}
		if !l.focused || a.popup != nil || l.typing() {
			return false
		}
		i := l.ta.find(a.now(), e.Text, l.Selected, len(l.Items), func(i int) string { return l.Items[i] })
		if i < 0 {
			return false
		}
		l.Select(i)
		return true
	case EventKey:
		l.spaceTyped = false
		if !l.focused || a.popup != nil || l.rows() == 0 || l.typing() {
			return false
		}
		if l.ed != nil { // a refused edit left open
			switch e.Key {
			case scReturn, scKPEnter:
				l.takeEdit()
				return true
			case scEscape:
				l.cancel()
				return true
			}
		}
		if l.atAdd() {
			return l.addKey(e)
		}
		if l.OnMenu != nil && l.Selected >= 0 && (e.Key == KeyMenu || e.Key == scF10 && e.Shift) {
			l.reveal(l.Selected)
			r := l.rowRect(l.Selected)
			l.openMenu(l.Selected, r.X+a.padX(), r.Y+r.H)
			return true
		}
		n := len(l.Items)
		switch e.Key {
		case scEscape:
			if !l.moving {
				return false
			}
			l.held, l.moving = false, false
		case scDelete:
			if l.OnRemove == nil || l.Selected < 0 {
				return false
			}
			l.OnRemove(l.Selected)
		case scDown:
			if e.Alt && l.OnMove != nil {
				l.move(l.Selected, l.Selected+1)
				break
			}
			if l.OnAdd != nil && l.Selected == n-1 {
				l.toAdd()
				break
			}
			l.Select(min(l.Selected+1, n-1))
		case scUp:
			if e.Alt && l.OnMove != nil {
				l.move(l.Selected, l.Selected-1)
				break
			}
			l.Select(max(l.Selected-1, 0))
		case scPageDown:
			l.Select(min(max(l.Selected, 0)+l.pageRows(), n-1))
		case scPageUp:
			l.Select(max(l.Selected-l.pageRows(), 0))
		case scHome:
			l.Select(0)
		case scEnd:
			l.Select(n - 1)
		case scReturn, scKPEnter:
			if l.Selected < 0 || l.OnActivate == nil {
				return false
			}
			l.OnActivate(l.Selected)
		default:
			return false
		}
		return true
	}
	return false
}

// addKey handles a key while on the add row.
func (l *List) addKey(e Event) bool {
	n := len(l.Items)
	switch e.Key {
	case scReturn, scKPEnter, scSpace:
		l.spaceTyped = e.Key == scSpace
		l.add()
	case scUp:
		l.Select(n - 1)
	case scPageUp:
		l.Select(max(n-l.pageRows(), 0))
	case scHome:
		l.Select(0)
	case scEnd:
		l.Select(n - 1)
	case scDown, scPageDown:
	default:
		return false
	}
	return true
}
