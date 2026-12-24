package ui

import (
	"fmt"
	"sync"
)

// ChangeKind says what happened to a row.
type ChangeKind int

const (
	ChangeInserted ChangeKind = iota // a row with a new key appeared
	ChangeRemoved                    // the row with this key is gone
	ChangeUpdated                    // the row with this key changed
	ChangeReset                      // everything changed; Key is meaningless
)

// Change is one change to a ListModel, named by the row's key and never by
// its index, which goes stale as soon as another row moves.
type Change[K comparable] struct {
	Kind ChangeKind
	Key  K
}

// ListModel is the rows a list or table shows, owned by the app. Keys
// identify rows (a MAC address, an ID); views use them to keep the selection
// on the same row while others come and go.
type ListModel[K comparable, T any] interface {
	// Len, Key and At describe the rows as the views last saw them. They are
	// for the UI goroutine.
	Len() int
	Key(i int) K
	At(i int) T
	// Subscribe calls fn on the UI goroutine with the changes since the last
	// call; changes between two frames arrive together. It returns a
	// function that stops the calls.
	Subscribe(fn func([]Change[K])) (cancel func())
}

// Rows is the standard ListModel: a keyed set of rows that any goroutine may
// change. Views read a copy made when the changes are delivered, so a frame
// always sees a consistent list.
type Rows[K comparable, T any] struct {
	app  *App
	key  func(T) K
	mu   sync.Mutex
	live []T
	idx  map[K]int
	pend []Change[K]
	subs map[int]func([]Change[K])
	next int

	shown []T // the rows as of the last delivery
}

// NewRows makes an empty set of rows; key names a row.
func NewRows[K comparable, T any](app *App, key func(T) K) *Rows[K, T] {
	return &Rows[K, T]{app: app, key: key, idx: map[K]int{}, subs: map[int]func([]Change[K]){}}
}

func (r *Rows[K, T]) queue(c Change[K]) {
	post := len(r.pend) == 0
	r.pend = append(r.pend, c)
	if post {
		r.app.Post(r.deliver)
	}
}

// Upsert adds row, or replaces the row with its key. Safe from any goroutine.
func (r *Rows[K, T]) Upsert(row T) {
	k := r.key(row)
	r.mu.Lock()
	defer r.mu.Unlock()
	if i, ok := r.idx[k]; ok {
		r.live[i] = row
		r.queue(Change[K]{ChangeUpdated, k})
		return
	}
	r.idx[k] = len(r.live)
	r.live = append(r.live, row)
	r.queue(Change[K]{ChangeInserted, k})
}

// Remove drops the row with key k, if there is one. Safe from any goroutine.
func (r *Rows[K, T]) Remove(k K) {
	r.mu.Lock()
	defer r.mu.Unlock()
	i, ok := r.idx[k]
	if !ok {
		return
	}
	r.live = append(r.live[:i], r.live[i+1:]...)
	delete(r.idx, k)
	for j := i; j < len(r.live); j++ {
		r.idx[r.key(r.live[j])] = j
	}
	r.queue(Change[K]{ChangeRemoved, k})
}

// Reset replaces all the rows. Safe from any goroutine.
func (r *Rows[K, T]) Reset(rows []T) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.live = append([]T(nil), rows...)
	r.idx = make(map[K]int, len(rows))
	for i, row := range r.live {
		r.idx[r.key(row)] = i
	}
	r.queue(Change[K]{Kind: ChangeReset})
}

// Lookup is the current row with key k, whether or not a view has seen it
// yet. Safe from any goroutine.
func (r *Rows[K, T]) Lookup(k K) (T, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if i, ok := r.idx[k]; ok {
		return r.live[i], true
	}
	var zero T
	return zero, false
}

// deliver runs on the UI goroutine: the views' copy catches up, then the
// subscribers hear what changed.
func (r *Rows[K, T]) deliver() {
	r.mu.Lock()
	r.shown = append([]T(nil), r.live...)
	changes := r.pend
	r.pend = nil
	fns := make([]func([]Change[K]), 0, len(r.subs))
	for id := 0; id < r.next; id++ {
		if fn, ok := r.subs[id]; ok {
			fns = append(fns, fn)
		}
	}
	r.mu.Unlock()
	for _, fn := range fns {
		fn(changes)
	}
}

// Len is the number of rows the views last saw.
func (r *Rows[K, T]) Len() int { return len(r.shown) }

// Key is the key of row i.
func (r *Rows[K, T]) Key(i int) K { return r.key(r.shown[i]) }

// At is row i.
func (r *Rows[K, T]) At(i int) T { return r.shown[i] }

// Subscribe calls fn with each delivery of changes.
func (r *Rows[K, T]) Subscribe(fn func([]Change[K])) (cancel func()) {
	r.mu.Lock()
	defer r.mu.Unlock()
	id := r.next
	r.next++
	r.subs[id] = fn
	return func() {
		r.mu.Lock()
		delete(r.subs, id)
		r.mu.Unlock()
	}
}

// indexOf is the row of m with key k, or -1.
func indexOf[K comparable, T any](m ListModel[K, T], k K) int {
	for i := 0; i < m.Len(); i++ {
		if m.Key(i) == k {
			return i
		}
	}
	return -1
}

// BindList shows m in l, one line of text(row) each. The chosen row stays
// chosen by key as rows come and go; if it is removed, nothing is chosen.
// A list bound this way takes its OnChange over only to remember the key,
// and still calls the app's.
func BindList[K comparable, T any](l *List, m ListModel[K, T], text func(T) string) {
	var chosen K // the key of the chosen row, remembered because by the time a change is heard the rows have moved
	have := false
	remember := func(i int) {
		have = i >= 0 && i < m.Len()
		if have {
			chosen = m.Key(i)
		}
	}
	rebuild := func() {
		l.Items = l.Items[:0]
		for i := 0; i < m.Len(); i++ {
			l.Items = append(l.Items, text(m.At(i)))
		}
		if have {
			l.Selected = indexOf(m, chosen)
			have = l.Selected >= 0
		}
		l.clamp()
		if l.app != nil {
			l.app.dirty = true
		}
	}
	prev := l.OnChange
	l.OnChange = func(i int) {
		remember(i)
		if prev != nil {
			prev(i)
		}
	}
	remember(l.Selected)
	rebuild()
	m.Subscribe(func([]Change[K]) { rebuild() })
}

// BindTable shows m in t: a row's cells come from cell(row, col), and the
// table's selection and cursor follow rows by key as they come and go.
func BindTable[K comparable, T any](t *Table, m ListModel[K, T], cell func(row T, col int) string) {
	t.Len = m.Len
	t.Cell = func(i, col int) string { return cell(m.At(i), col) }
	t.Key = func(i int) string { return fmt.Sprint(m.Key(i)) }
	t.Refresh()
	m.Subscribe(func([]Change[K]) { t.Refresh() })
}
