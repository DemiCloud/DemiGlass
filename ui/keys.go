package ui

// More scancodes for Event.Key (USB HID usage ids, the same on every
// platform), beside KeyReturn, KeyEscape, KeyTab, the arrows and the others
// in run.go: letters, digits, function keys, punctuation, Space, Insert and
// the modifiers.
const (
	KeyA = 4 + iota
	KeyB
	KeyC
	KeyD
	KeyE
	KeyF
	KeyG
	KeyH
	KeyI
	KeyJ
	KeyK
	KeyL
	KeyM
	KeyN
	KeyO
	KeyP
	KeyQ
	KeyR
	KeyS
	KeyT
	KeyU
	KeyV
	KeyW
	KeyX
	KeyY
	KeyZ
	Key1
	Key2
	Key3
	Key4
	Key5
	Key6
	Key7
	Key8
	Key9
	Key0
)

const (
	KeySpace        = scSpace
	KeyKPEnter      = scKPEnter // Enter on the numeric keypad
	KeyMinus        = 45
	KeyEqual        = 46
	KeyLeftBracket  = 47
	KeyRightBracket = 48
	KeyBackslash    = 49
	KeySemicolon    = 51
	KeyQuote        = 52
	KeyGrave        = 53
	KeyComma        = 54
	KeyPeriod       = 55
	KeySlash        = 56
	KeyInsert       = 73
	KeyLCtrl        = 224
	KeyLShift       = 225
	KeyRCtrl        = 228
	KeyRShift       = 229
)

// Function keys (KeyF5 and KeyF10 are in run.go).
const (
	KeyF1  = 58
	KeyF2  = 59
	KeyF3  = 60
	KeyF4  = scF4
	KeyF6  = 63
	KeyF7  = 64
	KeyF8  = 65
	KeyF9  = 66
	KeyF11 = 68
	KeyF12 = 69
)
