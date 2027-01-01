package ui

import (
	"cmp"
	"encoding/json"
	"math"
	"slices"
	"sort"
	"strconv"
	"strings"
)

// Align is how a column's text sits in its cell.
type Align uint8

const (
	AlignLeft Align = iota
	AlignRight
	AlignCenter
)

// Column describes one table column. Its index in Table.Columns is what
// Table.Cell is asked for, whatever order the user drags the columns into.
type Column struct {
	Title  string
	Width  float64 // logical pixels; 0 is 120
	Align  Align
	Hidden bool // the user can show it again from the header's context menu
	NoSort bool // clicking its header does nothing
}

const (
	tblNone = iota
	tblResize
	tblHeader
	tblRows
	tblVBar // dragging the vertical scrollbar
	tblHBar // dragging the horizontal scrollbar
	tblBand // dragging a selection band from the empty space below the rows
)

type colPos struct {
	idx  int   // index in Columns
	x, w int32 // pixels from the table's left edge, before horizontal scrolling
}

// CellStyle colours one table cell. A colour with A == 0 is unset and the
// theme's colour is used. A Dot with A != 0 draws a filled circle before the
// text (a status dot); with empty text the dot stands alone.
type CellStyle struct{ Fg, Bg, Dot RGBA }

// Table is a virtual grid: the app owns the data and answers Len and Cell;
// the table owns scrolling, sorting, filtering, selection, column widths,
// order and visibility. Rows are named by their index in the app's data,
// whatever order they are shown in.
//
// Call Draw from the View's Draw and Event from its Event. Call Refresh
// whenever the data changes (a change of Len is noticed by itself).
type Table struct {
	Columns        []Column
	Len            func() int                                     // number of rows (nil: none)
	Cell           func(row, col int) string                      // the text of a cell; required once Len is above 0
	Chips          func(row, col int) []string                    // optional: a cell with labels here shows them as read-only chips ("+N" when too narrow) instead of its text; Cell should still give them joined, for sorting, filtering and copying
	Less           func(col, a, b int) bool                       // optional: orders rows a and b by col; the default compares numbers as numbers and text without case
	OnChange       func()                                         // the selection changed (nil: ignored)
	OnActivate     func(row int)                                  // double click, or Enter on the cursor row
	OnChipClick    func(row, col int, label string)               // a click on a chip drawn for Chips (not the "+N" one): it does not select the row or reach OnActivate, and the pointer becomes a hand over it
	OnActivateCell func(row, col int)                             // the same, with the column (an index into Columns): the one double clicked, or for Enter the last one clicked (the first shown if none)
	OnMenu         func(row int) []MenuItem                       // right click on a row (-1 for empty space): the items to show
	NoStripes      bool                                           // plain rows
	Placeholder    string                                         // shown, wrapped and centred, when no rows are
	Style          func(row, col int) CellStyle                   // optional: colours of a cell; the zero value is the theme's
	Key            func(row int) string                           // optional: a row's identity, so the selection and cursor follow a row when the data changes
	Editable       func(row, col int) bool                        // optional: which cells the user can edit in place (F2, Enter or a double click on one); col is an index into Columns
	OnEdit         func(row, col int, text string)                // the user committed an edited cell whose text changed; the table shows Cell until the app's data changes
	Choices        func(row, col int) (items []string, free bool) // optional: an editable cell with items edits with a text field and a drop-down of them: typing narrows the list and only an item can commit; free also commits typed text
	Keep           func(row int) bool                             // optional: only rows it accepts are shown, in addition to the text filter; call Refresh after what it tests changes
	DateFormat     func(row, col int) string                      // optional: an editable cell with a Go time layout (such as "2006-01-02") edits as a date: a text field with an arrow that opens a calendar; a pick or Enter commits the day in that layout, an empty text clears it, and text that is no date is dropped

	fixed    map[int]bool // columns the user sized: the last one then no longer stretches
	filter   string
	cells    []string // scratch for match
	order    []int    // shown rows: indexes into the app's data
	pos      []int    // row to its place in order; -1 if filtered out
	n        int      // Len at the last Refresh
	sortCol  int      // -1 is the data's own order
	sortDesc bool
	inited   bool
	colOrder []int
	sel      map[int]bool
	snapKeys map[string]bool // Key of each selected row at the last selection change
	snapCur  string
	snapAnc  string
	snapped  bool
	cur, anc int          // cursor and range anchor rows; -1 for none
	top      int          // first shown row (place in order)
	bandY    int32        // where a band drag began, in pixels from the first row's top
	bandBase map[int]bool // the selection a band drag adds to (Ctrl), else empty
	scrollX  int32

	app        *App
	rect       Rect
	chipHits   []chipHit // the chips drawn this frame, for OnChipClick
	hdrH, rowH int32
	cols       []colPos
	total      int32
	focused    bool
	kbOn       bool // had the Tab focus last frame
	mode       int
	dragCol    int // place in cols
	curCol     int // the column last clicked in a row, an index into Columns; -1 for none
	dragX      int32
	dragW      int32
	grab       int32 // where in the scrollbar thumb a drag took hold
	moved      bool
	dropAt     int // place in cols the dragged header would take
	ed         *cellEdit
	arr        *tableArrange // columns being arranged from the keyboard
}

func (t *Table) init() {
	if t.inited {
		return
	}
	t.inited, t.sortCol, t.cur, t.anc, t.curCol = true, -1, -1, -1, -1
	t.sel = map[int]bool{}
}

func colWidth(c Column) float64 {
	if c.Width <= 0 {
		return 120
	}
	return max(c.Width, 24)
}

// Refresh rebuilds what is shown from the app's data: filter, then sort.
func (t *Table) Refresh() {
	t.init()
	n := 0
	if t.Len != nil {
		n = t.Len()
	}
	t.remapSel(n)
	t.n = n
	f := ParseFilter(t.filter)
	t.order = t.order[:0]
	for r := 0; r < n; r++ {
		if t.match(r, f) {
			t.order = append(t.order, r)
		}
	}
	t.resort()
	for r := range t.sel {
		if r >= n {
			delete(t.sel, r)
		}
	}
	if t.cur >= n {
		t.cur = -1
	}
	if t.anc >= n {
		t.anc = -1
	}
	t.resolveEdit(n)
	t.snap()
	t.clamp()
}

