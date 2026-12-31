package match

import "time"

// Matcher runs the queue on one goroutine. Every method is safe to call from
// anywhere, and none of them waits for the reader of Matches.
type Matcher struct {
	cmds    chan func(*queue)
	matches chan Match
	quit    chan struct{}
}

func New() *Matcher {
	m := &Matcher{cmds: make(chan func(*queue)), matches: make(chan Match), quit: make(chan struct{})}
	go m.run()
	return m
}

func (m *Matcher) run() {
	q := newQueue()
	stopped := false
	tick := time.NewTicker(100 * time.Millisecond)
	defer tick.Stop()
	for {
		var out chan Match
		var next Match
		if len(q.pending) > 0 {
			out, next = m.matches, q.pending[0]
		}
		select {
		case cmd := <-m.cmds:
			cmd(q)
		case out <- next:
			q.pending = q.pending[1:]
		case now := <-tick.C:
			if !stopped {
				q.retry(now)
			}
		case <-m.quit:
			return
		}
	}
}

func (m *Matcher) do(f func(*queue)) {
	done := make(chan struct{})
	select {
	case m.cmds <- func(q *queue) { f(q); close(done) }:
		<-done
	case <-m.quit:
	}
}

// Matches delivers pairs. Both are marked as in a room until Release or Abort.
func (m *Matcher) Matches() <-chan Match { return m.matches }

func (m *Matcher) Join(s Seeker) (err error) {
	m.do(func(q *queue) { err = q.join(s, time.Now()) })
	return err
}

// Leave removes a waiting pass and reports whether it was waiting.
func (m *Matcher) Leave(pass int64) (was bool) {
	m.do(func(q *queue) { was = q.leave(pass) })
	return was
}

// Free takes a pass out of the queue, if it is there, and reports whether it is
// free to look for someone: false once it has been matched.
func (m *Matcher) Free(pass int64) (free bool) {
	m.do(func(q *queue) { q.leave(pass); free = !q.busy[pass] })
	return free
}

// Together matches two people who asked for each other, whatever their other
// wishes. It reports false if either has just been matched.
func (m *Matcher) Together(a, b Seeker) (ok bool) {
	m.do(func(q *queue) {
		if q.busy[a.Pass] || q.busy[b.Pass] {
			return
		}
		q.leave(a.Pass)
		q.leave(b.Pass)
		q.pair(a, b)
		ok = true
	})
	return ok
}

// Release frees passes whose room has ended.
func (m *Matcher) Release(passes ...int64) {
	m.do(func(q *queue) {
		for _, p := range passes {
			delete(q.busy, p)
		}
	})
}

func (m *Matcher) Abort(a, b int64) { m.do(func(q *queue) { q.abort(a, b) }) }

// Waiting is the number of people in the queue.
func (m *Matcher) Waiting() (n int) {
	m.do(func(q *queue) { n = len(q.nodes) })
	return n
}

func (m *Matcher) Close() { close(m.quit) }
