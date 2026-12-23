//go:build darwin

package ui

import "testing"

// macOS virtual key codes (ANSI positions) to Key.
func TestMacKeysFull(t *testing.T) {
	want := map[int]int{
		0: KeyA, 11: KeyB, 8: KeyC, 2: KeyD, 14: KeyE, 3: KeyF, 5: KeyG, 4: KeyH, 34: KeyI, 38: KeyJ, 40: KeyK,
		37: KeyL, 46: KeyM, 45: KeyN, 31: KeyO, 35: KeyP, 12: KeyQ, 15: KeyR, 1: KeyS, 17: KeyT, 32: KeyU,
		9: KeyV, 13: KeyW, 7: KeyX, 16: KeyY, 6: KeyZ,
		18: Key1, 19: Key2, 20: Key3, 21: Key4, 23: Key5, 22: Key6, 26: Key7, 28: Key8, 25: Key9, 29: Key0,
		36: KeyReturn, 53: KeyEscape, 51: KeyBackspace, 48: KeyTab, 49: KeySpace, 27: KeyMinus, 24: KeyEqual,
		33: KeyLeftBracket, 30: KeyRightBracket, 42: KeyBackslash, 41: KeySemicolon, 39: KeyQuote,
		50: KeyGrave, 43: KeyComma, 47: KeyPeriod, 44: KeySlash, 57: KeyCapsLock, 10: KeyNonUSBackslash,
		122: KeyF1, 120: KeyF2, 99: KeyF3, 118: KeyF4, 96: KeyF5, 97: KeyF6, 98: KeyF7, 100: KeyF8, 101: KeyF9,
		109: KeyF10, 103: KeyF11, 111: KeyF12, 105: KeyF13, 107: KeyF14, 113: KeyF15, 106: KeyF16, 64: KeyF17,
		79: KeyF18, 80: KeyF19, 90: KeyF20,
		114: KeyInsert, 115: KeyHome, 116: KeyPageUp, 117: KeyDelete, 119: KeyEnd, 121: KeyPageDown,
		124: KeyRight, 123: KeyLeft, 125: KeyDown, 126: KeyUp, 110: KeyMenu,
		71: KeyNumLock, 75: KeyKPSlash, 67: KeyKPMultiply, 78: KeyKPMinus, 69: KeyKPPlus, 76: KeyKPEnter,
		65: KeyKPPeriod, 81: KeyKPEqual,
		82: KeyKP0, 83: KeyKP1, 84: KeyKP2, 85: KeyKP3, 86: KeyKP4, 87: KeyKP5, 88: KeyKP6, 89: KeyKP7,
		91: KeyKP8, 92: KeyKP9,
		59: KeyLeftCtrl, 56: KeyLeftShift, 58: KeyLeftAlt, 55: KeyLeftGUI,
		62: KeyRightCtrl, 60: KeyRightShift, 61: KeyRightAlt, 54: KeyRightGUI,
	}
	for code, k := range want {
		if got := int(macKeys[code]); got != k {
			t.Errorf("mac key %d = %d, want %d", code, got, k)
		}
	}
}
