//go:build tui

package ui

// The terminal backend: tcell is the driver (input, clipboard, output) and a
// cellPainter draws the frame on a virtual grid of 8x16 pixel cells. Selected
// with DEMIGLASS_BACKEND=tui, and on Linux when neither WAYLAND_DISPLAY nor
// DISPLAY is set. The window is the terminal: cols*8 x rows*16 pixels, scale 1.

import (
	"bytes"
	"fmt"
	"image"
	"os"
	"os/exec"
	"os/signal"
	"slices"
	"syscall"
	"time"
	"unicode"

	"github.com/gdamore/tcell/v2"
)

// tuiScreen makes the terminal screen; tests replace it with a simulation.
var tuiScreen = func() (tcell.Screen, error) { return tcell.NewScreen() }

// newTUIBackend is the terminal backend.
func newTUIBackend() backend {
	return &tuiBackend{cellPainter: newCellPainter(), wakec: make(chan struct{}, 1)}
}

func tuiRequested() bool { return os.Getenv("DEMIGLASS_BACKEND") == "tui" }

type tuiBackend struct {
	*cellPainter
	scr   tcell.Screen
	evs   chan tcell.Event
	quit  chan struct{}
	wakec chan struct{}
	sigc  chan os.Signal
	out   []Event
	ascii bool // draw plain ASCII stand-ins for box and symbol glyphs
	caps  termCaps

	sixels map[sixelKey][]byte // encoded pictures by source and pixel size
	shown  []shownImage        // pictures on screen as of the last present

	pasting bool // inside a bracketed paste
	paste   []rune

	cb      string // the clipboard as last set here or reported by the terminal
	btn     tcell.ButtonMask
	lastCx  int // last pointer cell
	lastCy  int
	clickAt time.Time
	clicks  uint8
}

func (b *tuiBackend) open(o windowOpts) error {
	b.caps = detectTermCaps() // before the screen takes the terminal over
	scr, err := tuiScreen()
	if err != nil {
		return err
	}
	if err := scr.Init(); err != nil {
		return err
	}
	scr.EnableMouse()
	scr.EnablePaste()
	scr.HideCursor()
	scr.SetTitle(o.title)
	b.scr = scr
	b.ascii = asciiTerm(scr.CharacterSet())
	b.evs, b.quit = make(chan tcell.Event, 64), make(chan struct{})
	go func() {
		for {
			ev := scr.PollEvent()
			if ev == nil {
				return
			}
			select {
			case b.evs <- ev:
			case <-b.quit:
				return
			}
		}
	}()
	// A terminated or hung-up process still leaves the alternate screen:
	// the signal becomes a close request, and Run's deferred close restores
	// the terminal.
	b.sigc = make(chan os.Signal, 1)
	signal.Notify(b.sigc, syscall.SIGTERM, syscall.SIGHUP)
	go func() {
		select {
		case <-b.sigc:
			_ = scr.PostEvent(tcell.NewEventInterrupt(termSignal{}))
		case <-b.quit:
		}
	}()
	scr.GetClipboard()
	b.size()
	return nil
}

// termSignal is the data of the interrupt posted for SIGTERM and SIGHUP.
type termSignal struct{}

func (b *tuiBackend) close() {
	if b.scr == nil {
		return
	}
	signal.Stop(b.sigc)
	close(b.quit)
	b.scr.Fini()
	b.scr = nil
}

// attach gives the terminal to cmd until it exits, then takes it back and
// repaints everything. SIGINT and SIGQUIT are held off while it runs.
func (b *tuiBackend) attach(cmd *exec.Cmd) error {
	if err := b.scr.Suspend(); err != nil {
		return err
	}
	// Ctrl+C reaches the whole foreground group: only the child may take it.
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, syscall.SIGINT, syscall.SIGQUIT)
	runErr := cmd.Run()
	signal.Stop(sig)
	if err := b.scr.Resume(); err != nil {
		return err
	}
	b.scr.Sync()
	b.shown = nil
	return runErr
}

func (b *tuiBackend) size() (winW, winH, pixW, pixH int32, dpi float64) {
	cols, rows := b.scr.Size()
	b.resize(cols, rows)
	w, h := int32(cols*cellW), int32(rows*cellH)
	return w, h, w, h, 1
}

