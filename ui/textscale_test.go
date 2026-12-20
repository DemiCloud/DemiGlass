package ui

import "testing"

func TestTextScaleOnlyText(t *testing.T) {
	a := NewSim(Config{Title: "t"}, 200, 100).App()
	base, baseH, basePx := a.fpx(13), a.metrics().ControlH, a.px(10)

	a.follow, a.textScale = true, 2
	if got := a.fpx(13); got != base*2 {
		t.Errorf("font px = %d, want %d", got, base*2)
	}
	if got := a.metrics().ControlH; got != baseH*2 {
		t.Errorf("ControlH = %v, want %v", got, baseH*2)
	}
	if got := a.px(10); got != basePx {
		t.Errorf("px must not follow the text size: %d, want %d", got, basePx)
	}

	a.follow = false
	if a.fpx(13) != base || a.metrics().ControlH != baseH {
		t.Error("text size applied while not following the system")
	}

	a.follow, a.rd.cell = true, true
	if a.rd.tscale() != 1 {
		t.Error("text size applied in cell mode")
	}
}
