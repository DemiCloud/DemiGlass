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
	focus  func(i int)          // set by the backend: the focused node changed (UI thread)
	alert  func(text string)    // set by the backend: speak text now (UI thread)
	// changed is set by the backend: what differs from the last frame (UI thread).
	changed func(c []a11yChange)
}

// newBridge makes the App's side of the bridge.
func (a *App) newBridge() *a11yBridge {
	a.ax.br = &a11yBridge{enable: a.a11yEnable, nodes: a.a11yNodes, post: a.Post}
	a.ax.foc = -1
	return a.ax.br
}

// Announce has an active screen reader speak text without moving the focus,
// as a status change or a toast should. It does nothing when none is
// listening. Call it on the UI goroutine (see Post).
func (a *App) Announce(text string) {
	a.assertUI("Announce")
	a.ax.announce(text)
}

// hitNode is the index of the node under the point, or the one nearest above
// or below it within a few pixels (the gap between two lines of text), or -1.
func hitNode(nodes []Node, px, py int32) int {
	for i := len(nodes) - 1; i >= 0; i-- { // the last drawn is on top
		r := nodes[i].R
		if px >= r.X && py >= r.Y && px < r.X+r.W && py < r.Y+r.H {
			return i
		}
	}
	best, bd := -1, int32(13)
	for i := len(nodes) - 1; i >= 0; i-- {
		r := nodes[i].R
		if px < r.X || px >= r.X+r.W || nodes[i].Role != RoleText {
			continue
		}
		d := r.Y - py
		if py >= r.Y+r.H {
			d = py - (r.Y + r.H) + 1
		}
		if d > 0 && d < bd {
			best, bd = i, d
		}
	}
	return best
}

// uiaID is the AutomationId: the author's ID, else a position-based one.
func uiaID(n Node, idx int) string {
	if n.ID != "" {
		return n.ID
	}
	return "dg" + itoa(idx)
}
