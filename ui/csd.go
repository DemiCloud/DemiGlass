package ui

// A framed window on a compositor that draws no frame (Wayland without
// xdg-decoration, as GNOME and WSLg) gets a title bar from the toolkit: the
// title and the minimize, maximize and close buttons. The empty space moves
// the window and a double click maximizes it; the backend adds the resize
// edges. The window grows by the bar's height so the app's area keeps its size.

// clientDecorator is implemented by a driver that may need the toolkit to
// draw the title bar of a framed window.
type clientDecorator interface {
	clientDeco() bool
}

// csdState is the toolkit-drawn title bar of a framed window, if any.
type csdState struct {
	on   bool
	h    int32 // the bar's height, device pixels
	capX int32 // where the buttons start, set by the last draw
}

// csdLogicalH is the title bar's height in logical pixels, for the window size.
func (a *App) csdLogicalH() int32 { return int32(a.metrics().ControlH) + 4 }

// csdHeight is the title bar's height in device pixels.
func (a *App) csdHeight() int32 { return a.uy(a.metrics().ControlH) + a.uy(4) }

// drawChrome draws the title bar and returns the height it took.
func (a *App) drawChrome() int32 {
	if !a.csd.on {
		return 0
	}
	h := a.csd.h
	r := Rect{0, 0, a.win.w, h}
	c := &Canvas{a}
	a.fill(0, 0, a.win.w, h, a.theme.MenuBar)
	a.csd.capX = c.CaptionButtons(r)
	title := a.cfg.Title
	x := a.ux(12)
	a.pushClip(0, 0, max(a.csd.capX, 0), h)
	a.text(title, x, a.uy(a.metrics().PadSmall)*3/2, 13, false, a.theme.Text)
	a.popClip()
	a.fill(0, h-1, a.win.w, 1, a.theme.Line)
	return h
}

// chromeHit is Config.HitTest for the title bar.
func (a *App) chromeHit(x, y int32) HitRegion {
	if a.csd.on && y < a.csd.h && x < a.csd.capX && a.csd.capX > 0 {
		return HitDrag
	}
	return HitNormal
}
