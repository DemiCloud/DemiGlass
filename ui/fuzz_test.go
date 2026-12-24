package ui

import "testing"

func FuzzParseFilter(f *testing.F) {
	for _, s := range []string{"", "alice", "-bob", `"a b"`, "col:val", "a OR b", `"`, "-", ":", "\x00"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, q string) {
		flt := ParseFilter(q)
		flt.Match([]string{"Alice", "bob@example.com", ""})
		flt.Match(nil)
	})
}
