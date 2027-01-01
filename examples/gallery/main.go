// Gallery shows a single-View app with its own title bar, a menu bar, a
// dialog, a timer and file drops.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/DemiCloud/DemiGlass/ui"
)

// tsv joins rows of cells into tab separated lines.
func tsv(rows [][]string) string {
	var b strings.Builder
	for _, r := range rows {
		b.WriteString(strings.Join(r, "\t") + "\n")
	}
	return b.String()
}

type gallery struct {
	app    *ui.App
	menu   ui.MenuBar
	name   ui.Field
	log    ui.Field
	doc    *ui.CodeBlock // a text file dropped on the form page
	ticks  int
	last   string
	grid   bool
	page   int // 0 form, 1 table, 2 tabs
	tabs   ui.Tabs
	combo  ui.Combo
	multi  ui.MultiCombo
	hint   ui.Label
	radio  ui.Radio
	slider ui.Slider
	tl     ui.Timeline
	gr     ui.Graph
	prog   ui.Progress
	bars   ui.BarChart
	days   ui.BarChart
	steps  ui.Steps
	picked string
	list   ui.List
	chosen ui.List // rows drag between list and chosen
	vlist  ui.VirtualList
	tiles  ui.VirtualGrid
	split  ui.Splitter
	form   ui.Splitter // the form page's divider: the controls and the code block
	tree   ui.Tree
	spin   ui.Spin
	sw     ui.Switch
	date   ui.DatePicker
	link   ui.Link
	exp    ui.Expander
	sep    ui.Separator
	group  ui.GroupBox
	scroll ui.ScrollView
	bar    ui.StatusBar
	status string
	tbl    ui.Table
	find   ui.Field
	rows   [][4]string
	capX   int32 // where the caption buttons start
}

const barH = 32

func (s *gallery) Draw(c *ui.Canvas, r ui.Rect) {
	h := s.bar.Height(c)
	s.status = ""
	parts := ui.Down(r, 0, ui.Flex(1), ui.Fixed(h))
	s.drawPage(c, parts[0])
	if s.status == "" {
		s.status = "ready"
	}
	names := []string{"Form", "Table", "Tabs"}
	theme := "Light"
	if s.app.HighContrast() {
		theme = "High contrast"
	} else if s.app.Dark() {
		theme = "Dark"
	}
	s.bar.Sections = []ui.StatusSection{
		{Text: s.status},
		{Text: names[s.page], Width: 80, Align: ui.AlignCenter},
		{Text: theme, Width: 110, Align: ui.AlignCenter, Tip: "Theme (View menu)"},
	}
	s.bar.Draw(c, parts[1])
}

// drawSplit shows Splitter, Tree, Spin and Switch on the third tab.
func (s *gallery) drawSplit(c *ui.Canvas, r ui.Rect) {
	if s.tree.Roots == nil {
		s.split = ui.Splitter{Vertical: true, Pos: 0.35}
		s.spin = ui.Spin{Min: 0, Max: 10, Step: 0.5, Decimals: 1, Value: 2}
		s.sw = ui.Switch{Label: "Notifications", On: true}
		leaf := func(t string) *ui.TreeNode { return &ui.TreeNode{Text: t} }
		s.tree.Roots = []*ui.TreeNode{
			{Text: "Documents", Open: true, Children: []*ui.TreeNode{leaf("Report.txt"), leaf("Notes.md"), {Text: "Archive", Children: []*ui.TreeNode{leaf("2025.zip"), leaf("2026.zip")}}}},
			{Text: "Pictures", Children: []*ui.TreeNode{leaf("Cat.png"), leaf("Dog.png")}},
			leaf("Readme"),
		}
	}
	a, b := s.split.Draw(c, r)
	c.Label("Files")
	s.tree.Draw(c, a)
	pane := ui.NewStack(ui.Rect{X: b.X + c.Cols(16, 2), Y: b.Y + c.Rows(16, 1), W: c.Cols(120, 15), H: b.H}, c.Rows(16, 1))
	pane.Put(func(x, y, w int32) int32 { c.Label("Quantity"); return s.spin.Draw(c, x, y, w) })
	pane.Put(func(x, y, _ int32) int32 { return s.sw.Draw(c, x, y) })
	sel := "none"
	if s.tree.Selected != nil {
		sel = s.tree.Selected.Text
	}
	s.status = fmt.Sprintf("selected %s, spin %.1f", sel, s.spin.Value)
}

