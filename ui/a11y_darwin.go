//go:build darwin

package ui

// NSAccessibility for the Cocoa backend. The window's content view gets one
// NSAccessibilityElement per Node (a subclass that answers the press action),
// kept from frame to frame while the role at its index stays. Recording starts once VoiceOver is
// running. Like the rest of this backend it is exercised by testers on real
// Macs; the Linux dev machine can only cross-compile it.

import (
	"sync"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
)

var (
	axClassOnce sync.Once
	axClass     objc.Class
	axMu        sync.Mutex
	axIndex     = map[objc.ID]int{} // element -> node index in the current tree
)

// cocoaAX is the backend's accessibility state.
type cocoaAX struct {
	br       *a11yBridge
	seq      int
	on       bool
	elems    []objc.ID
	postNote func(el objc.ID, note objc.ID)
	postInfo func(el objc.ID, note objc.ID, info objc.ID)
	focusKey objc.ID // NSAccessibilityFocusedUIElementChangedNotification
	announce objc.ID // NSAccessibilityAnnouncementRequestedNotification
	annKey   objc.ID // NSAccessibilityAnnouncementKey

	roles      []Role  // the role each element was made for
	valueNote  objc.ID // NSAccessibilityValueChangedNotification
	titleNote  objc.ID // NSAccessibilityTitleChangedNotification
	selectNote objc.ID // NSAccessibilitySelectedChildrenChangedNotification
	openNote   objc.ID // NSAccessibilityRowExpandedNotification
	closeNote  objc.ID // NSAccessibilityRowCollapsedNotification
	textNote   objc.ID // NSAccessibilitySelectedTextChangedNotification
	layoutNote objc.ID // NSAccessibilityLayoutChangedNotification
}

var axRoles = map[Role]string{
	RoleText: "AXStaticText", RoleButton: "AXButton", RoleCheckBox: "AXCheckBox", RoleEdit: "AXTextField",
	RoleTab: "AXRadioButton", RoleListItem: "AXRow", RoleMenuItem: "AXMenuItem", RoleSlider: "AXSlider",
	RoleProgress: "AXProgressIndicator", RoleLink: "AXLink", RoleRadio: "AXRadioButton", RoleSwitch: "AXCheckBox",
	RoleColumnHeader: "AXStaticText", RoleCustom: "AXGroup", RoleSplitter: "AXSplitter", RoleAlert: "AXStaticText",
	RoleList: "AXList", RoleTabList: "AXTabGroup", RoleTable: "AXTable", RoleMenuBar: "AXMenuBar",
}

func (d *cocoa) axSym(lib uintptr, name string) objc.ID {
	p, err := purego.Dlsym(lib, name)
	if err != nil || p == 0 {
		return 0
	}
	return *(*objc.ID)(*(*unsafe.Pointer)(unsafe.Pointer(&p))) // the symbol is an NSString* variable
}

// axStart wires accessibility for the window (open, after the view exists).
func (d *cocoa) axStart() {
	br := d.opts.a11y
	if br == nil || d.view == 0 {
		return
	}
	lib, err := purego.Dlopen("/System/Library/Frameworks/AppKit.framework/AppKit", purego.RTLD_NOW|purego.RTLD_GLOBAL)
	if err != nil {
		return
	}
	axClassOnce.Do(func() {
		axClass, _ = objc.RegisterClass("DemiGlassAXElement", objc.GetClass("NSAccessibilityElement"), nil, nil, []objc.MethodDef{
			{Cmd: objc.RegisterName("accessibilityPerformPress"), Fn: func(self objc.ID, _ objc.SEL) bool {
				axMu.Lock()
				i, ok := axIndex[self]
				axMu.Unlock()
				if !ok {
					return false
				}
				nodes, _ := br.nodes()
				if i >= len(nodes) || nodes[i].Invoke == nil {
					return false
				}
				br.post(nodes[i].Invoke)
				return true
			}},
		})
	})
	if axClass == 0 {
		return
	}
	ax := &d.ax
	ax.br = br
	purego.RegisterLibFunc(&ax.postNote, lib, "NSAccessibilityPostNotification")
	purego.RegisterLibFunc(&ax.postInfo, lib, "NSAccessibilityPostNotificationWithUserInfo")
	ax.focusKey = d.axSym(lib, "NSAccessibilityFocusedUIElementChangedNotification")
	ax.announce = d.axSym(lib, "NSAccessibilityAnnouncementRequestedNotification")
	ax.annKey = d.axSym(lib, "NSAccessibilityAnnouncementKey")
	br.focus = d.axFocus
	br.alert = d.axAnnounce
	br.changed = d.axChanged
	br.restructure = d.axRestructured
	ax.valueNote = d.axSym(lib, "NSAccessibilityValueChangedNotification")
	ax.titleNote = d.axSym(lib, "NSAccessibilityTitleChangedNotification")
	ax.selectNote = d.axSym(lib, "NSAccessibilitySelectedChildrenChangedNotification")
	ax.openNote = d.axSym(lib, "NSAccessibilityRowExpandedNotification")
	ax.closeNote = d.axSym(lib, "NSAccessibilityRowCollapsedNotification")
	ax.textNote = d.axSym(lib, "NSAccessibilitySelectedTextChangedNotification")
	ax.layoutNote = d.axSym(lib, "NSAccessibilityLayoutChangedNotification")
}

