//go:build windows

package ui

// The Win32 input method bridge. The window draws the composition itself, so
// it hides the IME's own composition window, reports the pending text as
// EventPreedit and the committed text as EventText, and keeps the candidate
// list beside the caret.

import (
	"unicode/utf16"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	imm32                 = windows.NewLazySystemDLL("imm32.dll")
	pImmGetContext        = imm32.NewProc("ImmGetContext")
	pImmReleaseContext    = imm32.NewProc("ImmReleaseContext")
	pImmGetCompString     = imm32.NewProc("ImmGetCompositionStringW")
	pImmSetCompWindow     = imm32.NewProc("ImmSetCompositionWindow")
	pImmSetCandidateWin   = imm32.NewProc("ImmSetCandidateWindow")
	pImmAssociateContext  = imm32.NewProc("ImmAssociateContext")
	pImmAssociateContextE = imm32.NewProc("ImmAssociateContextEx")
)

const (
	wmImeStartComposition = 0x010D
	wmImeEndComposition   = 0x010E
	wmImeComposition      = 0x010F
	wmImeSetContext       = 0x0281

	gcsCompStr   = 0x0008
	gcsCursorPos = 0x0080
	gcsResultStr = 0x0800

	iscShowUIComposition = 0x80000000 // ISC_SHOWUICOMPOSITIONWINDOW

	cfsPoint   = 0x0002
	cfsExclude = 0x0080

	iaceDefault = 0x0010
)

type imeCompForm struct {
	style uint32
	pt    point
	area  winRect
}

type imeCandForm struct {
	index, style uint32
	pt           point
	area         winRect
}

// winRect is a Win32 RECT.
type winRect struct{ l, t, r, b int32 }

// imeString reads one string of the composition (GCS_COMPSTR or GCS_RESULTSTR).
func imeString(himc, what uintptr) string {
	n := call(pImmGetCompString, himc, what, 0, 0)
	if int32(n) <= 0 {
		return ""
	}
	u := make([]uint16, n/2)
	call(pImmGetCompString, himc, what, uintptr(unsafe.Pointer(&u[0])), n)
	return string(utf16.Decode(u))
}

// imeComposition handles WM_IME_COMPOSITION: committed text first, then what is
// still being composed.
func (b *win32Backend) imeComposition(hwnd, lp uintptr) {
	himc := call(pImmGetContext, hwnd)
	if himc == 0 {
		return
	}
	defer call(pImmReleaseContext, hwnd, himc)
	if lp&gcsResultStr != 0 {
		if s := imeString(himc, gcsResultStr); s != "" {
			b.push(Event{Kind: EventText, Text: s})
		}
	}
	if lp&gcsResultStr != 0 && lp&gcsCompStr == 0 {
		b.push(Event{Kind: EventPreedit})
		return
	}
	s := imeString(himc, gcsCompStr)
	cur := 0
	if s != "" {
		// The cursor is a count of UTF-16 units; the event wants a byte offset.
		u := utf16.Encode([]rune(s))
		n := min(int(call(pImmGetCompString, himc, gcsCursorPos, 0, 0)&0xFFFF), len(u))
		cur = len(string(utf16.Decode(u[:n])))
	}
	b.push(Event{Kind: EventPreedit, Text: s, CaretPos: int32(cur)})
}

// setIME turns the IME on for a text widget and puts its candidate list by the
// caret, or turns it off.
func (b *win32Backend) setIME(on bool, r Rect) {
	hwnd := b.hwnd.Load()
	if hwnd == 0 {
		return
	}
	if !on {
		if b.imeOn {
			call(pImmAssociateContext, hwnd, 0)
			b.imeOn = false
		}
		return
	}
	if !b.imeOn {
		call(pImmAssociateContextE, hwnd, 0, iaceDefault)
		b.imeOn = true
	}
	himc := call(pImmGetContext, hwnd)
	if himc == 0 {
		return
	}
	defer call(pImmReleaseContext, hwnd, himc)
	area := winRect{r.X, r.Y, r.X + r.W, r.Y + r.H}
	cf := imeCompForm{style: cfsPoint, pt: point{r.X, r.Y}}
	call(pImmSetCompWindow, himc, uintptr(unsafe.Pointer(&cf)))
	cd := imeCandForm{style: cfsExclude, pt: point{r.X, r.Y + r.H}, area: area}
	call(pImmSetCandidateWin, himc, uintptr(unsafe.Pointer(&cd)))
}