// drawOverview shows GroupBox, DatePicker, Toast and ScrollView.
func (s *gallery) drawOverview(c *ui.Canvas, r ui.Rect) {
	t := c.Theme()
	s.group.Title = "Schedule"
	// The left column is as wide as its date picker needs (plus the group's
	// padding), and no narrower than a comfortable default: nothing here is
	// tuned to a text size.
	dw, _ := s.date.Measure(c)
	need := dw.Pref + c.Cols(32, 4)
	cols := ui.Across(inset(c, r), c.Cols(24, 3), ui.Content(ui.Span{Min: need, Pref: max(need, c.Cols(260, 32))}), ui.Fixed(c.Cols(240, 30)))
	left := ui.Down(cols[0], c.Rows(14, 1), ui.Fixed(2*c.RowHeight()+c.Rows(16, 1)+c.Rows(66, 5)), ui.Flex(1))
	in := s.group.Draw(c, left[0])
	form := ui.NewStack(in, c.Rows(16, 1))
	form.Put(func(x, y, _ int32) int32 { return s.date.Draw(c, x, y, dw.Pref) })
	form.Put(func(x, y, _ int32) int32 {
		return c.Button("Toast", x, y, 0, func() {
			if s.date.Value.IsZero() {
				c.App().Toast("No date chosen")
			} else {
				c.App().Toast("Booked " + s.date.Value.Format("Mon 2 Jan 2006"))
			}
		})
	})
	more := ui.NewStack(left[1], c.Rows(8, 1))
	more.Put(func(x, y, w int32) int32 { s.sep.Draw(c, x, y, w); return 1 })
	s.link.Text, s.link.OnClick = "Project website", func() { c.App().Toast("Link clicked") }
	more.Put(func(x, y, _ int32) int32 { return s.link.Draw(c, x, y) })
	s.exp.Title = "Details"
	more.Put(func(x, y, w int32) int32 { return s.exp.Draw(c, x, y, w) })
	if s.exp.Open {
		c.Text("Hidden until expanded", more.X+c.Cols(16, 2), more.Y, 13, false, t.Muted)
	}
	view := ui.Down(cols[1], 0, ui.Fixed(c.Rows(96, 6)))[0]
	row := c.RowHeight()
	s.scroll.ContentH = 30 * row
	c.ContextMenu(view, func() []ui.MenuItem {
		return []ui.MenuItem{{Label: "Top", Do: func() { s.scroll.Top = 0 }}, {Label: "Toast", Do: func() { c.App().Toast("From the context menu") }}, {Label: "OS notification", Do: func() {
			c.App().Notify(ui.Notification{Title: "DemiGlass", Body: "This is an OS Toast!"})
		}}}
	})
	body := s.scroll.Draw(c, view)
	c.Region(view, "Scrolling lines")
	for i := 0; i < 30; i++ {
		c.SelectableText("scroll", i, fmt.Sprintf("Scrolling line %d", i+1), body.X+c.Cols(8, 1), body.Y+int32(i)*row+(row-c.LineHeight(13, false))/2, 13, false, t.Text)
	}
	s.scroll.End(c)
	// A stat tile and a card under the schedule.
	tile := ui.StatTile{Icon: "▲", Label: "Open tickets", Value: "128", Delta: "+12 this week", OnClick: func() { c.App().Toast("Tile clicked") }}
	card := ui.Card{Icon: "●", Title: "Release notes"}
	ch := c.LineHeight(13, false)
	under := ui.Down(ui.Rect{X: view.X, Y: view.Y + view.H + c.Rows(12, 1), W: view.W, H: tile.Height(c) + card.Height(c, ch) + c.Rows(8, 1)}, c.Rows(8, 1), ui.Fixed(tile.Height(c)), ui.Fixed(card.Height(c, ch)))
	tile.Draw(c, under[0])
	cr := under[1]
	in2 := card.Draw(c, cr)
	c.Text("Cards group related content.", in2.X, in2.Y, 13, false, t.Text)
	s.status = "Ctrl+Tab switches tabs"
}

