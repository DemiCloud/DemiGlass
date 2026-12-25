//go:build darwin

package ui

// NSAccessibility for the Cocoa backend. The window's content view gets one
// NSAccessibilityElement per Node (a subclass that answers the press action),
// rebuilt when the frame's tree changes. Recording starts once VoiceOver is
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
	axOwner     *cocoa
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
		axOwner = d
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
		el := d.send(d.send(objc.ID(axClass), "alloc"), "init")
		elems[i] = el
		axIndex[el] = i
		role := axRoles[n.Role]
		if role == "" {
			role = "AXGroup"
		}
		d.send(el, "setAccessibilityRole:", d.str(role))
		d.send(el, "setAccessibilityLabel:", d.str(n.Name))
		if n.Describe != "" {
			d.send(el, "setAccessibilityHelp:", d.str(n.Describe))
		}
		switch {
		case n.Role == RoleCheckBox || n.Role == RoleSwitch || n.Role == RoleRadio:
			v := 0
			if n.Checked {
				v = 1
			}
			d.send(el, "setAccessibilityValue:", d.send(d.class("NSNumber"), "numberWithInt:", v))
		case n.Value != "":
			d.send(el, "setAccessibilityValue:", d.str(n.Value))
		}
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
		d.send(el, "release") // the array holds it now
	}
	axMu.Unlock()
	for i, el := range elems {
		if k := kids[i+1]; k != 0 {
			d.send(el, "setAccessibilityChildren:", k)
		}
	}
	if k := kids[0]; k != 0 {
		d.send(d.view, "setAccessibilityChildren:", k)
	}
	ax.elems = elems
}

// axFocus tells VoiceOver node i took the focus (UI thread).
func (d *cocoa) axFocus(i int) {
	ax := &d.ax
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
