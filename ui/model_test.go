package ui

import (
	"sync"
	"testing"
)

func TestValueCoalescesAndNotifies(t *testing.T) {
	s := NewSim(Config{}, 200, 100)
	m := NewValue(s.App(), 1)
	calls := 0
	cancel := m.Subscribe(func() { calls++ })
	m.Set(2)
	m.Set(3)
	m.Set(3)
	if m.Get() != 3 || calls != 0 {
		t.Fatalf("Get %d, calls %d before the frame", m.Get(), calls)
	}
	s.Frame()
	if calls != 1 {
		t.Errorf("%d notifications for two changes, want 1", calls)
	}
	cancel()
	m.Set(4)
	s.Frame()
	if calls != 1 {
		t.Error("a cancelled subscriber was called")
	}
}

func TestValueSetFromGoroutines(t *testing.T) {
	s := NewSim(Config{}, 200, 100)
	m := NewValue(s.App(), 0)
	var wg sync.WaitGroup
	for i := 1; i <= 20; i++ {
		wg.Add(1)
		go func() { defer wg.Done(); m.Set(i) }()
	}
	wg.Wait()
	s.Frame()
	if m.Get() == 0 {
		t.Error("no Set landed")
	}
}

func TestBindFieldBothWays(t *testing.T) {
	s := NewSim(Config{}, 200, 100)
	m := NewValue(s.App(), "abc")
	f := &Field{}
	changes := 0
	f.OnChange = func(string) { changes++ }
	f.Bind(m)
	if f.Text != "abc" {
		t.Fatalf("field shows %q, want the model's value", f.Text)
	}
	m.Set("xyz")
	s.Frame()
	if f.Text != "xyz" {
		t.Errorf("field shows %q after the model changed", f.Text)
	}
	typed(f, "!")
	if m.Get() != "xyz!" || changes != 1 {
		t.Errorf("model %q, own OnChange ran %d times", m.Get(), changes)
	}
}

func TestBindSwitchSliderRadio(t *testing.T) {
	s := NewSim(Config{}, 200, 100)
	on := NewValue(s.App(), true)
	sw := &Switch{}
	sw.Bind(on)
	if !sw.On {
		t.Error("switch ignores the model's initial value")
	}
	sw.Set(false)
	if on.Get() {
		t.Error("switch did not write back")
	}
	on.Set(true)
	s.Frame()
	if !sw.On {
		t.Error("switch missed the model's change")
	}

	v := NewValue(s.App(), 0.5)
	sl := &Slider{Min: 0, Max: 1, Step: 0.25}
	sl.Bind(v)
	v.Set(0.74)
	s.Frame()
	if sl.Value != 0.75 || v.Get() != 0.75 {
		t.Errorf("slider %v, model %v: want both snapped to 0.75", sl.Value, v.Get())
	}

	i := NewValue(s.App(), 1)
	r := &Radio{Items: []string{"a", "b", "c"}}
	r.Bind(i)
	r.Select(2)
	if i.Get() != 2 || r.Selected != 2 {
		t.Errorf("radio %d, model %d", r.Selected, i.Get())
	}
}

func TestComboBindText(t *testing.T) {
	s := NewSim(Config{}, 200, 100)
	m := NewValue(s.App(), "Two")
	cb := &Combo{Items: []string{"One", "Two", "Three"}, Mode: ComboEdit}
	cb.BindText(m)
	if cb.Selected != 1 {
		t.Fatalf("selected %d, want the item the model names", cb.Selected)
	}
	m.Set("free")
	s.Frame()
	if cb.Selected != -1 || cb.Text() != "free" {
		t.Errorf("selected %d text %q after the model changed", cb.Selected, cb.Text())
	}
	cb.Select(2)
	if m.Get() != "Three" {
		t.Errorf("model %q after choosing an item", m.Get())
	}
}
