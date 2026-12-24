package ui

import "testing"

// wrapView runs fn on every Draw, in the root view.
type wrapView struct{ fn func(c *Canvas, r Rect) }

func (v *wrapView) Draw(c *Canvas, r Rect) {
	if v.fn != nil {
		v.fn(c, r)
	}
}
func (v *wrapView) Event(Event) bool { return false }

func wrapSim(fn func(c *Canvas, r Rect)) *Sim {
	return NewSim(Config{Root: &wrapView{fn}}, 400, 300)
}

func TestCanvasMetricsWrappers(t *testing.T) {
	var c0 *Canvas
	s := wrapSim(func(c *Canvas, r Rect) { c0 = c })
	c := c0
	if c.App() != s.App() || c.Theme() != &s.App().theme {
		t.Fatal("App/Theme")
	}
	if c.Px(10) != 10 || c.Cells() || c.Cols(7, 3) != 7 || c.Rows(9, 2) != 9 {
		t.Fatalf("Px %d Cells %v Cols %d Rows %d", c.Px(10), c.Cells(), c.Cols(7, 3), c.Rows(9, 2))
	}
	if c.RowHeight() <= 0 || c.LineHeight(13, false) <= 0 {
		t.Fatal("heights")
	}
	if w := c.TextWidth("Hello", 13, false); w <= 0 || c.TextWidth("Hello!", 13, false) <= w {
		t.Fatalf("TextWidth %d", w)
	}
	long := "a long line of text that cannot fit"
	if got := c.Ellipsize(long, 60, 13, false); got == long || len(got) == 0 {
		t.Fatalf("Ellipsize %q", got)
	}
	if lines := c.Wrap(long, 80, 13); len(lines) < 2 {
		t.Fatalf("Wrap %q", lines)
	}
	s.Move(30, 40)
	if x, y := c.Mouse(); x != 30 || y != 40 {
		t.Fatalf("Mouse %d,%d", x, y)
	}
}

func TestCanvasDrawWrappers(t *testing.T) {
	var widths []int32
	var clicks int
	s := wrapSim(func(c *Canvas, r Rect) {
		widths = widths[:0]
		red := RGBA{255, 0, 0, 255}
		c.Fill(Rect{0, 0, 10, 10}, red)
		c.Round(Rect{20, 0, 10, 10}, 3, red)
		c.Outline(Rect{40, 0, 10, 10}, 3, 1, red, RGBA{})
		c.PushClip(Rect{0, 20, 200, 30})
		widths = append(widths,
			c.Text("plain", 0, 20, 13, false, red),
			c.StrikeText("struck", 60, 20, 13, true, red),
			c.MonoText("mono", 130, 20, red))
		c.PopClip()
		c.OnClick(Rect{0, 60, 50, 20}, func(bool) { clicks++ })
		widths = append(widths, c.SelText("reg", "\n", "selectable", 0, 90, 13, false, red))
		c.Scrollbar(380, 0, 100, 0, 5, 20)
	})
	for i, w := range widths {
		if w <= 0 {
			t.Errorf("width %d = %d", i, w)
		}
	}
	for _, want := range []string{"plain", "struck", "mono", "selectable"} {
		if !s.Has(want) {
			t.Errorf("%q not drawn: %s", want, s.Dump())
		}
	}
	s.Click(10, 70)
	if clicks != 1 {
		t.Fatalf("OnClick ran %d times", clicks)
	}
}

func TestCanvasStatusAndSay(t *testing.T) {
	s := NewSim(Config{}, 400, 300) // a page, so the status bar is there
	s.App().pages[0].view = &wrapView{func(c *Canvas, r Rect) { c.Status("frame status") }}
	s.Frame()
	if !s.Has("frame status") {
		t.Fatalf("Status not shown: %s", s.Dump())
	}
	s.App().pages[0].view = &wrapView{}
	(&Canvas{s.App()}).Say("saved ok", false)
	s.Frame()
	if !s.Has("saved ok") || s.Has("frame status") {
		t.Fatalf("Say: %s", s.Dump())
	}
	(&Canvas{s.App()}).Say("broke", true)
	s.Frame()
	if !s.Has("broke") || !s.App().msgErr {
		t.Fatalf("error Say: %s", s.Dump())
	}
}

func TestCanvasMenusAndPopup(t *testing.T) {
	s := wrapSim(nil)
	c := &Canvas{s.App()}

	got := -1
	c.OpenMenuItems(10, 10, []MenuItem{{Label: "Alpha", Do: func() { got = 0 }}, {Label: "Beta", Do: func() { got = 1 }}})
	s.Frame()
	if err := s.ClickText("Beta"); err != nil || got != 1 {
		t.Fatalf("OpenMenuItems: err %v got %d", err, got)
	}

	got = -1
	c.OpenPopup(10, 10, 120, []string{"One", "Two", "Three"}, 0, func(i int) { got = i })
	s.Frame()
	if err := s.ClickText("Three"); err != nil || got != 2 {
		t.Fatalf("OpenPopup: err %v got %d", err, got)
	}

	done := false
	c.OpenMenuItems(10, 10, []MenuItem{{Label: "Run", Do: func() { done = true }}})
	s.Frame()
	if err := s.ClickText("Run"); err != nil || !done || s.App().popup != nil {
		t.Fatalf("OpenMenuItems: err %v done %v", err, done)
	}
}

