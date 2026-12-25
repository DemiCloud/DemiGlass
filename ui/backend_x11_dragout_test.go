//go:build linux

package ui

import (
	"image"
	"image/color"
	"os"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/jezek/xgb"
	"github.com/jezek/xgb/xproto"
)

// xdndPeer is a second client with an XDND-aware window: the drop target.
type xdndPeer struct {
	c   *xgb.Conn
	win xproto.Window
	at  map[string]xproto.Atom
}

func (p *xdndPeer) atom(name string) xproto.Atom {
	if a, ok := p.at[name]; ok {
		return a
	}
	r, err := xproto.InternAtom(p.c, false, uint16(len(name)), name).Reply()
	if err != nil {
		return 0
	}
	p.at[name] = r.Atom
	return r.Atom
}

// next is the next client message of type name to the peer, or ok false.
func (p *xdndPeer) next(name string) (d []uint32, ok bool) {
	want := p.atom(name)
	for end := time.Now().Add(2 * time.Second); time.Now().Before(end); time.Sleep(5 * time.Millisecond) {
		for {
			ev, _ := p.c.PollForEvent()
			if ev == nil {
				break
			}
			if m, is := ev.(xproto.ClientMessageEvent); is && m.Type == want {
				return m.Data.Data32, true
			}
		}
	}
	return nil, false
}

func TestX11DragOut(t *testing.T) {
	if os.Getenv("DEMIGLASS_TEST_WINDOWS") == "" {
		t.Skip("set DEMIGLASS_TEST_WINDOWS=1 to open a real window")
	}
	if os.Getenv("DISPLAY") == "" {
		t.Skip("no X display")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	xb := &x11Backend{}
	b := newSoftBackend(xb)
	if err := b.open(windowOpts{title: "src", size: Size{200, 100}}); err != nil {
		t.Skipf("cannot open an X window: %v", err)
	}
	defer b.close()
	b.show()

	c, err := xgb.NewConn()
	if err != nil {
		t.Skip(err)
	}
	defer c.Close()
	p := &xdndPeer{c: c, at: map[string]xproto.Atom{}}
	root := xproto.Setup(c).DefaultScreen(c).Root
	p.win, _ = xproto.NewWindowId(c)
	xproto.CreateWindow(c, 0, p.win, root, 600, 400, 100, 100, 0, xproto.WindowClassInputOutput, 0, xproto.CwOverrideRedirect, []uint32{1}) // no window manager in the way
	xproto.ChangeProperty(c, xproto.PropModeReplace, p.win, p.atom("XdndAware"), xproto.AtomAtom, 32, 1, []byte{5, 0, 0, 0})
	xproto.MapWindow(c, p.win)
	p.atom("XdndEnter")
	p.atom("XdndPosition")
	p.atom("XdndDrop")
	p.atom("XdndLeave")
	c.Sync()

	if !xb.dragOut(DragData{Files: []string{"/tmp/a b.txt"}, Text: "hi"}) {
		t.Fatal("dragOut refused")
	}
	xb.dragMotion(620, 420)
	if d, ok := p.next("XdndEnter"); !ok || xproto.Window(d[0]) != xb.win || d[1]>>24 != 5 || d[1]&1 == 0 {
		t.Fatalf("XdndEnter = %v %v", d, ok)
	}
	if d, ok := p.next("XdndPosition"); !ok || d[2] != 620<<16|420 {
		t.Fatalf("XdndPosition = %v %v", d, ok)
	}
	// the target accepts; the source then drops on release
	st := xproto.ClientMessageEvent{Format: 32, Window: xb.win, Type: p.atom("XdndStatus"),
		Data: xproto.ClientMessageDataUnionData32New([]uint32{uint32(p.win), 1, 0, 0, uint32(p.atom("XdndActionCopy"))})}
	xproto.SendEvent(c, false, xb.win, 0, string(st.Bytes()))
	c.Sync()
	xb.wait(200*time.Millisecond, func(Event) {})
	if !xb.xout.accept {
		t.Fatal("XdndStatus not taken")
	}
	xb.dragRelease()
	if _, ok := p.next("XdndDrop"); !ok {
		t.Fatal("no XdndDrop")
	}
	// the target asks for the data
	xproto.ConvertSelection(c, p.win, p.atom("XdndSelection"), p.atom("text/uri-list"), p.atom("DEST"), 0)
	c.Sync()
	xb.wait(200*time.Millisecond, func(Event) {})
	r, err := xproto.GetProperty(c, true, p.win, p.atom("DEST"), xproto.AtomAny, 0, 1024).Reply()
	if err != nil || strings.TrimSpace(string(r.Value)) != "file:///tmp/a%20b.txt" {
		t.Fatalf("uri-list = %+v %v", r, err)
	}
	fin := xproto.ClientMessageEvent{Format: 32, Window: xb.win, Type: p.atom("XdndFinished"),
		Data: xproto.ClientMessageDataUnionData32New([]uint32{uint32(p.win), 1, uint32(p.atom("XdndActionCopy")), 0, 0})}
	xproto.SendEvent(c, false, xb.win, 0, string(fin.Bytes()))
	c.Sync()
	xb.wait(200*time.Millisecond, func(Event) {})
	if xb.xout != nil {
		t.Fatal("drag state kept after XdndFinished")
	}
}

func TestX11DragIcon(t *testing.T) {
	if os.Getenv("DEMIGLASS_TEST_WINDOWS") == "" {
		t.Skip("set DEMIGLASS_TEST_WINDOWS=1 to open a real window")
	}
	if os.Getenv("DISPLAY") == "" {
		t.Skip("no X display")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	xb := &x11Backend{}
	b := newSoftBackend(xb)
	if err := b.open(windowOpts{title: "src", size: Size{200, 100}}); err != nil {
		t.Skipf("cannot open an X window: %v", err)
	}
	defer b.close()
	b.show()

	img := image.NewNRGBA(image.Rect(0, 0, 20, 10))
	for y := 0; y < 10; y++ {
		for x := 0; x < 20; x++ {
			img.Set(x, y, color.NRGBA{255, 0, 0, 255})
		}
	}
	if !xb.dragOut(DragData{Text: "hi", Image: img}) {
		t.Fatal("dragOut refused")
	}
	ic := xb.xout.icon
	if ic == nil {
		t.Skip("no 32-bit visual")
	}
	xb.dragMotion(300, 300)
	g, err := xproto.GetGeometry(xb.c, xproto.Drawable(ic.win)).Reply()
	if err != nil || g.Depth != 32 || g.X != 300+ic.offset || g.Y != 300+ic.offset || g.Width != 48 && int(g.Width) != int(48*xb.dpiScale+0.5) {
		t.Fatalf("icon geometry = %+v %v", g, err)
	}
	xb.dragCancel()
	if _, err := xproto.GetGeometry(xb.c, xproto.Drawable(ic.win)).Reply(); err == nil {
		t.Fatal("icon window kept after cancel")
	}
}
