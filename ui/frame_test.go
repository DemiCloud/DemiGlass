package ui

import (
	"image/color"
	"testing"
)

type frameRoot struct {
	f *Frame
	o FrameOpts
}

func (v frameRoot) Draw(c *Canvas, r Rect) { c.Frame(v.f, r, v.o) }
func (v frameRoot) Event(Event) bool       { return false }

func TestFrameDrawsAndAspectFits(t *testing.T) {
	f := NewFrame(2, 1)
	// XRGB: B, G, R, X bytes. Left pixel red, right pixel blue.
	f.Update([]byte{0, 0, 255, 0, 255, 0, 0, 0}, 0, FrameXRGB)
	s := NewSim(Config{Root: frameRoot{f, FrameOpts{Nearest: true}}}, 100, 100)
	img := s.Image()
	at := func(x, y int) color.NRGBA { return color.NRGBAModel.Convert(img.At(x, y)).(color.NRGBA) }
	if c := at(25, 50); c.R < 200 || c.B > 50 {
		t.Fatalf("left half is %v, want red", c)
	}
	if c := at(75, 50); c.B < 200 || c.R > 50 {
		t.Fatalf("right half is %v, want blue", c)
	}
	if c := at(50, 5); c.R > 50 && c.B > 50 { // 2:1 in a square: bands above and below
		t.Fatalf("band above the frame is %v, want the background", c)
	}
	// A later Update shows at the next frame without allocating a new image.
	f.Update([]byte{0, 255, 0, 255, 0, 255, 0, 255}, 0, FrameRGBA)
	s.Frame()
	img = s.Image()
	if c := at(25, 50); c.R > 50 || c.G < 200 {
		t.Fatalf("after Update the left half is %v, want green", c)
	}
}

func TestFrameUpdateIgnoresShortInput(t *testing.T) {
	f := NewFrame(4, 4)
	f.Update(make([]byte, 10), 0, FrameRGBA)
	if f.dirty && f.pix[0] != 0 {
		t.Fatal("short input changed the frame")
	}
	if w, h := f.Size(); w != 4 || h != 4 {
		t.Fatalf("size %dx%d", w, h)
	}
}

func TestFocusLostReachesRoot(t *testing.T) {
	got := false
	s := NewSim(Config{Root: focusRoot{&got}}, 50, 50)
	s.App().event(Event{Kind: EventFocusLost})
	if !got {
		t.Fatal("the view never saw EventFocusLost")
	}
}

type focusRoot struct{ got *bool }

func (focusRoot) Draw(*Canvas, Rect) {}
func (v focusRoot) Event(e Event) bool {
	if e.Kind == EventFocusLost {
		*v.got = true
	}
	return false
}
