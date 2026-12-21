package ui

// dropPanel draws a zone big enough to hold an icon as a panel: a translucent
// wash over the area, a dashed border inset from its edge, a download icon and
// the hint under it. It reports false for a small zone, which the caller
// draws as a plain highlight instead.
func (a *App) dropPanel(z dropTgt, fill, accent RGBA, on bool) bool {
	r := z.r
	lh := a.lineHeight(13, true)
	icon := min(r.W, r.H) / 3
	icon = min(icon, 4*lh)
	if z.style == DropHighlight || r.H < icon+3*lh+2*lh || r.W < 2*icon || icon < lh {
		return false
	}
	m := a.metrics()
	t := max(a.ux(m.DropBorder)/2, 1)
	a.fill(r.X, r.Y, r.W, r.H, fill)
	// Dashed border, inset so it floats inside the wash.
	in := max(a.ux(m.Gap), 2)
	dash := max(a.ux(m.DropDash), t)
	line := accent
	if !on {
		line.A = 160
	}
	x0, y0, x1, y1 := r.X+in, r.Y+in, r.X+r.W-in, r.Y+r.H-in
	for x := x0; x < x1; x += 2 * dash {
		w := min(dash, x1-x)
		a.fill(x, y0, w, t, line)
		a.fill(x, y1-t, w, t, line)
	}
	for y := y0; y < y1; y += 2 * dash {
		h := min(dash, y1-y)
		a.fill(x0, y, t, h, line)
		a.fill(x1-t, y, t, h, line)
	}
	// Icon over hint, centred as one block.
	gap := lh / 2
	hint := ""
	th := int32(0)
	if z.hint != "" {
		hint = a.ellipsize(z.hint, max(r.W-4*in, 0), 13, true)
		th = a.lineHeight(13, true)
	}
	top := r.Y + (r.H-(icon+gap+th))/2
	a.dropIcon(r.X+r.W/2, top, icon, max(icon/10, 1), line)
	if hint != "" {
		a.text(hint, r.X+(r.W-a.textWidth(hint, 13, true))/2, top+icon+gap, 13, true, a.theme.Text)
	}
	return true
}

// dropIcon draws a tray with an arrow dropping into it, icon px square, its
// top middle at cx, y.
func (a *App) dropIcon(cx, y, icon, t int32, c RGBA) {
	left := cx - icon/2
	base := y + icon - t
	a.fill(left, base-icon/5, t, icon/5+t, c)        // tray, left wall
	a.fill(left+icon-t, base-icon/5, t, icon/5+t, c) // right wall
	a.fill(left, base, icon, t, c)                   // floor
	a.fill(cx-t/2, y, t, icon*5/8, c)                // shaft
	head := icon / 4
	tip := y + icon*5/8
	for i := int32(0); i <= head; i++ { // head, a stepped V whose point meets the shaft's end
		a.fill(cx-(head-i)-t/2, tip-head+i, t, t, c)
		a.fill(cx+(head-i)-t/2, tip-head+i, t, t, c)
	}
}
