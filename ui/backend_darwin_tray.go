//go:build darwin

package ui

import (
	"bytes"
	"image/png"
	"sync"
	"unsafe"

	"github.com/ebitengine/purego/objc"
)

// cocoaTray is the menu-bar icon: an NSStatusItem whose button and menu items
// call back into one small Objective-C target class. Untested here (macOS only).
type cocoaTray struct {
	item, target objc.ID
	t            *Tray
	post         func(func())
	flat         []*MenuItem // menu item tags index this
	mu           sync.Mutex
}

var (
	trayClassOnce sync.Once
	trayClass     objc.Class
	trayOwner     *cocoa // the target class's methods find their state here
)

const (
	nsStatusLength    = -1.0 // NSVariableStatusItemLength
	nsRightMouseUpMsk = 1 << nsRightMouseUp
	nsLeftMouseUpMsk  = 1 << nsLeftMouseUp
	menuBarIcon       = 18.0
)

func (d *cocoa) trayTarget() objc.ID {
	trayClassOnce.Do(func() {
		trayOwner = d
		trayClass, _ = objc.RegisterClass("DemiGlassTray", objc.GetClass("NSObject"), nil, nil, []objc.MethodDef{
			{Cmd: objc.RegisterName("click:"), Fn: func(self objc.ID, _ objc.SEL, sender objc.ID) { trayOwner.trayClick() }},
			{Cmd: objc.RegisterName("pick:"), Fn: func(self objc.ID, _ objc.SEL, sender objc.ID) { trayOwner.trayPick(sender) }},
		})
	})
	if trayClass == 0 {
		return 0
	}
	return d.send(d.send(objc.ID(trayClass), "alloc"), "init")
}

func (d *cocoa) setTray(t *Tray, post func(func())) bool {
	tr := &d.tr
	if t == nil || t.Icon == nil {
		d.removeTray()
		return false
	}
	var buf bytes.Buffer
	if png.Encode(&buf, t.Icon) != nil || buf.Len() == 0 {
		return false
	}
	if tr.item == 0 {
		tr.target = d.trayTarget()
		if tr.target == 0 {
			return false
		}
		bar := d.send(d.class("NSStatusBar"), "systemStatusBar")
		tr.item = d.send(bar, "statusItemWithLength:", nsStatusLength)
		if tr.item == 0 {
			return false
		}
		d.send(tr.item, "retain")
		btn := d.send(tr.item, "button")
		d.send(btn, "setTarget:", tr.target)
		d.send(btn, "setAction:", d.sel("click:"))
		d.send(btn, "sendActionOn:", uint(nsLeftMouseUpMsk|nsRightMouseUpMsk))
	}
	tr.mu.Lock()
	tr.t, tr.post = t, post
	tr.mu.Unlock()

	data := d.send(d.class("NSData"), "dataWithBytes:length:", unsafe.Pointer(&buf.Bytes()[0]), uint(buf.Len()))
	img := d.send(d.send(d.class("NSImage"), "alloc"), "initWithData:", data)
	if img != 0 {
		d.send(img, "setSize:", cgSize{menuBarIcon, menuBarIcon})
		d.send(d.send(tr.item, "button"), "setImage:", img)
		d.send(img, "release")
	}
	d.send(d.send(tr.item, "button"), "setToolTip:", d.str(t.Tooltip))
	return true
}

func (d *cocoa) removeTray() {
	tr := &d.tr
	if tr.item != 0 {
		d.send(d.send(d.class("NSStatusBar"), "systemStatusBar"), "removeStatusItem:", tr.item)
		d.send(tr.item, "release")
		tr.item = 0
	}
	if tr.target != 0 {
		d.send(tr.target, "release")
		tr.target = 0
	}
	tr.mu.Lock()
	tr.t, tr.flat = nil, nil
	tr.mu.Unlock()
}

// hide takes the window off the screen; the Dock icon and menu-bar icon stay.
func (d *cocoa) hide() {
	if d.win != 0 {
		d.send(d.win, "orderOut:", objc.ID(0))
		d.shown = false
	}
}

// trayClick runs on the AppKit thread when the status button is released.
func (d *cocoa) trayClick() {
	tr := &d.tr
	tr.mu.Lock()
	t, post := tr.t, tr.post
	tr.mu.Unlock()
	if t == nil {
		return
	}
	ev := d.send(d.app, "currentEvent")
	right := ev != 0 && objc.Send[uint](ev, d.sel("type")) == nsRightMouseUp
	if (right || t.OnClick == nil) && len(t.Menu) > 0 {
		d.trayMenu(t)
		return
	}
	if t.OnClick != nil && post != nil {
		post(t.OnClick)
	}
}

func (d *cocoa) trayMenu(t *Tray) {
	tr := &d.tr
	tr.mu.Lock()
	tr.flat = tr.flat[:0]
	tr.mu.Unlock()
	menu := d.buildMenu(t.Menu)
	d.send(tr.item, "popUpStatusItemMenu:", menu) // deprecated, but the one call that keeps our own click handler
	d.send(menu, "release")
}

func (d *cocoa) buildMenu(items []MenuItem) objc.ID {
	tr := &d.tr
	menu := d.send(d.send(d.class("NSMenu"), "alloc"), "init")
	d.send(menu, "setAutoenablesItems:", false)
	for i := range items {
		it := &items[i]
		if it.Separator {
			d.send(menu, "addItem:", d.send(d.class("NSMenuItem"), "separatorItem"))
			continue
		}
		mi := d.send(d.send(d.class("NSMenuItem"), "alloc"), "initWithTitle:action:keyEquivalent:",
			d.str(it.Label), d.sel("pick:"), d.str(""))
		tr.mu.Lock()
		tr.flat = append(tr.flat, it)
		tag := len(tr.flat)
		tr.mu.Unlock()
		d.send(mi, "setTag:", tag)
		d.send(mi, "setTarget:", tr.target)
		d.send(mi, "setEnabled:", !it.Disabled)
		if it.Checked || (it.CheckedFn != nil && it.CheckedFn()) {
			d.send(mi, "setState:", 1)
		}
		if len(it.Sub) > 0 {
			sub := d.buildMenu(it.Sub)
			d.send(mi, "setSubmenu:", sub)
			d.send(sub, "release")
		}
		d.send(menu, "addItem:", mi)
		d.send(mi, "release")
	}
	return menu
}

// trayPick runs the chosen item's Do on the toolkit's UI goroutine.
func (d *cocoa) trayPick(sender objc.ID) {
	tag := int(objc.Send[int](sender, d.sel("tag")))
	tr := &d.tr
	tr.mu.Lock()
	var do func()
	if tag >= 1 && tag <= len(tr.flat) {
		do = tr.flat[tag-1].Do
	}
	post := tr.post
	tr.mu.Unlock()
	if do != nil && post != nil {
		post(do)
	}
}
