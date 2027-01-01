//go:build linux

package ui

import (
	"math"
	"strconv"
	"strings"
	"sync"

	"github.com/godbus/dbus/v5"
)

// AT-SPI provider: the frame's Node list as an accessibility tree on the
// accessibility bus (see A11Y_DESIGN.md). The tree is the application, one
// window frame, and the nodes as the frame's children. A node's object path is
// its position in the last whole frame, so a path can name another control
// after the tree changes; a client re-reads the children after a change.
// Coordinates are window-relative (the window's screen position is unknown,
// notably on Wayland).

const (
	atPrefix   = "/org/a11y/atspi/accessible"
	atRootPath = dbus.ObjectPath(atPrefix + "/root")
	atWinPath  = dbus.ObjectPath(atPrefix + "/window")

	atAccessible  = "org.a11y.atspi.Accessible"
	atComponent   = "org.a11y.atspi.Component"
	atAction      = "org.a11y.atspi.Action"
	atText        = "org.a11y.atspi.Text"
	atApplication = "org.a11y.atspi.Application"
	atValue       = "org.a11y.atspi.Value"
	atEventObject = "org.a11y.atspi.Event.Object"
	atEventFocus  = "org.a11y.atspi.Event.Focus"
	dbusProps     = "org.freedesktop.DBus.Properties"
)

// AT-SPI roles (AtspiRole).
const (
	atRoleAlert        = 2
	atRoleCheckBox     = 7
	atRoleFrame        = 23
	atRoleLabel        = 29
	atRoleList         = 31
	atRoleListItem     = 32
	atRoleMenuBar      = 34
	atRoleMenuItem     = 35
	atRolePageTab      = 37
	atRolePageTabList  = 38
	atRoleProgress     = 42
	atRolePushButton   = 43
	atRoleRadio        = 44
	atRoleSeparator    = 50
	atRoleSlider       = 51
	atRoleTable        = 55
	atRoleColHeader    = 57
	atRoleToggleButton = 62
	atRoleUnknown      = 67
	atRoleApplication  = 75
	atRoleEntry        = 79
	atRoleLink         = 88
)

// AT-SPI states (AtspiStateType): bit numbers.
const (
	atStateActive     = 1
	atStateChecked    = 4
	atStateCollapsed  = 5
	atStateEditable   = 7
	atStateEnabled    = 8
	atStateExpandable = 9
	atStateExpanded   = 10
	atStateFocusable  = 11
	atStateFocused    = 12
	atStateSelectable = 22
	atStateSelected   = 23
	atStateSensitive  = 24
	atStateShowing    = 25
	atStateSingleLine = 26
	atStateMultiLine  = 17
	atStateVisible    = 30
)

// atRef is an (so) object reference: bus name and path.
type atRef struct {
	Name string
	Path dbus.ObjectPath
}

type atRelation struct {
	Kind    uint32
	Targets []atRef
}

type atAct struct{ Name, Desc, Key string }

type atKind int

const (
	atRoot atKind = iota
	atWindow
	atNode
)

// atObj is what a path means in the last whole frame.
type atObj struct {
	kind  atKind
	idx   int
	n     Node
	count int // nodes in the frame
	all   []Node
}

// atspi serves one window's tree on the accessibility bus.
type atspi struct {
	br    *a11yBridge
	title string
	conn  *dbus.Conn

	mu     sync.Mutex
	parent atRef // the registry's root: the application's parent
}

var atRoleOf = map[Role]uint32{
	RoleText: atRoleLabel, RoleButton: atRolePushButton, RoleCheckBox: atRoleCheckBox,
	RoleEdit: atRoleEntry, RoleTab: atRolePageTab, RoleListItem: atRoleListItem,
	RoleMenuItem: atRoleMenuItem, RoleSlider: atRoleSlider, RoleProgress: atRoleProgress,
	RoleLink: atRoleLink, RoleRadio: atRoleRadio, RoleSwitch: atRoleToggleButton,
	RoleColumnHeader: atRoleColHeader, RoleCustom: atRoleUnknown, RoleSplitter: atRoleSeparator,
	RoleAlert: atRoleAlert, RoleList: atRoleList, RoleTabList: atRolePageTabList,
	RoleTable: atRoleTable, RoleMenuBar: atRoleMenuBar,
}

