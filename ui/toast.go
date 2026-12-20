package ui

import "time"

const (
	toastFor = 3 * time.Second // how long a toast stays
	toastMax = 3               // most shown at once; a newer one pushes out the oldest
)

type toast struct {
	text string
	at   time.Time
}

// Toast shows text in a small box at the bottom right of the window, above
// the status bar, for about three seconds. Up to three stack, newest at the
// bottom. Call it on the UI goroutine (see Post).
func (a *App) Toast(text string) {
	a.toasts = append(a.toasts, toast{text, a.now()})
	if len(a.toasts) > toastMax {
		a.toasts = a.toasts[len(a.toasts)-toastMax:]
	}
	a.dirty = true
	a.Announce(text)
}

// expireToasts drops the toasts that have run their time and reports whether
// any went.
func (a *App) expireToasts() bool {
	now, n := a.now(), 0
	for _, t := range a.toasts {
		if now.Sub(t.at) < toastFor {
			a.toasts[n] = t
			n++
		}
	}
	gone := n != len(a.toasts)
	a.toasts = a.toasts[:n]
	return gone
}

// drawToasts draws the live toasts over everything but the tooltip.
func (a *App) drawToasts() {
	a.expireToasts()
	if len(a.toasts) == 0 {
		return
	}
	th := a.theme
	pad, gap := a.either(12, cellW), a.either(8, 0)
	rad, b := a.deco(6), a.hair()
	lh := a.lineHeight(13, false)
	maxW := min(a.px(320), a.win.w-2*a.either(12, cellW))
	y := a.win.h - a.statusH() - a.either(12, 0)
	sh := th.Shadow
	if sh.A == 0 {
		sh = RGBA{0, 0, 0, 20}
	}
	for i := len(a.toasts) - 1; i >= 0; i-- { // newest at the bottom
		lines := a.wrap(a.toasts[i].text, maxW-2*pad, 13)
		w := int32(0)
		for _, l := range lines {
			w = max(w, a.textWidth(l, 13, false))
		}
		w += 2 * pad
		h := int32(len(lines))*lh + 2*a.either(8, 0)
		x, top := a.win.w-a.either(12, cellW)-w, y-h
		for k := int32(1); k <= 3 && !a.rd.cell; k++ {
			s := a.px(float64(k))
			a.round(x-s, top-s+a.px(2), w+2*s, h+2*s, rad+s, sh)
		}
		a.round(x-b, top-b, w+2*b, h+2*b, rad, th.Line)
		a.round(x, top, w, h, rad, th.Popup)
		for j, l := range lines {
			a.text(l, x+pad, top+a.either(8, 0)+int32(j)*lh, 13, false, th.Text)
		}
		y = top - gap
	}
}

// noticeState is what the window tells the user without asking: this frame's
// Status text, the Say message, and the Toasts still showing.
type noticeState struct {
	status  string // this frame's Status
	message string
	msgErr  bool
	msgAt   time.Time

	toasts []toast // Toast notifications still showing, oldest first
}