// axPoll runs once per event-loop pass on the UI thread: it turns recording on
// when VoiceOver starts and rebuilds the element tree when the frame changed.
func (d *cocoa) axPoll() {
	ax := &d.ax
	if ax.br == nil {
		return
	}
	if !ax.on {
		ws := d.send(d.class("NSWorkspace"), "sharedWorkspace")
		if ws == 0 || !objc.Send[bool](ws, d.sel("isVoiceOverEnabled")) {
			return
		}
		ax.on = true
		ax.br.enable()
		return
	}
	d.axSync()
}

// axSync brings the elements up to the last frame.
func (d *cocoa) axSync() {
	ax := &d.ax
	nodes, seq := ax.br.nodes()
	if seq == ax.seq || nodes == nil {
		return
	}
	ax.seq = seq
	d.axRebuild(nodes)
}

func (d *cocoa) axRebuild(nodes []Node) {
	ax := &d.ax
	_, h := d.contentSize()
	scale := 1.0 // nodes are in window units (points), as the events are
	arr := d.send(d.class("NSMutableArray"), "arrayWithCapacity:", uint(len(nodes)))
	kids := map[int]objc.ID{} // container (1+index, 0 the window) to its children
	elems := make([]objc.ID, len(nodes))
	axMu.Lock()
	axIndex = make(map[objc.ID]int, len(nodes))
	for i, n := range nodes {
		// The same element for the same index, so VoiceOver keeps its place
		// and hears changes to it. We hold the reference from alloc.
		var el objc.ID
		if i < len(ax.elems) && ax.roles[i] == n.Role {
			el = ax.elems[i]
		} else {
			el = d.send(d.send(objc.ID(axClass), "alloc"), "init")
		}
		elems[i] = el
		axIndex[el] = i
		role := axRoles[n.Role]
		if role == "" {
			role = "AXGroup"
		}
		if n.multiline {
			role = "AXTextArea"
		}
		d.send(el, "setAccessibilityRole:", d.str(role))
		d.send(el, "setAccessibilityLabel:", d.str(n.Name))
		var help objc.ID
		if n.Describe != "" {
			help = d.str(n.Describe)
		}
		d.send(el, "setAccessibilityHelp:", help)
		switch {
		case n.Role == RoleCheckBox || n.Role == RoleSwitch || n.Role == RoleRadio:
			v := 0
			if n.Checked {
				v = 1
			}
			d.send(el, "setAccessibilityValue:", d.send(d.class("NSNumber"), "numberWithInt:", v))
		case n.Value != "":
			d.send(el, "setAccessibilityValue:", d.str(n.Value))
		default:
			d.send(el, "setAccessibilityValue:", objc.ID(0))
		}
		// VoiceOver reads the caret and selection from these (UTF-16 units).
		if n.text {
			loc, sel := utf16Span(n.Value, n.from, n.to)
			all, _ := utf16Span(n.Value, len(n.Value), len(n.Value))
			line := lineOf(n.Value, n.caret)
			d.send(el, "setAccessibilityNumberOfCharacters:", all)
			d.send(el, "setAccessibilityVisibleCharacterRange:", nsRange{0, uint(all)})
			d.send(el, "setAccessibilitySelectedTextRange:", nsRange{uint(loc), uint(sel)})
			d.send(el, "setAccessibilitySelectedText:", d.str(selectedText(n.Value, n.from, n.to)))
			d.send(el, "setAccessibilityInsertionPointLineNumber:", line)
		}
		d.send(el, "setAccessibilitySelected:", n.Selected)
		d.send(el, "setAccessibilityExpanded:", n.Expanded)
		d.send(el, "setAccessibilityEnabled:", !n.Disabled)
		d.send(el, "setAccessibilityFocused:", n.Focused)
		parent, ph, px, py := d.view, h, 0.0, 0.0
		if n.up > 0 {
			parent = elems[n.up-1]
			p := nodes[n.up-1].R
			ph, px, py = float64(p.H)*scale, float64(p.X)*scale, float64(p.Y)*scale
		}
		d.send(el, "setAccessibilityParent:", parent)
		r := n.R // top-down window units to AppKit's bottom-up frame in the parent
		d.send(el, "setAccessibilityFrameInParentSpace:", cgRect{
			X: float64(r.X)*scale - px, Y: ph - (float64(r.Y)*scale - py) - float64(r.H)*scale, W: float64(r.W) * scale, H: float64(r.H) * scale,
		})
		if kids[n.up] == 0 {
			kids[n.up] = d.send(d.class("NSMutableArray"), "arrayWithCapacity:", uint(len(nodes)))
		}
		d.send(kids[n.up], "addObject:", el)
		d.send(arr, "addObject:", el)
	}
	axMu.Unlock()
	for i, el := range elems {
		d.send(el, "setAccessibilityChildren:", kids[i+1])
	}
	d.send(d.view, "setAccessibilityChildren:", kids[0])
	for i, el := range ax.elems {
		if i >= len(elems) || elems[i] != el {
			d.send(el, "release")
		}
	}
	ax.elems = elems
	ax.roles = ax.roles[:0]
	for _, n := range nodes {
		ax.roles = append(ax.roles, n.Role)
	}
}