var atRoleName = map[uint32]string{
	atRoleAlert: "alert", atRoleCheckBox: "check box", atRoleColHeader: "table column header",
	atRoleFrame: "frame", atRoleLabel: "label", atRoleLink: "link", atRoleListItem: "list item",
	atRoleMenuItem: "menu item", atRolePageTab: "page tab", atRoleProgress: "progress bar",
	atRolePushButton: "push button", atRoleRadio: "radio button", atRoleSeparator: "separator",
	atRoleSlider: "slider", atRoleToggleButton: "toggle button", atRoleUnknown: "unknown",
	atRoleApplication: "application", atRoleEntry: "entry", atRoleList: "list",
	atRoleMenuBar: "menu bar", atRolePageTabList: "page tab list", atRoleTable: "table",
}

// newAtspi exports the tree on conn (the accessibility bus; a test may pass
// any bus). It does not tell the registry: see register.
func newAtspi(conn *dbus.Conn, br *a11yBridge, title string) (*atspi, error) {
	s := &atspi{br: br, title: title, conn: conn, parent: atRef{"", atRootPath}}
	acc := map[string]any{
		"GetChildAtIndex":      s.getChildAtIndex,
		"GetChildren":          s.getChildren,
		"GetIndexInParent":     s.getIndexInParent,
		"GetRelationSet":       func(dbus.Message) ([]atRelation, *dbus.Error) { return []atRelation{}, nil },
		"GetRole":              s.getRole,
		"GetRoleName":          func(m dbus.Message) (string, *dbus.Error) { return s.roleName(m) },
		"GetLocalizedRoleName": func(m dbus.Message) (string, *dbus.Error) { return s.roleName(m) },
		"GetState":             s.getState,
		"GetAttributes":        s.getAttributes,
		"GetApplication":       func(dbus.Message) (atRef, *dbus.Error) { return atRef{s.name(), atRootPath}, nil },
		"GetInterfaces":        s.getInterfaces,
	}
	comp := map[string]any{
		"Contains":             s.contains,
		"GetAccessibleAtPoint": s.accessibleAtPoint,
		"GetExtents":           s.getExtents,
		"GetPosition":          s.getPosition,
		"GetSize":              s.getSize,
		"GetLayer":             func(dbus.Message) (uint32, *dbus.Error) { return 3, nil }, // widget
		"GetMDIZOrder":         func(dbus.Message) (int16, *dbus.Error) { return 0, nil },
		"GrabFocus":            s.grabFocus,
		"GetAlpha":             func(dbus.Message) (float64, *dbus.Error) { return 1, nil },
	}
	act := map[string]any{
		"GetNActions":      s.nActions,
		"GetDescription":   func(dbus.Message, int32) (string, *dbus.Error) { return "", nil },
		"GetName":          s.actionName,
		"GetLocalizedName": s.actionName,
		"GetKeyBinding":    func(dbus.Message, int32) (string, *dbus.Error) { return "", nil },
		"GetActions":       s.getActions,
		"DoAction":         s.doAction,
	}
	txt := map[string]any{
		"GetText":              s.getText,
		"GetCharacterCount":    s.charCount,
		"GetCaretOffset":       s.caretOffset,
		"GetCharacterAtOffset": s.charAt,
		"GetStringAtOffset":    s.stringAt,
		"GetTextAtOffset":      s.textAt,
		"GetNSelections":       s.nSelections,
		"GetSelection":         s.getSelection,
	}
	props := map[string]any{
		"Get": s.propGet, "GetAll": s.propGetAll,
		"Set": s.propSet,
	}
	tables := map[string]map[string]any{atAccessible: acc, atComponent: comp, atAction: act, atText: txt, dbusProps: props}
	for iface, tbl := range tables {
		if err := conn.ExportSubtreeMethodTable(tbl, atPrefix, iface); err != nil {
			return nil, err
		}
		// The root has its own entry (Application), which shadows the subtree.
		if err := conn.ExportMethodTable(tbl, atRootPath, iface); err != nil {
			return nil, err
		}
	}
	app := map[string]any{"GetLocale": func(dbus.Message, uint32) (string, *dbus.Error) { return "", nil }}
	if err := conn.ExportMethodTable(app, atRootPath, atApplication); err != nil {
		return nil, err
	}
	return s, nil
}

