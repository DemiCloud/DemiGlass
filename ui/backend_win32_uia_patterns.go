//go:build windows

package ui

// The UI Automation patterns of selectable, expandable and ranged elements.

import (
	"math"
	"strconv"
	"strings"
	"syscall"
	"unsafe"
)

const (
	uiaSelectionPattern      = 10001
	uiaRangeValuePattern     = 10003
	uiaExpandCollapsePattern = 10005
	uiaSelectionItemPattern  = 10010

	uiaElementSelectedEvent = 20012

	vtR8      = 5
	vtUnknown = 13
)

var (
	iidSelection = comGUID{0xfb8b03af, 0x3bdf, 0x48d4, [8]byte{0xbd, 0x36, 0x1a, 0x65, 0x79, 0x3b, 0xe1, 0x68}}
	iidRange     = comGUID{0x36dc7aef, 0x33e6, 0x4691, [8]byte{0xaf, 0xe1, 0x2b, 0xe7, 0x27, 0x4b, 0x3d, 0x33}}
	iidExpand    = comGUID{0xd847d3a5, 0xcab0, 0x4a98, [8]byte{0x8c, 0x32, 0xec, 0xb4, 0x5c, 0x59, 0xad, 0x24}}
	iidSelItem   = comGUID{0x2acad808, 0xb2d4, 0x452d, [8]byte{0xa4, 0x07, 0x91, 0xff, 0x1a, 0xd1, 0x67, 0xb2}}
)

// selectable says whether n is one choice of several.
func selectable(n Node) bool {
	return n.Invoke != nil && (n.Role == RoleTab || n.Role == RoleRadio || n.Role == RoleListItem)
}

// holdsSelection says whether n is a container of selectable elements.
func holdsSelection(n Node) bool {
	return n.Role == RoleList || n.Role == RoleTabList || n.Role == RoleTable
}

// rangeOf is n's value as a number, and whether n has a range.
func rangeOf(n Node) (float64, bool) {
	if n.Role != RoleSlider && n.Role != RoleProgress {
		return 0, false
	}
	v, err := strconv.ParseFloat(strings.TrimSuffix(n.Value, "%"), 64)
	return v, err == nil
}

// live is the node of interface k's object, if it still exists.
func comNode(this uintptr, k int) (*uiaObj, Node, bool) {
	o := comSelf(this, k)
	if o == nil {
		return nil, Node{}, false
	}
	n, ok := o.node()
	return o, n, ok
}

// selected is the indexes of the selected elements directly inside node i.
func selected(nodes []Node, i int) (out []int) {
	for j, n := range nodes {
		if n.up == i+1 && n.Selected {
			out = append(out, j)
		}
	}
	return out
}

func selectionVtable() []uintptr {
	return append(unknownMethods(ifSelection),
		syscall.NewCallback(func(this, ret uintptr) uintptr { // GetSelection
			o := comSelf(this, ifSelection)
			comPut(ret, 0)
			if o == nil {
				return hrUnavailable
			}
			nodes, _ := o.p.br.nodes()
			sel := selected(nodes, o.idx)
			sa := call(pSafeArrayCreateVec, vtUnknown, 0, uintptr(len(sel)))
			if sa == 0 {
				return hrOK
			}
			if len(sel) > 0 {
				var data uintptr
				call(pSafeArrayAccess, sa, uintptr(unsafe.Pointer(&data)))
				for k, i := range sel {
					t := o.p.obj(i)
					t.refs.Add(1)
					comPut(data+uintptr(k)*unsafe.Sizeof(data), t.iface(ifSimple))
				}
				call(pSafeArrayUnaccess, sa)
			}
			comPut(ret, sa)
			return hrOK
		}),
		syscall.NewCallback(func(this, ret uintptr) uintptr { // get_CanSelectMultiple
			o, n, ok := comNode(this, ifSelection)
			*(*int32)(comPtr(ret)) = 0
			if ok && n.Role == RoleTable {
				nodes, _ := o.p.br.nodes()
				if len(selected(nodes, o.idx)) > 1 {
					*(*int32)(comPtr(ret)) = 1
				}
			}
			return hrOK
		}),
		syscall.NewCallback(func(this, ret uintptr) uintptr { // get_IsSelectionRequired
			*(*int32)(comPtr(ret)) = 0
			return hrOK
		}),
	)
}

