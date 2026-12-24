//go:build linux

package ui

// Input methods on Wayland: zwp_text_input_v3. The compositor relays the
// input method's preedit and committed text; the driver turns them into
// EventPreedit and EventText.
const (
	wlTIMgrGet      = 1 // zwp_text_input_manager_v3.get_text_input
	wlTIEnable      = 1
	wlTIDisable     = 2
	wlTISurrounding = 3
	wlTICause       = 4
	wlTIContentType = 5
	wlTICursorRect  = 6
	wlTICommit      = 7
)

// wlTextInput is the text input's state: the object, whether the window has
// the text focus, whether it is enabled, and what the compositor has sent
// since the last done.
type wlTextInput struct {
	mgr, obj  uint32
	entered   bool
	enabled   bool
	want      bool // a text widget has the caret
	rect      Rect
	sentRect  Rect
	composing bool
	pre       string
	preCur    int32
	commit    string
}

func (b *waylandBackend) initTextInput() {
	if b.ti.mgr == 0 || b.seat == 0 || b.ti.obj != 0 {
		return
	}
	c := b.conn
	b.ti.obj = c.newID(b.textInputEvent)
	c.send(b.ti.mgr, wlTIMgrGet, b.ti.obj, b.seat)
}

func (b *waylandBackend) textInputEvent(op uint16, d *wlDecoder) {
	t := &b.ti
	switch op {
	case 0: // enter
		d.object()
		t.entered, t.enabled = true, false
		b.syncTextInput()
	case 1: // leave
		d.object()
		t.entered, t.enabled = false, false
		t.pre, t.commit = "", ""
		b.endPreedit()
	case 2: // preedit_string
		s, begin, end := d.str(), d.i32(), d.i32()
		t.pre = s
		t.preCur = int32(len(s))
		if begin >= 0 && int(begin) <= len(s) {
			t.preCur = begin
		} else if end >= 0 && int(end) <= len(s) {
			t.preCur = end
		}
	case 3: // commit_string
		t.commit = d.str()
	case 4: // delete_surrounding_text: no surrounding text is shared
		d.u32()
		d.u32()
	case 5: // done
		d.u32()
		if t.commit != "" {
			b.endPreedit()
			b.out = append(b.out, Event{Kind: EventText, Text: t.commit})
		}
		switch {
		case t.pre != "":
			t.composing = true
			b.out = append(b.out, Event{Kind: EventPreedit, Text: t.pre, CaretPos: t.preCur})
		default:
			b.endPreedit()
		}
		t.pre, t.commit = "", ""
	}
}

// endPreedit ends a composition the widget is showing.
func (b *waylandBackend) endPreedit() {
	if b.ti.composing {
		b.ti.composing = false
		b.out = append(b.out, Event{Kind: EventPreedit})
	}
}

// syncTextInput tells the compositor whether a text widget has the caret and
// where, sending only what changed.
func (b *waylandBackend) syncTextInput() {
	t, c := &b.ti, b.conn
	if c == nil || t.obj == 0 || !t.entered {
		return
	}
	switch {
	case t.want && !t.enabled:
		c.send(t.obj, wlTIEnable)
		c.send(t.obj, wlTISurrounding, "", int32(0), int32(0))
		c.send(t.obj, wlTICause, uint32(0))
		c.send(t.obj, wlTIContentType, uint32(0), uint32(0)) // none, normal
		b.sendCaret()
		c.send(t.obj, wlTICommit)
		t.enabled = true
	case !t.want && t.enabled:
		c.send(t.obj, wlTIDisable)
		c.send(t.obj, wlTICommit)
		t.enabled = false
	case t.want && t.rect != t.sentRect:
		b.sendCaret()
		c.send(t.obj, wlTICommit)
	default:
		return
	}
	c.flush()
}

// sendCaret sends the caret rectangle in the surface's logical pixels.
func (b *waylandBackend) sendCaret() {
	t := &b.ti
	s := int64(b.scale120())
	l := func(v int32) int32 { return int32(int64(v) * 120 / s) }
	b.conn.send(t.obj, wlTICursorRect, l(t.rect.X), l(t.rect.Y), max(l(t.rect.W), 1), max(l(t.rect.H), 1))
	t.sentRect = t.rect
}

func (b *waylandBackend) setIME(on bool, caret Rect) {
	b.ti.want, b.ti.rect = on, caret
	b.syncTextInput()
}
