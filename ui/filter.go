package ui

import "strings"

// Filter is a parsed search query, as Table.SetFilter takes. Matching is
// case-insensitive. Terms are separated by spaces and all must hold:
//
//	admin      a cell contains it
//	res-*      a cell starts with "res-" (a term with * matches the whole cell)
//	*-admin    a cell ends with "-admin"
//	a*b        starts with a, ends with b; any number of * is fine
//	-access    no cell contains "access" (a leading - only; res- is literal)
//	"two words"  a quoted phrase is one term, and may carry - or *
//
// A lone -, an empty phrase and a lone * are ignored, so a half-typed query
// still shows rows. There is no regex.
type Filter struct{ pos, neg []filterTerm }

type filterTerm struct {
	parts []string // lower-cased, split at *; one part means plain contains
}

// ParseFilter parses q; the zero Filter (from an empty q) matches everything.
func ParseFilter(q string) Filter {
	var f Filter
	rs := []rune(q)
	for i := 0; i < len(rs); {
		if rs[i] == ' ' || rs[i] == '\t' {
			i++
			continue
		}
		neg := false
		if rs[i] == '-' && i+1 < len(rs) && rs[i+1] != ' ' && rs[i+1] != '\t' {
			neg = true
			i++
		}
		var w string
		if rs[i] == '"' {
			i++
			j := i
			for j < len(rs) && rs[j] != '"' {
				j++
			}
			w = string(rs[i:j])
			i = min(j+1, len(rs))
		} else {
			j := i
			for j < len(rs) && rs[j] != ' ' && rs[j] != '\t' {
				j++
			}
			w = string(rs[i:j])
			i = j
		}
		if strings.Trim(w, "*") == "" || w == "-" && !neg {
			continue
		}
		t := filterTerm{strings.Split(strings.ToLower(w), "*")}
		if neg {
			f.neg = append(f.neg, t)
		} else {
			f.pos = append(f.pos, t)
		}
	}
	return f
}

// Empty reports whether f matches everything.
func (f Filter) Empty() bool { return len(f.pos) == 0 && len(f.neg) == 0 }

// Match reports whether a row with these cells passes: every plain term is
// found in some cell and no negated term is.
func (f Filter) Match(cells []string) bool {
	if f.Empty() {
		return true
	}
	var buf [16]string
	low := buf[:0]
	for _, c := range cells {
		low = append(low, strings.ToLower(c))
	}
	for _, t := range f.neg {
		if t.inAny(low) {
			return false
		}
	}
	for _, t := range f.pos {
		if !t.inAny(low) {
			return false
		}
	}
	return true
}

func (t filterTerm) inAny(cells []string) bool {
	for _, c := range cells {
		if t.matches(c) {
			return true
		}
	}
	return false
}

// matches tests one lower-cased cell.
func (t filterTerm) matches(s string) bool {
	p := t.parts
	if len(p) == 1 {
		return strings.Contains(s, p[0])
	}
	if !strings.HasPrefix(s, p[0]) {
		return false
	}
	s = s[len(p[0]):]
	for _, m := range p[1 : len(p)-1] {
		k := strings.Index(s, m)
		if k < 0 {
			return false
		}
		s = s[k+len(m):]
	}
	return strings.HasSuffix(s, p[len(p)-1])
}