func (b *tuiBackend) wait(timeout time.Duration, handle func(Event)) {
	if len(b.out) == 0 {
		t := time.NewTimer(timeout)
		select {
		case ev := <-b.evs:
			b.translate(ev)
		case <-b.wakec:
		case <-t.C:
		}
		t.Stop()
	}
	for more := true; more; {
		select {
		case ev := <-b.evs:
			b.translate(ev)
		default:
			more = false
		}
	}
	out := b.out
	b.out = nil
	for _, e := range out {
		handle(e)
	}
}

func (b *tuiBackend) wake() {
	select {
	case b.wakec <- struct{}{}:
	default:
	}
}

func (b *tuiBackend) startTextInput()            {}
func (b *tuiBackend) setIME(on bool, caret Rect) {}
func (b *tuiBackend) setTitle(s string)          { b.scr.SetTitle(s) }
func (b *tuiBackend) show()                      {}
func (b *tuiBackend) raise()                     {}
func (b *tuiBackend) maximize()                  {}
func (b *tuiBackend) restore()                   {}
func (b *tuiBackend) minimize()                  {}
func (b *tuiBackend) maximized() bool            { return true }
func (b *tuiBackend) position() (Point, bool)    { return Point{}, false }
func (b *tuiBackend) windowHandle() uintptr      { return 0 }
func (b *tuiBackend) setCursor(c Cursor)         {}
func (b *tuiBackend) setCursorVisible(bool)      {}

func (b *tuiBackend) presentRGBA(buf []byte, w, h, stride int) {}

// clipboard is the last text known; the terminal answers a request
// asynchronously, so each call also asks for a fresh copy (OSC 52).
func (b *tuiBackend) clipboard() string {
	if b.scr != nil {
		b.scr.GetClipboard()
	}
	return b.cb
}

func (b *tuiBackend) setClipboard(s string) {
	b.cb = s
	if b.scr != nil {
		b.scr.SetClipboard([]byte(s))
	}
}

// present writes the cell grid to the terminal.
func (b *tuiBackend) present() {
	if b.scr == nil {
		return
	}
	for y := 0; y < b.rows; y++ {
		for x := 0; x < b.cols; x++ {
			k := b.cells[y*b.cols+x]
			if k.r == -1 {
				continue
			}
			st := tcell.StyleDefault.
				Foreground(tcell.NewRGBColor(int32(k.fg.R), int32(k.fg.G), int32(k.fg.B))).
				Background(tcell.NewRGBColor(int32(k.bg.R), int32(k.bg.G), int32(k.bg.B)))
			if k.attr&attrBold != 0 {
				st = st.Bold(true)
			}
			if k.attr&attrUnder != 0 {
				st = st.Underline(true)
			}
			if k.attr&attrStrike != 0 {
				st = st.StrikeThrough(true)
			}
			if k.attr&attrRev != 0 {
				st = st.Reverse(true)
			}
			if k.attr&attrDim != 0 {
				st = st.Dim(true)
			}
			s := " "
			if k.r != 0 {
				r := k.r
				if b.ascii {
					r = asciiGlyph(r)
				}
				s = string(r)
			}
			b.scr.Put(x, y, s, st)
		}
	}
	b.scr.Show()
	b.showImages()
}

// translate turns one tcell event into zero or more Events.
func (b *tuiBackend) translate(ev tcell.Event) {
	switch ev := ev.(type) {
	case *tcell.EventResize:
		b.scr.Sync()
		b.shown = nil // the screen was redrawn without the pictures
		b.out = append(b.out, Event{Kind: eventResize})
	case *tcell.EventClipboard:
		b.cb = string(ev.Data())
	case *tcell.EventPaste:
		b.pasting = ev.Start()
		if !b.pasting && len(b.paste) > 0 {
			text := string(b.paste)
			if files := pastedFiles(text); len(files) > 0 {
				b.out = append(b.out, Event{Kind: eventPastePaths, Text: text, Files: files,
					X: int32(b.lastCx*cellW + cellW/2), Y: int32(b.lastCy*cellH + cellH/2)})
			} else {
				b.out = append(b.out, Event{Kind: EventText, Text: text})
			}
		}
		b.paste = b.paste[:0]
	case *tcell.EventKey:
		if b.pasting {
			b.pasteKey(ev)
			return
		}
		b.key(ev)
	case *tcell.EventMouse:
		b.mouse(ev)
	case *tcell.EventInterrupt:
		if _, ok := ev.Data().(termSignal); ok {
			b.out = append(b.out, Event{Kind: eventQuit})
			break
		}
		b.out = append(b.out, Event{Kind: eventOther})
	}
}

