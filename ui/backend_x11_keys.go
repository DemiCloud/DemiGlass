//go:build linux

package ui

import (
	"sort"
	"unicode"
)

// evdevToHID maps a Linux evdev key code (an X keycode minus 8) to the USB HID
// usage the toolkit uses as a key code.
var evdevToHID = func() (t [256]uint8) {
	for i, c := range []uint8{ // 1 to 11: Esc, 1 to 0
		41, 30, 31, 32, 33, 34, 35, 36, 37, 38, 39} {
		t[1+i] = c
	}
	for i, c := range []uint8{ // 12 to 27: - = Bksp Tab q w e r t y u i o p [ ]
		45, 46, 42, 43, 20, 26, 8, 21, 23, 28, 24, 12, 18, 19, 47, 48} {
		t[12+i] = c
	}
	t[28], t[29] = 40, 224     // Return, left Ctrl
	for i, c := range []uint8{ // 30 to 41: a s d f g h j k l ; ' `
		4, 22, 7, 9, 10, 11, 13, 14, 15, 51, 52, 53} {
		t[30+i] = c
	}
	t[42], t[43] = 225, 49     // left Shift, backslash
	for i, c := range []uint8{ // 44 to 53: z x c v b n m , . /
		29, 27, 6, 25, 5, 17, 16, 54, 55, 56} {
		t[44+i] = c
	}
	t[54], t[55], t[56], t[57], t[58] = 229, 85, 226, 44, 57 // right Shift, KP *, left Alt, Space, Caps
	for i := 0; i < 10; i++ {                                // F1 to F10
		t[59+i] = uint8(58 + i)
	}
	t[69], t[70] = 83, 71      // NumLock, ScrollLock
	for i, c := range []uint8{ // 71 to 83: KP 7 8 9 - 4 5 6 + 1 2 3 0 .
		95, 96, 97, 86, 92, 93, 94, 87, 89, 90, 91, 98, 99} {
		t[71+i] = c
	}
	t[86], t[87], t[88] = 100, 68, 69 // the extra key by left Shift, F11, F12
	for k, c := range map[int]uint8{
		96: 88, 97: 228, 98: 84, 99: 70, 100: 230, 102: 74, 103: 82, 104: 75, 105: 80, 106: 79,
		107: 77, 108: 81, 109: 78, 110: 73, 111: 76, 116: 102, 117: 103, 119: 72, 125: 227, 126: 231, 127: 101, 139: 101,
	} {
		t[k] = c
	}
	for i := 0; i < 12; i++ { // F13 to F24
		t[183+i] = uint8(104 + i)
	}
	return
}()

var keypadRunes = map[uint32]rune{0xFF80: ' ', 0xFFBD: '=', 0xFFAA: '*', 0xFFAB: '+', 0xFFAC: ',',
	0xFFAD: '-', 0xFFAE: '.', 0xFFAF: '/'}

// keysymRune is the character a keysym stands for, or 0 for none (function,
// modifier and dead keys).
func keysymRune(ks uint32) rune {
	switch {
	case ks >= 0x20 && ks <= 0x7E, ks >= 0xA0 && ks <= 0xFF:
		return rune(ks)
	case ks >= 0x01000100 && ks <= 0x0110FFFF:
		return rune(ks - 0x01000000)
	case ks >= 0xFFB0 && ks <= 0xFFB9: // KP_0 to KP_9
		return rune('0' + ks - 0xFFB0)
	}
	if r, ok := keypadRunes[ks]; ok {
		return r
	}
	if ks < 0x100 || ks >= 0x01000000 {
		return 0
	}
	i := sort.Search(len(keysymUCS), func(i int) bool { return keysymUCS[i][0] >= ks })
	if i < len(keysymUCS) && keysymUCS[i][0] == ks {
		return rune(keysymUCS[i][1])
	}
	return 0
}

func isKeypadKeysym(ks uint32) bool { return ks >= 0xFF80 && ks <= 0xFFBD }

// X modifier masks in a key event's state.
const (
	xShift   = 1 << 0
	xLock    = 1 << 1
	xControl = 1 << 2
	xMod1    = 1 << 3 // Alt
	xMod2    = 1 << 4 // NumLock
	xMod4    = 1 << 6 // Super
	xMod5    = 1 << 7 // AltGr (ISO_Level3_Shift)
)

// keyRune is the character a key makes with the modifiers in state, or 0;
// syms is the key's row of the keymap. There is no input method: dead keys and
// compose sequences make no text.
func keyRune(syms []uint32, state uint16) rune {
	sym := func(i int) uint32 {
		if i < len(syms) {
			return syms[i]
		}
		return 0
	}
	base := 0
	switch {
	case state>>13&3 == 1 && len(syms) >= 4: // the second XKB group
		base = 2
	case state&xMod5 != 0 && len(syms) >= 6: // level 3 (AltGr)
		base = 4
	}
	s0, s1 := sym(base), sym(base+1)
	if s0 == 0 {
		s0 = sym(0)
	}
	if s1 == 0 {
		s1 = s0
	}
	shift, lock := state&xShift != 0, state&xLock != 0
	if isKeypadKeysym(s0) || isKeypadKeysym(s1) {
		if state&xMod2 != 0 && isKeypadKeysym(s1) { // NumLock: the digits
			if shift {
				return keysymRune(s0)
			}
			return keysymRune(s1)
		}
		if shift {
			return keysymRune(s1)
		}
		return keysymRune(s0)
	}
	r0, r1 := keysymRune(s0), keysymRune(s1)
	switch {
	case shift && lock && unicode.IsLower(r0) && unicode.ToUpper(r0) != r0:
		return r0 // Shift undoes Caps Lock
	case shift:
		return r1
	case lock && unicode.IsLower(r0):
		return unicode.ToUpper(r0)
	}
	return r0
}
