package requests

import "sync"

// running counts the work in the background, so Wait can wait for it. Unlike
// a sync.WaitGroup, new work may start at any time, also while Wait waits: a
// WaitGroup panics when that happens just as its count reaches zero.
type running struct {
	mu   sync.Mutex
	n    int
	idle chan struct{} // closed once n is back at zero
}

func (r *running) Add(n int) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.n == 0 {
		r.idle = make(chan struct{})
	}
	r.n += n
}

func (r *running) Done() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.n--
	if r.n == 0 {
		close(r.idle)
	}
}

// Wait returns once nothing runs. It holds no lock while it waits.
func (r *running) Wait() {
	r.mu.Lock()
	idle := r.idle
	r.mu.Unlock()
	if idle != nil {
		<-idle
	}
}