// Appended tells the table that rows were added at the end of the data and
// none of the others changed. It inserts each new row at its place by binary
// search, honouring the filter and the sort, so it costs far less than
// Refresh on a big sorted table. If the data shrank it does a Refresh.
func (t *Table) Appended() {
	t.init()
	n := 0
	if t.Len != nil {
		n = t.Len()
	}
	if n < t.n || len(t.pos) != t.n {
		t.Refresh()
		return
	}
	f := ParseFilter(t.filter)
	col, desc := t.sortCol, t.sortDesc
	sorted := col >= 0 && col < len(t.Columns)
	for r := t.n; r < n; r++ {
		t.pos = append(t.pos, -1)
		if !t.match(r, f) {
			continue
		}
		at := len(t.order)
		if sorted {
			var key string
			if t.Less == nil {
				key = t.Cell(r, col)
			}
			at = sort.Search(len(t.order), func(i int) bool {
				o := t.order[i]
				if t.Less != nil {
					if desc {
						return t.Less(col, o, r)
					}
					return t.Less(col, r, o)
				}
				if desc {
					return cmpCell(t.Cell(o, col), key) < 0
				}
				return cmpCell(key, t.Cell(o, col)) < 0
			})
		}
		t.order = append(t.order, 0)
		copy(t.order[at+1:], t.order[at:])
		t.order[at] = r
		for i := at; i < len(t.order); i++ {
			t.pos[t.order[i]] = i
		}
		if at < t.top {
			t.top++
		}
	}
	t.n = n
	t.clamp()
}

func (t *Table) match(row int, f Filter) bool {
	if t.Keep != nil && !t.Keep(row) {
		return false
	}
	if f.Empty() {
		return true
	}
	t.cells = t.cells[:0]
	for i, c := range t.Columns {
		if !c.Hidden {
			t.cells = append(t.cells, t.Cell(row, i))
		}
	}
	return f.Match(t.cells)
}

func (t *Table) resort() {
	if t.sortCol >= 0 && t.sortCol < len(t.Columns) {
		col, desc := t.sortCol, t.sortDesc
		if t.Less != nil {
			sort.SliceStable(t.order, func(i, j int) bool {
				a, b := t.order[i], t.order[j]
				if desc {
					a, b = b, a
				}
				return t.Less(col, a, b)
			})
		} else {
			// Parse and lower-case each cell once, not on every comparison.
			type entry struct {
				row   int
				num   float64
				isNum bool
				text  string
			}
			es := make([]entry, len(t.order))
			for i, r := range t.order {
				c := t.Cell(r, col)
				es[i].row = r
				if f, ok := cellNum(c); ok {
					es[i].num, es[i].isNum = f, true
				} else {
					es[i].text = strings.ToLower(c)
				}
			}
			slices.SortStableFunc(es, func(x, y entry) int {
				if desc {
					x, y = y, x
				}
				switch {
				case x.isNum && y.isNum:
					return cmp.Compare(x.num, y.num)
				case x.isNum:
					return -1
				case y.isNum:
					return 1
				}
				return strings.Compare(x.text, y.text)
			})
			for i, e := range es {
				t.order[i] = e.row
			}
		}
	}
	if cap(t.pos) < t.n {
		t.pos = make([]int, t.n)
	}
	t.pos = t.pos[:t.n]
	for i := range t.pos {
		t.pos[i] = -1
	}
	for i, r := range t.order {
		t.pos[r] = i
	}
}

// cmpCell orders two cell texts: numbers as numbers, anything else without
// regard to case; numbers come before text.
func cmpCell(a, b string) int {
	fa, oka := cellNum(a)
	fb, okb := cellNum(b)
	switch {
	case oka && okb:
		return cmp.Compare(fa, fb)
	case oka:
		return -1
	case okb:
		return 1
	}
	return strings.Compare(strings.ToLower(a), strings.ToLower(b))
}

func cellNum(s string) (float64, bool) {
	s = strings.TrimSpace(strings.ReplaceAll(s, ",", ""))
	s = strings.TrimSuffix(s, "%")
	f, err := strconv.ParseFloat(s, 64)
	return f, err == nil
}

// SetFilter shows only the rows whose visible cells match the query s; empty
// shows all. The syntax (contains, res-*, *-admin, several terms, -not,
// "quoted phrase") is that of ParseFilter.
func (t *Table) SetFilter(s string) {
	t.init()
	if s != t.filter {
		t.filter = s
		t.top = 0
		t.Refresh()
	}
}

// FilterText is the text set by SetFilter.
func (t *Table) FilterText() string { return t.filter }

// Shown is the number of rows passing the filter.
func (t *Table) Shown() int { return len(t.order) }

// ShownRows is the data row index of each shown row, in display order: the
// current sort and filter applied. Row i of Rows(false) is data row
// ShownRows()[i].
func (t *Table) ShownRows() []int {
	t.init()
	return append([]int(nil), t.order...)
}

// SortBy sorts by column col, descending or not; col -1 restores the data's
// own order.
func (t *Table) SortBy(col int, desc bool) {
	t.init()
	if col < 0 || col >= len(t.Columns) {
		col = -1
	}
	t.sortCol, t.sortDesc = col, desc
	t.Refresh()
}

// SortState is the sorted column (-1 for none) and its direction.
func (t *Table) SortState() (col int, desc bool) {
	t.init()
	return t.sortCol, t.sortDesc
}

// ColumnOrder is the columns' indexes as shown, left to right, hidden ones
// included. Save it with the widths and Hidden flags to restore the layout.
func (t *Table) ColumnOrder() []int {
	t.fixOrder()
	return append([]int(nil), t.colOrder...)
}

type tableLayout struct {
	Titles []string  `json:"titles"`
	Order  []int     `json:"order"`
	Widths []float64 `json:"widths"`
	Hidden []bool    `json:"hidden"`
	Sort   int       `json:"sort"`
	Desc   bool      `json:"desc"`
}

// Layout is the column order, widths, visibility and sort as a string to
// save; SetLayout restores it.
func (t *Table) Layout() string {
	t.init()
	l := tableLayout{Order: t.ColumnOrder(), Sort: t.sortCol, Desc: t.sortDesc}
	for _, c := range t.Columns {
		l.Titles = append(l.Titles, c.Title)
		l.Widths = append(l.Widths, colWidth(c))
		l.Hidden = append(l.Hidden, c.Hidden)
	}
	b, _ := json.Marshal(l)
	return string(b)
}

