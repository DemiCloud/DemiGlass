package ui

import "testing"

func TestAcrossFixedAndFlex(t *testing.T) {
	got := Across(Rect{X: 10, Y: 5, W: 100, H: 20}, 4, Fixed(20), Flex(1), Flex(2))
	want := []Rect{{10, 5, 20, 20}, {34, 5, 24, 20}, {62, 5, 48, 20}}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("track %d = %v, want %v", i, got[i], want[i])
		}
	}
	if end := got[2].X + got[2].W; end != 110 {
		t.Fatalf("tracks end at %d, want 110: flex shares must fill the row", end)
	}
}

func TestDownAndGrid(t *testing.T) {
	c := Down(Rect{W: 50, H: 100}, 0, Fixed(30), Flex(1))
	if c[0] != (Rect{0, 0, 50, 30}) || c[1] != (Rect{0, 30, 50, 70}) {
		t.Fatalf("column = %v", c)
	}
	g := Grid(Rect{W: 90, H: 40}, 3, 2, 0)
	if len(g) != 6 || g[5] != (Rect{60, 20, 30, 20}) {
		t.Fatalf("grid = %v", g)
	}
}

func TestTooSmallNeverNegative(t *testing.T) {
	for _, r := range Across(Rect{W: 10, H: 10}, 8, Fixed(20), Flex(1), Flex(1)) {
		if r.W < 0 {
			t.Fatalf("negative width: %v", r)
		}
	}
	if (Rect{W: 4, H: 4}).Inset(5).W != 0 {
		t.Fatal("Inset must clamp at zero")
	}
}

func TestStackAdvancesByHeight(t *testing.T) {
	st := NewStack(Rect{X: 10, Y: 20, W: 100, H: 200}, 4)
	var ys []int32
	st.Put(func(x, y, w int32) int32 { ys = append(ys, y); return 30 })
	st.Put(func(x, y, w int32) int32 { ys = append(ys, y); return 10 })
	if ys[0] != 20 || ys[1] != 54 {
		t.Fatalf("ys = %v", ys)
	}
	if got := st.Rest(); got != (Rect{X: 10, Y: 68, W: 100, H: 152}) {
		t.Fatalf("rest = %v", got)
	}
	st.Skip(1000)
	if st.Rest().H != 0 {
		t.Fatal("rest went negative")
	}
}
