package ui

// pointerState is the mouse as the frame sees it: where it is, and the
// regions drawn this frame that a click can land on.
type pointerState struct {
	mx, my        int32
	rightClicking bool
	held          bool   // the left button is down
	press         Rect   // the button the left button went down on, if pressOn
	pressFn       func() // what releasing over press does
	pressOn       bool
	passing       bool // a click the popup let through is looking for its target
	pressView     View // the view the last press went to,
	pressGen      int  // and modalGen at that time
	modalGen      int  // counts modals opened and closed
	hits          []hit
	pastes        []pasteHit // where a middle click pastes
}

// beginPointer starts a frame: regions are drawn afresh.
func (p *pointerState) beginPointer() { p.hits, p.pastes = p.hits[:0], p.pastes[:0] }