// drawControls shows Radio, Slider, Progress and List on the Settings tab.
func (s *gallery) drawControls(c *ui.Canvas, r ui.Rect) {
	if s.radio.Items == nil {
		s.radio = ui.Radio{Items: []string{"Fast", "Balanced", "Thorough"}, Selected: 1}
		s.slider = ui.Slider{Max: 100, Step: 5, Value: 40}
		s.list = ui.List{Selected: -1}
		for i := 1; i <= 40; i++ {
			s.list.Items = append(s.list.Items, fmt.Sprintf("Item %d", i))
		}
		s.list.OnMove = func(from, to int) { // drag a row, or Alt+Up/Down
			item := s.list.Items[from]
			s.list.Items = slices.Insert(slices.Delete(s.list.Items, from, from+1), to, item)
		}
		s.list.OnEdit = func(i int) { s.list.Edit(i, s.list.Items[i]) } // the pencil
		s.list.OnMenu = func(i int) []ui.MenuItem {                     // ⋮ or a right click
			if i < 0 {
				return nil
			}
			return []ui.MenuItem{{Label: "Move to top", Do: func() {
				item := s.list.Items[i]
				s.list.Items = slices.Insert(slices.Delete(s.list.Items, i, i+1), 0, item)
				s.list.Selected = 0
			}}}
		}
		s.list.AddOutline = ui.OutlineDashed
		s.list.OnAdd = func() { // the + row
			s.list.Items = append(s.list.Items, "")
			s.list.Edit(len(s.list.Items)-1, "")
		}
		drop := func(i int) { // a new item left blank goes again
			if s.list.Items[i] == "" {
				s.list.Items = slices.Delete(s.list.Items, i, i+1)
			}
		}
		s.list.OnRename = func(i int, text string) bool {
			if text = strings.TrimSpace(text); text == "" {
				drop(i)
			} else {
				s.list.Items[i] = text
			}
			return true
		}
		s.list.OnCancel = drop
		s.chosen = ui.List{Selected: -1}
		take := func(to *ui.List) func(*ui.List, int, int) {
			return func(from *ui.List, i, at int) {
				item := from.Items[i]
				from.Items = slices.Delete(from.Items, i, i+1)
				to.Items = slices.Insert(to.Items, at, item)
			}
		}
		s.list.DragTo, s.list.OnReceive = []*ui.List{&s.chosen}, take(&s.list)
		s.chosen.DragTo, s.chosen.OnReceive = []*ui.List{&s.list}, take(&s.chosen)
		s.list.OnRemove = func(i int) { // the X, or Delete
			s.list.Items = slices.Delete(s.list.Items, i, i+1)
			if s.list.Selected > i || s.list.Selected >= len(s.list.Items) {
				s.list.Selected--
			}
		}
		s.tiles = ui.VirtualGrid{
			Selected: -1,
			Len:      func() int { return 10000 },
			CellW:    48,
			CellH:    48,
			Cell: func(c *ui.Canvas, i int, r ui.Rect) {
				c.Text(fmt.Sprintf("%d", i+1), r.X+6, r.Y+(r.H-c.LineHeight(13, false))/2, 13, false, c.Theme().Text)
			},
		}
		if c.Cells() {
			s.tiles.CellW, s.tiles.CellH = 7, 3
		}
		s.vlist = ui.VirtualList{
			Selected: -1,
			Len:      func() int { return 100000 },
			RowH:     func(i int) int32 { return 28 + int32(i%3)*10 },
			Row: func(c *ui.Canvas, i int, r ui.Rect) {
				c.Text(fmt.Sprintf("Row %d of 100000", i+1), r.X+6, r.Y+(r.H-c.LineHeight(13, i%3 == 0))/2, 13, i%3 == 0, c.Theme().Text)
			},
		}
	}
	rw, _ := s.radio.Measure(c)
	cols := ui.Across(inset(c, r), c.Cols(24, 3), ui.Content(ui.Span{Min: rw.Min, Pref: max(rw.Pref, c.Cols(260, 32))}), ui.Flex(1), ui.Flex(1))
	st := ui.NewStack(cols[0], c.Rows(16, 1))
	st.Put(func(x, y, w int32) int32 { return s.radio.Draw(c, x, y, w) })
	st.Put(func(x, y, w int32) int32 { c.Label("Level"); return s.slider.Draw(c, x, y, w) })
	s.prog.Value, s.prog.Label = s.slider.Value/100, fmt.Sprintf("%.0f%%", s.slider.Value)
	st.Put(func(x, y, w int32) int32 { return s.prog.Draw(c, x, y, w) })
	st.Put(func(x, y, w int32) int32 {
		h := c.Rows(100, 8)
		c.Label("Tiles")
		s.tiles.Draw(c, ui.Rect{X: x, Y: y, W: w, H: h})
		return h
	})
	if c.Cells() { // rows of one to three lines; the pixel heights above would be that many lines
		s.vlist.RowH = func(i int) int32 { return 1 + int32(i%3) }
	}
	c.Label("Rows")
	s.list.Draw(c, ui.Rect{X: cols[1].X, Y: cols[1].Y, W: min(cols[1].W, c.Cols(200, 25)), H: c.Rows(220, 14)})
	c.Label("Chosen")
	s.chosen.Draw(c, ui.Rect{X: cols[1].X, Y: cols[1].Y + c.Rows(228, 15), W: min(cols[1].W, c.Cols(200, 25)), H: c.Rows(100, 5)})
	c.Label("All rows")
	s.vlist.Draw(c, ui.Rect{X: cols[2].X, Y: cols[2].Y, W: min(cols[2].W, c.Cols(200, 25)), H: c.Rows(220, 14)})
	s.status = fmt.Sprintf("%s, level %.0f", s.radio.Items[s.radio.Selected], s.slider.Value)
}

