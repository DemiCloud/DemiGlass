package ui

import "time"

// tipDelay is how long the pointer rests on a rectangle before its tooltip
// shows.
const tipDelay = 500 * time.Millisecond

type tipKey struct {
	r     Rect
	s     string
	wait  time.Duration // the rest before it shows
	popup bool          // asked for by an item of an open popup
}

// tipState is the tooltip bookkeeping inside App.
type tipState struct {
	tipNext  tipKey    // asked for this frame, if the pointer is over it
	tipShown tipKey    // asked for last frame
	tipSince time.Time // when the pointer came to rest
	tipHide  bool      // dismissed by a click or key until the pointer moves
}

// Tooltip shows text in a small box near the pointer once the pointer has
// rested over r for half a second. Call it every frame from Draw, like any
// widget. Moving the pointer, clicking or pressing a key dismisses the tip
// until the pointer moves again.
func (c *Canvas) Tooltip(r Rect, text string) { c.tooltipAfter(r, text, tipDelay) }

// tooltipAfter is Tooltip with its own delay, for data read by pointing.
func (c *Canvas) tooltipAfter(r Rect, text string, wait time.Duration) {
	if text != "" && c.a.ax.on {
		c.a.ax.tips = append(c.a.ax.tips, a11yRegion{r, text})
	}
	if text != "" && c.Hovered(r) {
		c.a.tipNext = tipKey{r: r, s: text, wait: wait}
	}
}

// tipEvent restarts the wait when the pointer moves and dismisses the tip on
// a click or key.
func (a *App) tipEvent(e Event) {
	switch e.Kind {
	case EventMouseMove:
		a.tipSince, a.tipHide = a.now(), false
	case EventMouseDown, EventKey, EventText:
		a.tipHide = true
	}
}

// resolveTip turns this frame's Tooltip request into a.tip once the delay is
// up, and keeps the app redrawing while it waits.
func (a *App) resolveTip() {
	k := a.tipNext
	a.tipNext = tipKey{}
	if k.s == "" {
		a.tipShown = tipKey{}
		return
	}
	if k != a.tipShown {
		a.tipShown, a.tipSince, a.tipHide = k, a.now(), false
	}
	if a.tipHide || a.popup != nil && !k.popup {
		return
	}
	if a.now().Sub(a.tipSince) < k.wait {
		a.dirty = true
		return
	}
	a.tip = k.s
}