// SetLayout restores a Layout, matching columns by Title, so one saved by
// another version of the app still applies: columns it does not know keep
// their settings and go last, and ones it names but are gone are dropped. A
// string that is not a Layout is ignored.
func (t *Table) SetLayout(s string) {
	t.init()
	var l tableLayout
	if json.Unmarshal([]byte(s), &l) != nil {
		return
	}
	n := len(l.Titles)
	if n == 0 || len(l.Widths) != n || len(l.Hidden) != n || len(l.Order) != n {
		return
	}
	at := make([]int, n) // saved column -> current column, -1 if gone
	used := make([]bool, len(t.Columns))
	for si, title := range l.Titles {
		at[si] = -1
		for i, c := range t.Columns {
			if !used[i] && c.Title == title {
				at[si], used[i] = i, true
				break
			}
		}
	}
	var order []int
	for _, si := range l.Order {
		if si >= 0 && si < n && at[si] >= 0 {
			order = append(order, at[si])
		}
	}
	for i := range t.Columns {
		if !used[i] {
			order = append(order, i)
		}
	}
	for si, i := range at {
		if i >= 0 {
			t.Columns[i].Width, t.Columns[i].Hidden = max(l.Widths[si], 24), l.Hidden[si]
		}
	}
	t.SetColumnOrder(order)
	sc := -1
	if l.Sort >= 0 && l.Sort < n {
		sc = at[l.Sort]
	}
	t.SortBy(sc, l.Desc)
}

// SetColumnOrder restores an order from ColumnOrder; one that does not name
// every column once is ignored.
func (t *Table) SetColumnOrder(o []int) {
	seen := make([]bool, len(t.Columns))
	if len(o) != len(t.Columns) {
		return
	}
	for _, i := range o {
		if i < 0 || i >= len(seen) || seen[i] {
			return
		}
		seen[i] = true
	}
	t.colOrder = append([]int(nil), o...)
}

func (t *Table) fixOrder() {
	if len(t.colOrder) == len(t.Columns) {
		return
	}
	t.colOrder = t.colOrder[:0]
	for i := range t.Columns {
		t.colOrder = append(t.colOrder, i)
	}
}

// Selected is the selected rows, in the order shown.
func (t *Table) Selected() []int {
	var out []int
	for _, r := range t.order {
		if t.sel[r] {
			out = append(out, r)
		}
	}
	return out
}

// Cursor is the row with the keyboard cursor, or -1.
func (t *Table) Cursor() int { t.init(); return t.cur }

// Select makes rows the selection.
func (t *Table) Select(rows ...int) {
	t.init()
	t.sel = map[int]bool{}
	for _, r := range rows {
		if r >= 0 && r < t.n {
			t.sel[r] = true
		}
	}
	if len(rows) > 0 {
		t.cur, t.anc = rows[len(rows)-1], rows[0]
	}
	t.changed()
}

// SelectAll selects every shown row.
func (t *Table) SelectAll() {
	t.init()
	t.sel = make(map[int]bool, len(t.order))
	for _, r := range t.order {
		t.sel[r] = true
	}
	t.changed()
}

// ScrollTo brings row into view if it is shown.
func (t *Table) ScrollTo(row int) {
	if row >= 0 && row < len(t.pos) && t.pos[row] >= 0 {
		t.reveal(t.pos[row])
	}
}

// snap records the identity of the selected rows (when Key is set).
func (t *Table) snap() {
	if t.Key == nil {
		return
	}
	t.snapKeys = make(map[string]bool, len(t.sel))
	for r := range t.sel {
		if r >= 0 && r < t.n {
			t.snapKeys[t.Key(r)] = true
		}
	}
	t.snapCur, t.snapAnc = "", ""
	if t.cur >= 0 && t.cur < t.n {
		t.snapCur = t.Key(t.cur)
	}
	if t.anc >= 0 && t.anc < t.n {
		t.snapAnc = t.Key(t.anc)
	}
	t.snapped = true
}

// remapSel finds the rows of the last snapshot in the data as it now is.
func (t *Table) remapSel(n int) {
	if t.Key == nil || !t.snapped || (len(t.snapKeys) == 0 && t.snapCur == "" && t.snapAnc == "") {
		return
	}
	rows := make(map[string]int, n)
	for r := 0; r < n; r++ {
		rows[t.Key(r)] = r
	}
	t.sel = make(map[int]bool, len(t.snapKeys))
	for k := range t.snapKeys {
		if r, ok := rows[k]; ok {
			t.sel[r] = true
		}
	}
	t.cur, t.anc = -1, -1
	if r, ok := rows[t.snapCur]; ok && t.snapCur != "" {
		t.cur = r
	}
	if r, ok := rows[t.snapAnc]; ok && t.snapAnc != "" {
		t.anc = r
	}
}

func (t *Table) changed() {
	t.snap()
	if t.OnChange != nil {
		t.OnChange()
	}
	if t.app != nil {
		t.app.dirty = true
	}
}

// Rows is the cells of the rows as shown: the current order and filter, the
// visible columns in their column order. With selectedOnly it is the
// selected rows (the cursor row if none are selected), else every shown row.
func (t *Table) Rows(selectedOnly bool) [][]string {
	t.init()
	rows := t.order
	if selectedOnly {
		rows = t.Selected()
		if len(rows) == 0 && t.cur >= 0 && t.cur < len(t.pos) && t.pos[t.cur] >= 0 {
			rows = []int{t.cur}
		}
	}
	t.fixOrder()
	out := make([][]string, 0, len(rows))
	for _, r := range rows {
		var line []string
		for _, i := range t.colOrder {
			if !t.Columns[i].Hidden {
				line = append(line, t.Cell(r, i))
			}
		}
		out = append(out, line)
	}
	return out
}

// ExportFormat is a text format for Table.Export.
type ExportFormat uint8

const (
	// ExportTSV is tab separated lines; tabs and line breaks in a cell become spaces.
	ExportTSV ExportFormat = iota
	// ExportCSV is comma separated lines (RFC 4180: a cell with a comma, quote
	// or line break is quoted).
	ExportCSV
)

// Export is every shown row in format f, led by the column titles if header.
func (t *Table) Export(f ExportFormat, header bool) string {
	if f == ExportCSV {
		return t.text(t.Rows(false), header, ",", true)
	}
	return t.text(t.Rows(false), header, "\t", false)
}

