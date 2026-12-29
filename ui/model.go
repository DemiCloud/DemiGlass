package ui

import (
	"reflect"
	"sync"
	"time"
)

// Model is a value a widget can show and edit, owned by the app. Widgets
// work without one; Bind makes the model the single source of truth, so
// the widget and the app's state cannot drift apart.
type Model[T any] interface {
	// Get is the current value. Safe from any goroutine.
	Get() T
	// Set replaces the value. Safe from any goroutine; bound widgets update
	// on the UI goroutine.
	Set(T)
	// Subscribe calls fn on the UI goroutine after the value changes, with
	// changes between two frames coalesced into one call. It returns a
	// function that stops the calls.
	Subscribe(fn func()) (cancel func())
}

// Value is the standard Model: a value guarded by a mutex, whose changes
// reach subscribers through App.Post.
type Value[T any] struct {
	app     *App
	mu      sync.Mutex
	v       T
	subs    map[int]func()
	next    int
	pending bool
}

// NewValue makes a Value holding v. Its subscribers run on app's UI goroutine.
func NewValue[T any](app *App, v T) *Value[T] {
	return &Value[T]{app: app, v: v, subs: map[int]func(){}}
}

// Get is the current value.
func (m *Value[T]) Get() T {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.v
}

// Set stores v and, if it differs from the current value, tells the
// subscribers on the UI goroutine. Many Sets before the next frame make one
// notification.
func (m *Value[T]) Set(v T) {
	m.mu.Lock()
	if reflect.DeepEqual(m.v, v) {
		m.mu.Unlock()
		return
	}
	m.v = v
	post := !m.pending
	m.pending = true
	m.mu.Unlock()
	if post {
		m.app.Post(m.notify)
	}
}

func (m *Value[T]) notify() {
	m.mu.Lock()
	m.pending = false
	fns := make([]func(), 0, len(m.subs))
	for id := 0; id < m.next; id++ {
		if fn, ok := m.subs[id]; ok {
			fns = append(fns, fn)
		}
	}
	m.mu.Unlock()
	for _, fn := range fns {
		fn()
	}
}

// Subscribe calls fn after each change, on the UI goroutine.
func (m *Value[T]) Subscribe(fn func()) (cancel func()) {
	m.mu.Lock()
	defer m.mu.Unlock()
	id := m.next
	m.next++
	m.subs[id] = fn
	return func() {
		m.mu.Lock()
		delete(m.subs, id)
		m.mu.Unlock()
	}
}

// bind ties a widget's value to m. set shows a value in the widget (and, as
// the widget's own Set does, reports it through OnChange); on is the
// widget's OnChange, which is wrapped so a user's change goes to the model.
// An OnChange the app set before Bind still runs.
func bind[T any](m Model[T], on *func(T), set func(T)) {
	prev := *on
	*on = func(v T) {
		m.Set(v)
		if prev != nil {
			prev(v)
		}
	}
	set(m.Get())
	m.Subscribe(func() { set(m.Get()) })
}

// Bind shows m in the field and writes the user's edits back to it.
func (f *Field) Bind(m Model[string]) {
	prev := f.OnChange
	f.OnChange = func(text string) {
		m.Set(text)
		if prev != nil {
			prev(text)
		}
	}
	f.set(m.Get())
	m.Subscribe(func() {
		if v := m.Get(); v != f.Text {
			f.set(v)
		}
	})
}

// Bind shows m in the switch and writes changes back to it.
func (s *Switch) Bind(m Model[bool]) { bind(m, &s.OnChange, s.Set) }

// Bind shows m in the slider and writes changes back to it.
func (s *Slider) Bind(m Model[float64]) { bind(m, &s.OnChange, s.Set) }

// Bind shows m in the spin box and writes changes back to it.
func (s *Spin) Bind(m Model[float64]) { bind(m, &s.OnChange, s.Set) }

// Bind shows m, the chosen index, in the radio group and writes changes back.
func (r *Radio) Bind(m Model[int]) { bind(m, &r.OnChange, r.Select) }

// Bind shows m, the chosen row, in the list and writes changes back.
func (l *List) Bind(m Model[int]) { bind(m, &l.OnChange, l.Select) }

// Bind shows m, the chosen item (-1 for none or free text), in the combo box
// and writes changes back.
func (cb *Combo) Bind(m Model[int]) { bind(m, &cb.OnChange, cb.Select) }

// BindText shows m, the box's text, in the combo box and writes changes back:
// an item's text when one is chosen, else the free text of a ComboEdit box.
func (cb *Combo) BindText(m Model[string]) {
	prev := cb.OnChange
	cb.OnChange = func(i int) {
		m.Set(cb.Text())
		if prev != nil {
			prev(i)
		}
	}
	cb.SetText(m.Get())
	m.Subscribe(func() {
		if v := m.Get(); v != cb.Text() {
			cb.SetText(v)
			if cb.app != nil {
				cb.app.dirty = true
			}
		}
	})
}

// Bind shows m, the chosen day (the zero Time for none), in the picker and
// writes changes back.
func (dp *DatePicker) Bind(m Model[time.Time]) { bind(m, &dp.OnChange, dp.Set) }

// Bind shows m, whether the expander is open, and writes changes back.
func (x *Expander) Bind(m Model[bool]) { bind(m, &x.OnChange, x.Set) }

// Bind shows m, the current tab, and writes changes back.
func (t *Tabs) Bind(m Model[int]) { bind(m, &t.OnChange, t.Select) }

// Bind shows m, the chosen row, in the list and writes changes back.
func (l *VirtualList) Bind(m Model[int]) { bind(m, &l.OnChange, l.Select) }

// Bind shows m, the chosen texts, in the box and writes changes back.
func (mc *MultiCombo) Bind(m Model[[]string]) { bind(m, &mc.OnChange, mc.SetValues) }

// Bind shows m, the chosen cell, in the grid and writes changes back.
func (g *VirtualGrid) Bind(m Model[int]) { bind(m, &g.OnChange, g.Select) }
