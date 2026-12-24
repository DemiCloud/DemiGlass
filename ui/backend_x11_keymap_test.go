//go:build linux

package ui

import "testing"

func TestX11LockState(t *testing.T) {
	b := &x11Backend{}
	for _, down := range []bool{true, false} {
		e, ok := b.keyEvent(8+30, xLock|xMod2, down) // A
		if !ok || !e.Caps || !e.Num || e.Scroll {
			t.Errorf("down=%v: %+v", down, e)
		}
		e, _ = b.keyEvent(8+30, 0, down)
		if e.Caps || e.Num {
			t.Errorf("down=%v, no locks: %+v", down, e)
		}
	}
}

// Every key of a 105-key keyboard, its keypad and modifiers: evdev code to Key.
// X11 and Wayland share evdevToHID.
func TestEvdevToHIDFull(t *testing.T) {
	want := map[int]int{
		1: KeyEscape, 2: Key1, 3: Key2, 4: Key3, 5: Key4, 6: Key5, 7: Key6, 8: Key7, 9: Key8, 10: Key9, 11: Key0,
		12: KeyMinus, 13: KeyEqual, 14: KeyBackspace, 15: KeyTab,
		16: KeyQ, 17: KeyW, 18: KeyE, 19: KeyR, 20: KeyT, 21: KeyY, 22: KeyU, 23: KeyI, 24: KeyO, 25: KeyP,
		26: KeyLeftBracket, 27: KeyRightBracket, 28: KeyReturn, 29: KeyLeftCtrl,
		30: KeyA, 31: KeyS, 32: KeyD, 33: KeyF, 34: KeyG, 35: KeyH, 36: KeyJ, 37: KeyK, 38: KeyL,
		39: KeySemicolon, 40: KeyQuote, 41: KeyGrave, 42: KeyLeftShift, 43: KeyBackslash,
		44: KeyZ, 45: KeyX, 46: KeyC, 47: KeyV, 48: KeyB, 49: KeyN, 50: KeyM,
		51: KeyComma, 52: KeyPeriod, 53: KeySlash, 54: KeyRightShift, 55: KeyKPMultiply, 56: KeyLeftAlt,
		57: KeySpace, 58: KeyCapsLock,
		59: KeyF1, 60: KeyF2, 61: KeyF3, 62: KeyF4, 63: KeyF5, 64: KeyF6, 65: KeyF7, 66: KeyF8, 67: KeyF9, 68: KeyF10,
		69: KeyNumLock, 70: KeyScrollLock,
		71: KeyKP7, 72: KeyKP8, 73: KeyKP9, 74: KeyKPMinus, 75: KeyKP4, 76: KeyKP5, 77: KeyKP6, 78: KeyKPPlus,
		79: KeyKP1, 80: KeyKP2, 81: KeyKP3, 82: KeyKP0, 83: KeyKPPeriod,
		86: KeyNonUSBackslash, 87: KeyF11, 88: KeyF12,
		96: KeyKPEnter, 97: KeyRightCtrl, 98: KeyKPSlash, 99: KeyPrintScreen, 100: KeyRightAlt,
		102: KeyHome, 103: KeyUp, 104: KeyPageUp, 105: KeyLeft, 106: KeyRight, 107: KeyEnd, 108: KeyDown,
		109: KeyPageDown, 110: KeyInsert, 111: KeyDelete, 116: KeyPower, 117: KeyKPEqual, 119: KeyPause,
		125: KeyLeftGUI, 126: KeyRightGUI, 127: KeyMenu, 139: KeyMenu,
	}
	for i := 0; i < 12; i++ {
		want[183+i] = KeyF13 + i
	}
	seen := map[int]int{}
	for ev, k := range want {
		if got := int(evdevToHID[ev]); got != k {
			t.Errorf("evdev %d = %d, want %d", ev, got, k)
		}
		if p, dup := seen[k]; dup && k != KeyMenu {
			t.Errorf("evdev %d and %d both map to %d", p, ev, k)
		}
		seen[k] = ev
	}
}

func TestX11ScrollLock(t *testing.T) {
	b := &x11Backend{scrollTest: true}
	for _, down := range []bool{true, false} {
		if e, _ := b.keyEvent(8+70, 0, down); !e.Scroll {
			t.Errorf("down=%v: Scroll Lock LED is lit, %+v", down, e)
		}
	}
}