func (s *gallery) drawPage(c *ui.Canvas, r ui.Rect) {
	t := c.Theme()
	c.Fill(r, t.Background)
	titleH := c.Rows(barH, 1)
	if !s.app.Borderless() { // the OS draws the title bar
		titleH = 0
	}
	rows := ui.Down(r, 0, ui.Fixed(titleH), ui.Fixed(c.Rows(28, 1)), ui.Flex(1))
	title, menuBar, body := rows[0], rows[1], rows[2]
	if titleH > 0 {
		c.Fill(title, t.Bar)
		c.Text("Gallery", r.X+c.Cols(12, 1), r.Y+c.Rows(8, 0), 13, true, t.Text)
		s.capX = c.CaptionButtons(title)
	}

	s.menu.Menus = []ui.Menu{
		{Label: "&File", Items: []ui.MenuItem{
			{Label: "&Open...", Shortcut: "Ctrl+O", Do: func() { c.Say("open", false) }},
			{Separator: true},
			{Label: "&Quit", Do: s.app.Quit},
		}},
		{Label: "&View", Items: []ui.MenuItem{
			{Label: "&Default", Radio: true, CheckedFn: func() bool { return s.page == 0 }, Do: func() { s.page = 0 }},
			{Label: "&Table", Radio: true, CheckedFn: func() bool { return s.page == 1 }, Do: func() { s.page = 1 }},
			{Label: "T&abs", Radio: true, CheckedFn: func() bool { return s.page == 2 }, Do: func() { s.page = 2 }},
			{Separator: true},
			{Label: "&Grid", Checked: s.grid, Do: func() { s.grid = !s.grid }},
			{Separator: true},
			{Label: "&Theme", Sub: []ui.MenuItem{
				{Label: "&System", Radio: true, KeepOpen: true, CheckedFn: s.app.Following, Do: func() { s.app.FollowSystem(ui.DarkTheme(), ui.LightTheme()) }},
				{Label: "&Dark", Radio: true, KeepOpen: true, CheckedFn: func() bool { return !s.app.Following() && s.app.Dark() && !s.app.HighContrast() }, Do: func() { s.app.SetTheme(ui.DarkTheme()) }},
				{Label: "&Light", Radio: true, KeepOpen: true, CheckedFn: func() bool { return !s.app.Following() && !s.app.Dark() }, Do: func() { s.app.SetTheme(ui.LightTheme()) }},
				{Label: "&High contrast", Radio: true, KeepOpen: true, CheckedFn: func() bool { return !s.app.Following() && s.app.HighContrast() }, Do: func() { s.app.SetTheme(ui.HighContrastTheme()) }},
			}},
			{Label: "&More", Sub: []ui.MenuItem{{Label: "Nothing", Disabled: true}, {Label: "Hello"}}},
		}},
	}
	s.menu.Draw(c, menuBar)

	if s.page == 2 {
		s.tabs.Titles = []string{"Overview", "Details", "A much longer tab title", "Settings", "Timeline", "Map", "Charts"}
		page := s.tabs.Draw(c, body)
		if s.tabs.Selected == 1 {
			s.drawTable(c, page)
			s.status = (fmt.Sprintf("%d of %d rows, %d selected", s.tbl.Shown(), len(s.rows), len(s.tbl.Selected())))
			return
		}
		if s.tabs.Selected == 2 {
			s.drawSplit(c, page)
			return
		}
		if s.tabs.Selected == 3 {
			s.drawControls(c, page)
			return
		}
		if s.tabs.Selected == 4 {
			s.drawTimeline(c, page)
			return
		}
		if s.tabs.Selected == 5 {
			s.drawMap(c, page)
			return
		}
		if s.tabs.Selected == 6 {
			s.drawCharts(c, page)
			return
		}
		s.drawOverview(c, page)
		return
	}
	if s.page == 1 {
		s.drawTable(c, body)
		s.status = (fmt.Sprintf("%d of %d rows, %d selected", s.tbl.Shown(), len(s.rows), len(s.tbl.Selected())))
		return
	}
	m := c.Cols(16, 2)
	if s.form.MinA == 0 { // the consumer's choice: the divider is optional, and the window size does not set it
		s.form = ui.Splitter{Vertical: true, MinA: 180, MinB: 120, Pos: float64(c.Cols(300, 38)+m) / float64(max(body.W, 1))}
	}
	pa, pb := s.form.Draw(c, inset(c, body))
	in := ui.Rect{X: pa.X, Y: pa.Y, W: pa.W - m, H: body.H}
	s.drawDoc(c, pb)
	st := ui.NewStack(in, c.Rows(8, 1)) // heights follow the text size, so nothing is placed by a fixed offset
	s.name.Placeholder = "Your name"
	s.log.ReadOnly = true
	s.log.Text = fmt.Sprintf("ticks %d, dropped %q", s.ticks, s.last)
	st.Put(func(x, y, w int32) int32 { s.name.Draw(c, x, y, w); return c.RowHeight() })
	st.Put(func(x, y, w int32) int32 {
		c.Label("Log")
		s.log.Draw(c, x, y, w)
		// Files from the file manager, or the name dragged from the chip below.
		c.DropZone(ui.DropZone{Rect: ui.Rect{X: x, Y: y, W: w, H: c.RowHeight()}, Kinds: ui.DropFiles | ui.DropText, Hint: "Drop here",
			Drop: func(d ui.DragData) { s.last = strings.Join(d.Files, ", ") + d.Text }})
		return c.RowHeight()
	})
	st.Put(func(x, y, w int32) int32 {
		bw := c.Button("Drag the name", x, y, ui.ButtonNormal, func() {})
		c.DragSource(ui.Rect{X: x, Y: y, W: bw, H: c.RowHeight()}, func() (ui.DragData, bool) {
			return ui.DragData{Text: s.name.Text}, s.name.Text != ""
		})
		return c.RowHeight()
	})
	st.Put(func(x, y, w int32) int32 {
		gap := c.Cols(10, 1)
		x0, y0, h := x, y, c.RowHeight()
		// place wraps to the next line when a button would pass the pane's edge.
		place := func(label string, style ui.ButtonStyle, fn func()) int32 {
			bw, _ := c.ButtonSpan(label)
			if x > x0 && x+bw.Min > x0+w {
				x, y = x0, y+h+gap
			}
			n := c.Button(label, x, y, style, fn)
			x += n + gap
			return n
		}
		bw := place("About", ui.ButtonAccent, func() { s.about() })
		c.Tooltip(ui.Rect{X: x0, Y: y0, W: bw, H: h}, "About this demo")
		place("Copy", 0, func() { s.app.SetClipboard(s.name.Text) })
		place("Delete", ui.ButtonDanger, func() { c.Say("deleted nothing", false) })
		place("Notify", 0, func() { c.App().Notify(ui.Notification{Title: "DemiGlass", Body: "This is an OS Toast!"}) })
		return y + h - y0
	})
	if s.combo.Items == nil {
		s.combo = ui.Combo{Items: []string{"Small", "Medium", "Large"}, Selected: -1, Placeholder: "Pick or type a size", Mode: ui.ComboEdit}
	}
	if s.multi.Items == nil {
		s.multi = ui.MultiCombo{Items: []string{"Ada", "Grace", "Linus", "Margaret", "Ken", "Dennis"}, Placeholder: "Pick people"}
	}
	st.Put(func(x, y, w int32) int32 { return s.multi.Draw(c, x, y, w) })
	s.hint = ui.Label{Text: "The arrow opens a list; click the text to type your own.", Muted: true, Wrap: true}
	st.Put(func(x, y, w int32) int32 { s.combo.Draw(c, x, y, w); return c.RowHeight() })
	st.Put(func(x, y, w int32) int32 { return s.hint.Draw(c, x, y, w) })
	s.status = "ready"
}

