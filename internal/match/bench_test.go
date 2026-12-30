package match

import (
	"testing"
	"time"
)

const waiting = 10_000

// A queue of 10,000 over 100 campuses. With stuck set, everyone has everyone
// blocked, so each search checks a full window and finds nothing.
func crowded(stuck bool) *queue {
	q := newQueue()
	all := make(map[int64]bool, waiting+1)
	for p := int64(1); p <= waiting+1; p++ {
		all[p] = true
	}
	for p := int64(1); p <= waiting; p++ {
		n := q.insert(seeker(p, p%100, ScopeAll), t0)
		if stuck {
			n.blocked = all
		}
		q.schedule(n, t0)
	}
	return q
}

// A newcomer who matches at once.
func BenchmarkJoinAndMatch10k(b *testing.B) {
	q := crowded(false)
	next := int64(waiting + 1)
	for b.Loop() {
		q.join(seeker(next, 2, ScopeAll), t0)
		m := q.pending[0]
		q.pending = q.pending[:0]
		delete(q.busy, m.A.Pass)
		delete(q.busy, m.B.Pass)
		delete(q.recent, m.A.Pass)
		delete(q.recent, m.B.Pass)
		q.insert(m.A, t0) // keep the queue at 10,000
		next++
	}
}

// Worst case search: 32 candidates checked, none allowed. Then cancel.
func BenchmarkJoinNoMatchAndCancel10k(b *testing.B) {
	q := crowded(true)
	for b.Loop() {
		q.join(seeker(waiting+1, 1, ScopeAll), t0)
		q.leave(waiting + 1)
		if len(q.retries) > 2*waiting {
			q.retries = q.retries[:waiting]
		}
	}
}

// One full 2 s retry round: all 10,000 search again.
func BenchmarkRetryRound10k(b *testing.B) {
	q := crowded(true)
	now := t0
	for b.Loop() {
		now = now.Add(retryEvery + time.Nanosecond)
		q.retry(now)
	}
}

// Nine men who want women for each woman: a man's search finds nobody, and a
// woman's finds the longest-waiting man.
func BenchmarkJoinUnevenGenders10k(b *testing.B) {
	q := newQueue()
	man := func(p int64) Seeker {
		return Seeker{Pass: p, Campus: p % 100, Gender: Man, Wants: Woman}
	}
	for p := int64(1); p <= waiting; p++ {
		q.insert(man(p), t0)
	}
	next := int64(waiting + 1)
	for b.Loop() {
		for range 9 {
			q.search(q.insert(man(next), t0), t0)
			q.leave(next)
			next++
		}
		q.join(Seeker{Pass: next, Campus: 1, Gender: Woman, Wants: Man}, t0)
		m := q.pending[0]
		q.pending = q.pending[:0]
		clear(q.busy)
		clear(q.recent)
		q.insert(m.A, t0)
		next++
	}
}
