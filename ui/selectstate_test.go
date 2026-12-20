package ui

import "testing"

func TestSelectStateWithoutApp(t *testing.T) {
	s := selectState{selText: map[string][]string{"r": {"hello world", "second"}}}
	s.selHits = []selHit{
		{region: "r", idx: 0, x: 0, y: 0, w: 100, h: 10, text: "hello world"},
		{region: "r", idx: 1, x: 0, y: 10, w: 100, h: 10, text: "second"},
	}
	if h := s.selAt(5, 15, 0); h == nil || h.idx != 1 {
		t.Fatalf("selAt: %v", h)
	}
	if s.selAt(500, 5, 0) != nil {
		t.Fatal("selAt outside")
	}
	s.selStart(&s.selHits[0], 2, func(*selHit) int { return 8 })
	if got := s.selected_(); got != "world" {
		t.Fatalf("word: %q", got)
	}
	s.selStart(&s.selHits[0], 3, nil)
	s.selDrag(5, 15, 0, func(*selHit) int { return 3 })
	if got := s.selected_(); got != "hello world\nsec" {
		t.Fatalf("drag: %q", got)
	}
}
