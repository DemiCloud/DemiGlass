package ui

import (
	"strings"
	"testing"
)

// FuzzTable drives a Table's data, filter and sort with arbitrary input: no
// panic, and the shown rows are distinct, in range, correctly sorted, and
// all rows when unfiltered.
func FuzzTable(f *testing.F) {
	f.Add("a\t1\tx\nB\t10\ty\nc\t2\tz", "a -b", []byte{0, 1, 2, 3, 4, 5})
	f.Add("res-1\t3%\t\nres-2\t1,000\t\nweb-admin\t-5\t\n", "res-* *-admin \"web\"", []byte{9, 8, 7, 6, 5})
	f.Add("", "*", []byte{0, 1})
	f.Fuzz(func(t *testing.T, data, query string, ops []byte) {
		if len(data) > 2048 || len(query) > 128 || len(ops) > 100 {
			t.Skip()
		}
		var rows [][]string
		for _, line := range strings.Split(data, "\n") {
			c := strings.Split(line, "\t")
			for len(c) < 3 {
				c = append(c, "")
			}
			rows = append(rows, c)
		}
		tb := &Table{
			Columns: []Column{{Title: "A"}, {Title: "B"}, {Title: "C"}},
			Len:     func() int { return len(rows) },
			Cell:    func(r, c int) string { return rows[r][c] },
		}
		check := func(filtered bool) {
			shown := tb.ShownRows()
			if len(shown) != tb.Shown() || len(shown) > len(rows) {
				t.Fatalf("shown %d rows %d", len(shown), len(rows))
			}
			seen := map[int]bool{}
			for _, r := range shown {
				if r < 0 || r >= len(rows) || seen[r] {
					t.Fatalf("bad or duplicate row %d in %v", r, shown)
				}
				seen[r] = true
			}
			if !filtered && len(shown) != len(rows) {
				t.Fatalf("unfiltered shows %d of %d", len(shown), len(rows))
			}
			if col, desc := tb.SortState(); col >= 0 {
				for i := 1; i < len(shown); i++ {
					c := cmpCell(rows[shown[i-1]][col], rows[shown[i]][col])
					if desc {
						c = -c
					}
					if c > 0 {
						t.Fatalf("not sorted by %d desc=%v at %d: %q > %q", col, desc, i,
							rows[shown[i-1]][col], rows[shown[i]][col])
					}
				}
			}
			for _, r := range tb.Selected() {
				if r < 0 || r >= len(rows) {
					t.Fatalf("selected row %d out of range", r)
				}
			}
		}
		tb.Refresh()
		check(false)
		filtered := false
		for i, op := range ops {
			switch op % 5 {
			case 0:
				tb.SetFilter(query)
				filtered = query != ""
			case 1:
				tb.SetFilter("")
				filtered = false
			case 2:
				tb.SortBy(int(op/5)%5-1, op&1 == 0)
			case 3: // the data shrinks or grows under the table
				if len(rows) > 1 && i%2 == 0 {
					rows = rows[:len(rows)-1]
				} else {
					rows = append(rows, []string{query, data, "z"})
				}
				tb.Refresh()
			case 4:
				tb.Refresh()
			}
			check(filtered)
		}
	})
}
