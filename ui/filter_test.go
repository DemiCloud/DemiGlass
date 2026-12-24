package ui

import (
	"reflect"
	"testing"
)

func newFilterComboSim() (*Sim, *Combo, *[]int) {
	s, cb, got := newComboSim()
	cb.Mode = ComboFilter
	cb.Items = []string{"Alpha", "Beta", "Gamma", "Delta"}
	s.Frame()
	return s, cb, got
}

func TestComboFilterEnterTakesFirstMatch(t *testing.T) {
	s, cb, got := newFilterComboSim()
	s.Click(40, 20)
	s.Type("gam")
	if len(cb.match) != 1 || s.Has("Beta") {
		t.Fatalf("not narrowed: %v", cb.match)
	}
	s.Key(scReturn)
	if cb.Selected != 2 || !reflect.DeepEqual(*got, []int{2}) || cb.editing || s.App().popup != nil {
		t.Fatalf("selected %d %v", cb.Selected, *got)
	}
}

func TestComboFilterArrowsChooseAmongMatches(t *testing.T) {
	s, cb, got := newFilterComboSim()
	s.Click(40, 20)
	s.Type("a") // Alpha, Beta, Gamma, Delta
	s.Key(scDown)
	s.Key(scDown)
	s.Key(scReturn)
	if cb.Selected != 1 || !reflect.DeepEqual(*got, []int{1}) {
		t.Fatalf("selected %d %v", cb.Selected, *got)
	}
}

func TestComboFilterRefusesFreeText(t *testing.T) {
	s, cb, got := newFilterComboSim()
	cb.Select(1)
	*got = nil
	s.Click(40, 20)
	s.Type("zzz")
	if !cb.editing || s.App().popup != nil {
		t.Fatal("no match closes the list but keeps editing")
	}
	s.Key(scReturn)
	if cb.Selected != 1 || cb.Text() != "Beta" || len(*got) != 0 || cb.editing {
		t.Fatalf("free text got in: %d %q %v", cb.Selected, cb.Text(), *got)
	}
	// Esc reverts, and leaving the box with a partial match reverts too.
	s.Click(40, 20)
	s.Type("gam")
	s.Key(scEscape)
	if cb.Selected != 1 || cb.editing {
		t.Fatal("Esc did not revert")
	}
	s.Click(40, 20)
	s.Type("gam")
	s.Click(250, 150)
	s.Click(250, 150) // the first closes the list
	if cb.Selected != 1 || cb.editing || len(*got) != 0 {
		t.Fatalf("leaving committed %d %v", cb.Selected, *got)
	}
	// A whole item's text, in any case, commits on leaving.
	s.Click(40, 20)
	s.Type("DELTA")
	s.Click(250, 150)
	s.Click(250, 150)
	if cb.Selected != 3 || !reflect.DeepEqual(*got, []int{3}) {
		t.Fatalf("whole item: %d %v", cb.Selected, *got)
	}
}

func TestComboFilterSetTextKeepsNoFreeText(t *testing.T) {
	_, cb, _ := newFilterComboSim()
	cb.SetText("nothing")
	if cb.Selected != -1 || cb.Text() != "" {
		t.Fatalf("%d %q", cb.Selected, cb.Text())
	}
}

func newFilterTableSim(free bool) (*Sim, *Table, *[]editLog) {
	var log []editLog
	tb := &Table{
		Columns:  []Column{{Title: "User", Width: 160}},
		Len:      func() int { return 1 },
		Cell:     func(r, c int) string { return "alice" },
		Editable: func(r, c int) bool { return true },
		Choices:  func(r, c int) ([]string, bool) { return []string{"alice", "bob", "carol", "bobby"}, free },
		OnEdit:   func(r, c int, s string) { log = append(log, editLog{r, c, s}) },
	}
	return NewSim(Config{Root: tblView{tb}}, 600, 300), tb, &log
}

func TestTableChoiceFiltersAsYouType(t *testing.T) {
	for _, free := range []bool{false, true} {
		s, tb, log := newFilterTableSim(free)
		tb.Edit(0, 0)
		s.Frame()
		s.Frame()
		if free {
			s.Key(scF4) // a free editor opens its list on request
		}
		if s.a.popup == nil || !s.Has("carol") {
			t.Fatalf("free %v: the list is not open", free)
		}
		s.Type("bo")
		s.Frame()
		if s.a.popup == nil || s.Has("carol") || !s.Has("bobby") || !s.Has("bob") {
			t.Fatalf("free %v: not narrowed", free)
		}
		s.Key(scBackspace)
		s.Key(scBackspace)
		s.Type("ca")
		s.Frame()
		if s.Has("bob") || !s.Has("carol") {
			t.Fatalf("free %v: backspace and retype did not refilter", free)
		}
		s.Key(scReturn)
		s.Frame()
		want := "carol" // Enter takes the highlighted match; a free editor takes the typed text
		if free {
			want = "ca"
		}
		if !reflect.DeepEqual(*log, []editLog{{0, 0, want}}) {
			t.Fatalf("free %v: %v", free, *log)
		}
	}
}

func TestTableChoiceOnlyListedItems(t *testing.T) {
	s, tb, log := newFilterTableSim(false)
	tb.Edit(0, 0)
	s.Frame()
	s.Frame()
	s.Type("zzz")
	s.Frame()
	if s.a.popup != nil {
		t.Fatal("no match should close the list")
	}
	if _, _, ok := tb.Editing(); !ok {
		t.Fatal("the edit should go on")
	}
	s.Key(scReturn)
	s.Frame()
	if len(*log) != 0 {
		t.Fatalf("free text committed: %v", *log)
	}
	if _, _, ok := tb.Editing(); ok {
		t.Fatal("still editing")
	}
}

func TestTableChoiceFreeKeepsTypedText(t *testing.T) {
	s, tb, log := newFilterTableSim(true)
	tb.Edit(0, 0)
	s.Frame()
	tb.openChoices(tb.ed.r.X, tb.ed.r.Y, tb.ed.r.W)
	s.Type("bo")
	s.Frame()
	s.Key(scReturn) // free text: Enter takes what is typed, not the highlighted match
	s.Frame()
	if !reflect.DeepEqual(*log, []editLog{{0, 0, "bo"}}) {
		t.Fatalf("%v", *log)
	}
}
