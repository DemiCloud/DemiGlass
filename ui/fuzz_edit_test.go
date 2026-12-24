package ui

import "testing"

type fuzzEditView struct {
	f *Field
	t *TextArea
}

func (v *fuzzEditView) Draw(c *Canvas, r Rect) {
	c.Field(v.f, r.X+10, r.Y+10, 200)
	c.TextArea(v.t, Rect{X: r.X + 10, Y: r.Y + 60, W: 250, H: 120}, false)
}
func (v *fuzzEditView) Event(e Event) bool { return false }

var fuzzKeys = []int32{
	KeyBackspace, KeyDelete, KeyLeft, KeyRight, KeyUp, KeyDown, KeyHome, KeyEnd,
	KeyReturn, KeyA, KeyC, KeyV, KeyX, KeyZ, KeyTab,
}

// FuzzEdit drives a Field and a TextArea with arbitrary keys and text: no
// panic, and the carets stay inside the text.
func FuzzEdit(f *testing.F) {
	f.Add([]byte("hello\x00\x01\x02\x03"), "héllo wörld\n日本語")
	f.Add([]byte{0, 0, 1, 1, 2, 3, 4, 5, 6, 7}, "")
	f.Add([]byte{8, 9, 10, 11, 12, 13, 14}, "a\r\nb\tc\x00")
	f.Fuzz(func(t *testing.T, ops []byte, text string) {
		old := sys
		defer func() { sys = old }()
		sys = &clipDrv{}
		if len(ops) > 200 || len(text) > 256 {
			t.Skip()
		}
		v := &fuzzEditView{f: &Field{}, t: NewTextArea("")}
		s := NewSim(Config{Root: v}, 300, 200)
		for _, focus := range []func(){func() { s.Click(20, 20) }, func() { s.Click(40, 80) }} {
			focus()
			for i, op := range ops {
				if len(v.f.Text) > 1024 || len(v.t.Text()) > 1024 { // paste can double the text each round
					break
				}
				switch {
				case op >= 128:
					s.Type(text)
				case op%2 == 0:
					mods := []string{}
					if op&0x20 != 0 {
						mods = append(mods, "shift")
					}
					if op&0x40 != 0 {
						mods = append(mods, "ctrl")
					}
					s.Key(fuzzKeys[int(op>>1)%len(fuzzKeys)], mods...)
				default:
					if i%2 == 0 {
						s.Type(string(rune(op)))
					} else {
						s.Preedit(text, int(op))
					}
				}
				if v.f.cur < 0 || v.f.cur > len(v.f.Text) {
					t.Fatalf("field caret %d, text %q", v.f.cur, v.f.Text)
				}
				if v.t.row < 0 || v.t.row >= len(v.t.lines) && len(v.t.lines) > 0 {
					t.Fatalf("area row %d of %d", v.t.row, len(v.t.lines))
				}
			}
		}
	})
}