func (t *Table) text(rows [][]string, header bool, sep string, quote bool) string {
	if header {
		var h []string
		t.fixOrder()
		for _, i := range t.colOrder {
			if !t.Columns[i].Hidden {
				h = append(h, t.Columns[i].Title)
			}
		}
		rows = append([][]string{h}, rows...)
	}
	var b strings.Builder
	for _, row := range rows {
		for i, s := range row {
			if i > 0 {
				b.WriteString(sep)
			}
			if quote {
				if strings.ContainsAny(s, ",\"\r\n") {
					s = `"` + strings.ReplaceAll(s, `"`, `""`) + `"`
				}
			} else {
				s = strings.NewReplacer("\t", " ", "\r", " ", "\n", " ").Replace(s)
			}
			b.WriteString(s)
		}
		b.WriteByte('\n')
	}
	return b.String()
}

// --- geometry ---

func (t *Table) layout() {
	a := t.app
	t.fixOrder()
	t.cols = t.cols[:0]
	var x int32
	for _, i := range t.colOrder {
		c := t.Columns[i]
		if c.Hidden {
			continue
		}
		w := int32(math.Round(colWidth(c) * a.win.scale * a.rd.tscale())) // text-sized: widths grow with the text, not the window
		t.cols = append(t.cols, colPos{i, x, w})
		x += w
	}
	if n := len(t.cols); n > 0 && x < t.rect.W && !t.fixed[t.cols[n-1].idx] { // the last column takes the spare room until the user sizes it
		t.cols[n-1].w += t.rect.W - x
		x = t.rect.W
	}
	t.total = x
}

func (t *Table) pageRows() int {
	if t.rowH <= 0 {
		return 1
	}
	return max(1, int((t.rect.H-t.hdrH)/t.rowH))
}

func (t *Table) clamp() {
	t.top = max(0, min(t.top, len(t.order)-t.pageRows()))
	t.scrollX = max(0, min(t.scrollX, t.total-t.rect.W))
}

func (t *Table) reveal(di int) {
	if di < t.top {
		t.top = di
	} else if p := t.pageRows(); di >= t.top+p {
		t.top = di - p + 1
	}
	t.clamp()
}

func (t *Table) inRect(x, y int32) bool {
	r := t.rect
	return x >= r.X && x < r.X+r.W && y >= r.Y && y < r.Y+r.H
}

// rowAt is the place in order of the row at pixel y, or -1.
func (t *Table) rowAt(y int32) int {
	by := t.rect.Y + t.hdrH
	if y < by {
		return -1
	}
	di := t.top + int((y-by)/t.rowH)
	if di >= len(t.order) {
		return -1
	}
	return di
}

// colAt is the place in cols of the column at pixel x, and whether x is on
// its right edge (the resize handle).
func (t *Table) colAt(x int32) (i int, edge bool) {
	rx := x - t.rect.X + t.scrollX
	h := t.app.px(4)
	for k, c := range t.cols {
		in := h
		if k == len(t.cols)-1 { // the last edge is the table's border: give it room inside
			in = t.app.px(14)
		}
		if len(t.cols) > 1 && rx >= c.x+c.w-in && rx < c.x+c.w+h { // a lone column has nothing to trade width with
			return k, true
		}
		if rx >= c.x && rx < c.x+c.w {
			return k, false
		}
	}
	return -1, false
}

// --- drawing ---

// drawPlaceholder centres the placeholder in body, wrapped to its width.
func (t *Table) drawPlaceholder(c *Canvas, body Rect) {
	a := c.a
	lines := a.wrapAny(t.Placeholder, body.W-2*a.padX(), 13)
	lh := c.LineHeight(13, false)
	// From the top when it is taller than the body; on a whole row in cells.
	off := max(0, body.H-int32(len(lines))*lh) / 2
	if a.rd.cell {
		off -= off % lh
	}
	for i, l := range lines {
		c.Text(l, body.X+(body.W-c.TextWidth(l, 13, false))/2, body.Y+off+int32(i)*lh, 13, false, a.theme.Faint)
	}
}

