package ui

// focusState is where keyboard input goes: at most one of a text Field or a
// TextArea holds the caret, and focusKey names the tab stop (button, check,
// list...) that Space and Enter act on. App embeds it, so a.focus and friends
// stay short; everything that changes focus as a whole lives here.
type focusState struct {
	focus     *Field
	focusArea *TextArea
	focusKey  any  // key of the keyboard-focused stop, nil none
	focusSeen bool // the focused Field or TextArea was drawn this frame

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

// endFrame drops a text focus whose editor was not drawn, so a field that
// left the tree never keeps receiving keys.
func (f *focusState) endFrame() {
	if !f.focusSeen {
		f.focus, f.focusArea = nil, nil
	}
}
