package ui

import (
	"image"
	"net/url"
	"strings"
)

// Drag and drop. A drag starts inside the window (a DragSource the pointer
// pulls away from) or outside it (files from the file manager); either ends on
// a DropZone. dragState decides who is dragged and who is dropped on; the
// app feeds it pointer positions and draws the feedback.

// DropKind says what a drag carries, and what a target takes.
type DropKind uint8

const (
	DropFiles DropKind = 1 << iota // file paths
	DropText                       // text
	DropValue                      // an application value, from a drag inside the window
)

// DragData is what a drag carries.
type DragData struct {
	Files []string // paths, from the file manager or an application source
	Text  string
	Value any    // set only by a source in this window
	Label string // shown beside the pointer; empty: the text, or the first file name
	// Image, if set, is drawn beside the pointer in place of the label while the
	// drag is in this window: a thumbnail of what is carried. Like Canvas.Image
	// it is uploaded once, so return the same value for the same item.
	Image image.Image
}

// kinds is which fields are set.
func (d DragData) kinds() DropKind {
	var k DropKind
	if len(d.Files) > 0 {
		k |= DropFiles
	}
	if d.Text != "" {
		k |= DropText
	}
	if d.Value != nil {
		k |= DropValue
	}
	return k
}

// dragSlop is how far the pointer moves, in pixels, before a press on a source
// becomes a drag.
const dragSlop = 5

type dragSrc struct {
	r     Rect
	layer int
	fn    func() (DragData, bool)
}

type dropTgt struct {
	r      Rect
	layer  int
	kinds  DropKind
	hint   string
	style  DropStyle
	reject string
	effect DropEffect
	accept func(DragData) bool
	drop   func(DragData)
	paint  func(*Canvas, DropPaint)
}

// DropEffect is what a zone does with a drop, told to the source (the file
// manager shows a copy or move cursor).
type DropEffect uint8

const (
	DropCopy DropEffect = iota // the drop takes a copy; the source keeps its own
	DropMove                   // the drop takes it over; the source may remove it
	dropNone                   // refused, for the source's no-drop cursor
)

// dragState is the drag in progress and the sources and targets drawn this
// frame.
type dragState struct {
	srcs []dragSrc
	tgts []dropTgt

	press  *dragSrc // a source the button went down on
	px, py int32    // where
	active bool
	ext    bool     // the drag comes from another application
	extK   DropKind // what an external drag carries, before it is dropped
	known  bool     // data holds what an external drag carries, not only its kind
	data   DragData
	x, y   int32
}

// beginDrag starts a frame: sources and targets are drawn afresh.
func (d *dragState) beginDrag() { d.srcs, d.tgts = d.srcs[:0], d.tgts[:0] }

func (d *dragState) addSource(s dragSrc) { d.srcs = append(d.srcs, s) }
func (d *dragState) addTarget(t dropTgt) { d.tgts = append(d.tgts, t) }

// pressAt notes a button press: a source under the point may start a drag.
// Only sources on layer top or above count, so a dialog covers the page.
func (d *dragState) pressAt(x, y int32, top int) {
	d.press = nil
	for i := len(d.srcs) - 1; i >= 0; i-- {
		s := &d.srcs[i]
		if s.layer < top {
			break
		}
		if inRect(s.r, x, y) {
			d.press, d.px, d.py = s, x, y
			return
		}
	}
}

// moveTo follows the pointer. It starts the drag once the pointer has left the
// slop around the press, and reports whether a drag is now in progress.
func (d *dragState) moveTo(x, y int32) bool {
	d.x, d.y = x, y
	if d.active || d.press == nil {
		return d.active
	}
	dx, dy := x-d.px, y-d.py
	if dx*dx+dy*dy < dragSlop*dragSlop {
		return false
	}
	if data, ok := d.press.fn(); ok && data.kinds() != 0 {
		d.active, d.data, d.ext = true, data, false
	}
	d.press = nil
	return d.active
}

// kindNow is what the drag in progress carries.
func (d *dragState) kindNow() DropKind {
	if d.ext {
		return d.extK
	}
	return d.data.kinds()
}

// takes reports whether t takes the drag now: its kind matches and Accept, if
// it has one, approves. Accept is asked only when the drag's contents are
// known; an external drag whose files are not yet readable is taken on its kind
// alone and judged again when it is dropped.
func (d *dragState) takes(t *dropTgt) bool {
	if t.kinds&d.kindNow() == 0 {
		return false
	}
	return t.accept == nil || (d.ext && !d.known) || t.accept(d.data)
}