// Draw draws the table in r and records where things are for Event.
func (t *Table) Draw(c *Canvas, r Rect) {
	t.init()
	a := c.a
	t.app, t.rect = a, r
	m := a.metrics()
	t.hdrH, t.rowH = a.uy(m.HeaderH), a.uy(m.RowH)
	if t.Len != nil && t.Len() != t.n {
		t.Refresh()
	}
	t.layout()
	t.clamp()
	a.kbStop(t, r, nil, &t.focused, &t.kbOn)
	if s := t.arr; s != nil && (!t.focused || a.focus != nil || a.focusArea != nil || t.place(s.col) < 0) {
		t.arr = nil // the keyboard went elsewhere: what was arranged stays
	}
	a.modeEsc = a.modeEsc || t.arr != nil
	th := a.theme
	a.note(Node{Role: RoleTable, R: r})
	c.Fill(r, th.Field)
	t.chipHits = t.chipHits[:0]

	if t.mode == tblResize {
		a.win.cursor = CursorResizeH
	} else if t.mode == tblNone && a.popup == nil && a.my >= r.Y && a.my < r.Y+t.hdrH && t.inRect(a.mx, a.my) {
		if _, edge := t.colAt(a.mx); edge {
			a.win.cursor = CursorResizeH
		}
	}

	// header
	c.PushClip(Rect{r.X, r.Y, r.W, t.hdrH})
	c.Fill(Rect{r.X, r.Y, r.W, t.hdrH}, th.Bar)
	for k, cp := range t.cols {
		x := r.X + cp.x - t.scrollX
		hr := Rect{x, r.Y, cp.w, t.hdrH}
		if t.mode == tblNone && c.Hovered(hr) && !t.Columns[cp.idx].NoSort {
			c.Fill(hr, th.SurfaceHover)
		}
		chosen := t.arr != nil && t.arr.col == cp.idx
		if chosen || t.mode == tblHeader && t.moved && k == t.dragCol {
			c.Fill(hr, th.Highlight)
		}
		pad := a.padX()
		room := cp.w - 2*pad
		sorted := t.sortCol == cp.idx
		resv := int32(0) // the arrow's room is always kept, so the label does not move
		if !t.Columns[cp.idx].NoSort {
			resv = a.ux(a.metrics().ArrowW)
		}
		room -= resv
		{
			col := cp.idx
			hd := Node{Role: RoleColumnHeader, Name: t.Columns[col].Title, R: hr, Focused: chosen}
			if !t.Columns[col].NoSort {
				hd.Invoke = func() { t.SortBy(col, t.sortCol == col && !t.sortDesc) }
			}
			if sorted {
				hd.Value = "ascending"
				if t.sortDesc {
					hd.Value = "descending"
				}
			}
			a.note(hd)
		}
		s := c.Ellipsize(t.Columns[cp.idx].Title, room, 13, true)
		tx := x + pad
		switch t.Columns[cp.idx].Align {
		case AlignRight:
			tx = x + cp.w - pad - resv - c.TextWidth(s, 13, true)
		case AlignCenter:
			tx = x + (cp.w-resv-c.TextWidth(s, 13, true))/2
		}
		c.Text(s, tx, r.Y+(t.hdrH-c.LineHeight(13, true))/2, 13, true, th.Muted)
		if sorted {
			kind := glyphSortUp
			if t.sortDesc {
				kind = glyphSortDown
			}
			ax := x + cp.w - a.px(14)
			if a.rd.cell { // in the room kept after the title
				ax = x + cp.w - pad - resv/2
			}
			a.glyph(kind, Rect{ax, r.Y + t.hdrH/2, 0, 0}, th.Muted)
		}
		if k < len(t.cols)-1 || cp.x+cp.w < r.W { // the last column's edge is the table's border when it fills the width: no divider there
			a.separator(Rect{x + cp.w - 1, r.Y + a.uy(a.metrics().PadSmall), 1, t.hdrH - 2*a.uy(a.metrics().PadSmall)}, true, th.Line)
		}
	}
	if t.mode == tblHeader && t.moved {
		var x int32
		if t.dropAt < len(t.cols) {
			x = t.cols[t.dropAt].x
		} else if n := len(t.cols); n > 0 {
			x = t.cols[n-1].x + t.cols[n-1].w
		}
		c.Fill(Rect{r.X + x - t.scrollX - 1, r.Y, 2, t.hdrH}, th.Accent)
	}
	c.PopClip()
	if !a.rd.cell { // a one-row header has no room for a rule
		c.Fill(Rect{r.X, r.Y + t.hdrH - 1, r.W, 1}, th.Line)
	}

	// rows
	body := Rect{r.X, r.Y + t.hdrH, r.W, r.H - t.hdrH}
	c.PushClip(body)
	if len(t.order) == 0 && t.Placeholder != "" {
		t.drawPlaceholder(c, body)
	}
	ty := (t.rowH - c.LineHeight(13, false)) / 2
	for di := t.top; di < len(t.order); di++ {
		y := body.Y + int32(di-t.top)*t.rowH
		if y >= body.Y+body.H {
			break
		}
		row := t.order[di]
		rr := Rect{r.X, y, r.W, t.rowH}
		switch {
		case t.sel[row]:
			c.Fill(rr, th.Selection)
		case c.Hovered(rr) && t.mode == tblNone:
			c.Fill(rr, th.SurfaceHover)
		case di%2 == 1 && !t.NoStripes:
			if th.Stripe.A == 0 {
				c.Fill(rr, th.Surface)
			} else {
				c.Fill(rr, th.Stripe)
			}
		}
		if a.ax.on {
			parts := make([]string, 0, len(t.cols))
			for _, cp := range t.cols {
				parts = append(parts, t.Cell(row, cp.idx))
			}
			row := row
			a.note(Node{Role: RoleListItem, Name: strings.Join(parts, ", "), Pos: di + 1, Of: len(t.order), R: rr, Focused: t.kbOn && t.arr == nil && row == t.cur, Selected: t.sel[row], Invoke: func() { t.Select(row) }})
		}
		for _, cp := range t.cols {
			x := r.X + cp.x - t.scrollX
			if x+cp.w < r.X || x > r.X+r.W {
				continue
			}
			pad := a.padX()
			var st CellStyle
			if t.Style != nil {
				st = t.Style(row, cp.idx)
			}
			if st.Bg.A != 0 && !t.sel[row] {
				c.Fill(Rect{x, y, cp.w, t.rowH}, st.Bg)
			}
			text := t.Cell(row, cp.idx)
			dw := int32(0)
			if st.Dot.A != 0 {
				dw = a.px(8)
				if text != "" {
					dw += a.px(6)
				}
			}
			if t.Chips != nil {
				if labels := t.Chips(row, cp.idx); len(labels) > 0 {
					t.drawChips(c, row, cp.idx, Rect{x + pad, y, cp.w - 2*pad, t.rowH}, labels, t.Columns[cp.idx].Align)
					continue
				}
			}
			s := c.Ellipsize(text, cp.w-2*pad-dw, 13, false)
			tx := x + pad + dw
			switch t.Columns[cp.idx].Align {
			case AlignRight:
				tx = x + cp.w - pad - c.TextWidth(s, 13, false)
			case AlignCenter:
				tx = x + (cp.w-dw-c.TextWidth(s, 13, false))/2 + dw
			}
			if st.Dot.A != 0 {
				d := a.px(8)
				c.Round(Rect{tx - dw, y + (t.rowH-d)/2, d, d}, d/2, st.Dot)
			}
			fg := th.Text
			if st.Fg.A != 0 {
				fg = st.Fg
			}
			c.Text(s, tx, y+ty, 13, false, fg)
		}
		if t.focused && row == t.cur {
			if a.rd.cell { // a rule would cover the row of text
				a.rowFocus(rr, th.Accent)
			} else {
				c.Fill(Rect{r.X, y, r.W, 1}, th.Accent)
				c.Fill(Rect{r.X, y + t.rowH - 1, r.W, 1}, th.Accent)
			}
		}
	}
	t.drawEdit(c, r, body)
	c.Scrollbar(r.X+r.W-a.scrollOff(), body.Y, body.H, t.top, t.pageRows(), len(t.order))
	if t.total > r.W {
		w := a.uy(a.metrics().ScrollW)
		tx, tw := t.hThumb()
		by := r.Y + r.H - w - a.uy(a.metrics().PadSmall)/2
		a.scrollbarTrack(Rect{r.X, by, r.W, w}, false, Rect{tx, by, tw, w})
	}
	c.PopClip()
}

// vThumb is the vertical scrollbar thumb's top and height in pixels.
func (t *Table) vThumb() (y, h int32) {
	by, bh := t.rect.Y+t.hdrH, t.rect.H-t.hdrH
	vis, n := t.pageRows(), len(t.order)
	h = max(t.app.thumbMinV(), bh*int32(vis)/int32(max(n, 1)))
	return by + (bh-h)*int32(t.top)/int32(max(1, n-vis)), h
}

