package ui

// Role is what a control is, as a screen reader says it.
type Role int

// The roles.
const (
	RoleText Role = iota
	RoleButton
	RoleCheckBox
	RoleEdit
	RoleTab
	RoleListItem
	RoleMenuItem
	RoleSlider
	RoleProgress
	RoleLink
	RoleRadio
	RoleSwitch
	RoleColumnHeader
	RoleCustom   // a focusable control with no better role
	RoleSplitter // a draggable divider; Value is its position
	RoleAlert    // a live message, spoken when it appears (see App.Announce)
	RoleList     // a container of list items
	RoleTabList  // a container of tabs
	RoleTable    // a container of rows
	RoleMenuBar  // a container of menu items
)

// isContainer reports whether the role only groups the nodes drawn inside it.
func (r Role) isContainer() bool { return r >= RoleList && r <= RoleMenuBar }

// Node describes one control for assistive technology (see A11Y_DESIGN.md).
type Node struct {
	Role       Role
	Name       string
	ID         string // set by Canvas.ID; empty if none
	Value      string
	Describe   string // longer help, from a tooltip
	R          Rect
	Focused    bool
	Checked    bool
	Disabled   bool
	Selected   bool
	Expandable bool // has a disclosed state; Expanded says which
	Expanded   bool
	Pos, Of    int     // 1-based place in a set of Of siblings (tab 2 of 5); 0 if none
	Min, Max   float64 // the range of a slider or progress bar
	Invoke     func()  // default action, run on the UI goroutine; nil if none
	up         int     // 1 + index of the containing node in the frame; 0 = the window

	stop any           // the tab stop that takes the keyboard for it, nil none
	set  func(float64) // sets a range's value, run on the UI goroutine; nil if read-only

	// An editable text: where the caret is and what is selected, as rune
	// offsets in Value. from and to are the caret when nothing is selected.
	text            bool
	multiline       bool
	caret, from, to int
	sel             func(from, to int) // selects, run on the UI goroutine; nil if it cannot
}

// Region marks r as one block of text for a screen reader: the lines drawn
// inside it become a single node, named name, whose value is the lines
// joined by newlines, instead of one stop per line.
func (c *Canvas) Region(r Rect, name string) {
	if c.a.ax.on {
		c.a.ax.regs = append(c.a.ax.regs, a11yRegion{r, name})
	}
}

// Context names what a row or card is about, for a screen reader: every
// control drawn inside r is spoken with it after its own name, so a column of
// "Delete" buttons reads "Delete, Alice", "Delete, Bob". Call it with the row's
// rectangle before or after drawing the row.
func (c *Canvas) Context(r Rect, name string) {
	if c.a.ax.on && name != "" {
		c.a.ax.ctxs = append(c.a.ax.ctxs, a11yRegion{r, name})
	}
}

// a11yBridge joins an App to a backend's accessibility provider.
type a11yBridge struct {
	enable func()               // a client connected: start recording (UI thread)
	nodes  func() ([]Node, int) // the last whole frame (any thread)
	post   func(fn func())      // run fn on the UI goroutine (any thread)
	grab   func(n Node) bool    // give n the keyboard; false if it cannot (any thread)
	focus  func(i int)          // set by the backend: the focused node changed (UI thread)
	alert  func(text string)    // set by the backend: speak text now (UI thread)
	// changed is set by the backend: what differs from the last frame (UI thread).
	changed func(c []a11yChange)
	// restructure is set by the backend: nodes appeared, went or changed
	// places between the two frames (UI thread).
	restructure func(old, now []Node)
}

// newBridge makes the App's side of the bridge.
func (a *App) newBridge() *a11yBridge {
	a.ax.br = &a11yBridge{enable: a.a11yEnable, nodes: a.a11yNodes, post: a.Post, grab: a.a11yGrab}
	a.ax.foc = -1
	return a.ax.br
}

// a11yGrab moves the keyboard to n's tab stop, as a screen reader asks.
func (a *App) a11yGrab(n Node) bool {
	if n.stop == nil || n.Disabled {
		return false
	}
	a.Post(func() {
		if a.focusStop(n.stop) {
			a.dirty = true
		}
	})
	return true
}

// Announce has an active screen reader speak text without moving the focus,
// as a status change or a toast should. It does nothing when none is
// listening. Call it on the UI goroutine (see Post).
func (a *App) Announce(text string) {
	a.assertUI("Announce")
	a.ax.announce(text)
}