// resolve finds what is under the pointer: the topmost zone that takes the
// drag, or the topmost one that has a Reject text and would take the drag but
// for its Accept (refused). Zones that neither take it nor show a refusal are
// passed through.
func (d *dragState) resolve(top int) (t *dropTgt, refused bool) {
	if !d.active {
		return nil, false
	}
	for i := len(d.tgts) - 1; i >= 0; i-- {
		t := &d.tgts[i]
		if t.layer < top {
			break
		}
		if !inRect(t.r, d.x, d.y) {
			continue
		}
		if d.takes(t) {
			return t, false
		}
		if t.reject != "" && t.kinds&d.kindNow() != 0 {
			return t, true
		}
	}
	return nil, false
}

// target is the topmost target under the pointer that takes the drag.
func (d *dragState) target(top int) *dropTgt {
	t, refused := d.resolve(top)
	if refused {
		return nil
	}
	return t
}

// refusing is the zone under the pointer that shows a refusal of the drag.
func (d *dragState) refusing(top int) *dropTgt {
	t, refused := d.resolve(top)
	if !refused {
		return nil
	}
	return t
}

// effect is what to tell the source the drop would do at the pointer now.
func (d *dragState) effect(top int) DropEffect {
	t, refused := d.resolve(top)
	switch {
	case refused:
		return dropNone
	case t != nil:
		return t.effect
	}
	return DropCopy
}

// zones are the targets that take the drag now, for the overlay that marks
// where it may be dropped; on is the one under the pointer.
func (d *dragState) zones(top int) (all []dropTgt, on *dropTgt) {
	if !d.active {
		return nil, nil
	}
	for i := range d.tgts {
		t := &d.tgts[i]
		if t.layer >= top && d.takes(t) {
			all = append(all, *t)
		}
	}
	return all, d.target(top)
}

// over reports whether r is the rectangle of the target the drag is over.
func (d *dragState) over(r Rect, top int) bool {
	t := d.target(top)
	return t != nil && t.r == r
}

// release ends a drag at the pointer, dropping on the target there. It
// reports whether a drag was in progress, and so whether the button-up
// belongs to it.
func (d *dragState) release(top int) bool {
	d.press = nil
	if !d.active {
		return false
	}
	t := d.target(top)
	data := d.data
	d.cancel()
	if t != nil {
		t.drop(data)
	}
	return true
}

// cancel ends a drag without dropping.
func (d *dragState) cancel() {
	d.press, d.active, d.ext, d.extK, d.known, d.data = nil, false, false, 0, false, DragData{}
}

// enterExternal notes a drag from another application hovering at x, y,
// carrying k. have is what the drag carries if the backend can read it before
// the drop, else the zero DragData.
func (d *dragState) enterExternal(x, y int32, k DropKind, have DragData) {
	if !d.active || !d.ext {
		d.cancel()
		d.active, d.ext = true, true
	}
	d.extK = k
	d.known = have.kinds() != 0
	d.data = have
	d.x, d.y = x, y
}

// dropExternal drops data from another application at x, y. It reports
// whether a zone took it or refused it, so the page is not told.
func (d *dragState) dropExternal(x, y int32, data DragData, top int) (handled bool) {
	d.cancel()
	d.x, d.y = x, y
	d.active, d.ext, d.extK, d.known, d.data = true, true, data.kinds(), true, data
	t, refused := d.resolve(top)
	d.cancel()
	if refused {
		return true
	}
	if t == nil {
		return false
	}
	t.drop(data)
	return true
}

// ghost is the text drawn beside the pointer during a drag.
func (d *dragState) ghost() string {
	if !d.active || d.ext {
		return ""
	}
	if d.data.Label != "" {
		return d.data.Label
	}
	if d.data.Text != "" {
		return d.data.Text
	}
	if n := len(d.data.Files); n > 0 {
		f := d.data.Files[0]
		for i := len(f) - 1; i >= 0; i-- {
			if f[i] == '/' || f[i] == '\\' {
				f = f[i+1:]
				break
			}
		}
		if n > 1 {
			return f + " +" + itoa(n-1)
		}
		return f
	}
	return "Item"
}

// webURIs is the http and https URIs of a text/uri-list, one per line: what a
// browser carries when a link or an image is dragged out of it.
func webURIs(data string) string {
	var out []string
	for _, l := range strings.Split(data, "\n") {
		l = strings.TrimSpace(l)
		if strings.HasPrefix(l, "http://") || strings.HasPrefix(l, "https://") {
			out = append(out, l)
		}
	}
	return strings.Join(out, "\n")
}

// fileURIList is files as a text/uri-list: one file:// URI per line.
func fileURIList(files []string) string {
	var sb strings.Builder
	for _, f := range files {
		sb.WriteString((&url.URL{Scheme: "file", Path: f}).String())
		sb.WriteString("\r\n")
	}
	return sb.String()
}
