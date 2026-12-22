package ui

import (
	"image"
	"image/color"
	"testing"
)

type cardView struct {
	card  Card
	tile  StatTile
	in    Rect
	tileR Rect
	cardH int32
}

func (v *cardView) Draw(c *Canvas, r Rect) {
	v.cardH = v.card.Height(c, 40)
	v.in = v.card.Draw(c, Rect{r.X, r.Y, r.W, v.cardH})
	v.tileR = Rect{r.X, r.Y + v.cardH + 4, r.W / 2, v.tile.Height(c)}
	v.tile.Draw(c, v.tileR)
}

func (v *cardView) Event(e Event) bool { return false }

func TestCardAndStatTile(t *testing.T) {
	clicks := 0
	v := &cardView{
		card: Card{Icon: "*", Title: "Users"},
		tile: StatTile{Icon: "#", Label: "Accounts", Value: "42", Delta: "+3", OnClick: func() { clicks++ }},
	}
	s := NewSim(Config{Root: v}, 320, 240)
	s.Frame()
	if v.in.H != 40 {
		t.Errorf("content height %d, want 40", v.in.H)
	}
	if v.in.X <= 0 || v.in.Y <= 0 || v.in.Y+v.in.H >= v.cardH {
		t.Errorf("inner rect %+v is not inset in a card %d high", v.in, v.cardH)
	}
	for _, w := range []string{"Users", "Accounts", "42", "+3"} {
		if !s.Has(w) {
			t.Errorf("%q not drawn", w)
		}
	}
	s.Click(v.tileR.X+v.tileR.W/2, v.tileR.Y+v.tileR.H/2)
	if clicks != 1 {
		t.Errorf("tile clicked %d times, want 1", clicks)
	}
}

func TestCardImageIcon(t *testing.T) {
	art := image.NewNRGBA(image.Rect(0, 0, 8, 8))
	for i := range 8 {
		art.Set(i, i, color.NRGBA{0, 0, 0, 255})
	}
	v := &cardView{card: Card{Image: art, Title: "Users"}, tile: StatTile{Image: art, Label: "Accounts", Value: "1"}}
	s := NewSim(Config{Root: v}, 320, 240)
	s.Frame()
	if !s.Has("Users") || !s.Has("Accounts") {
		t.Error("titles not drawn beside an image icon")
	}
}
