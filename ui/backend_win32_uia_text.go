//go:build windows

package ui

// The UI Automation text pattern: where the caret is in an edit, what is
// selected, and reading it by character, word and line. The ranges have no
// screen rectangles, as a node does not say where its characters are drawn.

import (
	"sync/atomic"
	"syscall"
	"unicode/utf16"
	"unsafe"
)

const (
	uiaTextPattern        = 10014
	uiaTextSelectionEvent = 20014
	uiaTextChangedEvent   = 20015
)

var (
	iidText      = comGUID{0x3589c92c, 0x63f3, 0x4367, [8]byte{0x99, 0xbb, 0xad, 0xa6, 0x53, 0xb7, 0x7c, 0xf2}}
	iidTextRange = comGUID{0x5347ad7b, 0xc355, 0x46f8, [8]byte{0xaf, 0xf5, 0x90, 0x90, 0x33, 0x58, 0x2f, 0x63}}

	pUiaNotSupported = uiacore.NewProc("UiaGetReservedNotSupportedValue")

	rangeVtab []uintptr // set once by initVtables; globals never move
)

// uiaRange is a run of one edit's text, as rune offsets.
type uiaRange struct {
	vt       uintptr
	refs     atomic.Int32
	o        *uiaObj
	from, to int
}

// uiaRanges is every live range by its address, under uiaMu.
var uiaRanges = map[uintptr]*uiaRange{}

// newRange makes a range over o's text with one reference, the caller's.
func newRange(o *uiaObj, from, to int) uintptr {
	g := &uiaRange{vt: uintptr(unsafe.Pointer(&rangeVtab[0])), o: o, from: from, to: to}
	g.refs.Store(1)
	at := uintptr(unsafe.Pointer(g))
	uiaMu.Lock()
	uiaRanges[at] = g
	uiaMu.Unlock()
	return at
}

func rangeSelf(this uintptr) *uiaRange {
	uiaMu.Lock()
	defer uiaMu.Unlock()
	return uiaRanges[this]
}

// text is the range's node and text now, with the range pulled inside it.
func (g *uiaRange) text() (Node, []rune, bool) {
	n, ok := g.o.node()
	if !ok || !n.text {
		return n, nil, false
	}
	r := []rune(n.Value)
	g.from = max(0, min(g.from, len(r)))
	g.to = max(g.from, min(g.to, len(r)))
	return n, r, true
}

// rangeMethod is the range and its text for a callback, or ok false once the
// edit is gone.
func rangeMethod(this uintptr) (*uiaRange, Node, []rune, bool) {
	g := rangeSelf(this)
	if g == nil {
		return nil, Node{}, nil, false
	}
	n, r, ok := g.text()
	return g, n, r, ok
}

func uiaUnit(u uintptr) textUnit {
	switch int32(u) {
	case 0: // Character
		return unitChar
	case 1, 2: // Format (we have none, so the next larger), Word
		return unitWord
	case 3, 4: // Line, Paragraph
		return unitLine
	}
	return unitAll // Page, Document
}

// comArray is a SAFEARRAY of the given values.
func comArray(vt uintptr, vals ...uintptr) uintptr {
	sa := call(pSafeArrayCreateVec, vt, 0, uintptr(len(vals)))
	if sa == 0 || len(vals) == 0 {
		return sa
	}
	var data uintptr
	call(pSafeArrayAccess, sa, uintptr(unsafe.Pointer(&data)))
	for i, v := range vals {
		comPut(data+uintptr(i)*unsafe.Sizeof(v), v)
	}
	call(pSafeArrayUnaccess, sa)
	return sa
}