func (s *atspi) name() string {
	if n := s.conn.Names(); len(n) > 0 {
		return n[0]
	}
	return ""
}

// register tells the registry about the application (Socket.Embed) and keeps
// the registry's root as the application's parent.
func (s *atspi) register() error {
	call := s.conn.Object("org.a11y.atspi.Registry", atRootPath).
		Call("org.a11y.atspi.Socket.Embed", 0, atRef{s.name(), atRootPath})
	if call.Err != nil {
		return call.Err
	}
	var parent atRef
	if call.Store(&parent) == nil {
		s.mu.Lock()
		s.parent = parent
		s.mu.Unlock()
	}
	return nil
}

func (s *atspi) close() {
	if s != nil && s.conn != nil {
		_ = s.conn.Close()
	}
}

func atErr() *dbus.Error { return dbus.NewError("org.freedesktop.DBus.Error.UnknownObject", nil) }

func pathOf(m dbus.Message) dbus.ObjectPath {
	p, _ := m.Headers[dbus.FieldPath].Value().(dbus.ObjectPath)
	return p
}

// resolve says what path is in the last whole frame.
func (s *atspi) resolve(p dbus.ObjectPath) (atObj, bool) {
	nodes, _ := s.br.nodes()
	switch p {
	case atRootPath:
		return atObj{kind: atRoot, count: len(nodes), all: nodes}, true
	case atWinPath:
		return atObj{kind: atWindow, count: len(nodes), all: nodes}, true
	}
	rest, ok := strings.CutPrefix(string(p), atPrefix+"/n")
	if !ok {
		return atObj{}, false
	}
	i, err := strconv.Atoi(rest)
	if err != nil || i < 0 || i >= len(nodes) {
		return atObj{}, false
	}
	return atObj{kind: atNode, idx: i, n: nodes[i], count: len(nodes), all: nodes}, true
}

func nodePath(i int) dbus.ObjectPath { return dbus.ObjectPath(atPrefix + "/n" + strconv.Itoa(i)) }

func (s *atspi) with(m dbus.Message) (atObj, *dbus.Error) {
	o, ok := s.resolve(pathOf(m))
	if !ok {
		return o, atErr()
	}
	return o, nil
}

func (o atObj) role() uint32 {
	switch o.kind {
	case atRoot:
		return atRoleApplication
	case atWindow:
		return atRoleFrame
	}
	if r, ok := atRoleOf[o.n.Role]; ok {
		return r
	}
	return atRoleUnknown
}

func (o atObj) textual() bool {
	return o.kind == atNode && (o.n.Role == RoleEdit || o.n.Role == RoleText)
}

// ranged says o is a number in a range, read through the Value interface.
func (o atObj) ranged() bool {
	return o.kind == atNode && (o.n.Role == RoleSlider || o.n.Role == RoleProgress)
}

// number is a ranged node's value; a progress bar's ends in a percent sign.
func number(n Node) float64 {
	v, _ := strconv.ParseFloat(strings.TrimSuffix(n.Value, "%"), 64)
	return v
}

// text is what the Text interface reads: a field's or region's value, else
// the label.
func (o atObj) text() string {
	if o.n.Value != "" || o.n.Role == RoleEdit {
		return o.n.Value
	}
	return o.n.Name
}

func (o atObj) states() []uint32 {
	var set uint64
	add := func(b uint) { set |= 1 << b }
	add(atStateVisible)
	add(atStateShowing)
	if o.kind != atNode {
		add(atStateEnabled)
		add(atStateSensitive)
		if o.kind == atWindow {
			add(atStateActive)
		}
		return []uint32{uint32(set), uint32(set >> 32)}
	}
	n := o.n
	if !n.Disabled {
		add(atStateEnabled)
		add(atStateSensitive)
		if n.Role != RoleText && n.Role != RoleProgress && n.Role != RoleAlert && !n.Role.isContainer() {
			add(atStateFocusable)
		}
	}
	if n.Focused {
		add(atStateFocused)
	}
	if n.Checked {
		add(atStateChecked)
	}
	if n.Role == RoleListItem || n.Role == RoleTab {
		add(atStateSelectable)
	}
	if n.Selected {
		add(atStateSelected)
	}
	if n.Expandable {
		add(atStateExpandable)
		if n.Expanded {
			add(atStateExpanded)
		} else {
			add(atStateCollapsed)
		}
	}
	if n.Role == RoleEdit {
		if n.multiline {
			add(atStateMultiLine)
		} else {
			add(atStateSingleLine)
		}
		if !n.Disabled {
			add(atStateEditable)
		}
	}
	return []uint32{uint32(set), uint32(set >> 32)}
}

