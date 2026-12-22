package ui

// Card is a titled panel on the surface colour: a rounded, outlined box with
// an optional Icon and Title in a header row. Draw it from the View's Draw,
// then lay the content out in the rectangle Draw returns. To size a card to
// its content, ask Height.
//
// Icon is a short string drawn as text before the title: a symbol, an emoji
// or a Nerd Font glyph (the toolkit ships no icon set; use whatever the app's
// font has). With neither Icon nor Title there is no header.
type Card struct {
	Icon  string
	Title string
}

// cardChrome returns the horizontal and vertical padding of a card and
// stat tile: 12px in a window, one cell in a terminal (where the border
// takes that cell).
func cardChrome(c *Canvas) (padX, padY int32) { return c.Cols(12, 1), c.Rows(12, 1) }

// cardRadius is the corner radius of cards and tiles; a terminal's are square.
func cardRadius(c *Canvas) int32 { return c.Cols(6, 0) }

// drawPanel fills r with fill and outlines it in the theme's line colour.
func drawPanel(c *Canvas, r Rect, fill RGBA) {
	c.Round(r, cardRadius(c), fill)
	c.Outline(r, cardRadius(c), c.Px(1), c.Theme().Line, fill)
}

// iconText draws icon (if any) then s at x, y.
func iconText(c *Canvas, icon, s string, x, y int32, size float64, bold bool, icol, col RGBA) {
	if icon != "" {
		x += c.Text(icon, x, y, size, bold, icol) + c.Cols(6, 1)
	}
	if s != "" {
		c.Text(s, x, y, size, bold, col)
	}
}

// iconRoom is the width left for text after icon in a row w wide.
func iconRoom(c *Canvas, icon string, w int32, size float64, bold bool) int32 {
	if icon != "" {
		w -= c.TextWidth(icon, size, bold) + c.Cols(6, 1)
	}
	return max(w, 0)
}

func (k *Card) headH(c *Canvas) int32 {
	if k.Icon == "" && k.Title == "" {
		return 0
	}
	return c.LineHeight(13, true) + c.Rows(8, 0)
}

// Height is the height of a card whose content is contentH high.
func (k *Card) Height(c *Canvas, contentH int32) int32 {
	_, py := cardChrome(c)
	return 2*py + k.headH(c) + contentH
}

// Draw draws the card in r and returns the rectangle inside it for the
// content, below the header.
func (k *Card) Draw(c *Canvas, r Rect) Rect {
	th := c.Theme()
	px, py := cardChrome(c)
	drawPanel(c, r, th.Surface)
	head := k.headH(c)
	if head > 0 {
		title := c.Ellipsize(k.Title, iconRoom(c, k.Icon, r.W-2*px, 13, true), 13, true)
		iconText(c, k.Icon, title, r.X+px, r.Y+py, 13, true, th.Muted, th.Text)
	}
	top := r.Y + py + head
	return Rect{r.X + px, top, max(r.W-2*px, 0), max(r.Y+r.H-py-top, 0)}
}

// StatTile is a small card showing one figure: Label (with Icon) above a
// large Value, and an optional Delta line in the accent colour under it. If
// OnClick is set the tile is a button: it lightens under the pointer and
// calls OnClick, for example to jump to the tab that explains the figure.
type StatTile struct {
	Icon    string
	Label   string
	Value   string
	Delta   string
	OnClick func()
}

const statValueSize = 24

// Height is the height of a tile.
func (s *StatTile) Height(c *Canvas) int32 {
	_, py := cardChrome(c)
	h := 2*py + c.LineHeight(12, false) + c.LineHeight(statValueSize, true)
	if s.Delta != "" {
		h += c.LineHeight(12, false)
	}
	return h
}

// Draw draws the tile in r.
func (s *StatTile) Draw(c *Canvas, r Rect) {
	th := c.Theme()
	px, py := cardChrome(c)
	fill := th.Surface
	if s.OnClick != nil {
		if c.Hovered(r) {
			fill = th.SurfaceHover
		}
		c.OnClick(r, func(bool) { s.OnClick() })
	}
	drawPanel(c, r, fill)
	w := max(r.W-2*px, 0)
	y := r.Y + py
	label := c.Ellipsize(s.Label, iconRoom(c, s.Icon, w, 12, false), 12, false)
	iconText(c, s.Icon, label, r.X+px, y, 12, false, th.Accent, th.Muted)
	y += c.LineHeight(12, false)
	c.Text(c.Ellipsize(s.Value, w, statValueSize, true), r.X+px, y, statValueSize, true, th.Text)
	if s.Delta != "" {
		y += c.LineHeight(statValueSize, true)
		c.Text(c.Ellipsize(s.Delta, w, 12, false), r.X+px, y, 12, false, th.Accent)
	}
}
