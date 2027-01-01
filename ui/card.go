package ui

import "image"

// Card is a titled panel on the surface colour: a rounded, outlined box with
// an optional Icon and Title in a header row. Draw it from the View's Draw,
// then lay the content out in the rectangle Draw returns. To size a card to
// its content, ask Height.
//
// Icon is a short string drawn as text before the title: a symbol, an emoji
// or a Nerd Font glyph (the toolkit ships no icon set; use whatever the app's
// font has). With neither Icon nor Title there is no header.
//
// Image, if set, replaces Icon in a window: art with an alpha channel, drawn
// a text line high as a mask in the muted colour so it follows the theme. A
// terminal cannot draw it and shows Icon instead.
type Card struct {
	Icon  string
	Image image.Image
	Title string
}

// cardChrome returns the horizontal and vertical padding of a card and
// stat tile: 12px in a window, one cell in a terminal.
func cardChrome(c *Canvas) (padX, padY int32) { return c.Cols(12, 1), c.Rows(12, 1) }

// cardRadius is the corner radius of cards and tiles; a terminal's are square.
func cardRadius(c *Canvas) int32 { return c.Cols(6, 0) }

// drawPanel fills r with fill and outlines it in the theme's line colour (a
// terminal shows the fill alone).
func drawPanel(c *Canvas, r Rect, fill RGBA) {
	c.Round(r, cardRadius(c), fill)
	if c.Cells() {
		return // a 1px line lands on a cell centre only by chance; the fill alone marks the panel
	}
	c.Outline(r, cardRadius(c), c.Px(1), c.Theme().Line, fill)
}

// iconText draws the icon (the image in a window, else the string, if any)
// then s at x, y; icol tints the icon.
func iconText(c *Canvas, img image.Image, icon, s string, x, y int32, size float64, bold bool, icol, col RGBA) {
	if w := iconWidth(c, img, icon, size, bold); w > 0 {
		if img != nil && !c.Cells() {
			c.Image(img, x, y, c.LineHeight(size, bold), icol)
		} else {
			c.Text(icon, x, y, size, bold, icol)
		}
		x += w + c.Cols(6, 1)
	}
	if s != "" {
		c.Text(s, x, y, size, bold, col)
	}
}

// iconWidth is the width of the icon iconText draws, 0 for none.
func iconWidth(c *Canvas, img image.Image, icon string, size float64, bold bool) int32 {
	if img != nil && !c.Cells() {
		return c.LineHeight(size, bold)
	}
	if icon != "" {
		return c.TextWidth(icon, size, bold)
	}
	return 0
}

// iconRoom is the width left for text after the icon in a row w wide.
func iconRoom(c *Canvas, img image.Image, icon string, w int32, size float64, bold bool) int32 {
	if iw := iconWidth(c, img, icon, size, bold); iw > 0 {
		w -= iw + c.Cols(6, 1)
	}
	return max(w, 0)
}

func (k *Card) headH(c *Canvas) int32 {
	if k.Icon == "" && k.Image == nil && k.Title == "" {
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
		title := c.Ellipsize(k.Title, iconRoom(c, k.Image, k.Icon, r.W-2*px, 13, true), 13, true)
		iconText(c, k.Image, k.Icon, title, r.X+px, r.Y+py, 13, true, th.Muted, th.Text)
	}
	top := r.Y + py + head
	return Rect{r.X + px, top, max(r.W-2*px, 0), max(r.Y+r.H-py-top, 0)}
}

// StatTile is a small card showing one figure: Label (with Icon) above a
// large Value, and an optional Delta line in the accent colour under it. If
// OnClick is set the tile is a button: it lightens under the pointer (which turns to a hand) and
// calls OnClick, for example to jump to the tab that explains the figure.
//
// Image, if set, replaces Icon in a window, as on Card, tinted in the accent
// colour.
type StatTile struct {
	Icon    string
	Image   image.Image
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
		c.HandCursor(r)
		c.OnClick(r, func(bool) { s.OnClick() })
	}
	drawPanel(c, r, fill)
	if s.OnClick != nil {
		c.a.keyButton(s, r, Node{Name: s.Label, Value: s.Value}, s.OnClick)
	}
	w := max(r.W-2*px, 0)
	y := r.Y + py
	label := c.Ellipsize(s.Label, iconRoom(c, s.Image, s.Icon, w, 12, false), 12, false)
	iconText(c, s.Image, s.Icon, label, r.X+px, y, 12, false, th.Accent, th.Muted)
	y += c.LineHeight(12, false)
	c.Text(c.Ellipsize(s.Value, w, statValueSize, true), r.X+px, y, statValueSize, true, th.Text)
	if s.Delta != "" {
		y += c.LineHeight(statValueSize, true)
		c.Text(c.Ellipsize(s.Delta, w, 12, false), r.X+px, y, 12, false, th.Accent)
	}
}
