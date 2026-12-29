package ui

import "testing"

type ctxTextView struct {
	empty  bool
	opened int
}

func (v *ctxTextView) Draw(c *Canvas, r Rect) {
	c.ContextMenu(Rect{X: 0, Y: 0, W: 300, H: 100}, func() []MenuItem {
		if v.empty {
			return nil
		}
		return []MenuItem{{Label: "Play", Do: func() { v.opened++ }}}
	})
	c.SelectableText("card", 0, "alpha", 10, 10, 13, false, c.Theme().Text)
}

func (v *ctxTextView) Event(Event) bool { return false }

func TestContextMenuOverSelectableText(t *testing.T) {
	v := &ctxTextView{}
	s := NewSim(Config{Root: v}, 320, 240)
	s.Frame()
	rightClick(s, 20, 18)
	if !s.Has("Play") || s.Has("Copy") {
		t.Fatalf("nothing selected: want the app's menu alone, got %q", s.Texts())
	}
	if err := s.ClickText("Play"); err != nil || v.opened != 1 {
		t.Fatalf("Play: %v, opened %d", err, v.opened)
	}

	s.send(Event{Kind: EventMouseDown, X: 20, Y: 18, Button: 1, Clicks: 2}) // takes the word
	s.send(Event{Kind: EventMouseUp, X: 20, Y: 18, Button: 1})
	rightClick(s, 20, 18)
	if !s.Has("Play") || !s.Has("Copy") {
		t.Fatalf("selected: want the app's items and Copy, got %q", s.Texts())
	}
	if err := s.ClickText("Copy"); err != nil {
		t.Fatal(err)
	}
	if got := s.App().Clipboard(); got != "alpha" {
		t.Fatalf("clipboard %q", got)
	}

	v.empty = true
	s.App().tsel.active = false
	rightClick(s, 20, 18)
	if !s.Has("Copy all") {
		t.Fatalf("an app menu with no items must leave the text's menu, got %q", s.Texts())
	}
}

func TestStatTileHandCursor(t *testing.T) {
	v := &cardView{tile: StatTile{Label: "Accounts", Value: "42", OnClick: func() {}}}
	s := NewSim(Config{Root: v}, 320, 240)
	s.Frame()
	s.Move(v.tileR.X+v.tileR.W/2, v.tileR.Y+v.tileR.H/2)
	s.Frame()
	if s.App().win.cursor != CursorHand {
		t.Fatalf("cursor over a clickable tile is %v", s.App().win.cursor)
	}
	s.Move(1, 239)
	s.Frame()
	if s.App().win.cursor == CursorHand {
		t.Fatal("the hand stayed off the tile")
	}
}