// textExts are the file types the document box takes.
var textExts = map[string]bool{".txt": true, ".md": true, ".toml": true, ".json": true, ".yaml": true, ".yml": true,
	".ini": true, ".cfg": true, ".conf": true, ".log": true, ".csv": true, ".xml": true, ".go": true}

// drawDoc draws a text box that takes known text files dropped on it and
// loads them; any other file is turned away with a message.
func (s *gallery) drawDoc(c *ui.Canvas, r ui.Rect) {
	if r.W < c.Cols(120, 12) {
		return // too narrow to be useful
	}
	if s.doc == nil {
		s.doc = ui.NewCodeBlock("// Drop a text file here: txt, md, toml, json, yaml, ini, csv, xml or go.\n// It opens in this code block, coloured by its type.\npackage main\n\nfunc main() {\n\tprintln(\"hello\", 42)\n}\n", "go")
	}
	c.Label("Document")
	s.doc.Draw(c, r)
	c.DropZone(ui.DropZone{Rect: r, Kinds: ui.DropFiles, Hint: "Drop a text file", Reject: "Only text files",
		Paint: func(c *ui.Canvas, p ui.DropPaint) { // the application draws the overlay: a red cross when the drag is turned away
			if !p.Refused {
				c.Fill(p.Rect, ui.RGBA{R: 40, G: 120, B: 200, A: 60})
				c.Text(p.Text, p.Rect.X+c.Cols(12, 1), p.Rect.Y+c.Rows(8, 1), 14, true, ui.RGBA{R: 255, G: 255, B: 255, A: 255})
				return
			}
			c.Fill(p.Rect, ui.RGBA{R: 200, G: 40, B: 40, A: 70})
			n := min(p.Rect.W, p.Rect.H) / 2
			cx, cy := p.Rect.X+p.Rect.W/2, p.Rect.Y+p.Rect.H/2
			for i := -n / 2; i <= n/2; i++ {
				t := c.Cols(3, 1)
				c.Fill(ui.Rect{X: cx + i, Y: cy + i, W: t, H: t}, ui.RGBA{R: 220, G: 40, B: 40, A: 255})
				c.Fill(ui.Rect{X: cx + i, Y: cy - i, W: t, H: t}, ui.RGBA{R: 220, G: 40, B: 40, A: 255})
			}
		},
		Accept: func(d ui.DragData) bool {
			for _, f := range d.Files {
				if !textExts[strings.ToLower(filepath.Ext(f))] {
					return false
				}
			}
			return len(d.Files) > 0
		},
		Drop: func(d ui.DragData) {
			b, err := os.ReadFile(d.Files[0])
			if err != nil {
				c.Say("cannot read "+filepath.Base(d.Files[0]), true)
				return
			}
			s.doc.SetLang(ui.LangForFile(d.Files[0]))
			s.doc.Set(string(b))
			s.last = d.Files[0]
		}})
}

