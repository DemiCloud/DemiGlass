//go:build darwin

package ui

import (
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
)

// systemDark reports whether macOS is in dark mode: the global default
// AppleInterfaceStyle is "Dark" then, and unset in light mode. It is read
// once, when the app starts following the system; changes are not followed
// yet.
func systemDark() (dark, ok bool) {
	if _, err := purego.Dlopen("/System/Library/Frameworks/Foundation.framework/Foundation", purego.RTLD_NOW|purego.RTLD_GLOBAL); err != nil {
		return false, false
	}
	defaults := objc.ID(objc.GetClass("NSUserDefaults"))
	if defaults == 0 {
		return false, false
	}
	defaults = defaults.Send(objc.RegisterName("standardUserDefaults"))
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

// systemHighContrast reports whether the OS is in a high-contrast mode;
// macOS isn't asked yet.
func systemHighContrast() bool { return false }

// watchSystem calls f whenever the OS appearance changes; nothing is
// reported here yet.
func watchSystem(f func()) {}
