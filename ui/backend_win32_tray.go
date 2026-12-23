//go:build windows

package ui

import (
	"time"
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
	pLoadIcon        = user32.NewProc("LoadIconW")
)

const (
	nimAdd, nimModify, nimDelete                        = 0, 1, 2
	nifMessage, nifIcon, nifTip, nifInfo                = 1, 2, 4, 0x10
	niifInfo, niifWarning                               = 1, 2
	ninBalloonTimeout, ninBalloonUserClick              = 0x404, 0x405
	idiApplication                                      = 32512
	mfString, mfGrayed, mfChecked, mfSeparator, mfPopup = 0, 1, 8, 0x800, 0x10
	tpmReturnCmd, tpmRightButton                        = 0x100, 2
	swHide                                              = 0
)

// notifyIconData is NOTIFYICONDATAW up to dwInfoFlags, the size that carries a
// balloon (a toast on Windows 10 and later).
type notifyIconData struct {
	size      uint32
	hwnd      uintptr
	id        uint32
	flags     uint32
	callback  uint32
	icon      uintptr
	tip       [128]uint16
	state     uint32
	stateMask uint32
	info      [256]uint16
	version   uint32
	infoTitle [64]uint16
	infoFlags uint32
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

// toastIcon is the id of the temporary icon a toast borrows when the app has
// no tray icon; the tray's own is 1.
const toastIcon = 2

// toastLife is how long the temporary icon stays if the shell never reports the
// toast gone.
const toastLife = 45 * time.Second

// notify raises a toast through the tray icon. Without one it adds a temporary
// icon, the window's own, and removes it once the toast is clicked or gone.
func (b *win32Backend) notify(n Notification, post func(func()), failed func()) bool {
	h := b.hwnd.Load()
	if h == 0 {
		return false
	}
	nid := &notifyIconData{hwnd: h, id: 1, flags: nifInfo, infoFlags: niifInfo}
	nid.size = uint32(unsafe.Sizeof(*nid))
	if n.Urgent {
		nid.infoFlags = niifWarning
	}
	copy(nid.info[:255], windows.StringToUTF16(n.Body))
	copy(nid.infoTitle[:63], windows.StringToUTF16(n.Title))
	b.nidKeep = nid
	if b.tray == nil {
		nid.id, nid.flags, nid.callback = toastIcon, nid.flags|nifMessage|nifIcon, wmTray
		if nid.icon = b.hicon; nid.icon == 0 {
			nid.icon = call(pLoadIcon, 0, idiApplication)
		}
		op := uintptr(nimAdd)
		if b.toastTmp {
			op = nimModify
		}
		if call(pShellNotifyIcon, op, uintptr(unsafe.Pointer(nid))) == 0 {
			return false
		}
		b.toastTmp = true
		b.toastGen++
		gen := b.toastGen
		time.AfterFunc(toastLife, func() { post(func() { b.dropToastIcon(gen) }) })
	} else if call(pShellNotifyIcon, nimModify, uintptr(unsafe.Pointer(nid))) == 0 {
		return false
	}
	b.toastClick = n.OnClick
	if b.trayPost == nil {
		b.trayPost = post
	}
	return true
}

// dropToastIcon removes the temporary icon; gen, when not 0, is the toast it
// was armed for, so a newer toast keeps its icon.
func (b *win32Backend) dropToastIcon(gen int) {
	if !b.toastTmp || (gen != 0 && gen != b.toastGen) {
		return
	}
	nid := &notifyIconData{hwnd: b.hwnd.Load(), id: toastIcon}
	nid.size = uint32(unsafe.Sizeof(*nid))
	b.nidKeep = nid
	call(pShellNotifyIcon, nimDelete, uintptr(unsafe.Pointer(nid)))
	b.toastTmp = false
}

func (b *win32Backend) hide() { call(pShowWindow, b.hwnd.Load(), swHide) }

// trayEvent handles the callback message: wp is the icon's id and lp's low
// word the mouse or balloon message.
func (b *win32Backend) trayEvent(wp, lp uintptr) {
	if wp == toastIcon {
		switch lp & 0xFFFF {
		case ninBalloonUserClick:
			if f, post := b.toastClick, b.trayPost; f != nil && post != nil {
				post(f)
			}
			b.dropToastIcon(0)
		case ninBalloonTimeout:
			b.dropToastIcon(0)
		}
		return
	}
	t := b.tray
	if t == nil || b.trayPost == nil {
		return
	}
	switch lp & 0xFFFF {
	case ninBalloonUserClick:
		if f := b.toastClick; f != nil {
			b.trayPost(f)
		}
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
