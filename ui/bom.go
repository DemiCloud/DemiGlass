package ui

import "strings"

// Component is one line of a bill of materials.
type Component struct {
	Name    string
	Version string
	URL     string // when set, Name is a link that opens in the browser
	Missing bool   // the component is absent: its version reads "missing"
}

// bomRows is how many components the dialog shows before it scrolls, and
// bomMaxW the widest it grows, in logical pixels.
const (
	bomRows = 12
	bomMaxW = 640
)

// BillOfMaterials shows a "Software Bill of Materials" modal: the components'
// names at the left (a link when the component has a URL), their versions
// right-aligned. The dialog widens for long ones, and shortens them with "…"
// where the window is too narrow. It scrolls with the wheel, Up, Down, PageUp, PageDown, Home and
// End when there are more than a dozen. Copy puts the list on the clipboard as
// "name version" lines and leaves the dialog open; Close closes it. Call it from
// the loop (an event, a click or a Post func).
func (a *App) BillOfMaterials(parts []Component) {
	b := &bomBody{a: a, parts: parts}
	b.links = make([]*Link, len(parts))
	for i, p := range parts {
		if p.URL != "" {
			url := p.URL
			b.links[i] = &Link{Text: p.Name, OnClick: func() { _ = Open(url) }}
		}
	}
	d := &Dialog{Title: lang.BillOfMaterials, Body: b, BodySize: b.size()}
	d.Left = []DialogButton{{Label: lang.Copy, Keep: true, Do: func() { a.SetClipboard(bomText(parts)) }}}
	d.Right = []DialogButton{{Label: lang.Close, Default: true, Cancel: true}}
	d.Open(a)
}

// bomText is the list as text: one "name version" line per component.
func bomText(parts []Component) string {
	var sb strings.Builder
	for _, p := range parts {
		sb.WriteString(p.Name)
		if v := bomVersion(p); v != "" {
			sb.WriteString(" " + v)
		}
		sb.WriteByte('\n')
	}
	return sb.String()
}

func bomVersion(p Component) string {
	if p.Missing {
		return "missing"
	}
	return p.Version
}

// bomBody is the scrolling two-column list.
type bomBody struct {
	a     *App
	parts []Component
	links []*Link // per component; nil without a URL
	top   int     // the first row shown
	vis   int     // how many rows fit, as of the last Draw
}

func (b *bomBody) rowH() int32 { return b.a.uy(b.a.metrics().ControlH) }

func (b *bomBody) size() Size {
	a := b.a
	var need int32
	for _, p := range b.parts {
		need = max(need, a.textWidth(p.Name, dialogTextSize, false)+a.textWidth(bomVersion(p), dialogTextSize, false))
	}
	need += b.colGap()
	if len(b.parts) > bomRows {
		need += b.barW()
	}
	return Size{W: min(max(bodyW, a.logical(need)), bomMaxW), H: a.logical(bomRows * b.rowH())}
}

// colGap parts the two columns; barW is what the scrollbar takes from them.
func (b *bomBody) colGap() int32 { return b.a.ux(2 * float64(b.a.metrics().Gap)) }

func (b *bomBody) barW() int32 { return b.a.ux(b.a.metrics().Gap) + b.a.scrollW() }

func (b *bomBody) visible(h int32) int { return max(1, int(h/b.rowH())) }

func (b *bomBody) scroll(by, vis int) {
	b.top = max(0, min(b.top+by, len(b.parts)-vis))
	b.a.dirty = true
}

func (b *bomBody) Draw(c *Canvas, r Rect) {
	a, th := c.a, c.a.theme
	rh := b.rowH()
	vis := b.visible(r.H)
	b.vis = vis
	b.scroll(0, vis)
	more := len(b.parts) > vis
	right := r.X + r.W
	if more {
		right -= b.barW()
	}
	lh := c.LineHeight(dialogTextSize, false)
	for k := 0; k < vis && b.top+k < len(b.parts); k++ {
		i := b.top + k
		p := b.parts[i]
		y := r.Y + int32(k)*rh
		// A version keeps at least half the row; the name has what is left.
		avail := right - r.X - b.colGap()
		v := bomVersion(p)
		v = c.Ellipsize(v, max(avail/2, avail-c.TextWidth(p.Name, dialogTextSize, false)), dialogTextSize, false)
		room := max(avail-c.TextWidth(v, dialogTextSize, false), 1)
		if l := b.links[i]; l != nil {
			l.room = room
			l.Draw(c, r.X, y)
		} else {
			c.Text(c.Ellipsize(p.Name, room, dialogTextSize, false), r.X, y+(rh-lh)/2, dialogTextSize, false, th.Text)
		}
		col := th.Muted
		if p.Missing {
			col = th.Faint
		}
		c.Text(v, right-c.TextWidth(v, dialogTextSize, false), y+(rh-lh)/2, dialogTextSize, false, col)
	}
	if more {
		c.Scrollbar(r.X+r.W-a.scrollW(), r.Y, int32(vis)*rh, b.top, vis, len(b.parts))
	}
}

func (b *bomBody) Event(e Event) bool {
	vis := max(1, b.vis)
	switch e.Kind {
	case EventWheel:
		b.scroll(-int(e.Wheel)*3, vis)
		return true
	case EventKey:
		switch e.Key {
		case scUp:
			b.scroll(-1, vis)
		case scDown:
			b.scroll(1, vis)
		case scPageUp:
			b.scroll(-vis, vis)
		case scPageDown:
			b.scroll(vis, vis)
		case scHome:
			b.scroll(-len(b.parts), vis)
		case scEnd:
			b.scroll(len(b.parts), vis)
		default:
			return b.linkEvent(e)
		}
		return true
	}
	return b.linkEvent(e)
}

// linkEvent gives e to the links on screen.
func (b *bomBody) linkEvent(e Event) bool {
	for i := b.top; i < len(b.links) && i < b.top+max(1, b.vis); i++ {
		if l := b.links[i]; l != nil && l.Event(e) {
			return true
		}
	}
	return false
}