func TestCanvasToastAndNotify(t *testing.T) {
	s := wrapSim(nil)
	c := &Canvas{s.App()}
	c.App().Toast("heads up")
	s.Frame()
	if !s.Has("heads up") {
		t.Fatalf("Toast: %s", s.Dump())
	}
	// A Sim has no OS notifier: Notify reports false and shows a toast.
	if c.App().Notify(Notification{Title: "Done", Body: "all files"}) {
		t.Fatal("Notify without a notifier must report false")
	}
	s.Frame()
	if !s.Has("Done: all files") {
		t.Fatalf("Notify toast: %s", s.Dump())
	}
}

func TestCanvasFocusedAndTextWrappers(t *testing.T) {
	s := wrapSim(nil)
	c := &Canvas{s.App()}
	f, ta, cb, mc := &Field{}, &TextArea{}, &Combo{Items: []string{"a"}}, &MultiCombo{Items: []string{"a"}}
	code := NewCodeBlock("x := 1", "go")
	all := []Focusable{f, ta, cb, mc, code}
	for i, w := range all {
		c.App().Focus(w)
		for j, o := range all {
			if want := i == j; c.Focused(o) != want {
				t.Errorf("after Focus(#%d), Focused(#%d) = %v", i, j, !want)
			}
		}
	}
	c.App().Focus(nil)
	for i, w := range all {
		if c.Focused(w) {
			t.Errorf("Focus(nil) left #%d focused", i)
		}
	}
	if c.Focused(nil) {
		t.Error("Focused(nil)")
	}

	f.Set("abc")
	if f.Text != "abc" {
		t.Errorf("Field.Set: %q", f.Text)
	}
	ta.Set("one")
	ta.Insert("!")
	if ta.Text() != "one!" && ta.Text() != "!one" {
		t.Errorf("TextArea %q", ta.Text())
	}
}

func TestCanvasFieldAndTextAreaDraw(t *testing.T) {
	f, ta := &Field{}, &TextArea{}
	f.Set("field text")
	ta.Set("area text")
	s := wrapSim(func(c *Canvas, r Rect) {
		f.Draw(c, 10, 10, 150)
		ta.Draw(c, Rect{10, 60, 200, 80})
	})
	if !s.Has("field text") || !s.Has("area text") {
		t.Fatalf("not drawn: %s", s.Dump())
	}
}

func TestCanvasCaptionButtons(t *testing.T) {
	d := newWinDrv()
	var x0 int32
	s := NewSim(Config{Borderless: true, Root: &wrapView{func(c *Canvas, r Rect) {
		x0 = c.CaptionButtons(Rect{0, 0, r.W, 30})
	}}}, 400, 300)
	s.App().win.drv = d
	s.Frame()
	if x0 != 400-3*46 {
		t.Fatalf("buttons start at %d", x0)
	}
	s.Click(x0+23, 15) // minimize
	if !d.minimized {
		t.Fatal("minimize button")
	}
	s.Click(x0+69, 15) // maximize
	if !d.max {
		t.Fatal("maximize button")
	}
	s.Frame() // now drawn as restore
	s.Click(x0+69, 15)
	if !d.restored {
		t.Fatal("restore button")
	}
	s.Move(x0+115, 15) // hover the close button
	s.Click(x0+115, 15)
	if !s.Closed() {
		t.Fatal("close button")
	}
}

func TestCanvasOnTopRunsAtOnceWithoutModal(t *testing.T) {
	ran := 0
	wrapSim(func(c *Canvas, r Rect) { c.OnTop(func(*Canvas) { ran++ }) })
	if ran == 0 {
		t.Fatal("OnTop with no modal must run fn immediately")
	}
}

func TestCanvasIDAndLabel(t *testing.T) {
	s := wrapSim(func(c *Canvas, r Rect) {
		c.ID("go")
		c.Label("Go now")
		c.Button("Go", 10, 10, ButtonNormal, func() {})
		c.Checkbox(10, 60, true, "Opt", func() {})
	})
	if _, ok := s.FindID("go"); !ok {
		t.Fatalf("ID not found:\n%s", s.Tree())
	}
	if _, ok := s.FindNode(RoleButton, "Go now"); !ok {
		t.Fatalf("Label not used:\n%s", s.Tree())
	}
}