func (o atObj) interfaces() []string {
	out := []string{atAccessible, atComponent}
	if o.kind == atRoot {
		out = append(out, atApplication)
	}
	if o.kind == atNode && o.n.Invoke != nil {
		out = append(out, atAction)
	}
	if o.textual() {
		out = append(out, atText)
	}
	if o.ranged() {
		out = append(out, atValue)
	}
	return out
}

func (o atObj) label(title string) string {
	if o.kind == atNode {
		return o.n.Name
	}
	return title
}

func (s *atspi) childRefs(o atObj) []atRef {
	me := s.name()
	switch o.kind {
	case atRoot:
		return []atRef{{me, atWinPath}}
	case atWindow:
		return kidRefs(me, o.all, 0)
	}
	return kidRefs(me, o.all, o.idx+1)
}

// kidRefs are the nodes whose container is up (0 is the window).
func kidRefs(me string, nodes []Node, up int) []atRef {
	out := []atRef{}
	for i, n := range nodes {
		if n.up == up {
			out = append(out, atRef{me, nodePath(i)})
		}
	}
	return out
}

func (s *atspi) parentRef(o atObj) atRef {
	switch o.kind {
	case atNode:
		if o.n.up > 0 {
			return atRef{s.name(), nodePath(o.n.up - 1)}
		}
		return atRef{s.name(), atWinPath}
	case atWindow:
		return atRef{s.name(), atRootPath}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.parent
}

func (s *atspi) getChildAtIndex(m dbus.Message, i int32) (atRef, *dbus.Error) {
	o, e := s.with(m)
	if e != nil {
		return atRef{}, e
	}
	c := s.childRefs(o)
	if i < 0 || int(i) >= len(c) {
		return atRef{}, dbus.NewError("org.freedesktop.DBus.Error.InvalidArgs", nil)
	}
	return c[i], nil
}

func (s *atspi) getChildren(m dbus.Message) ([]atRef, *dbus.Error) {
	o, e := s.with(m)
	if e != nil {
		return nil, e
	}
	return s.childRefs(o), nil
}

func (s *atspi) getIndexInParent(m dbus.Message) (int32, *dbus.Error) {
	o, e := s.with(m)
	if e != nil {
		return 0, e
	}
	if o.kind == atNode {
		var at int32
		for _, n := range o.all[:o.idx] {
			if n.up == o.n.up {
				at++
			}
		}
		return at, nil
	}
	return 0, nil
}

func (s *atspi) getRole(m dbus.Message) (uint32, *dbus.Error) {
	o, e := s.with(m)
	if e != nil {
		return 0, e
	}
	return o.role(), nil
}

func (s *atspi) roleName(m dbus.Message) (string, *dbus.Error) {
	o, e := s.with(m)
	if e != nil {
		return "", e
	}
	return atRoleName[o.role()], nil
}

func (s *atspi) getState(m dbus.Message) ([]uint32, *dbus.Error) {
	o, e := s.with(m)
	if e != nil {
		return nil, e
	}
	return o.states(), nil
}

func (s *atspi) getAttributes(m dbus.Message) (map[string]string, *dbus.Error) {
	o, e := s.with(m)
	if e != nil {
		return nil, e
	}
	out := map[string]string{"toolkit": "DemiGlass"}
	if o.kind == atNode {
		out["id"] = uiaID(o.n, o.idx)
		if o.n.Of > 0 {
			out["posinset"], out["setsize"] = strconv.Itoa(o.n.Pos), strconv.Itoa(o.n.Of)
		}
	}
	return out, nil
}

func (s *atspi) getInterfaces(m dbus.Message) ([]string, *dbus.Error) {
	o, e := s.with(m)
	if e != nil {
		return nil, e
	}
	return o.interfaces(), nil
}

// --- Component ---

func (s *atspi) contains(m dbus.Message, x, y int32, _ uint32) (bool, *dbus.Error) {
	o, e := s.with(m)
	if e != nil {
		return false, e
	}
	r := o.n.R
	return o.kind == atNode && x >= r.X && y >= r.Y && x < r.X+r.W && y < r.Y+r.H, nil
}

func (s *atspi) accessibleAtPoint(m dbus.Message, x, y int32, _ uint32) (atRef, *dbus.Error) {
	o, e := s.with(m)
	if e != nil {
		return atRef{}, e
	}
	if o.kind == atNode {
		return atRef{}, nil
	}
	nodes, _ := s.br.nodes()
	if i := hitNode(nodes, x, y); i >= 0 {
		return atRef{s.name(), nodePath(i)}, nil
	}
	return atRef{}, nil
}

func (s *atspi) getExtents(m dbus.Message, _ uint32) (int32, int32, int32, int32, *dbus.Error) {
	o, e := s.with(m)
	if e != nil {
		return 0, 0, 0, 0, e
	}
	r := o.n.R
	return r.X, r.Y, r.W, r.H, nil
}

func (s *atspi) getPosition(m dbus.Message, _ uint32) (int32, int32, *dbus.Error) {
	x, y, _, _, e := s.getExtents(m, 0)
	return x, y, e
}

func (s *atspi) getSize(m dbus.Message) (int32, int32, *dbus.Error) {
	_, _, w, h, e := s.getExtents(m, 0)
	return w, h, e
}

// --- Action ---

func (s *atspi) nActions(m dbus.Message) (int32, *dbus.Error) {
	o, e := s.with(m)
	if e != nil {
		return 0, e
	}
	if o.n.Invoke != nil {
		return 1, nil
	}
	return 0, nil
}

func (s *atspi) actionName(m dbus.Message, i int32) (string, *dbus.Error) {
	o, e := s.with(m)
	if e != nil {
		return "", e
	}
	if i != 0 || o.n.Invoke == nil {
		return "", nil
	}
	return "click", nil
}

func (s *atspi) getActions(m dbus.Message) ([]atAct, *dbus.Error) {
	o, e := s.with(m)
	if e != nil {
		return nil, e
	}
	if o.n.Invoke == nil {
		return []atAct{}, nil
	}
	return []atAct{{Name: "click"}}, nil
}

func (s *atspi) doAction(m dbus.Message, i int32) (bool, *dbus.Error) {
	o, e := s.with(m)
	if e != nil {
		return false, e
	}
	if i != 0 || o.n.Invoke == nil {
		return false, nil
	}
	s.br.post(o.n.Invoke)
	return true, nil
}

// --- Text ---

func (s *atspi) getText(m dbus.Message, from, to int32) (string, *dbus.Error) {
	o, e := s.with(m)
	if e != nil {
		return "", e
	}
	r := []rune(o.text())
	if to < 0 || int(to) > len(r) {
		to = int32(len(r))
	}
	if from < 0 || from > to {
		from = 0
	}
	return string(r[from:to]), nil
}

func (s *atspi) charCount(m dbus.Message) (int32, *dbus.Error) {
	o, e := s.with(m)
	if e != nil {
		return 0, e
	}
	return int32(len([]rune(o.text()))), nil
}

func (s *atspi) caretOffset(m dbus.Message) (int32, *dbus.Error) {
	o, e := s.with(m)
	if e != nil {
		return 0, e
	}
	return int32(o.n.caret), nil
}

func (s *atspi) charAt(m dbus.Message, at int32) (int32, *dbus.Error) {
	o, e := s.with(m)
	if e != nil {
		return 0, e
	}
	if r := []rune(o.text()); at >= 0 && int(at) < len(r) {
		return r[at], nil
	}
	return 0, nil
}

// around answers a request for the unit of text at an offset.
func (s *atspi) around(m dbus.Message, at int32, unit textUnit) (string, int32, int32, *dbus.Error) {
	o, e := s.with(m)
	if e != nil {
		return "", 0, 0, e
	}
	str, from, to := textAround([]rune(o.text()), int(at), unit)
	return str, int32(from), int32(to), nil
}

// stringAt takes a granularity: character, word, sentence, line, paragraph.
// Sentences are not found; they read as lines.
func (s *atspi) stringAt(m dbus.Message, at int32, granularity uint32) (string, int32, int32, *dbus.Error) {
	return s.around(m, at, [...]textUnit{unitChar, unitWord, unitLine, unitLine, unitLine}[min(granularity, 4)])
}

// textAt is the older form, by boundary: character, then the start and end of
// a word, of a sentence and of a line.
func (s *atspi) textAt(m dbus.Message, at int32, boundary uint32) (string, int32, int32, *dbus.Error) {
	unit := unitLine
	switch boundary {
	case 0:
		unit = unitChar
	case 1, 2:
		unit = unitWord
	}
	return s.around(m, at, unit)
}

func (s *atspi) nSelections(m dbus.Message) (int32, *dbus.Error) {
	o, e := s.with(m)
	if e != nil || o.n.from == o.n.to {
		return 0, e
	}
	return 1, nil
}

func (s *atspi) getSelection(m dbus.Message, i int32) (int32, int32, *dbus.Error) {
	o, e := s.with(m)
	if e != nil || i != 0 || o.n.from == o.n.to {
		return 0, 0, e
	}
	return int32(o.n.from), int32(o.n.to), nil
}

// --- Properties ---

func (s *atspi) propsOf(o atObj, iface string) map[string]dbus.Variant {
	v := dbus.MakeVariant
	switch iface {
	case atAccessible:
		return map[string]dbus.Variant{
			"Name": v(o.label(s.title)), "Description": v(o.n.Describe), "Parent": v(s.parentRef(o)),
			"ChildCount": v(int32(len(s.childRefs(o)))), "Locale": v(""), "AccessibleId": v(""), "HelpText": v(o.n.Describe),
		}
	case atApplication:
		if o.kind == atRoot {
			return map[string]dbus.Variant{"ToolkitName": v("DemiGlass"), "Version": v("1"), "AtspiVersion": v("2.1"), "Id": v(int32(0))}
		}
	case atAction:
		n := int32(0)
		if o.n.Invoke != nil {
			n = 1
		}
		return map[string]dbus.Variant{"NActions": v(n)}
	case atValue:
		if o.ranged() {
			return map[string]dbus.Variant{
				"MinimumValue": v(o.n.Min), "MaximumValue": v(o.n.Max), "MinimumIncrement": v(float64(0)),
				"CurrentValue": v(number(o.n)), "Text": v(o.n.Value),
			}
		}
	case atText:
		return map[string]dbus.Variant{"CharacterCount": v(int32(len([]rune(o.text())))), "CaretOffset": v(int32(o.n.caret))}
	}
	return nil
}

func (s *atspi) propGet(m dbus.Message, iface, name string) (dbus.Variant, *dbus.Error) {
	o, e := s.with(m)
	if e != nil {
		return dbus.Variant{}, e
	}
	if v, ok := s.propsOf(o, iface)[name]; ok {
		return v, nil
	}
	return dbus.Variant{}, dbus.NewError("org.freedesktop.DBus.Error.UnknownProperty", nil)
}

func (s *atspi) propGetAll(m dbus.Message, iface string) (map[string]dbus.Variant, *dbus.Error) {
	o, e := s.with(m)
	if e != nil {
		return nil, e
	}
	p := s.propsOf(o, iface)
	if p == nil {
		p = map[string]dbus.Variant{}
	}
	return p, nil
}

// propSet takes a new value for a range; anything else is left as it is.
func (s *atspi) propSet(m dbus.Message, iface, name string, v dbus.Variant) *dbus.Error {
	o, e := s.with(m)
	if e != nil {
		return e
	}
	if x, ok := v.Value().(float64); ok && iface == atValue && name == "CurrentValue" && o.n.set != nil && !math.IsNaN(x) {
		s.br.post(func() { o.n.set(x) })
	}
	return nil
}

func (s *atspi) grabFocus(m dbus.Message) (bool, *dbus.Error) {
	o, e := s.with(m)
	if e != nil {
		return false, e
	}
	return s.br.grab(o.n), nil
}

// --- Events ---

// emit sends member of iface from path: (kind, detail1, detail2, data, props).
func (s *atspi) emit(path dbus.ObjectPath, iface, member, kind string, d1, d2 int32, data dbus.Variant) {
	_ = s.conn.Emit(path, iface+"."+member, kind, d1, d2, data, map[string]dbus.Variant{})
}

// focused tells clients node i took the focus (UI thread).
func (s *atspi) focused(i int) {
	p := nodePath(i)
	zero := dbus.MakeVariant(int32(0))
	s.emit(p, atEventObject, "StateChanged", "focused", 1, 0, zero)
	s.emit(p, atEventFocus, "Focus", "", 0, 0, zero)
}

// restructured tells clients which children came and went. A path is a place
// in the frame, so a place another widget took is removed and added again.
func (s *atspi) restructured(old, now []Node) {
	child := func(nodes []Node, i int, kind string) {
		parent, up, at := atWinPath, nodes[i].up, int32(0)
		if up > 0 {
			parent = nodePath(up - 1)
		}
		for _, n := range nodes[:i] {
			if n.up == up {
				at++
			}
		}
		s.emit(parent, atEventObject, "ChildrenChanged", kind, at, 0, dbus.MakeVariant(atRef{s.name(), nodePath(i)}))
	}
	for i := len(old) - 1; i >= 0; i-- { // from the end, so indices stay true
		if i >= len(now) || !sameObject(old[i], now[i]) {
			child(old, i, "remove")
		}
	}
	var replaced []a11yChange
	for i, n := range now {
		if i < len(old) {
			o := old[i]
			if sameObject(o, n) {
				continue
			}
			// The client still holds what the old widget was.
			s.emit(nodePath(i), atEventObject, "PropertyChange", "accessible-role", 0, 0,
				dbus.MakeVariant(atObj{kind: atNode, n: n}.role()))
			replaced = append(replaced, a11yChange{i, compare(o, n), o, n})
		}
		child(now, i, "add")
	}
	s.changed(replaced)
}

// changed tells clients what differs from the last frame (UI thread).
func (s *atspi) changed(cs []a11yChange) {
	zero := dbus.MakeVariant(int32(0))
	for _, c := range cs {
		p := nodePath(c.i)
		state := func(name string, on bool) {
			d := int32(0)
			if on {
				d = 1
			}
			s.emit(p, atEventObject, "StateChanged", name, d, 0, zero)
		}
		was, now := atObj{kind: atNode, n: c.old}, atObj{kind: atNode, n: c.now}
		if c.what&axName != 0 {
			s.emit(p, atEventObject, "PropertyChange", "accessible-name", 0, 0, dbus.MakeVariant(c.now.Name))
		}
		if c.what&axValue != 0 && now.ranged() {
			s.emit(p, atEventObject, "PropertyChange", "accessible-value", 0, 0, dbus.MakeVariant(number(c.now)))
		}
		if now.textual() {
			pos, del, ins := textEdit(was.text(), now.text())
			if del != "" {
				s.emit(p, atEventObject, "TextChanged", "delete", int32(pos), int32(len([]rune(del))), dbus.MakeVariant(del))
			}
			if ins != "" {
				s.emit(p, atEventObject, "TextChanged", "insert", int32(pos), int32(len([]rune(ins))), dbus.MakeVariant(ins))
			}
		}
		// After the text, so a reader finds the offset in what it now holds.
		if c.what&axCaret != 0 {
			s.emit(p, atEventObject, "TextCaretMoved", "", int32(c.now.caret), 0, zero)
		}
		if c.what&axSelection != 0 {
			s.emit(p, atEventObject, "TextSelectionChanged", "", 0, 0, zero)
		}
		if c.what&axChecked != 0 {
			state("checked", c.now.Checked)
		}
		if c.what&axSelected != 0 {
			state("selected", c.now.Selected)
		}
		if c.what&axExpanded != 0 {
			state("expanded", c.now.Expanded)
		}
		if c.what&axEnabled != 0 {
			state("enabled", !c.now.Disabled)
			state("sensitive", !c.now.Disabled)
		}
	}
}

// announce has a screen reader speak text (UI thread).
func (s *atspi) announce(text string) {
	s.emit(atWinPath, atEventObject, "Announcement", "", 2, 0, dbus.MakeVariant(text))
}