var tuiKeys = map[tcell.Key]int32{
	tcell.KeyEnter: scReturn, tcell.KeyEsc: scEscape, tcell.KeyBackspace: scBackspace,
	tcell.KeyTab: scTab, tcell.KeyUp: scUp, tcell.KeyDown: scDown, tcell.KeyLeft: scLeft,
	tcell.KeyRight: scRight, tcell.KeyHome: scHome, tcell.KeyEnd: scEnd,
	tcell.KeyPgUp: scPageUp, tcell.KeyPgDn: scPageDown, tcell.KeyDelete: scDelete,
	tcell.KeyInsert: KeyInsert,
}

const (
	usPlain   = "-=[]\\;'`,./"
	usShifted = "_+{}|:\"~<>?"
	usNums    = "!@#$%^&*()"
)

// runeKey is the scancode of the key that types r on a US layout, and
// whether Shift is held to type it; 0 if none.
func runeKey(r rune) (sc int32, shift bool) {
	switch {
	case r >= 'a' && r <= 'z':
		return KeyA + int32(r-'a'), false
	case r >= 'A' && r <= 'Z':
		return KeyA + int32(r-'A'), true
	case r >= '1' && r <= '9':
		return Key1 + int32(r-'1'), false
	case r == '0':
		return Key0, false
	case r == ' ':
		return KeySpace, false
	}
	for i, p := range usPlain {
		if p == r {
			return [...]int32{KeyMinus, KeyEqual, KeyLeftBracket, KeyRightBracket, KeyBackslash, KeySemicolon, KeyQuote, KeyGrave, KeyComma, KeyPeriod, KeySlash}[i], false
		}
	}
	for i, p := range []rune(usShifted) {
		if p == r {
			return [...]int32{KeyMinus, KeyEqual, KeyLeftBracket, KeyRightBracket, KeyBackslash, KeySemicolon, KeyQuote, KeyGrave, KeyComma, KeyPeriod, KeySlash}[i], true
		}
	}
	for i, p := range usNums {
		if p == r {
			return [...]int32{Key1, Key2, Key3, Key4, Key5, Key6, Key7, Key8, Key9, Key0}[i], true
		}
	}
	return 0, false
}

// pasteKey collects one key of a bracketed paste; the whole paste is sent as
// one EventText, so it never fires shortcuts or Enter.
func (b *tuiBackend) pasteKey(ev *tcell.EventKey) {
	switch ev.Key() {
	case tcell.KeyRune:
		b.paste = append(b.paste, ev.Rune())
	case tcell.KeyEnter:
		b.paste = append(b.paste, '\n')
	case tcell.KeyTab:
		b.paste = append(b.paste, '\t')
	}
}

func (b *tuiBackend) key(ev *tcell.EventKey) {
	mod := ev.Modifiers()
	e := Event{Kind: EventKey, Ctrl: mod&tcell.ModCtrl != 0, Shift: mod&tcell.ModShift != 0, Alt: mod&tcell.ModAlt != 0}
	k := ev.Key()
	switch {
	case k == tcell.KeyBacktab:
		e.Key, e.Shift = scTab, true
	case k >= tcell.KeyF1 && k <= tcell.KeyF12:
		e.Key = KeyF1 + int32(k-tcell.KeyF1)
	case k == tcell.KeyRune:
		r := ev.Rune()
		sc, shift := runeKey(r)
		e.Key, e.Shift = sc, e.Shift || shift
		if sc == 0 && !unicode.IsPrint(r) {
			return
		}
		if sc != 0 {
			b.out = append(b.out, e)
		}
		if !e.Ctrl && !e.Alt {
			b.out = append(b.out, Event{Kind: EventText, Text: string(r)})
		}
		return
	case k >= tcell.KeyCtrlA && k <= tcell.KeyCtrlZ && tuiKeys[k] == 0:
		e.Key, e.Ctrl = KeyA+int32(k-tcell.KeyCtrlA), true
	default:
		sc, ok := tuiKeys[k]
		if !ok {
			return
		}
		e.Key = sc
	}
	b.out = append(b.out, e)
}

