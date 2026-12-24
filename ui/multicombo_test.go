package ui

import (
	"fmt"
	"reflect"
	"testing"
)

type multiView struct{ mc *MultiCombo }

func (v multiView) Draw(c *Canvas, r Rect) { v.mc.Draw(c, r.X+10, r.Y+10, 200) }
func (v multiView) Event(e Event) bool     { return v.mc.Event(e) }

func newMultiSim(w int) (*Sim, *MultiCombo, *[][]string) {
	var got [][]string
	mc := &MultiCombo{Items: []string{"Alpha", "Beta", "Gamma", "Delta"}, Placeholder: "Pick some",
		OnChange: func(c []string) { got = append(got, c) }}
	return NewSim(Config{Root: multiView{mc}}, w, 300), mc, &got
}

func TestMultiComboPickKeepsListOpen(t *testing.T) {
	s, mc, got := newMultiSim(320)
	if !s.Has("Pick some") {
		t.Fatal("placeholder not shown")
	}
	s.Click(60, 20)
	if !mc.isOpen() {
		t.Fatal("click did not open the list")
	}
	if err := s.ClickText("Beta"); err != nil {
		t.Fatal(err)
	}
	if !mc.isOpen() {
		t.Fatal("picking closed the list")
	}
	if err := s.ClickText("Delta"); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(mc.indices(), []int{1, 3}) || len(*got) != 2 {
		t.Fatalf("chosen %v, callbacks %v", mc.indices(), *got)
	}
	// the list offers only what is left
	p := s.App().popup
	if !reflect.DeepEqual(p.items, []string{"Alpha", "Gamma"}) {
		t.Fatalf("list %v", p.items)
	}
}

func TestMultiComboChipRemove(t *testing.T) {
	s, mc, _ := newMultiSim(320)
	mc.setIdx([]int{0, 2})
	s.Frame()
	x := mc.chips[0].x
	s.Click(x.X+x.W/2-2, x.Y+x.H/2)
	if !reflect.DeepEqual(mc.indices(), []int{2}) {
		t.Fatalf("chosen %v after clicking the first chip's x", mc.indices())
	}
}

func TestMultiComboTypeFilterAndKeys(t *testing.T) {
	s, mc, _ := newMultiSim(320)
	s.App().Focus(mc)
	s.Frame()
	s.Type("ta")
	if !reflect.DeepEqual(s.App().popup.items, []string{"Beta", "Delta"}) {
		t.Fatalf("filter shows %v", s.App().popup.items)
	}
	s.Key(scDown)
	s.Key(scDown)
	s.Key(scReturn) // the highlighted Delta
	if !reflect.DeepEqual(mc.indices(), []int{3}) || mc.fld.Text != "" || !mc.isOpen() {
		t.Fatalf("chosen %v text %q open %v", mc.indices(), mc.fld.Text, mc.isOpen())
	}
	s.Type("al")
	s.Key(scReturn) // no highlight: the first match
	if !reflect.DeepEqual(mc.indices(), []int{3, 0}) {
		t.Fatalf("chosen %v", mc.indices())
	}
	s.Key(scBackspace) // empty text: removes the last chip
	if !reflect.DeepEqual(mc.indices(), []int{3}) {
		t.Fatalf("chosen %v after backspace", mc.indices())
	}
	s.Key(scEscape)
	if mc.isOpen() {
		t.Fatal("Esc left the list open")
	}
}

func TestMultiComboWraps(t *testing.T) {
	s, mc, _ := newMultiSim(320)
	one := mc.rect.H
	mc.setIdx([]int{0, 1, 2, 3})
	s.Frame()
	if mc.rect.H <= one {
		t.Fatalf("box did not grow: %d then %d", one, mc.rect.H)
	}
	for _, ch := range mc.chips {
		if ch.r.X+ch.r.W > mc.rect.X+mc.rect.W {
			t.Fatalf("chip %v leaves the box %v", ch.r, mc.rect)
		}
	}
}

