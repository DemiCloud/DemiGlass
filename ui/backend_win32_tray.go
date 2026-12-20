//go:build windows

package ui

import (
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	pShellNotifyIcon = shell32.NewProc("Shell_NotifyIconW")
	pCreatePopupMenu = user32.NewProc("CreatePopupMenu")
	pAppendMenu      = user32.NewProc("AppendMenuW")
	pTrackPopupMenu  = user32.NewProc("TrackPopupMenu")
	pDestroyMenu     = user32.NewProc("DestroyMenu")
	pGetCursorPos    = user32.NewProc("GetCursorPos")
)

const (
	nimAdd, nimModify, nimDelete                        = 0, 1, 2
	nifMessage, nifIcon, nifTip                         = 1, 2, 4
	mfString, mfGrayed, mfChecked, mfSeparator, mfPopup = 0, 1, 8, 0x800, 0x10
	tpmReturnCmd, tpmRightButton                        = 0x100, 2
	swHide                                              = 0
)

// notifyIconData is NOTIFYICONDATAW up to szTip, with the version 1 size the
// shell accepts.
type notifyIconData struct {
	size     uint32
	hwnd     uintptr
	id       uint32
	flags    uint32
	callback uint32
	icon     uintptr
	tip      [128]uint16
}

func (b *win32Backend) setTray(t *Tray, post func(func())) bool {
	h := b.hwnd.Load()
	if h == 0 {
		return false
	}
	nid := &notifyIconData{hwnd: h, id: 1}
	b.nidKeep = nid
	nid.size = uint32(unsafe.Sizeof(*nid))
	if t == nil || t.Icon == nil {
		if b.tray != nil {
			call(pShellNotifyIcon, nimDelete, uintptr(unsafe.Pointer(nid)))
		}
		b.tray = nil
		if b.trayIcon != 0 {
			call(pDestroyIcon, b.trayIcon)
			b.trayIcon = 0
		}
		return false
	}
	ic := b.makeIcon(t.Icon)
	if ic == 0 {
		return b.tray != nil
	}
	nid.flags, nid.callback, nid.icon = nifMessage|nifIcon|nifTip, wmTray, ic
	copy(nid.tip[:127], windows.StringToUTF16(t.Tooltip))
	op := uintptr(nimAdd)
	if b.tray != nil {
		op = nimModify
	}
	ok := call(pShellNotifyIcon, op, uintptr(unsafe.Pointer(nid))) != 0
	if b.trayIcon != 0 {
		call(pDestroyIcon, b.trayIcon)
	}
	b.trayIcon, b.trayPost = ic, post
	if ok {
		b.tray = t
	}
	return ok
}

func (b *win32Backend) hide() { call(pShowWindow, b.hwnd.Load(), swHide) }

// trayEvent handles the callback message: lp's low word is the mouse message.
func (b *win32Backend) trayEvent(lp uintptr) {
	t := b.tray
	if t == nil || b.trayPost == nil {
		return
	}
	switch lp & 0xFFFF {
	case wmLButtonUp:
		if t.OnClick != nil {
			b.trayPost(t.OnClick)
		}
	case wmRButtonUp:
		if len(t.Menu) > 0 {
			b.trayMenu(t.Menu)
		}
	}
}

// trayMenu shows items as a native popup at the pointer and posts the chosen
// item's Do. The window may be hidden, so the toolkit's own menus cannot serve.
func (b *win32Backend) trayMenu(items []MenuItem) {
	var flat []*MenuItem
	var build func(items []MenuItem) uintptr
	build = func(items []MenuItem) uintptr {
		m := call(pCreatePopupMenu)
		for i := range items {
			it := &items[i]
			switch {
			case it.Separator:
				call(pAppendMenu, m, mfSeparator, 0, 0)
			case len(it.Sub) > 0:
				call(pAppendMenu, m, mfPopup, build(it.Sub), utf16p(it.Label))
			default:
				flat = append(flat, it)
				fl := uintptr(mfString)
				if it.Disabled {
					fl |= mfGrayed
				}
				if it.Checked || (it.CheckedFn != nil && it.CheckedFn()) {
					fl |= mfChecked
				}
				label := it.Label
				if it.Shortcut != "" {
					label += "\t" + it.Shortcut
				}
				call(pAppendMenu, m, fl, uintptr(len(flat)), utf16p(label))
			}
		}
		return m
	}
	m := build(items)
	defer call(pDestroyMenu, m)
	var pt [2]int32
	call(pGetCursorPos, uintptr(unsafe.Pointer(&pt)))
	h := b.hwnd.Load()
	call(pSetForegroundWindow, h) // or the menu will not close on an outside click
	id := call(pTrackPopupMenu, m, tpmReturnCmd|tpmRightButton, uintptr(pt[0]), uintptr(pt[1]), 0, h, 0)
	if id > 0 && int(id) <= len(flat) && flat[id-1].Do != nil {
		b.trayPost(flat[id-1].Do)
	}
}