// hThumb is the horizontal scrollbar thumb's left and width in pixels.
func (t *Table) hThumb() (x, w int32) {
	r := t.rect
	w = max(t.app.thumbMinH(), r.W*r.W/max(t.total, 1))
	return r.X + (r.W-w)*t.scrollX/max(1, t.total-r.W), w
}

// barDown starts a scrollbar drag if e lands in the strip along the right
// or bottom edge where a bar is showing: a press on the thumb grabs it, one
// on the track centres the thumb there. The strip is wider than the drawn
// bar so it can be hit.
func (t *Table) barDown(e Event) bool {
	r, strip := t.rect, t.app.scrollHit()
	if len(t.order) > t.pageRows() && e.X >= r.X+r.W-strip {
		t.mode = tblVBar
		ty, th := t.vThumb()
		t.grab = th / 2
		if e.Y >= ty && e.Y < ty+th {
			t.grab = e.Y - ty
		}
		t.barDrag(e)
		return true
	}
	if t.total > r.W && e.Y >= r.Y+r.H-strip {
		t.mode = tblHBar
		tx, tw := t.hThumb()
		t.grab = tw / 2
		if e.X >= tx && e.X < tx+tw {
			t.grab = e.X - tx
		}
		t.barDrag(e)
		return true
	}
	return false
}

// barDrag scrolls so the thumb follows the pointer.
func (t *Table) barDrag(e Event) {
	if t.mode == tblVBar {
		_, th := t.vThumb()
		if span := t.rect.H - t.hdrH - th; span > 0 {
			f := float64(e.Y-t.grab-(t.rect.Y+t.hdrH)) / float64(span)
			t.top = int(f*float64(len(t.order)-t.pageRows()) + .5)
		}
	} else {
		_, tw := t.hThumb()
		if span := t.rect.W - tw; span > 0 {
			f := float64(e.X-t.grab-t.rect.X) / float64(span)
			t.scrollX = int32(f*float64(t.total-t.rect.W) + .5)
		}
	}
	t.clamp()
}

// --- input ---

// wheelStep is how far one sideways wheel notch scrolls.
func (t *Table) wheelStep() int32 { return t.app.px(40) }

// Event handles keys, wheel and mouse for the table; true if it used the
// event. Call it from the View's Event.
func (t *Table) Event(e Event) bool {
	t.init()
	if t.app == nil || t.rowH == 0 {
		return false
	}
	switch e.Kind {
	case EventMouseDown:
		t.arr = nil
		return t.down(e)
	case EventMouseMove:
		return t.move(e)
	case EventMouseUp:
		return t.up(e)
	case EventWheel:
		if !t.inRect(e.X, e.Y) || t.app.popup != nil {
			return false
		}
		if shiftHeld {
			t.scrollX -= e.Wheel * t.wheelStep()
		} else {
			t.top -= int(e.Wheel) * 3
		}
		t.clamp()
		return true
	case EventWheelX:
		if !t.inRect(e.X, e.Y) || t.app.popup != nil {
			return false
		}
		t.scrollX += e.Wheel * t.wheelStep()
		t.clamp()
		return true
	case EventText:
		if t.arr != nil {
			return true
		}
		if ed := t.ed; ed != nil && ed.pop != nil && t.app.popup == ed.pop { // typing narrows the open list
			typed(&ed.f, e.Text)
			return true
		}
	case EventKey:
		if t.focused && t.app.focus == nil && t.app.focusArea == nil { // a focused text widget owns the keys
			return t.key(e)
		}
	}
	return false
}

func (t *Table) down(e Event) bool {
	a := t.app
	if a.popup != nil {
		return false
	}
	if t.ed != nil {
		if e.X >= t.ed.r.X && e.X < t.ed.r.X+t.ed.r.W && e.Y >= t.ed.r.Y && e.Y < t.ed.r.Y+t.ed.r.H {
			return true // the editor took it
		}
		t.commitEdit()
	}
	if !t.inRect(e.X, e.Y) {
		t.focused = false
		return false
	}
	t.focused = true
	hdr := e.Y < t.rect.Y+t.hdrH
	if e.Button == 3 {
		if hdr {
			t.columnMenu(e.X, e.Y)
			return true
		}
		di := t.rowAt(e.Y)
		row := -1
		if di >= 0 {
			row = t.order[di]
			if !t.sel[row] {
				t.sel = map[int]bool{row: true}
				t.cur, t.anc = row, row
				t.changed()
			}
		}
		if t.OnMenu != nil {
			if items := t.OnMenu(row); len(items) > 0 {
				a.openItems(e.X, e.Y, items, nil)
			}
		}
		return true
	}
	if e.Button != 1 {
		return false
	}
	if !hdr && t.barDown(e) {
		return true
	}
	if hdr {
		k, edge := t.colAt(e.X)
		if k < 0 {
			return true
		}
		t.dragCol, t.dragX, t.moved = k, e.X, false
		if edge && e.Clicks >= 2 {
			t.autosize(t.cols[k].idx)
			return true
		}
		if edge {
			t.mode, t.dragW = tblResize, t.cols[k].w
		} else {
			t.mode, t.dropAt = tblHeader, k
		}
		return true
	}
	if f := t.OnChipClick; f != nil && e.Y >= t.rect.Y+t.hdrH && t.inRect(e.X, e.Y) {
		for _, h := range t.chipHits {
			if h.r.has(e.X, e.Y) {
				f(h.row, h.col, h.label)
				return true
			}
		}
	}
	di := t.rowAt(e.Y)
	if di < 0 {
		t.bandBase = map[int]bool{}
		if ctrlHeld {
			for r := range t.sel {
				t.bandBase[r] = true
			}
		} else if len(t.sel) > 0 {
			t.sel = map[int]bool{}
			t.changed()
		}
		t.mode, t.bandY = tblBand, t.contentY(e.Y)
		return true
	}
	t.mode = tblRows
	t.click(di)
	t.curCol = -1
	if k, _ := t.colAt(e.X); k >= 0 {
		t.curCol = t.cols[k].idx
	}
	if e.Clicks >= 2 {
		if t.curCol >= 0 && t.Edit(t.order[di], t.curCol) {
			return true
		}
		t.open(t.order[di])
	}
	return true
}

