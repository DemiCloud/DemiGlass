package ui

import "sync"

// postQueue holds the functions other goroutines asked the UI goroutine to run.
type postQueue struct {
	mu  sync.Mutex
	fns []func()
}

func (q *postQueue) push(fn func()) {
	q.mu.Lock()
	q.fns = append(q.fns, fn)
	q.mu.Unlock()
}

// take returns the queued functions in order and empties the queue.
func (q *postQueue) take() []func() {
	q.mu.Lock()
	defer q.mu.Unlock()
	fns := q.fns
	q.fns = nil
	return fns
}