func selItemVtable() []uintptr {
	choose := syscall.NewCallback(func(this uintptr) uintptr { // Select, AddToSelection
		o, n, ok := comNode(this, ifSelItem)
		if !ok || n.Invoke == nil {
			return hrUnavailable
		}
		if !n.Selected {
			o.p.br.post(n.Invoke)
		}
		return hrOK
	})
	return append(unknownMethods(ifSelItem), choose, choose,
		syscall.NewCallback(func(this uintptr) uintptr { return hrNotSupported }), // RemoveFromSelection
		syscall.NewCallback(func(this, ret uintptr) uintptr { // get_IsSelected
			_, n, ok := comNode(this, ifSelItem)
			*(*int32)(comPtr(ret)) = int32(b2i(ok && n.Selected))
			return hrOK
		}),
		syscall.NewCallback(func(this, ret uintptr) uintptr { // get_SelectionContainer
			o, n, ok := comNode(this, ifSelItem)
			comPut(ret, 0)
			if !ok || n.up == 0 {
				return hrOK
			}
			nodes, _ := o.p.br.nodes()
			if n.up <= len(nodes) && holdsSelection(nodes[n.up-1]) {
				t := o.p.obj(n.up - 1)
				t.refs.Add(1)
				comPut(ret, t.iface(ifSimple))
			}
			return hrOK
		}),
	)
}

func expandVtable() []uintptr {
	// set opens or closes the element; its Invoke flips it.
	set := func(open bool) uintptr {
		return syscall.NewCallback(func(this uintptr) uintptr {
			o, n, ok := comNode(this, ifExpand)
			if !ok || n.Invoke == nil {
				return hrUnavailable
			}
			if n.Expanded != open {
				o.p.br.post(n.Invoke)
			}
			return hrOK
		})
	}
	return append(unknownMethods(ifExpand), set(true), set(false),
		syscall.NewCallback(func(this, ret uintptr) uintptr { // get_ExpandCollapseState
			_, n, ok := comNode(this, ifExpand)
			*(*int32)(comPtr(ret)) = int32(b2i(ok && n.Expanded))
			return hrOK
		}),
	)
}

func rangeVtable() []uintptr {
	num := func(f func(Node) float64) uintptr {
		return syscall.NewCallback(func(this, ret uintptr) uintptr {
			_, n, ok := comNode(this, ifRange)
			if !ok {
				return hrUnavailable
			}
			*(*float64)(comPtr(ret)) = f(n)
			return hrOK
		})
	}
	return append(unknownMethods(ifRange),
		uiaValueMethod(func(this, bits uintptr) uintptr { // SetValue
			o, n, ok := comNode(this, ifRange)
			if !ok || n.set == nil {
				return hrUnavailable
			}
			v := math.Float64frombits(uint64(bits))
			if !(v >= n.Min && v <= n.Max) {
				return hrBadArg
			}
			o.p.br.post(func() { n.set(v) })
			return hrOK
		}),
		num(func(n Node) float64 { v, _ := rangeOf(n); return v }),
		syscall.NewCallback(func(this, ret uintptr) uintptr { // get_IsReadOnly
			_, n, ok := comNode(this, ifRange)
			comPut32(ret, int32(b2i(!ok || n.set == nil)))
			return hrOK
		}),
		num(func(n Node) float64 { return n.Max }),
		num(func(n Node) float64 { return n.Min }),
		num(func(n Node) float64 { return (n.Max - n.Min) / 10 }),
		num(func(n Node) float64 { return (n.Max - n.Min) / 100 }),
	)
}

// raiseDouble is raise for a number.
func (p *uiaProvider) raiseDouble(i int, prop uintptr, was, now float64) {
	var oldV, newV [3]uint64
	oldV = [3]uint64{vtR8, math.Float64bits(was)}
	newV = [3]uint64{vtR8, math.Float64bits(now)}
	call(pUiaRaiseProp, p.obj(i).iface(ifSimple), prop,
		uintptr(unsafe.Pointer(&oldV)), uintptr(unsafe.Pointer(&newV)))
}