// click applies a press on the row shown at di: Ctrl toggles, Shift
// extends from the anchor, plain selects just it.
func (t *Table) click(di int) {
	row := t.order[di]
	switch {
	case shiftHeld && t.anc >= 0 && t.pos[t.anc] >= 0:
		if !ctrlHeld {
			t.sel = map[int]bool{}
		}
		t.span(t.pos[t.anc], di)
		t.cur = row
	case ctrlHeld:
		if t.sel[row] {
			delete(t.sel, row)
		} else {
			t.sel[row] = true
		}
		t.cur, t.anc = row, row
	default:
		t.sel = map[int]bool{row: true}
		t.cur, t.anc = row, row
	}
	t.changed()
}

// span selects the shown rows between places a and b.
func (t *Table) span(a, b int) {
	if a > b {
		a, b = b, a
	}
	for i := a; i <= b; i++ {
		t.sel[t.order[i]] = true
	}
}

func (t *Table) move(e Event) bool {
	a := t.app
	switch t.mode {
	case tblVBar, tblHBar:
		t.barDrag(e)
		return true
	case tblResize:
		w := max(t.dragW+e.X-t.dragX, a.px(24))
		t.size(t.cols[t.dragCol].idx, math.Round(float64(w)/(a.win.scale*a.rd.tscale())))
		t.layout()
		t.clamp()
		return true
	case tblHeader:
		if e.X-t.dragX > a.px(4) || t.dragX-e.X > a.px(4) {
			t.moved = true
		}
		if t.moved { // the gap whose edge is nearest
			rx := e.X - t.rect.X + t.scrollX
			t.dropAt = len(t.cols)
			for k, c := range t.cols {
				if rx < c.x+c.w/2 {
					t.dropAt = k
					break
				}
			}
		}
		return true
	case tblBand:
		t.band(e.Y)
		return true
	case tblRows:
		if e.Y < t.rect.Y+t.hdrH {
			t.top--
		} else if e.Y >= t.rect.Y+t.rect.H {
			t.top++
		}
		t.clamp()
		y := min(max(e.Y, t.rect.Y+t.hdrH), t.rect.Y+t.rect.H-1)
		di := t.rowAt(y)
		if di < 0 {
			di = len(t.order) - 1
		}
		if di >= 0 && t.anc >= 0 && t.pos[t.anc] >= 0 && t.order[di] != t.cur {
			if !ctrlHeld {
				t.sel = map[int]bool{}
			}
			t.span(t.pos[t.anc], di)
			t.cur = t.order[di]
			t.changed()
		}
		return true
	}
	return false
}

// contentY is y in pixels from the top of the first row, scrolling included.
func (t *Table) contentY(y int32) int32 {
	return int32(t.top)*t.rowH + y - (t.rect.Y + t.hdrH)
}

// band selects the rows between where a band drag began and y.
func (t *Table) band(y int32) {
	lo, hi := t.bandY, t.contentY(y)
	if lo > hi {
		lo, hi = hi, lo
	}
	sel := map[int]bool{}
	for r := range t.bandBase {
		sel[r] = true
	}
	first, last := int(max(lo, 0)/t.rowH), int(max(hi, 0)/t.rowH)
	if hi < 0 {
		last = -1
	}
	last = min(last, len(t.order)-1)
	for i := first; i <= last; i++ {
		sel[t.order[i]] = true
	}
	if last >= first {
		t.anc, t.cur = t.order[first], t.order[last]
		if t.contentY(y) < t.bandY {
			t.anc, t.cur = t.cur, t.anc
		}
	}
	if len(sel) != len(t.sel) || !sameSel(sel, t.sel) {
		t.sel = sel
		t.changed()
	}
}

func sameSel(a, b map[int]bool) bool {
	for k := range a {
		if !b[k] {
			return false
		}
	}
	return true
}

func (t *Table) up(e Event) bool {
	mode := t.mode
	t.mode = tblNone
	if e.Button != 1 || mode == tblNone {
		return false
	}
	if mode == tblHeader {
		if !t.moved {
			t.sortClick(t.cols[t.dragCol].idx)
		} else {
			t.moveColumn(t.cols[t.dragCol].idx, t.dropAt)
		}
	}
	return true
}

// autosize fits column col to its widest title or cell (of the first 2000
// shown rows), within 24 and 600 logical pixels.
func (t *Table) autosize(col int) {
	c := &Canvas{t.app}
	pad := t.app.padX()
	w := c.TextWidth(t.Columns[col].Title, 13, true)
	if !t.Columns[col].NoSort {
		w += t.app.ux(t.app.metrics().ArrowW)
	}
	for _, r := range t.order[:min(len(t.order), 2000)] {
		w = max(w, c.TextWidth(t.Cell(r, col), 13, false))
	}
	lw := math.Round(float64(w+2*pad) / (t.app.win.scale * t.app.rd.tscale()))
	t.size(col, min(max(lw, 24), 600))
	t.layout()
	t.clamp()
}

func (t *Table) sortClick(col int) {
	if t.Columns[col].NoSort {
		return
	}
	switch {
	case t.sortCol != col:
		t.SortBy(col, false)
	case !t.sortDesc:
		t.SortBy(col, true)
	default: // third click: back to data order
		t.SortBy(-1, false)
	}
}

// moveColumn puts column idx in front of the shown column at place at (the
// end if at is past the last).
func (t *Table) moveColumn(idx, at int) {
	before := -1
	if at < len(t.cols) {
		before = t.cols[at].idx
	}
	if before == idx {
		return
	}
	var out []int
	for _, i := range t.colOrder {
		if i == idx {
			continue
		}
		if i == before {
			out = append(out, idx)
		}
		out = append(out, i)
	}
	if before < 0 {
		out = append(out, idx)
	}
	t.colOrder = out
	t.layout()
}

// open reports a row (and the column last clicked) to OnActivate and OnActivateCell.
func (t *Table) open(row int) {
	if t.OnActivate != nil {
		t.OnActivate(row)
	}
	if t.OnActivateCell == nil {
		return
	}
	t.OnActivateCell(row, t.keyCol())
}

// keyCol is the column a key acts on: the last one clicked, else the first
// shown (-1 if none is).
func (t *Table) keyCol() int {
	col := t.curCol
	if col < 0 || col >= len(t.Columns) || t.Columns[col].Hidden {
		col = -1
		for i, c := range t.Columns {
			if !c.Hidden {
				col = i
				break
			}
		}
	}
	return col
}