// textVtable is ITextProvider.
func textVtable() []uintptr {
	// ranges answers a method with an array of the one range pick chooses.
	ranges := func(pick func(n Node) (int, int)) uintptr {
		return syscall.NewCallback(func(this, ret uintptr) uintptr {
			comPut(ret, 0)
			o, n, ok := comNode(this, ifText)
			if !ok || !n.text {
				return hrUnavailable
			}
			from, to := pick(n)
			comPut(ret, comArray(vtUnknown, newRange(o, from, to)))
			return hrOK
		})
	}
	document := func(this, ret uintptr) uintptr {
		comPut(ret, 0)
		o, n, ok := comNode(this, ifText)
		if !ok || !n.text {
			return hrUnavailable
		}
		comPut(ret, newRange(o, 0, len([]rune(n.Value))))
		return hrOK
	}
	return append(unknownMethods(ifText),
		ranges(func(n Node) (int, int) { // GetSelection: the caret when nothing is selected
			return n.from, n.to
		}),
		ranges(func(n Node) (int, int) { return 0, len([]rune(n.Value)) }), // GetVisibleRanges
		syscall.NewCallback(func(this, child, ret uintptr) uintptr { // RangeFromChild: text has none
			comPut(ret, 0)
			return hrBadArg
		}),
		// RangeFromPoint. Its point is not read, and arrives differently on
		// each processor, so no argument after this is touched.
		syscall.NewCallback(func(this uintptr) uintptr { return hrNotSupported }),
		syscall.NewCallback(document), // get_DocumentRange
		syscall.NewCallback(func(this, ret uintptr) uintptr { // get_SupportedTextSelection
			_, n, ok := comNode(this, ifText)
			comPut32(ret, 0) // none
			if ok && n.sel != nil {
				comPut32(ret, 1) // one range
			}
			return hrOK
		}),
	)
}

