package ui

// groupRows builds the rows of a drop-down from the items shown, vis (indices
// into items, ascending), with the headings and dividers in groups: groups[i]
// starts a group at item i that runs to the next key. Its heading is a row
// above the group's first shown item (none when the label is empty, then only
// a divider), and a divider goes above every group but the first row. idx maps
// a row to its item, or -1 for a heading or divider; off marks those rows,
// and head the headings.
func groupRows(items []string, groups map[int]string, vis []int) (rows []string, idx []int, off, head map[int]bool) {
	if len(groups) == 0 {
		rows = make([]string, len(vis))
		for r, i := range vis {
			rows[r] = items[i]
		}
		return rows, vis, nil, nil
	}
	off, head = map[int]bool{}, map[int]bool{}
	grp, shown := -1, -2
	next := 0 // the next item to look at for a new group
	for _, i := range vis {
		for ; next <= i; next++ {
			if _, ok := groups[next]; ok {
				grp = next
			}
		}
		if grp != shown {
			shown = grp
			if grp >= 0 {
				if len(rows) > 0 {
					off[len(rows)] = true
					rows, idx = append(rows, "-"), append(idx, -1)
				}
				if label := groups[grp]; label != "" {
					off[len(rows)], head[len(rows)] = true, true
					rows, idx = append(rows, label), append(idx, -1)
				}
			}
		}
		rows, idx = append(rows, items[i]), append(idx, i)
	}
	return rows, idx, off, head
}

// rowOf is the row showing item i, or -1.
func rowOf(idx []int, i int) int {
	for r, v := range idx {
		if v == i {
			return r
		}
	}
	return -1
}

// firstItem is the first row that is an item, or -1.
func firstItem(idx []int) int {
	for r, v := range idx {
		if v >= 0 {
			return r
		}
	}
	return -1
}