func TestMultiComboClickBoxWhileOpenKeepsList(t *testing.T) {
	s, mc, _ := newMultiSim(320)
	s.Click(60, 20)
	s.Click(60, 20) // a second click on the box: it must not just close and stay closed
	if !mc.isOpen() {
		t.Fatal("clicking the box while open left the list closed")
	}
	s.Click(300, 280) // elsewhere closes it and ends the focus
	if mc.isOpen() || mc.focused {
		t.Fatalf("outside click: open %v focused %v", mc.isOpen(), mc.focused)
	}
}

type fieldMultiView struct {
	f  *Field
	mc *MultiCombo
}

func (v fieldMultiView) Draw(c *Canvas, r Rect) {
	v.f.Draw(c, r.X+10, r.Y+10, 200)
	v.mc.Draw(c, r.X+10, r.Y+60, 200)
}
func (v fieldMultiView) Event(e Event) bool { return v.mc.Event(e) }

func TestMultiComboInDialogTakesFieldFocus(t *testing.T) {
	f := &Field{}
	mc := &MultiCombo{Items: []string{"Alpha", "Beta"}}
	s := NewSim(Config{Root: multiView{&MultiCombo{Disabled: true}}}, 400, 300)
	d := &Dialog{Title: "Add", Body: fieldMultiView{f, mc}, Right: []DialogButton{{Label: "OK", Default: true}}}
	d.Open(s.App())
	s.Frame()
	s.App().Focus(f)
	s.Frame()
	s.Click(mc.rect.X+20, mc.rect.Y+mc.rect.H/2)
	s.Frame()
	if s.App().focus == f || !mc.isOpen() {
		t.Fatalf("field still focused or list closed: open %v", mc.isOpen())
	}
	if err := s.ClickText("Beta"); err != nil {
		t.Fatal(err)
	}
	if !mc.hasIdx(1) {
		t.Fatalf("chosen %v", mc.indices())
	}
}

func TestSimKeyReleasesModifiers(t *testing.T) {
	s, _, _ := newMultiSim(320)
	s.Key(scA, "ctrl")
	if ctrlHeld || shiftHeld {
		t.Fatal("modifiers still held after Key")
	}
}

func newDevSim() (*Sim, *MultiCombo) {
	mc := &MultiCombo{Items: []string{"developers", "idm_admins"}}
	return NewSim(Config{Root: multiView{mc}}, 320, 300), mc
}

func TestMultiComboEnterPicksFilteredMatch(t *testing.T) {
	s, mc := newDevSim()
	s.Click(60, 20)
	s.Type("idm")
	s.Key(KeyReturn)
	if !reflect.DeepEqual(mc.indices(), []int{1}) {
		t.Fatalf("chosen %v, want [1] (idm_admins)", mc.indices())
	}
}

func TestMultiComboAppFocusKeepsTextWhenListOpens(t *testing.T) {
	s, mc := newDevSim()
	s.Frame()
	s.App().Focus(mc)
	s.Frame()
	s.Type("idm")
	s.Key(KeyReturn)
	if !reflect.DeepEqual(mc.indices(), []int{1}) {
		t.Fatalf("chosen %v, want [1] (idm_admins)", mc.indices())
	}
}

type lowMultiView struct{ mc *MultiCombo }

func (v lowMultiView) Draw(c *Canvas, r Rect) { v.mc.Draw(c, r.X+10, r.Y+r.H-50, 200) }
func (v lowMultiView) Event(e Event) bool     { return v.mc.Event(e) }

func TestMultiComboListOpensAboveAndFitsWindow(t *testing.T) {
	items := make([]string, 40)
	for i := range items {
		items[i] = fmt.Sprintf("item%02d", i)
	}
	mc := &MultiCombo{Items: items}
	s := NewSim(Config{Root: lowMultiView{mc}}, 320, 300)
	s.Frame()
	s.Click(60, 300-50+10)
	s.Frame()
	if !mc.isOpen() {
		t.Fatal("list did not open")
	}
	r := mc.app.popup.drawR
	if r.Y < 0 || r.Y+r.H > 300 || r.Y+r.H > mc.rect.Y {
		t.Fatalf("list %v should sit above the box at y=%d and inside the 300px window", r, mc.rect.Y)
	}
}

