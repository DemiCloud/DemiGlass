package ui

import "testing"

func TestMeasure(t *testing.T) {
	a := NewSim(Config{Title: "t"}, 400, 300).App()
	c := &Canvas{a}

	// Every span is well formed: Min <= Pref, and Max (when set) >= Pref.
	ok := func(name string, w, h Span) {
		t.Helper()
		for _, s := range []Span{w, h} {
			if s.Min > s.Pref || (s.Max != 0 && s.Max < s.Pref) || s.Pref <= 0 {
				t.Errorf("%s: bad span %+v", name, s)
			}
		}
	}
	bw, bh := c.ButtonSpan("OK")
	ok("button", bw, bh)
	if bw.Min != bw.Pref || bw.Pref < a.ux(a.metrics().ButtonMinW) {
		t.Errorf("a short button must still reach ButtonMinW: %+v", bw)
	}
	for name, m := range map[string]Measurer{
		"label":  &Label{Text: "Hello world"},
		"wrap":   &Label{Text: "Hello wide world", Wrap: true},
		"link":   &Link{Text: "docs"},
		"combo":  &Combo{Items: []string{"one", "three"}},
		"date":   &DatePicker{},
		"spin":   &Spin{},
		"switch": &Switch{Label: "On"},
		"slider": &Slider{},
		"radio":  &Radio{Items: []string{"a", "b"}},
		"prog":   &Progress{},
		"exp":    &Expander{Title: "More"},
		"field":  &Field{},
		"list":   &List{},
		"tree":   &Tree{},
		"table":  &Table{},
		"area":   NewTextArea(""),
	} {
		w, h := m.Measure(c)
		ok(name, w, h)
	}
	fw, _ := c.FieldSpan()
	if fw.Min >= fw.Pref {
		t.Errorf("a field must be able to shrink: %+v", fw)
	}

	// A wrapped label's longest word is its floor, and it grows taller when narrow.
	l := &Label{Text: "alpha beta gamma delta", Wrap: true}
	w, _ := l.Measure(c)
	if w.Min >= w.Pref {
		t.Errorf("wrapped label cannot shrink: %+v", w)
	}
	if l.HeightAt(c, w.Min) <= l.HeightAt(c, w.Pref) {
		t.Error("narrow wrapped label is not taller")
	}
}