func (b *tuiBackend) mouse(ev *tcell.EventMouse) {
	cx, cy := ev.Position()
	x, y := int32(cx*cellW+cellW/2), int32(cy*cellH+cellH/2)
	now, prev := ev.Buttons(), b.btn
	mod := ev.Modifiers()
	ctrl, shift, alt := mod&tcell.ModCtrl != 0, mod&tcell.ModShift != 0, mod&tcell.ModAlt != 0
	b.btn = now & (tcell.Button1 | tcell.Button2 | tcell.Button3)
	if cx != b.lastCx || cy != b.lastCy || now == prev || now&(tcell.WheelUp|tcell.WheelDown|tcell.WheelLeft|tcell.WheelRight) != 0 {
		b.out = append(b.out, Event{Kind: EventMouseMove, X: x, Y: y})
	}
	b.lastCx, b.lastCy = cx, cy
	if now&tcell.WheelUp != 0 {
		b.out = append(b.out, Event{Kind: EventWheel, X: x, Y: y, Wheel: 1, Ctrl: ctrl, Shift: shift, Alt: alt})
	}
	if now&tcell.WheelDown != 0 {
		b.out = append(b.out, Event{Kind: EventWheel, X: x, Y: y, Wheel: -1, Ctrl: ctrl, Shift: shift, Alt: alt})
	}
	if now&tcell.WheelLeft != 0 {
		b.out = append(b.out, Event{Kind: EventWheelX, X: x, Y: y, Wheel: -1, Ctrl: ctrl, Shift: shift, Alt: alt})
	}
	if now&tcell.WheelRight != 0 {
		b.out = append(b.out, Event{Kind: EventWheelX, X: x, Y: y, Wheel: 1, Ctrl: ctrl, Shift: shift, Alt: alt})
	}
	for _, m := range [...]struct {
		mask tcell.ButtonMask
		btn  uint8
	}{{tcell.Button1, 1}, {tcell.Button3, 2}, {tcell.Button2, 3}} {
		switch {
		case now&m.mask != 0 && prev&m.mask == 0:
			t := time.Now()
			if t.Sub(b.clickAt) < 500*time.Millisecond && b.clicks < 3 {
				b.clicks++
			} else {
				b.clicks = 1
			}
			b.clickAt = t
			b.out = append(b.out, Event{Kind: EventMouseDown, X: x, Y: y, Button: m.btn, Clicks: b.clicks, Ctrl: ctrl, Shift: shift, Alt: alt})
		case now&m.mask == 0 && prev&m.mask != 0:
			b.out = append(b.out, Event{Kind: EventMouseUp, X: x, Y: y, Button: m.btn, Ctrl: ctrl, Shift: shift, Alt: alt})
		}
	}
}

type sixelKey struct {
	img  image.Image
	w, h int
}

// shownImage is a picture drawn over its cells, and the signature of the cells
// then: it stays until they are redrawn.
type shownImage struct {
	pl  imagePlace
	sig uint64
}

// showImages draws the placed pictures over their placeholders where the
// terminal speaks Sixel. A picture already on screen is left alone while its
// cells are unchanged, as the screen only rewrites cells that changed.
func (b *tuiBackend) showImages() {
	if !b.caps.Sixel || b.ascii {
		return
	}
	tty, ok := b.scr.Tty()
	if !ok {
		return
	}
	cw, ch := b.caps.CellW, b.caps.CellH
	if cw <= 0 || ch <= 0 {
		cw, ch = cellW, cellH
	}
	var now []shownImage
	var buf bytes.Buffer
	for _, pl := range b.places {
		sig, ok := b.intact(pl)
		if !ok {
			continue
		}
		cur := shownImage{pl, sig}
		now = append(now, cur)
		if slices.Contains(b.shown, cur) {
			continue
		}
		w, h := (pl.c1-pl.c0)*cw, (pl.r1-pl.r0)*ch
		k := sixelKey{pl.img, w, h}
		data, ok := b.sixels[k]
		if !ok {
			if len(b.sixels) >= 16 {
				clear(b.sixels)
			}
			if b.sixels == nil {
				b.sixels = map[sixelKey][]byte{}
			}
			data = sixel(pl.img, w, h)
			b.sixels[k] = data
		}
		// Save the cursor, turn sixel scrolling off so a picture at the
		// bottom edge does not scroll the screen, draw, and restore.
		fmt.Fprintf(&buf, "\x1b7\x1b[?80h\x1b[%d;%dH", pl.r0+1, pl.c0+1)
		buf.Write(data)
		buf.WriteString("\x1b[?80l\x1b8")
	}
	b.shown = now
	if buf.Len() > 0 {
		_, _ = tty.Write(buf.Bytes())
	}
}
