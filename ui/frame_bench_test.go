package ui

import (
	"bytes"
	"strconv"
	"testing"
)

// A full-window frame at 1080p, split into its costs: painting the widgets
// and the row diff softBackend.present runs before it sends anything. These
// say whether damaged rectangles or skipping clean widgets would pay.
func newFrameBench() *Sim {
	tb := &Table{
		Columns: []Column{{Title: "Name", Width: 400}, {Title: "Size", Width: 300}, {Title: "Tag", Width: 300}},
		Len:     func() int { return 200 },
		Cell:    func(r, c int) string { return "row " + strconv.Itoa(r) + " col " + strconv.Itoa(c) },
	}
	return NewSim(Config{Root: tblView{tb}}, 1920, 1080)
}

func BenchmarkFramePaint1080p(b *testing.B) {
	s := newFrameBench()
	b.ResetTimer()
	for range b.N {
		s.Frame()
	}
}

func BenchmarkFrameDiff1080p(b *testing.B) {
	s := newFrameBench()
	cur := s.p.buf
	prev := append([]byte(nil), cur...)
	row := s.p.w * 4
	b.ResetTimer()
	for range b.N {
		y0 := 0
		for y0 < s.p.h && bytes.Equal(cur[y0*row:(y0+1)*row], prev[y0*row:(y0+1)*row]) {
			y0++
		}
	}
}