// drawTable draws a filter field over a sortable, resizable table of made-up
// processes.
func (s *gallery) drawTable(c *ui.Canvas, r ui.Rect) {
	if s.rows == nil {
		names := []string{"agent", "browser", "compiler", "daemon", "editor", "indexer", "player", "shell"}
		for i := 0; i < 200; i++ {
			s.rows = append(s.rows, [4]string{
				fmt.Sprintf("%s-%d", names[i%len(names)], i/len(names)),
				fmt.Sprint(1000 + (i*7919)%9000),
				fmt.Sprintf("%.1f%%", float64((i*37)%1000)/10),
				fmt.Sprintf("%d", 1024*(1+(i*8191)%90000)),
			})
		}
		s.tbl = ui.Table{
			Columns: []ui.Column{
				{Title: "Name", Width: 180},
				{Title: "PID", Width: 80, Align: ui.AlignRight},
				{Title: "CPU", Width: 80, Align: ui.AlignRight},
				{Title: "Memory (KB)", Width: 120, Align: ui.AlignRight},
			},
			Len:         func() int { return len(s.rows) },
			Cell:        func(row, col int) string { return s.rows[row][col] },
			Placeholder: "No matches",
			OnActivate:  func(row int) { s.last = s.rows[row][0] },
			OnMenu: func(row int) []ui.MenuItem {
				if row < 0 {
					return nil
				}
				return []ui.MenuItem{
					{Label: "Copy", Do: func() { s.app.SetClipboard(tsv(s.tbl.Rows(true))) }},
					{Label: "Select all", Do: s.tbl.SelectAll},
				}
			},
		}
		s.find.Placeholder = "Filter"
	}
	rows := ui.Down(r, 0, ui.Fixed(c.RowHeight()+c.Rows(8, 0)), ui.Flex(1))
	bar := rows[0]
	if !c.Cells() { // a hairline under the filter bar; a terminal row has no room for one
		c.Fill(ui.Rect{X: bar.X, Y: bar.Y + bar.H - 1, W: bar.W, H: 1}, c.Theme().Line)
	}
	fs, _ := (&s.find).Measure(c)
	s.find.Draw(c, bar.X+c.Cols(8, 1), bar.Y+c.Rows(4, 0), min(max(fs.Pref, c.Cols(240, 30)), bar.W-2*c.Cols(8, 1)))
	s.tbl.SetFilter(s.find.Text)
	t := rows[1]
	if !c.Cells() { // inset and framed in pixels, so the last column's edge is not the window's
		t = t.Inset(c.Px(8))
		ln := c.Theme().Line
		c.Fill(ui.Rect{X: t.X - 1, Y: t.Y, W: 1, H: t.H + 1}, ln)
		c.Fill(ui.Rect{X: t.X + t.W, Y: t.Y, W: 1, H: t.H + 1}, ln)
		c.Fill(ui.Rect{X: t.X - 1, Y: t.Y + t.H, W: t.W + 2, H: 1}, ln)
	}
	c.Label("Processes")
	s.tbl.Draw(c, t)
}

