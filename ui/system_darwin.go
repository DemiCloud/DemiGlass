//go:build darwin

package ui

import (
	"sync"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
)

// systemDark reports whether macOS is in dark mode: the global default
// AppleInterfaceStyle is "Dark" then, and unset in light mode. It is read
// each time the app applies the system theme; watchSystem reports changes.
func systemDark() (dark, ok bool) {
	if _, err := purego.Dlopen("/System/Library/Frameworks/Foundation.framework/Foundation", purego.RTLD_NOW|purego.RTLD_GLOBAL); err != nil {
		return false, false
	}
	defaults := objc.ID(objc.GetClass("NSUserDefaults"))
	if defaults == 0 {
		return false, false
	}
	defaults = defaults.Send(objc.RegisterName("standardUserDefaults"))
	defaults.Send(objc.RegisterName("synchronize")) // don't read a value cached from before the change
	key := objc.ID(objc.GetClass("NSString")).Send(objc.RegisterName("stringWithUTF8String:"), "AppleInterfaceStyle")
	s := defaults.Send(objc.RegisterName("stringForKey:"), key)
	if s == 0 {
		return false, true // light
	}
	p := objc.Send[uintptr](s, objc.RegisterName("UTF8String"))
	if p == 0 {
		return false, false
	}
	ptr := *(*unsafe.Pointer)(unsafe.Pointer(&p))
	n := 0
	for *(*byte)(unsafe.Add(ptr, n)) != 0 {
		n++
	}
	return string(unsafe.Slice((*byte)(ptr), n)) == "Dark", true
}

// systemTextScale is the OS text size as a multiplier; 1 where there is none.
func systemTextScale() float64 { return 1 }

// systemHighContrast reports whether the "Increase contrast" accessibility
// setting is on: NSWorkspace.accessibilityDisplayShouldIncreaseContrast.
func systemHighContrast() bool {
	if _, err := purego.Dlopen("/System/Library/Frameworks/AppKit.framework/AppKit", purego.RTLD_NOW|purego.RTLD_GLOBAL); err != nil {
		return false
	}
	ws := objc.ID(objc.GetClass("NSWorkspace"))
	if ws == 0 {
		return false
	}
	ws = ws.Send(objc.RegisterName("sharedWorkspace"))
	sel := objc.RegisterName("accessibilityDisplayShouldIncreaseContrast")
	if ws == 0 || !objc.Send[bool](ws, objc.RegisterName("respondsToSelector:"), sel) {
		return false // before macOS 10.10
	}
	return objc.Send[bool](ws, sel)
}

var (
	watchMu  sync.Mutex
	watchFns []func()
	watchCls objc.Class
)

// watchSystem calls f whenever the OS appearance changes: macOS posts
// AppleInterfaceThemeChangedNotification to the distributed notification
// center, which delivers it on the run loop of the thread that subscribed
// (the UI thread, when this is called from FollowSystem).
func watchSystem(f func()) {
	watchMu.Lock()
	defer watchMu.Unlock()
	watchFns = append(watchFns, f)
	if watchCls != 0 {
		return
	}
	if _, err := purego.Dlopen("/System/Library/Frameworks/Foundation.framework/Foundation", purego.RTLD_NOW|purego.RTLD_GLOBAL); err != nil {
		return
	}
	cls, err := objc.RegisterClass("DemiGlassAppearanceObserver", objc.GetClass("NSObject"), nil, nil, []objc.MethodDef{{
		Cmd: objc.RegisterName("appearanceChanged:"),
		Fn: func(self objc.ID, _ objc.SEL, note objc.ID) {
			watchMu.Lock()
			fns := append([]func(){}, watchFns...)
			watchMu.Unlock()
			for _, f := range fns {
				f()
			}
		},
	}})
	if err != nil {
		return
	}
	watchCls = cls
	obs := objc.ID(cls).Send(objc.RegisterName("new")) // kept for the life of the process
	center := objc.ID(objc.GetClass("NSDistributedNotificationCenter")).Send(objc.RegisterName("defaultCenter"))
	name := objc.ID(objc.GetClass("NSString")).Send(objc.RegisterName("stringWithUTF8String:"), "AppleInterfaceThemeChangedNotification")
	center.Send(objc.RegisterName("addObserver:selector:name:object:"), obs, objc.RegisterName("appearanceChanged:"), name, objc.ID(0))
	// "Increase contrast" is announced on the workspace's own center instead.
	if _, err := purego.Dlopen("/System/Library/Frameworks/AppKit.framework/AppKit", purego.RTLD_NOW|purego.RTLD_GLOBAL); err != nil {
		return
	}
	if ws := objc.ID(objc.GetClass("NSWorkspace")); ws != 0 {
		wc := ws.Send(objc.RegisterName("sharedWorkspace")).Send(objc.RegisterName("notificationCenter"))
		wn := objc.ID(objc.GetClass("NSString")).Send(objc.RegisterName("stringWithUTF8String:"), "NSWorkspaceAccessibilityDisplayOptionsDidChangeNotification")
		wc.Send(objc.RegisterName("addObserver:selector:name:object:"), obs, objc.RegisterName("appearanceChanged:"), wn, objc.ID(0))
	}
}
