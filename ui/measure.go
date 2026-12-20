package ui

import "strings"

// Measurer is implemented by widgets that can say how much room they need.
// Measure only reports: it reads the widget and the theme, never the parent's
// rect, and draws nothing. Containers (Down, Across, Stack's callers) are the
// one place that negotiates it against the space on offer, through Content.
type Measurer interface {
	Measure(c *Canvas) (w, h Span)
}

// exact is a Span that allows no other size.
func exact(n int32) Span { return Span{Min: n, Pref: n, Max: n} }

// control is the height of a one-row control.
func (c *Canvas) control() int32 { return c.a.uy(c.a.metrics().ControlH) }

// ButtonSpan is the room a button with this label needs. A button never
// shrinks below its label, and is never narrower than Metrics.ButtonMinW.
func (c *Canvas) ButtonSpan(label string) (w, h Span) {
	return exact(c.a.buttonW(label)), exact(c.control())
}

// CheckboxSpan is the room a checkbox with this label needs.
func (c *Canvas) CheckboxSpan(label string) (w, h Span) {
	a := c.a
	n := a.ux(a.metrics().CheckSize)
	if label != "" {
		n += a.ux(a.metrics().LabelPad) + a.textWidth(label, 13, false)
	}
	return exact(n), exact(c.control())
}

// FieldSpan is the room a text field needs: room for a few characters at
// least, and a usable width when there is space.
func (c *Canvas) FieldSpan() (w, h Span) {
	m := c.a.metrics()
	return Span{Min: c.a.ux(m.FieldMinW), Pref: c.a.ux(m.PopupW)}, exact(c.control())
}

// Measure reports a label's size on one line. A wrapped label can shrink to
// its longest word, and an unwrapped one to a few letters and an ellipsis;
// its height at a given width is HeightAt.
func (l *Label) Measure(c *Canvas) (w, h Span) {
	pref := c.TextWidth(l.Text, 13, l.Bold)
	least := c.TextWidth("M…", 13, l.Bold)
	if l.Wrap {
		least = 0
		for _, word := range strings.Fields(l.Text) {
			least = max(least, c.TextWidth(word, 13, l.Bold))
		}
	}
	return Span{Min: min(least, pref), Pref: pref}, exact(c.LineHeight(13, l.Bold))
}

// HeightAt is the height of the label drawn w wide.
func (l *Label) HeightAt(c *Canvas, w int32) int32 {
	lh := c.LineHeight(13, l.Bold)
	if !l.Wrap {
		return lh
	}
	return int32(max(len(c.Wrap(l.Text, w, 13)), 1)) * lh
}

// Measure reports a link's size: its text, which never shrinks.
func (l *Link) Measure(c *Canvas) (w, h Span) {
	return exact(c.TextWidth(l.Text, 13, false)), exact(c.control())
}

// Measure reports a combo's size: wide enough for its longest item.
func (cb *Combo) Measure(c *Canvas) (w, h Span) {
	a := c.a
	n := c.TextWidth(cb.Placeholder, 13, false)
	for _, it := range cb.Items {
		n = max(n, c.TextWidth(it, 13, false))
	}
	m := a.metrics()
	pref := n + a.ux(m.FieldPad) + a.ux(m.DropW)
	least := min(a.ux(a.metrics().FieldMinW), pref)
	return Span{Min: least, Pref: max(pref, least)}, exact(c.control())
}

// Measure reports a date picker's size: a whole date and its arrow, which
// it needs in full.
func (dp *DatePicker) Measure(c *Canvas) (w, h Span) {
	a := c.a
	m := a.metrics()
	n := c.TextWidth("0000-00-00", 13, false) + a.ux(m.FieldPad) + a.ux(m.DropW)
	return Span{Min: n, Pref: n}, exact(c.control())
}

// Measure reports a spin box's size: room for a few digits and its arrows.
func (s *Spin) Measure(c *Canvas) (w, h Span) {
	a := c.a
	arrows := a.ux(a.metrics().SpinW)
	pad := 2 * a.padX()
	return Span{Min: arrows + pad + c.TextWidth("000", 13, false), Pref: arrows + pad + c.TextWidth("00000", 13, false)}, exact(c.control())
}

// Measure reports a switch's size: its track and label.
func (s *Switch) Measure(c *Canvas) (w, h Span) {
	a := c.a
	n := a.ux(a.metrics().SwitchW)
	if s.Label != "" {
		n += a.ux(a.metrics().LabelPad) + c.TextWidth(s.Label, 13, false)
	}
	return exact(n), exact(c.control())
}

// Measure reports a slider's size: any width from a short track up.
func (s *Slider) Measure(c *Canvas) (w, h Span) {
	a := c.a
	return Span{Min: 4 * a.ux(a.metrics().ThumbW), Pref: a.ux(a.metrics().PopupW)}, exact(c.control())
}

// Measure reports a radio group's size: one row per item, as wide as the
// longest, shrinking to a few letters.
func (r *Radio) Measure(c *Canvas) (w, h Span) {
	a := c.a
	box := a.ux(a.metrics().RadioSize) + a.ux(a.metrics().LabelPad)
	var n int32
	for _, it := range r.Items {
		n = max(n, c.TextWidth(it, 13, false))
	}
	return Span{Min: box + min(n, c.TextWidth("M…", 13, false)), Pref: box + n}, exact(c.control() * int32(len(r.Items)))
}

// Measure reports a progress bar's size: any width from a short bar up.
func (p *Progress) Measure(c *Canvas) (w, h Span) {
	a := c.a
	hh := a.uy(a.metrics().ProgressH)
	if p.Label != "" {
		hh = a.uy(a.metrics().ProgressLH)
	}
	return Span{Min: a.ux(a.metrics().FieldMinW), Pref: a.ux(a.metrics().PopupW)}, exact(hh)
}

// Measure reports an expander's header size: its disclosure glyph and title.
func (e *Expander) Measure(c *Canvas) (w, h Span) {
	a := c.a
	gw := a.ux(a.metrics().GlyphW) + a.padX()
	return Span{Min: gw + c.TextWidth("M…", 13, true), Pref: gw + c.TextWidth(e.Title, 13, true)}, exact(c.control())
}

// Measure reports a text field's size: one row, as narrow as FieldSpan.
func (f *Field) Measure(c *Canvas) (w, h Span) { return c.FieldSpan() }

// scrollSpan is the room a scrolling region (a list, tree, table or text
// area) needs: a few rows tall at least, and room for a dozen when there is
// space. It scrolls, so it never needs more.
func (c *Canvas) scrollSpan() (w, h Span) {
	m := c.a.metrics()
	row := c.a.uy(m.RowH)
	return Span{Min: c.a.ux(m.FieldMinW), Pref: c.a.ux(m.PopupW)}, Span{Min: 3 * row, Pref: 12 * row}
}

// Measure reports a list's size; see scrollSpan.
func (l *List) Measure(c *Canvas) (w, h Span) { return c.scrollSpan() }

// Measure reports a tree's size; see scrollSpan.
func (t *Tree) Measure(c *Canvas) (w, h Span) { return c.scrollSpan() }

// Measure reports a table's size; see scrollSpan.
func (t *Table) Measure(c *Canvas) (w, h Span) { return c.scrollSpan() }

// Measure reports a text area's size; see scrollSpan.
func (t *TextArea) Measure(c *Canvas) (w, h Span) { return c.scrollSpan() }
