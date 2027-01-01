package ui

import "time"

// inlineEditor is a widget editing in place; it sees keys before the focus
// keys, so that Tab, Enter and Escape end the edit.
type inlineEditor interface {
	editKey(sc int32, ctrl, alt bool) bool
}

// focusState is where keyboard input goes: at most one of a text Field or a
// TextArea holds the caret, and focusKey names the tab stop (button, check,
// list...) that Space and Enter act on. App embeds it, so a.focus and friends
// stay short; everything that changes focus as a whole lives here.
type focusState struct {
	focus     *Field
	focusArea *TextArea
	focusKey  any          // key of the keyboard-focused stop, nil none
	left      any          // the stop Esc left, where the next Tab goes on from
	flashEnd  time.Time    // until when the focused button shows pressed after Enter or Space
	focusSeen bool         // the focused Field or TextArea was drawn this frame
	rowDrag   *List        // a list row being dragged away from its list
	modeEsc   bool         // a widget in a mode takes Esc before the Tab focus does
	inline    inlineEditor // the widget with a field over one of its rows or cells
	moved     bool         // App.Focus moved the keyboard since the last frame began
	dropping  bool         // this frame takes it from widgets that only had it by a click

	stops []tabStop   // the controls Tab visits, in draw order
	stopN map[any]int // how often each stop key was used this frame
}

// focusSave is a focus to give back later.
type focusSave struct {
	field *Field
	area  *TextArea
	key   any
}

// saveFocus returns the current focus and clears it.
func (f *focusState) saveFocus() focusSave {
	s := focusSave{f.focus, f.focusArea, f.focusKey}
	f.focus, f.focusArea, f.focusKey = nil, nil, nil
	return s
}

// restoreFocus gives back a saved focus.
func (f *focusState) restoreFocus(s focusSave) {
	f.focus, f.focusArea, f.focusKey = s.field, s.area, s.key
}

// beginFrame starts a frame: drawing marks the focused editor as seen.
func (f *focusState) beginFrame() {
	f.focusSeen = false
	f.dropping, f.moved = f.moved, false
	f.stops = f.stops[:0]
	clear(f.stopN)
}

// stopIndex is the place in stops of the keyboard-focused stop, or -1.
func (f *focusState) stopIndex() int {
	if f.focusKey == nil {
		return -1
	}
	for i, s := range f.stops {
		if s.key == f.focusKey {
			return i
		}
	}
	return -1
}

// stopAt is the key of the topmost stop under x, y, or nil.
func (f *focusState) stopAt(x, y int32) any {
	for i := len(f.stops) - 1; i >= 0; i-- {
		if f.stops[i].r.has(x, y) {
			return f.stops[i].key
		}
	}
	return nil
}

// endFrame drops a text focus whose editor was not drawn, so a field that
// left the tree never keeps receiving keys.
func (f *focusState) endFrame() {
	if !f.focusSeen {
		f.focus, f.focusArea = nil, nil
	}
}

// key handles the focus-traversal keys. moved reports that the focus changed
// and the frame should be redrawn; fn, when not nil, is the action of the
// focused stop for Enter or Space.
func (f *focusState) key(sc int32, ctrl, alt, shift bool) (moved bool, fn func()) {
	if a := f.focusArea; a != nil {
		// A writable area takes Tab as indentation, so Ctrl+Tab and
		// Shift+Tab leave it. Every other key is the area's.
		if sc == scTab && !alt && (ctrl || shift || a.ReadOnly) {
			if shift {
				return f.tabMove(-1), nil
			}
			return f.tabMove(1), nil
		}
		return false, nil
	}
	if ctrl || alt {
		return false, nil
	}
	switch {
	case sc == scTab && shift:
		return f.tabMove(-1), nil
	case sc == scTab:
		return f.tabMove(1), nil
	case f.focusKey != nil && sc == scEscape:
		f.focusKey = nil
		return true, nil
	case f.focusKey != nil && (sc == scReturn || sc == scKPEnter || sc == scSpace):
		if i := f.stopIndex(); i >= 0 {
			if s := f.stops[i]; s.fld == nil && s.fn != nil {
				return false, s.fn
			}
		}
	}
	return false, nil
}

// tabMove moves the keyboard focus d stops, wrapping; a Field stop gets the
// text focus, any other blurs it. It walks the stops of the last frame by
// key, so it is right however many events came since.
func (f *focusState) tabMove(d int) bool {
	n := len(f.stops)
	if n == 0 {
		return false
	}
	i := f.stopIndex()
	if i < 0 {
		i = -1
		if d < 0 {
			i = n
		}
		for j, s := range f.stops {
			if f.focus != nil && s.fld == f.focus || f.focusArea != nil && s.area == f.focusArea || f.focus == nil && f.focusArea == nil && s.key == f.left {
				i = j
			}
		}
	}
	i = (i + d + n) % n
	f.focusKey = f.stops[i].key
	f.focus, f.focusArea, f.left = f.stops[i].fld, f.stops[i].area, nil
	return true
}

// focusStop moves the keyboard to the stop called key, as Tab would; false if
// the last frame had no such stop.
func (f *focusState) focusStop(key any) bool {
	for _, s := range f.stops {
		if s.key == key {
			f.focusKey, f.focus, f.focusArea, f.left = s.key, s.fld, s.area, nil
			return true
		}
	}
	return false
}

// leaveArea takes the text focus from the area, remembering it so that the
// next Tab goes on from there.
func (f *focusState) leaveArea() {
	for _, s := range f.stops {
		if s.area == f.focusArea {
			f.left = s.key
		}
	}
	f.focusArea, f.focusKey = nil, nil
}

// flashFor is how long a button shows pressed after Enter or Space.
const flashFor = 120 * time.Millisecond

// flashLive reports whether the pressed look from flash is still on.
func (f *focusState) flashLive() bool { return time.Now().Before(f.flashEnd) }

// grabStop is Focusable.takeKeys for a widget that is a tab stop: key is its
// pointer and focused its own flag, false when it takes no input.
func (f *focusState) grabStop(key any, focused *bool, ok bool) {
	f.focus, f.focusArea, f.focusKey = nil, nil, key
	*focused = ok
}

// ownsKeys reports whether nothing but key holds the text or keyboard focus.
func (f *focusState) ownsKeys(key any) bool {
	return f.focus == nil && f.focusArea == nil && (f.focusKey == nil || f.focusKey == key)
}
