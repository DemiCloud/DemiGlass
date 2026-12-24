//go:build darwin

package ui

import "github.com/ebitengine/purego/objc"

// osDisplaySize is the main screen's frame in points, as window sizes are.
func osDisplaySize() (int32, int32, bool) {
	d := &cocoa{sels: map[string]objc.SEL{}}
	if d.load() != nil {
		return 0, 0, false
	}
	s := objc.ID(objc.GetClass("NSScreen")).Send(objc.RegisterName("mainScreen"))
	if s == 0 {
		return 0, 0, false
	}
	f := objc.Send[cgRect](s, objc.RegisterName("frame"))
	return int32(f.W), int32(f.H), f.W > 0 && f.H > 0
}
