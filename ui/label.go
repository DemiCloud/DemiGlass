package ui

// Label is static text. With Wrap it breaks into lines within the width it
// is drawn at; otherwise it stays on one line and ends in an ellipsis when
// it does not fit.
type Label struct {
	Text  string
	Bold  bool
	Muted bool // the quieter colour, for hints
	Wrap  bool
}

// Draw draws the label at x, y, at most w wide, and returns its height.
func (l *Label) Draw(c *Canvas, x, y, w int32) int32 {
	th := c.a.theme
	col := th.Text
	if l.Muted {
		col = th.Muted
	}
	lh := c.LineHeight(13, l.Bold)
	if !l.Wrap {
		c.Text(c.Ellipsize(l.Text, w, 13, l.Bold), x, y, 13, l.Bold, col)
		return lh
	}
	lines := c.Wrap(l.Text, w, 13)
	for i, s := range lines {
		c.Text(s, x, y+int32(i)*lh, 13, l.Bold, col)
	}
	return int32(len(lines)) * lh
}
