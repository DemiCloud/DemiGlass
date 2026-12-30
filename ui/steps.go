package ui

import (
	"strconv"
	"strings"
)

// Step is one stage of a Steps list.
type Step struct {
	Title string
	Badge string   // a short mark beside the title, such as "required"
	Chips []string // what belongs to the step; they wrap
}

// Steps draws numbered stages, top to bottom, with an arrow from each to
// the next. It takes no input and is not a Tab stop.
type Steps struct {
	Items []Step
}

// Draw draws the steps at x, y, w wide and returns their height.
func (s *Steps) Draw(c *Canvas, x, y, w int32) int32 {
	a := c.a
	th := a.theme
	m := a.metrics()
	padX, padY, gap := a.padX(), a.uy(m.PadSmall), a.ux(m.Gap)
	lh := c.LineHeight(13, false)
	_, chipH := c.ChipSize("", 0, ChipStyle{})
	at := y
	for i, it := range s.Items {
		if i > 0 {
			c.Text("↓", x+padX, at, 13, false, th.Muted)
			at += lh
		}
		num := strconv.Itoa(i+1) + "."
		left := x + padX + c.TextWidth(num, 13, true) + gap
		room := x + w - padX - left
		h := 2*padY + chipH
		if len(it.Chips) > 0 {
			h += padY + c.flowChips(left, at, room, it.Chips, ChipStyle{}, false)
		}
		card := Rect{x, at, w, h}
		a.round(card.X, card.Y, card.W, card.H, a.deco(m.PadSmall), th.Surface)
		ty := at + padY + (chipH-lh)/2
		c.Text(num, x+padX, ty, 13, true, th.Muted)
		var badge int32
		if it.Badge != "" {
			badge, _ = c.ChipSize(it.Badge, room, ChipStyle{})
		}
		title := c.Ellipsize(it.Title, room-badge-gap, 13, true)
		tw := c.Text(title, left, ty, 13, true, th.Text)
		if it.Badge != "" {
			c.Chip(left+tw+gap, at+padY, badge, it.Badge, ChipStyle{Fill: th.Accent, Text: a.onAccent()})
		}
		if len(it.Chips) > 0 {
			c.Chips(left, at+2*padY+chipH, room, it.Chips, ChipStyle{})
		}
		value := strings.Join(it.Chips, ", ")
		if it.Badge != "" {
			value = strings.TrimSuffix(it.Badge+": "+value, ": ")
		}
		a.note(Node{Role: RoleListItem, Name: it.Title, Value: value, R: card, Pos: i + 1, Of: len(s.Items)})
		at += h
	}
	return at - y
}
