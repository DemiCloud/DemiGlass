package ui

// TextRun is a piece of text in a StatusSection, optionally struck through.
type TextRun struct {
	Text   string
	Strike bool
}

// StatusSection is one cell of a StatusBar.
type StatusSection struct {
	Text    string
	Runs    []TextRun // replaces Text when set: parts of the text may be struck through
	Width   float64   // logical pixels; 0 shares what the fixed sections leave
	Align   Align     // of the text inside the cell
	OnClick func()    // makes the cell a button
	Tip     string    // tooltip
	Live    bool      // a screen reader speaks the text whenever it changes
	Fill    RGBA      // the cell's background, e.g. an environment colour; the zero value is the bar's own
	Fg      RGBA      // the text's colour; the zero value is the muted text colour, or black or white over a Fill
}

// StatusBar is a strip of sections along the bottom of the window. Draw it
// last, in the rectangle StatusBar.Height leaves free:
//
//	h := s.bar.Height(c)
//	body := ui.Rect{X: r.X, Y: r.Y, W: r.W, H: r.H - h}
//	s.bar.Draw(c, ui.Rect{X: r.X, Y: r.Y + r.H - h, W: r.W, H: h})
//
// A message from Canvas.Say replaces the first section's text, in the error
// colour for an error, until the next Say.
type StatusBar struct {
	Sections []StatusSection
	last     []string // each Live section's text as last announced
}

// Height is the bar's height in pixels.
func (s *StatusBar) Height(c *Canvas) int32 { return c.a.statusH() }

// statusKey is the Tab stop of a section that is a button.
type statusKey struct {
	s *StatusBar
	i int
}

// Draw draws the bar in r.
func (s *StatusBar) Draw(c *Canvas, r Rect) {
	a := c.a
	th := a.theme
	c.Fill(r, th.Bar)
	top := a.hair() // the bar's top edge: none in a terminal, where it is one row
	c.Fill(Rect{r.X, r.Y, r.W, top}, th.Line)
	n := len(s.Sections)
	if n == 0 {
		return
	}
	snap := func(v int32) int32 { // a section ends on a cell edge in a terminal
		if a.rd.cell {
			return (v + cellW/2) / cellW * cellW
		}
		return v
	}
	var fixed int32
	flex := 0
	for _, sec := range s.Sections {
		if sec.Width > 0 {
			fixed += snap(a.px(sec.Width))
		} else {
			flex++
		}
	}
	share := int32(0)
	if flex > 0 {
		share = snap(max(r.W-fixed, 0) / int32(flex))
	}
	pad := a.either(12, cellW)
	x := r.X
	for i, sec := range s.Sections {
		w := share
		if sec.Width > 0 {
			w = snap(a.px(sec.Width))
		}
		if i == n-1 && sec.Width == 0 { // rounding leaves the last flexible cell the remainder
			w = max(r.X+r.W-x, 0)
		}
		cell := Rect{x, r.Y + top, w, r.H - top}
		x += w
		text, col := sec.Text, th.Muted
		if len(sec.Runs) > 0 {
			text = ""
			for _, r := range sec.Runs {
				text += r.Text
			}
		}
		runs := sec.Runs
		if i == 0 && a.message != "" {
			text, runs = a.message, nil
			if a.msgErr {
				col = th.Error
			}
		}
		if sec.Live {
			if len(s.last) != n {
				s.last = make([]string, n)
				for j, o := range s.Sections { // the first frame is not news
					s.last[j] = o.Text
				}
			}
			if text != s.last[i] {
				s.last[i] = text
				a.Announce(text)
			}
		}
		if sec.Fill != (RGBA{}) {
			c.Fill(cell, sec.Fill)
			col = gContrast(sec.Fill)
		}
		if sec.Fg != (RGBA{}) {
			col = sec.Fg
		}
		if sec.OnClick != nil {
			if c.Hovered(cell) && sec.Fill == (RGBA{}) {
				c.Fill(cell, th.SurfaceHover)
				col = th.Text
			}
			c.PushClip(cell)
			a.clipHit(cell.X, cell.Y, cell.W, cell.H, func(bool) { sec.OnClick() })
			a.keyButton(statusKey{s, i}, cell, Node{Name: text}, sec.OnClick)
			c.PopClip()
		}
		if sec.Tip != "" {
			c.Tooltip(cell, sec.Tip)
		}
		room := w - 2*pad
		if len(runs) > 0 && c.TextWidth(text, 13, false) > room { // too long: plain and ellipsized
			runs = nil
		}
		text = c.Ellipsize(text, room, 13, false)
		tx := cell.X + pad
		switch sec.Align {
		case AlignRight:
			tx = cell.X + w - pad - c.TextWidth(text, 13, false)
		case AlignCenter:
			tx = cell.X + (w-c.TextWidth(text, 13, false))/2
		}
		ty := cell.Y + (cell.H-c.LineHeight(13, false))/2
		if len(runs) == 0 {
			c.Text(text, tx, ty, 13, false, col)
		}
		for _, r := range runs {
			if r.Strike {
				tx += c.StrikeText(r.Text, tx, ty, 13, false, col)
			} else {
				tx += c.Text(r.Text, tx, ty, 13, false, col)
			}
		}
		if i < n-1 {
			if a.rd.cell { // a rule glyph in the section's last column
				a.separator(Rect{cell.X + w - cellW, r.Y, cellW, r.H}, true, th.Line)
			} else {
				inset := a.px(6)
				c.Fill(Rect{cell.X + w - 1, r.Y + inset, 1, r.H - 2*inset}, th.Line)
			}
		}
	}
}