// textRangeVtable is ITextRangeProvider.
func textRangeVtable() []uintptr {
	// choose selects the range, or for remove leaves a caret at its start.
	choose := func(remove bool) uintptr {
		return syscall.NewCallback(func(this uintptr) uintptr {
			g, n, _, ok := rangeMethod(this)
			if !ok {
				return hrUnavailable
			}
			if n.sel == nil {
				return hrNotSupported
			}
			from, to, sel := g.from, g.to, n.sel
			if remove {
				to = from
			}
			g.o.p.br.post(func() { sel(from, to) })
			return hrOK
		})
	}
	return []uintptr{
		syscall.NewCallback(func(this, riid, out uintptr) uintptr { // QueryInterface
			g := rangeSelf(this)
			if iid := guidAt(riid); g == nil || iid != iidUnknown && iid != iidTextRange {
				comPut(out, 0)
				return hrNoInterface
			}
			g.refs.Add(1)
			comPut(out, this)
			return hrOK
		}),
		syscall.NewCallback(func(this uintptr) uintptr { // AddRef
			if g := rangeSelf(this); g != nil {
				return uintptr(g.refs.Add(1))
			}
			return 1
		}),
		syscall.NewCallback(func(this uintptr) uintptr { // Release
			g := rangeSelf(this)
			if g == nil {
				return 0
			}
			n := g.refs.Add(-1)
			if n <= 0 {
				uiaMu.Lock()
				delete(uiaRanges, this)
				uiaMu.Unlock()
			}
			return uintptr(n)
		}),
		syscall.NewCallback(func(this, ret uintptr) uintptr { // Clone
			comPut(ret, 0)
			g := rangeSelf(this)
			if g == nil {
				return hrUnavailable
			}
			comPut(ret, newRange(g.o, g.from, g.to))
			return hrOK
		}),
		syscall.NewCallback(func(this, other, ret uintptr) uintptr { // Compare
			g, h := rangeSelf(this), rangeSelf(other)
			if g == nil || h == nil {
				return hrBadArg
			}
			comPut32(ret, int32(b2i(g.o == h.o && g.from == h.from && g.to == h.to)))
			return hrOK
		}),
		syscall.NewCallback(func(this, end, other, otherEnd, ret uintptr) uintptr { // CompareEndpoints
			g, h := rangeSelf(this), rangeSelf(other)
			if g == nil || h == nil {
				return hrBadArg
			}
			a, b := g.from, h.from
			if int32(end) == 1 {
				a = g.to
			}
			if int32(otherEnd) == 1 {
				b = h.to
			}
			comPut32(ret, int32(a-b))
			return hrOK
		}),
		syscall.NewCallback(func(this, unit uintptr) uintptr { // ExpandToEnclosingUnit
			g, _, r, ok := rangeMethod(this)
			if !ok {
				return hrUnavailable
			}
			_, g.from, g.to = textAround(r, g.from, uiaUnit(unit))
			return hrOK
		}),
		syscall.NewCallback(func(this, attr, val, backward, ret uintptr) uintptr { // FindAttribute: none
			comPut(ret, 0)
			return hrOK
		}),
		syscall.NewCallback(func(this, want, backward, fold, ret uintptr) uintptr { // FindText
			comPut(ret, 0)
			g, _, r, ok := rangeMethod(this)
			if !ok {
				return hrUnavailable
			}
			if from, to, found := findText(r, g.from, g.to, bstrString(want), int32(backward) != 0, int32(fold) != 0); found {
				comPut(ret, newRange(g.o, from, to))
			}
			return hrOK
		}),
		syscall.NewCallback(func(this, attr, ret uintptr) uintptr { // GetAttributeValue: none
			var none uintptr
			call(pUiaNotSupported, uintptr(unsafe.Pointer(&none)))
			setVariant(ret, vtUnknown, none)
			return hrOK
		}),
		syscall.NewCallback(func(this, ret uintptr) uintptr { // GetBoundingRectangles
			comPut(ret, comArray(vtR8))
			return hrOK
		}),
		syscall.NewCallback(func(this, ret uintptr) uintptr { // GetEnclosingElement
			comPut(ret, 0)
			g := rangeSelf(this)
			if g == nil {
				return hrUnavailable
			}
			g.o.refs.Add(1)
			comPut(ret, g.o.iface(ifSimple))
			return hrOK
		}),
		syscall.NewCallback(func(this, limit, ret uintptr) uintptr { // GetText
			comPut(ret, 0)
			g, _, r, ok := rangeMethod(this)
			if !ok {
				return hrUnavailable
			}
			s := r[g.from:g.to]
			if n := int(int32(limit)); n >= 0 && n < len(s) {
				s = s[:n]
			}
			comPut(ret, comBstr(string(s)))
			return hrOK
		}),
		syscall.NewCallback(func(this, unit, count, ret uintptr) uintptr { // Move
			comPut32(ret, 0)
			g, _, r, ok := rangeMethod(this)
			if !ok {
				return hrUnavailable
			}
			var n int
			g.from, g.to, n = moveRange(r, g.from, g.to, uiaUnit(unit), int(int32(count)))
			comPut32(ret, int32(n))
			return hrOK
		}),
		syscall.NewCallback(func(this, end, unit, count, ret uintptr) uintptr { // MoveEndpointByUnit
			comPut32(ret, 0)
			g, _, r, ok := rangeMethod(this)
			if !ok {
				return hrUnavailable
			}
			var n int
			g.from, g.to, n = moveEnd(r, g.from, g.to, int32(end) == 1, uiaUnit(unit), int(int32(count)))
			comPut32(ret, int32(n))
			return hrOK
		}),
		syscall.NewCallback(func(this, end, other, otherEnd uintptr) uintptr { // MoveEndpointByRange
			g, h := rangeSelf(this), rangeSelf(other)
			if g == nil || h == nil {
				return hrBadArg
			}
			at := h.from
			if int32(otherEnd) == 1 {
				at = h.to
			}
			if int32(end) == 1 {
				g.from, g.to = min(g.from, at), at
			} else {
				g.from, g.to = at, max(g.to, at)
			}
			return hrOK
		}),
		choose(false), // Select
		syscall.NewCallback(func(this uintptr) uintptr { return hrNotSupported }), // AddToSelection
		choose(true), // RemoveFromSelection
		syscall.NewCallback(func(this, top uintptr) uintptr { return hrOK }), // ScrollIntoView: the caret is kept in view
		syscall.NewCallback(func(this, ret uintptr) uintptr { // GetChildren
			comPut(ret, comArray(vtUnknown))
			return hrOK
		}),
	}
}

// bstrString reads a BSTR.
func bstrString(b uintptr) string {
	if b == 0 {
		return ""
	}
	n := *(*uint32)(comPtr(b - 4)) / 2
	return string(utf16.Decode(unsafe.Slice((*uint16)(comPtr(b)), n)))
}
