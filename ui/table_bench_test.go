package ui

import (
	"fmt"
	"testing"
)

// BenchmarkTableRefresh10k measures Refresh on 10k rows, sorted and filtered,
// as a stream appending rows would call it.
func BenchmarkTableRefresh10k(b *testing.B) {
	for _, mode := range []string{"plain", "sorted", "sorted+filter"} {
		b.Run(mode, func(b *testing.B) {
			n := 10000
			t := &Table{
				Columns: []Column{{Title: "A"}, {Title: "B"}, {Title: "C"}},
				Len:     func() int { return n },
				Cell:    func(r, c int) string { return fmt.Sprintf("%d-%d", (r*7919)%n, c) },
				Key:     func(r int) string { return fmt.Sprint(r) },
			}
			t.Refresh()
			if mode != "plain" {
				t.SortBy(0, false)
			}
			if mode == "sorted+filter" {
				t.SetFilter("1")
			}
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				n++
				t.Refresh()
			}
		})
	}
	for _, mode := range []string{"sorted", "sorted+filter"} {
		b.Run("appended/"+mode, func(b *testing.B) {
			n := 10000
			t := &Table{
				Columns: []Column{{Title: "A"}, {Title: "B"}, {Title: "C"}},
				Len:     func() int { return n },
				Cell:    func(r, c int) string { return fmt.Sprintf("%d-%d", (r*7919)%n, c) },
			}
			t.SortBy(0, false)
			if mode == "sorted+filter" {
				t.SetFilter("1")
			}
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				n++
				t.Appended()
			}
		})
	}
}

// TestTableAppended checks that Appended gives the order Refresh would.
func TestTableAppended(t *testing.T) {
	for _, filter := range []string{"", "1"} {
		for _, desc := range []bool{false, true} {
			n := 50
			mk := func() *Table {
				tb := &Table{
					Columns: []Column{{Title: "A"}, {Title: "B"}},
					Len:     func() int { return n },
					Cell:    func(r, c int) string { return fmt.Sprint((r * 37) % 11 * (c + 1)) },
				}
				tb.SortBy(0, desc)
				tb.SetFilter(filter)
				return tb
			}
			a, b := mk(), mk()
			for k := 0; k < 30; k++ {
				n++
				a.Appended()
				b.Refresh()
				if fmt.Sprint(a.order) != fmt.Sprint(b.order) || fmt.Sprint(a.pos) != fmt.Sprint(b.pos) {
					t.Fatalf("filter %q desc %v step %d:\n%v\n%v", filter, desc, k, a.order, b.order)
				}
			}
		}
	}
}
