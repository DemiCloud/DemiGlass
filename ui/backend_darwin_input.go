//go:build darwin

package ui

// Text input on Cocoa: the content view is a subclass that implements
// NSTextInputClient, so dead keys and input methods (marked text, candidate
// windows) work. Key events go through interpretKeyEvents; the client methods
// turn the result into EventPreedit and EventText. Exercised by testers on real
// Macs; the Linux dev machine can only cross-compile it.

import (
	"sync"
	"unicode/utf16"

	"github.com/ebitengine/purego/objc"
)

type nsRange struct{ Loc, Len uint }

const nsNotFound = ^uint(0) >> 1

var (
	inClassOnce sync.Once
	inClass     objc.Class
	inOwner     *cocoa
)

// inputView makes the window's content view an NSTextInputClient and makes it
// the first responder (open, after the window exists).
func (d *cocoa) inputView() {
	inClassOnce.Do(func() {
		inOwner = d
		proto := objc.GetProtocol("NSTextInputClient")
		var protos []*objc.Protocol
		if proto != nil {
			protos = append(protos, proto)
		}
		inClass, _ = objc.RegisterClass("DemiGlassInputView", objc.GetClass("NSView"), protos, nil, []objc.MethodDef{
			{Cmd: objc.RegisterName("acceptsFirstResponder"), Fn: func(objc.ID, objc.SEL) bool { return true }},
			{Cmd: objc.RegisterName("hasMarkedText"), Fn: func(objc.ID, objc.SEL) bool { return inOwner.marked != "" }},
			{Cmd: objc.RegisterName("markedRange"), Fn: func(objc.ID, objc.SEL) nsRange {
				if inOwner.marked == "" {
					return nsRange{nsNotFound, 0}
				}
				return nsRange{0, uint(len(utf16.Encode([]rune(inOwner.marked))))}
			}},
			{Cmd: objc.RegisterName("selectedRange"), Fn: func(objc.ID, objc.SEL) nsRange { return nsRange{nsNotFound, 0} }},
			{Cmd: objc.RegisterName("setMarkedText:selectedRange:replacementRange:"), Fn: func(_ objc.ID, _ objc.SEL, str objc.ID, sel, _ nsRange) {
				inOwner.setMarked(str, sel)
			}},
			{Cmd: objc.RegisterName("unmarkText"), Fn: func(objc.ID, objc.SEL) { inOwner.endMarked() }},
			{Cmd: objc.RegisterName("validAttributesForMarkedText"), Fn: func(objc.ID, objc.SEL) objc.ID {
				return inOwner.send(inOwner.class("NSArray"), "array")
			}},
			{Cmd: objc.RegisterName("attributedSubstringForProposedRange:actualRange:"), Fn: func(objc.ID, objc.SEL, nsRange, uintptr) objc.ID { return 0 }},
			{Cmd: objc.RegisterName("insertText:replacementRange:"), Fn: func(_ objc.ID, _ objc.SEL, str objc.ID, _ nsRange) {
				inOwner.insert(str)
			}},
			{Cmd: objc.RegisterName("characterIndexForPoint:"), Fn: func(objc.ID, objc.SEL, cgPoint) uint { return nsNotFound }},
			{Cmd: objc.RegisterName("firstRectForCharacterRange:actualRange:"), Fn: func(objc.ID, objc.SEL, nsRange, uintptr) cgRect {
				return inOwner.caretOnScreen()
			}},
			{Cmd: objc.RegisterName("doCommandBySelector:"), Fn: func(objc.ID, objc.SEL, objc.SEL) {}}, // keys already went out as EventKey
		})
	})
	if inClass == 0 || d.win == 0 {
		return
	}
	v := d.send(d.send(objc.ID(inClass), "alloc"), "initWithFrame:", objc.Send[cgRect](d.view, d.sel("frame")))
	if v == 0 {
		return
	}
	d.send(d.win, "setContentView:", v)
	d.send(v, "release")
	d.view = d.send(d.win, "contentView")
	d.send(d.view, "setWantsLayer:", true)
	d.send(d.win, "makeFirstResponder:", d.view)
}

// text is an NSString, or an NSAttributedString holding one.
func (d *cocoa) plain(str objc.ID) string {
	if str == 0 {
		return ""
	}
	if objc.Send[bool](str, d.sel("isKindOfClass:"), d.class("NSAttributedString")) {
		str = d.send(str, "string")
	}
	return goStr(d, str)
}

func (d *cocoa) emitIn(e Event) {
	if d.inHandle != nil {
		d.inHandle(e)
	}
}

func (d *cocoa) setMarked(str objc.ID, sel nsRange) {
	s := d.plain(str)
	d.marked = s
	cur := 0
	if s != "" {
		u := utf16.Encode([]rune(s))
		n := min(int(sel.Loc), len(u))
		if sel.Loc == nsNotFound {
			n = len(u)
		}
		cur = len(string(utf16.Decode(u[:n])))
	}
	d.emitIn(Event{Kind: EventPreedit, Text: s, CaretPos: int32(cur)})
}

func (d *cocoa) endMarked() {
	if d.marked != "" {
		d.marked = ""
		d.emitIn(Event{Kind: EventPreedit})
	}
}

// insert is the committed text (also ordinary typing and dead-key results).
func (d *cocoa) insert(str objc.ID) {
	d.endMarked()
	for _, r := range d.plain(str) {
		if r >= 0x20 && r != 0x7f && !(r >= 0xF700 && r <= 0xF8FF) {
			d.emitIn(Event{Kind: EventText, Text: string(r)})
		}
	}
}

// caretOnScreen is the caret's rectangle in screen coordinates, for the
// candidate window.
func (d *cocoa) caretOnScreen() cgRect {
	if d.win == 0 {
		return cgRect{}
	}
	s := d.scale()
	_, h := d.contentSize()
	r := d.imeCaret
	local := cgRect{X: float64(r.X) / s, Y: h - float64(r.Y+r.H)/s, W: float64(r.W) / s, H: float64(r.H) / s}
	inWin := objc.Send[cgRect](d.view, d.sel("convertRect:toView:"), local, objc.ID(0))
	return objc.Send[cgRect](d.win, d.sel("convertRectToScreen:"), inWin)
}
