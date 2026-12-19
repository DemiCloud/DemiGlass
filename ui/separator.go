package ui

// Separator is a one-pixel line in the theme's Line colour: horizontal by
// default, vertical if Vertical is set.
type Separator struct {
	Vertical bool
}

// Draw draws the line from x, y, length pixels long.
func (s Separator) Draw(c *Canvas, x, y, length int32) {
	t := max(c.Px(1), 1)
	if s.Vertical {
		c.Fill(Rect{x, y, t, length}, c.a.theme.Line)
	} else {
		c.Fill(Rect{x, y, length, t}, c.a.theme.Line)
	}
}