func TestMultiComboPlaceholderBesideChips(t *testing.T) {
	s, mc, _ := newMultiSim(320)
	mc.addIdx(0)
	s.Frame()
	if !s.Has("Pick some") {
		t.Fatal("placeholder hidden beside a chip with room")
	}
}

func TestMultiComboMarksTypedText(t *testing.T) {
	s, mc, _ := newMultiSim(320)
	s.Click(60, 20)
	s.Type("lph")
	if mc.pop == nil || mc.pop.mark != "lph" {
		t.Fatalf("mark not set: %+v", mc.pop)
	}
}

func TestMultiComboCustomEnterAndAddRow(t *testing.T) {
	var vals [][]string
	mc := &MultiCombo{Items: []string{"developers", "idm_admins"}, AllowCustom: true,
		OnChange: func(v []string) { vals = append(vals, v) }}
	s := NewSim(Config{Root: multiView{mc}}, 320, 300)
	s.Click(60, 20)
	s.Type("admin")
	if p := s.App().popup; p == nil || p.items[len(p.items)-1] != `Add "admin"` {
		t.Fatal(`no Add "admin" row`)
	}
	s.Key(KeyReturn)
	s.Type("DEVELOPERS")
	s.Key(KeyReturn) // an item matched whole is chosen, not copied
	if got := mc.Values(); !reflect.DeepEqual(got, []string{"admin", "developers"}) {
		t.Fatalf("values %v", got)
	}
	if !reflect.DeepEqual(mc.indices(), []int{-1, 0}) || len(vals) != 2 {
		t.Fatalf("chosen %v, OnValues %v", mc.indices(), vals)
	}
	s.Frame()
	x := mc.chips[0].x // removing the custom chip leaves the item
	s.Click(x.X+x.W/2-2, x.Y+x.H/2)
	if got := mc.Values(); !reflect.DeepEqual(got, []string{"developers"}) {
		t.Fatalf("values %v after removing the custom chip", got)
	}
}

func TestMultiComboCustomOffByDefault(t *testing.T) {
	s, mc := newDevSim()
	s.Click(60, 20)
	s.Type("zzz")
	s.Key(KeyReturn)
	mc.Add("zzz")
	if len(mc.Values()) != 0 {
		t.Fatalf("values %v without AllowCustom", mc.Values())
	}
}

func TestMultiComboCustomSeparatorsAndSetValues(t *testing.T) {
	mc := &MultiCombo{Items: []string{"developers"}, AllowCustom: true, CustomSep: " ,"}
	s := NewSim(Config{Root: multiView{mc}}, 320, 300)
	s.Click(60, 20)
	s.Type("one,two three")
	if got := mc.Values(); !reflect.DeepEqual(got, []string{"one", "two"}) || mc.fld.Text != "three" {
		t.Fatalf("values %v, text %q", got, mc.fld.Text)
	}
	mc.SetValues([]string{"developers", "Zed", "zed"})
	if got := mc.Values(); !reflect.DeepEqual(got, []string{"developers", "Zed"}) {
		t.Fatalf("SetValues gave %v", got)
	}
}