// inset is r pulled in by a margin: 16 pixels, or two columns by one row.
func inset(c *ui.Canvas, r ui.Rect) ui.Rect {
	dx, dy := c.Cols(16, 2), c.Rows(16, 1)
	return ui.Rect{X: r.X + dx, Y: r.Y + dy, W: r.W - 2*dx, H: r.H - 2*dy}
}

func (s *gallery) about() {
	d := &ui.Dialog{Title: "About", BodySize: ui.Size{W: 280, H: 60}}
	d.Left = []ui.DialogButton{{Label: "Help", Keep: true}}
	d.Right = []ui.DialogButton{{Label: "OK", Default: true}, {Label: "Cancel", Cancel: true}}
	d.Open(s.app)
}

func (s *gallery) Event(e ui.Event) bool {
	if s.menu.Event(e) {
		return true
	}
	if s.page == 2 && s.tabs.Event(e) {
		return true
	}
	if s.page == 2 && s.tabs.Selected == 0 && (s.date.Event(e) || s.link.Event(e) || s.exp.Event(e) || s.scroll.Event(e)) {
		return true
	}
	if s.page == 2 && s.tabs.Selected == 2 && (s.split.Event(e) || s.tree.Event(e) || s.spin.Event(e) || s.sw.Event(e)) {
		return true
	}
	if s.page == 2 && s.tabs.Selected == 4 && s.tl.Event(e) {
		return true
	}
	if s.page == 2 && s.tabs.Selected == 6 && (s.bars.Event(e) || s.days.Event(e)) {
		return true
	}
	if s.page == 2 && s.tabs.Selected == 5 && s.gr.Event(e) {
		return true
	}
	if s.page == 2 && s.tabs.Selected == 3 && (s.radio.Event(e) || s.slider.Event(e) || s.list.Event(e) || s.chosen.Event(e) || s.vlist.Event(e) || s.tiles.Event(e)) {
		return true
	}
	if s.page == 2 && s.tabs.Selected == 1 && s.tbl.Event(e) {
		return true
	}
	if s.page == 0 && (s.form.Event(e) || s.combo.Event(e) || s.multi.Event(e)) {
		return true
	}
	if s.page == 1 && s.tbl.Event(e) {
		return true
	}
	if e.Kind == ui.EventDropFile {
		s.last = strings.Join(e.Files, ", ")
		return true
	}
	return false
}

// stateFile is gallery.state beside the executable.
func stateFile() string {
	exe, err := os.Executable()
	if err != nil {
		return "gallery.state"
	}
	return filepath.Join(filepath.Dir(exe), "gallery.state")
}

func main() {
	logPath := flag.String("log", "", "append diagnostics to `file`")
	save := flag.Bool("save-geometry", false, "keep window size, position and maximized state in gallery.state")
	lang := flag.String("lang", "", "translate the toolkit's own text: fr")
	flag.Parse()
	var lw io.Writer
	if *logPath != "" {
		if f, err := os.OpenFile(*logPath, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644); err == nil {
			lw = f
		}
	}
	s := &gallery{}
	cfg := ui.Config{
		Log:        lw,
		Title:      "Gallery",
		Size:       ui.Size{W: 640, H: 400},
		MinSize:    ui.Size{W: 320, H: 200},
		Root:       s,
		Borderless: true,
		Hidden:     true,
		HitTest: func(x, y int32) ui.HitRegion {
			if y < int32(float64(barH)*s.app.Scale()) && x < s.capX {
				return ui.HitDrag
			}
			return ui.HitNormal
		},
	}
	if *lang == "fr" {
		cfg.Strings = frenchStrings()
	}
	var state ui.WindowState
	path := stateFile()
	if *save {
		if b, err := os.ReadFile(path); err == nil {
			_ = json.Unmarshal(b, &state)
		}
		cfg.State = &state
	}
	s.app = ui.New(cfg)
	var last string
	stop := s.app.Every(time.Second, func() {
		s.ticks++
		if !*save {
			return
		}
		// The toolkit keeps state current; write it out when it changes.
		if b, err := json.Marshal(state); err == nil && string(b) != last {
			last = string(b)
			_ = os.WriteFile(path, b, 0o644)
		}
	})
	defer stop()
	s.app.Post(func() { s.app.Show() })
	if err := s.app.Run(); err != nil {
		log.Fatal(err)
	}
}

// drawTimeline shows a Timeline of made-up network events on the last tab.
func (s *gallery) drawTimeline(c *ui.Canvas, r ui.Rect) {
	s.tlEvents()
	s.tl.Draw(c, r.Inset(8))
	s.status = "Wheel zooms, drag pans, 0 fits, click a count to zoom in"
}