// ColumnItems is the header's right-click menu: one checked item per column
// to show or hide it. Put it in an app menu (View > Columns).
func (t *Table) ColumnItems() []MenuItem {
	t.init()
	var items []MenuItem
	for i := range t.Columns {
		i := i
		items = append(items, MenuItem{Label: t.Columns[i].Title, Checked: !t.Columns[i].Hidden, Do: func() {
			shown := 0
			for _, c := range t.Columns {
				if !c.Hidden {
					shown++
				}
			}
			if t.Columns[i].Hidden || shown > 1 { // never hide the last one
				t.Columns[i].Hidden = !t.Columns[i].Hidden
				t.Refresh()
			}
		}})
	}
	return items
}

func (t *Table) columnMenu(x, y int32) {
	t.app.openItems(x, y, t.ColumnItems(), nil)
}

// keyMenu is the Menu key: what a right click on the cursor's row shows,
// then sorting and the columns, which the mouse reaches on the header.
func (t *Table) keyMenu() {
	a := t.app
	di, row := -1, -1
	if t.cur >= 0 && t.cur < len(t.pos) && t.pos[t.cur] >= 0 {
		di, row = t.pos[t.cur], t.cur
		t.reveal(di)
	}
	var items []MenuItem
	if t.OnMenu != nil {
		items = t.OnMenu(row)
	}
	if len(items) == 0 {
		items = a.contextItems(t.rect)
	}
	items = slices.Clip(items)
	if len(items) > 0 {
		items = append(items, MenuItem{Separator: true})
	}
	var by []MenuItem
	for i, c := range t.Columns {
		if !c.Hidden && !c.NoSort {
			by = append(by, MenuItem{Label: c.Title, Radio: true, Checked: t.sortCol == i, Do: func() { t.sortClick(i) }})
		}
	}
	if len(by) > 0 {
		items = append(items, MenuItem{Label: lang.SortBy, Sub: by})
	}
	items = append(items, MenuItem{Label: lang.Columns, Sub: t.ColumnItems()}, MenuItem{Label: lang.ArrangeColumns, Do: t.arrange})
	y := t.rect.Y + t.hdrH
	if di >= 0 {
		y = min(y+int32(di-t.top+1)*t.rowH, t.rect.Y+t.rect.H)
	}
	a.openItems(t.rect.X+a.padX(), y, items, nil)
}

func (t *Table) key(e Event) bool {
	if t.app.popup != nil || t.ed != nil {
		return false
	}
	if t.arr != nil {
		t.arrangeKey(e)
		return true
	}
	if isMenuKey(e) {
		t.keyMenu()
		return true
	}
	to := -2 // the place to move the cursor to
	cur := -1
	if t.cur >= 0 && t.cur < len(t.pos) {
		cur = t.pos[t.cur]
	}
	last := len(t.order) - 1
	switch e.Key {
	case scDown:
		to = min(cur+1, last)
	case scUp:
		to = max(cur-1, 0)
	case scPageDown:
		to = min(max(cur, 0)+t.pageRows(), last)
	case scPageUp:
		to = max(cur-t.pageRows(), 0)
	case scHome:
		to = 0
	case scEnd:
		to = last
	case scA:
		if e.Ctrl {
			t.SelectAll()
			return true
		}
	case scC:
		if e.Ctrl {
			t.app.SetClipboard(t.text(t.Rows(true), true, "\t", false))
			return true
		}
	case KeyF2:
		if t.cur >= 0 && t.Edit(t.cur, t.keyCol()) {
			return true
		}
	case scReturn, scKPEnter:
		if t.cur >= 0 && t.Edit(t.cur, t.keyCol()) {
			return true
		}
		if t.cur >= 0 && (t.OnActivate != nil || t.OnActivateCell != nil) {
			t.open(t.cur)
			return true
		}
	case scEscape:
		if len(t.sel) > 0 {
			t.sel = map[int]bool{}
			t.changed()
			return true
		}
	}
	if to == -2 || last < 0 {
		return to != -2
	}
	row := t.order[to]
	if e.Shift && t.anc >= 0 && t.pos[t.anc] >= 0 {
		t.sel = map[int]bool{}
		t.span(t.pos[t.anc], to)
	} else {
		t.sel = map[int]bool{row: true}
		t.anc = row
	}
	t.cur = row
	t.reveal(to)
	t.changed()
	return true
}

// size sets a column's width by the user's hand; from then on it keeps it.
func (t *Table) size(col int, w float64) {
	if t.fixed == nil {
		t.fixed = map[int]bool{}
	}
	t.fixed[col] = true
	t.Columns[col].Width = w
}

// chipHit is a chip drawn for a cell, where a click on it goes to OnChipClick.
type chipHit struct {
	r        Rect
	row, col int
	label    string
}

// drawChips draws labels as read-only chips in r, centred vertically. When
// they do not all fit, the last ones give way to a "+N" chip; the first chip
// is always shown, cut with an ellipsis if need be.
func (t *Table) drawChips(c *Canvas, row, col int, r Rect, labels []string, al Align) {
	a := c.a
	gap := a.ux(a.metrics().PadSmall)
	st := ChipStyle{}
	width := func(n int) int32 { // the chips needed for labels[:n], and "+N" for the rest
		var w int32
		for _, l := range labels[:n] {
			cw, _ := c.ChipSize(l, 0, st)
			w += cw + gap
		}
		if n < len(labels) {
			cw, _ := c.ChipSize("+"+strconv.Itoa(len(labels)-n), 0, st)
			w += cw + gap
		}
		return w - gap
	}
	n := len(labels)
	for n > 1 && width(n) > r.W {
		n--
	}
	x := r.X
	switch al {
	case AlignRight:
		x = r.X + r.W - min(width(n), r.W)
	case AlignCenter:
		x = r.X + (r.W-min(width(n), r.W))/2
	}
	_, h := c.ChipSize("M", 0, st)
	y := r.Y + (r.H-h)/2
	end := r.X + r.W
	for i := 0; i < n; i++ {
		cr := c.Chip(x, y, max(0, end-x), labels[i], st)
		if t.OnChipClick != nil {
			t.chipHits = append(t.chipHits, chipHit{cr, row, col, labels[i]})
			if t.mode == tblNone && a.popup == nil && cr.has(a.mx, a.my) && t.inRect(a.mx, a.my) {
				a.win.cursor = CursorHand
			}
		}
		x += cr.W + gap
	}
	if n < len(labels) {
		c.Chip(x, y, max(0, end-x), "+"+strconv.Itoa(len(labels)-n), ChipStyle{Text: a.theme.Muted})
	}
}