func TestMultiComboCustomInDialog(t *testing.T) {
	f := &Field{}
	mc := &MultiCombo{Items: []string{"Alpha"}, AllowCustom: true}
	s := NewSim(Config{Root: multiView{&MultiCombo{Disabled: true}}}, 400, 300)
	d := &Dialog{Title: "Add", Body: fieldMultiView{f, mc}, Right: []DialogButton{{Label: "OK", Default: true}}}
	d.Open(s.App())
	s.Frame()
	s.Click(mc.rect.X+20, mc.rect.Y+mc.rect.H/2)
	s.Type("ops")
	if p := s.App().popup; p == nil || p.items[len(p.items)-1] != `Add "ops"` {
		t.Fatal(`no Add "ops" row`)
	}
	s.Key(KeyDown)
	s.Key(KeyReturn)
	if got := mc.Values(); !reflect.DeepEqual(got, []string{"ops"}) {
		t.Fatalf("values %v", got)
	}
}

func TestMultiComboCustomCommitsOnBlur(t *testing.T) {
	f := &Field{}
	mc := &MultiCombo{Items: []string{"Alpha"}, AllowCustom: true, CustomSep: " ,"}
	saved := false
	s := NewSim(Config{Root: multiView{&MultiCombo{Disabled: true}}}, 400, 300)
	d := &Dialog{Title: "Add", Body: fieldMultiView{f, mc}, Right: []DialogButton{{Label: "Save", Do: func() { saved = true }}}}
	d.Open(s.App())
	s.Frame()
	s.Click(mc.rect.X+20, mc.rect.Y+mc.rect.H/2)
	s.Type("openid admin,read")
	if err := s.ClickText("Save"); err != nil {
		t.Fatal(err)
	}
	if got := mc.Values(); !reflect.DeepEqual(got, []string{"openid", "admin", "read"}) {
		t.Fatalf("values %v after clicking away", got)
	}
	// one click both commits the text and presses the button
	if !saved {
		t.Fatal("Save not pressed by the click that committed the text")
	}
	mc.SetValues(nil)
	s.Click(mc.rect.X+20, mc.rect.Y+mc.rect.H/2)
	s.Type("gone")
	s.Key(KeyEscape)
	s.Key(KeyEscape)
	s.Click(5, 5)
	if len(mc.Values()) != 0 {
		t.Fatalf("Esc did not discard the text: %v", mc.Values())
	}
}

type multiSaveView struct {
	mc    *MultiCombo
	saved *[]string
}

func (v multiSaveView) Draw(c *Canvas, r Rect) {
	v.mc.Draw(c, r.X+10, r.Y+10, 200)
	c.Button("Save", r.X+10, r.Y+120, 0, func() { *v.saved = v.mc.Values() })
}
func (v multiSaveView) Event(e Event) bool { return v.mc.Event(e) }

// A button pressed while the typed text is still pending commits it first, by
// click and by Invoke.
func TestMultiComboButtonCommitsPending(t *testing.T) {
	for _, invoke := range []bool{false, true} {
		var saved []string
		mc := &MultiCombo{AllowCustom: true, CustomSep: " ,"}
		s := NewSim(Config{Root: multiSaveView{mc, &saved}}, 320, 300)
		s.Click(60, 20)
		s.Type("one two")
		if invoke {
			if err := s.Invoke(RoleButton, "Save"); err != nil {
				t.Fatal(err)
			}
		} else if err := s.ClickText("Save"); err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(saved, []string{"one", "two"}) {
			t.Errorf("invoke=%v: saved %q", invoke, saved)
		}
	}
}
func (mc *MultiCombo) hasIdx(i int) bool { return mc.at(i) >= 0 }

func TestMultiComboStringAPI(t *testing.T) {
	var got [][]string
	mc := &MultiCombo{Items: []string{"Alpha", "Beta"}, OnChange: func(v []string) { got = append(got, v) }}
	mc.Add("beta")
	mc.Add("Beta")
	mc.Add("nope")
	if !mc.Has("BETA") || mc.Has("Alpha") || len(got) != 1 {
		t.Fatalf("values %v, callbacks %v", mc.Values(), got)
	}
	mc.Remove("beta")
	mc.Remove("beta")
	if len(mc.Values()) != 0 || len(got) != 2 {
		t.Fatalf("values %v, callbacks %v", mc.Values(), got)
	}
}