// drawCharts shows BarChart, flat and as columns, and Steps with made-up
// job counts.
func (s *gallery) drawCharts(c *ui.Canvas, r ui.Rect) {
	if s.bars.Categories == nil {
		s.bars = ui.BarChart{
			Categories: []string{"small", "medium", "large"},
			Stacked:    true,
			Series: []ui.ChartSeries{
				{Name: "ok", Values: []float64{40, 22, 9}},
				{Name: "failed", Values: []float64{5, 2, 3}},
				{Name: "skipped", Values: []float64{8, 14, 0}},
			},
		}
		s.bars.OnClick = func(cat, series int) {
			s.picked = s.bars.Categories[cat] + ": " + s.bars.Series[series].Name
		}
		s.days = ui.BarChart{
			Categories: []string{"Mon", "Tue", "Wed", "Thu", "Fri"},
			Columns:    true,
			Solid:      true,
			Series: []ui.ChartSeries{
				{Name: "read", Values: []float64{900, 400, 700, 300, 550}},
				{Name: "written", Values: []float64{200, 300, 100, 150, 80}},
			},
		}
		s.steps = ui.Steps{Items: []ui.Step{
			{Title: "small", Badge: "required", Chips: []string{"alice", "bob"}},
			{Title: "medium", Chips: []string{"example.com"}},
			{Title: "large"},
		}}
	}
	cols := ui.Across(r.Inset(8), c.Cols(12, 2), ui.Flex(2), ui.Flex(1))
	rows := ui.Down(cols[0], c.Rows(12, 1), ui.Flex(1), ui.Flex(1))
	s.bars.Draw(c, rows[0])
	s.days.Draw(c, rows[1])
	s.steps.Draw(c, cols[1].X, cols[1].Y, cols[1].W)
	s.status = "Hover for values"
	if s.picked != "" {
		s.status = s.picked
	}
}

// drawMap shows a Graph of a made-up LAN on the Map tab.
func (s *gallery) drawMap(c *ui.Canvas, r ui.Rect) {
	if s.gr.Selected() == "" && len(s.gr.Root) == 0 {
		s.gr.Root = "gateway"
		green, red := ui.RGBA{R: 60, G: 190, B: 90, A: 255}, ui.RGBA{R: 220, G: 70, B: 70, A: 255}
		nodes := []ui.GraphNode{{ID: "gateway", Label: "gateway", Glyph: "G", Size: 40, Color: ui.RGBA{R: 70, G: 110, B: 200, A: 255}}}
		var edges []ui.GraphEdge
		for i, seg := range []string{"lan", "iot", "guest"} {
			nodes = append(nodes, ui.GraphNode{ID: seg, Label: seg, Glyph: "S", Size: 32, Color: ui.RGBA{R: 150, G: 100, B: 190, A: 255}})
			edges = append(edges, ui.GraphEdge{From: "gateway", To: seg})
			for j := range 4 + i*2 {
				id := fmt.Sprintf("%s-%d", seg, j)
				n := ui.GraphNode{ID: id, Label: id, Glyph: "H", Color: ui.RGBA{R: 90, G: 150, B: 150, A: 255}, Dashed: j%3 == 0, Badge: green}
				if j%4 == 3 {
					n.Badge = red
				}
				nodes = append(nodes, n)
				edges = append(edges, ui.GraphEdge{From: seg, To: id})
			}
		}
		s.gr.SetGraph(nodes, edges)
		s.gr.Layout = ui.GraphRadial
	}
	s.gr.Draw(c, r.Inset(8))
	s.status = "Wheel zooms, drag pans or moves a node, arrows select, 0 fits"
}

var galleryEvents []ui.TimelineEvent

// tlEvents fills the timeline once: a steady trickle and a burst of lookups.
func (s *gallery) tlEvents() []ui.TimelineEvent {
	if galleryEvents != nil {
		return galleryEvents
	}
	t0 := time.Now().Add(-10 * time.Minute)
	for i := range 120 {
		at := t0.Add(time.Duration(i) * 5 * time.Second)
		lane := []string{"dns", "http", "tls"}[i%3]
		host := fmt.Sprintf("host%d.example.com", i%17)
		galleryEvents = append(galleryEvents, ui.TimelineEvent{Time: at, Lane: lane, Label: host, Detail: lane + " to " + host})
	}
	for i := range 40 {
		galleryEvents = append(galleryEvents, ui.TimelineEvent{Time: t0.Add(5*time.Minute + time.Duration(i)*25*time.Millisecond),
			Lane: "dns", Label: fmt.Sprintf("burst%d.example.org", i), Detail: "lookup in a burst"})
	}
	s.tl.SetEvents(galleryEvents)
	return galleryEvents
}
