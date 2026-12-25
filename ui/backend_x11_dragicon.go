//go:build linux

package ui

import (
	"github.com/jezek/xgb/shape"
	"github.com/jezek/xgb/xproto"
)

// The drag image: a small override-redirect ARGB window that follows the
// pointer, a few pixels off it, with an empty input region so it never hides
// the window under the pointer from the XDND target lookup.

type xdndIcon struct {
	win    xproto.Window
	cmap   xproto.Colormap
	w, h   int
	mapped bool
	offset int16
}

// dragIconOpen creates the icon window for img, or nothing if there is no
// image or no 32-bit TrueColor visual.
func (b *x11Backend) dragIconOpen(img DragData) {
	if img.Image == nil || b.msb {
		return
	}
	scale := b.dpiScale
	if scale <= 0 {
		scale = 1
	}
	pix, w, h := dragIconBGRA(img.Image, int(48*scale+0.5))
	if pix == nil {
		return
	}
	scr := xproto.Setup(b.c).DefaultScreen(b.c)
	var vis xproto.Visualid
	for _, d := range scr.AllowedDepths {
		if d.Depth != 32 {
			continue
		}
		for _, v := range d.Visuals {
			if v.Class == xproto.VisualClassTrueColor && v.RedMask == 0xff0000 && v.GreenMask == 0xff00 && v.BlueMask == 0xff {
				vis = v.VisualId
			}
		}
	}
	if vis == 0 {
		return
	}
	cmap, err1 := xproto.NewColormapId(b.c)
	win, err2 := xproto.NewWindowId(b.c)
	pm, err3 := xproto.NewPixmapId(b.c)
	if err1 != nil || err2 != nil || err3 != nil {
		return
	}
	if xproto.CreateColormapChecked(b.c, xproto.ColormapAllocNone, cmap, b.root, vis).Check() != nil {
		return
	}
	xproto.CreatePixmap(b.c, 32, pm, xproto.Drawable(b.root), uint16(w), uint16(h))
	xproto.PutImage(b.c, xproto.ImageFormatZPixmap, xproto.Drawable(pm), b.gc, uint16(w), uint16(h), 0, 0, 0, 32, pix)
	// a border pixel and colormap are required when the depth differs from the parent's
	err := xproto.CreateWindowChecked(b.c, 32, win, b.root, -int16(w), -int16(h), uint16(w), uint16(h), 0,
		xproto.WindowClassInputOutput, vis,
		xproto.CwBackPixmap|xproto.CwBorderPixel|xproto.CwOverrideRedirect|xproto.CwColormap,
		[]uint32{uint32(pm), 0, 1, uint32(cmap)}).Check()
	xproto.FreePixmap(b.c, pm)
	if err != nil {
		xproto.FreeColormap(b.c, cmap)
		return
	}
	if shape.Init(b.c) == nil { // let the pointer and XDND lookups see through it
		shape.Rectangles(b.c, shape.SoSet, shape.SkInput, 0, win, 0, 0, nil)
	}
	b.xout.icon = &xdndIcon{win: win, cmap: cmap, w: w, h: h, offset: int16(12*scale + 0.5)}
}

// dragIconMove puts the icon beside the root point x, y, showing it first.
func (b *x11Backend) dragIconMove(x, y int16) {
	ic := b.xout.icon
	if ic == nil {
		return
	}
	xproto.ConfigureWindow(b.c, ic.win, xproto.ConfigWindowX|xproto.ConfigWindowY|xproto.ConfigWindowStackMode,
		[]uint32{uint32(int32(x + ic.offset)), uint32(int32(y + ic.offset)), xproto.StackModeAbove})
	if !ic.mapped {
		ic.mapped = true
		xproto.MapWindow(b.c, ic.win)
	}
}

// dragIconClose destroys the icon window.
func (b *x11Backend) dragIconClose() {
	if x := b.xout; x != nil && x.icon != nil {
		xproto.DestroyWindow(b.c, x.icon.win)
		xproto.FreeColormap(b.c, x.icon.cmap)
		x.icon = nil
	}
}