// axRestructured tells VoiceOver elements came or went (UI thread).
func (d *cocoa) axRestructured(_, _ []Node) {
	ax := &d.ax
	if ax.postNote == nil || ax.layoutNote == 0 {
		return
	}
	d.axSync()
	ax.postNote(d.view, ax.layoutNote)
}

// axChanged tells VoiceOver what differs from the last frame (UI thread).
func (d *cocoa) axChanged(cs []a11yChange) {
	ax := &d.ax
	if ax.postNote == nil {
		return
	}
	d.axSync()
	post := func(el, note objc.ID) {
		if el != 0 && note != 0 {
			ax.postNote(el, note)
		}
	}
	for _, c := range cs {
		if c.i >= len(ax.elems) {
			continue
		}
		el := ax.elems[c.i]
		if c.what&axName != 0 {
			post(el, ax.titleNote)
		}
		if c.what&(axValue|axChecked) != 0 {
			post(el, ax.valueNote)
		}
		if c.what&(axCaret|axSelection) != 0 {
			post(el, ax.textNote)
		}
		if c.what&axSelected != 0 && c.now.Selected {
			parent := d.view
			if c.now.up > 0 {
				parent = ax.elems[c.now.up-1]
			}
			post(parent, ax.selectNote)
		}
		if c.what&axExpanded != 0 {
			if c.now.Expanded {
				post(el, ax.openNote)
			} else {
				post(el, ax.closeNote)
			}
		}
	}
}

// axFocus tells VoiceOver node i took the focus (UI thread).
func (d *cocoa) axFocus(i int) {
	ax := &d.ax
	d.axSync()
	if i < 0 || i >= len(ax.elems) || ax.postNote == nil || ax.focusKey == 0 {
		return
	}
	ax.postNote(ax.elems[i], ax.focusKey)
}

// axAnnounce has VoiceOver speak text (UI thread).
func (d *cocoa) axAnnounce(text string) {
	ax := &d.ax
	if ax.postInfo == nil || ax.announce == 0 || ax.annKey == 0 {
		return
	}
	info := d.send(d.class("NSDictionary"), "dictionaryWithObject:forKey:", d.str(text), ax.annKey)
	ax.postInfo(d.app, ax.announce, info)
}
