// Package match pairs waiting users. All state is owned by one goroutine (see
// Matcher); this file is the plain data structure it runs on.
package match

import (
	"container/heap"
	"container/list"
	"errors"
	"math/bits"
	"time"
)

type Scope uint8

const (
	ScopeAll   Scope = iota // any campus
	ScopeOwn                // only my campus
	ScopeOther              // only other campuses
)

const (
	window        = 32              // candidates checked per search
	recentKept    = 20              // last partners never matched again
	interestGrace = 3 * time.Second // time an interest must be shared
	retryEvery    = 2 * time.Second
)

var (
	ErrBusy    = errors.New("already waiting or chatting")
	ErrStopped = errors.New("server is shutting down")
)

// Seeker is one request to be matched. Ticket comes back in the Match, so the
// caller can spot a request it has since cancelled.
type Seeker struct {
	Pass      int64
	Campus    int64
	Scope     Scope
	Interests uint64
	Blocked   []int64
	Ticket    uint64
}

type Match struct{ A, B Seeker }

type node struct {
	Seeker
	blocked  map[int64]bool
	joined   time.Time
	deadline time.Time
	// positions in the lists, nil when not in that list
	group, cross, global *list.Element
}

// A campus keeps its people by who they accept, so no search ever has to skip
// over a long run of others: own (scope own), all (scope all), and cross (scope
// all or other, the ones who accept someone from elsewhere).
type campusQueue struct {
	id              int64
	own, all, cross list.List
	ring            *list.Element // position in queue.ring while cross is non-empty
}

type queue struct {
	nodes    map[int64]*node // waiting, by pass
	busy     map[int64]bool  // in a room
	recent   map[int64][]int64
	campuses map[int64]*campusQueue
	global   list.List // everyone who accepts other campuses, oldest first
	ring     list.List // campuses with a non-empty cross list, rotated
	retries  deadlines
	pending  []Match
}

func newQueue() *queue {
	return &queue{
		nodes: map[int64]*node{}, busy: map[int64]bool{},
		recent: map[int64][]int64{}, campuses: map[int64]*campusQueue{},
	}
}

func (q *queue) join(s Seeker, now time.Time) error {
	if q.nodes[s.Pass] != nil || q.busy[s.Pass] {
		return ErrBusy
	}
	n := q.insert(s, now)
	if !q.search(n, now) {
		q.schedule(n, now)
	}
	return nil
}

// insert adds to the lists without searching. O(1).
func (q *queue) insert(s Seeker, now time.Time) *node {
	n := &node{Seeker: s, joined: now}
	if len(s.Blocked) > 0 {
		n.blocked = make(map[int64]bool, len(s.Blocked))
		for _, id := range s.Blocked {
			n.blocked[id] = true
		}
	}
	c := q.campuses[s.Campus]
	if c == nil {
		c = &campusQueue{id: s.Campus}
		q.campuses[s.Campus] = c
	}
	switch s.Scope {
	case ScopeOwn:
		n.group = c.own.PushBack(n)
	case ScopeAll:
		n.group = c.all.PushBack(n)
	}
	if s.Scope != ScopeOwn {
		n.cross = c.cross.PushBack(n)
		n.global = q.global.PushBack(n)
		if c.ring == nil {
			c.ring = q.ring.PushBack(c)
		}
	}
	q.nodes[s.Pass] = n
	return n
}

// remove takes a node out of every list. O(1); its heap entry is dropped later.
func (q *queue) remove(n *node) {
	c := q.campuses[n.Campus]
	switch n.Scope {
	case ScopeOwn:
		c.own.Remove(n.group)
	case ScopeAll:
		c.all.Remove(n.group)
	}
	if n.cross != nil {
		c.cross.Remove(n.cross)
		q.global.Remove(n.global)
		if c.cross.Len() == 0 {
			q.ring.Remove(c.ring)
			c.ring = nil
		}
	}
	if c.own.Len() == 0 && c.cross.Len() == 0 {
		delete(q.campuses, n.Campus)
	}
	delete(q.nodes, n.Pass)
}

func (q *queue) leave(pass int64) bool {
	n := q.nodes[pass]
	if n != nil {
		q.remove(n)
	}
	return n != nil
}

// candidates returns at most window of the longest-waiting people worth a look.
func (q *queue) candidates(n *node) []*node {
	out := make([]*node, 0, window)
	take := func(e *list.Element) *list.Element {
		out = append(out, e.Value.(*node))
		return e.Next()
	}
	// merge takes from two lists, longest-waiting first.
	merge := func(a, b *list.Element) {
		for len(out) < window && (a != nil || b != nil) {
			if b == nil || (a != nil && !b.Value.(*node).joined.Before(a.Value.(*node).joined)) {
				a = take(a)
			} else {
				b = take(b)
			}
		}
	}
	switch n.Scope {
	case ScopeOwn:
		if c := q.campuses[n.Campus]; c != nil {
			merge(c.own.Front(), c.all.Front())
		}
	case ScopeAll:
		// Everyone who accepts other campuses, plus own-campus-only people here.
		var own *list.Element
		if c := q.campuses[n.Campus]; c != nil {
			own = c.own.Front()
		}
		merge(q.global.Front(), own)
	case ScopeOther:
		// One from each other campus in turn, so no campus fills the window.
		var heads []*list.Element
		visited := 0
		for e := q.ring.Front(); e != nil && len(heads) < window; e = e.Next() {
			visited++
			if c := e.Value.(*campusQueue); c.id != n.Campus {
				heads = append(heads, c.cross.Front())
			}
		}
		for more := true; more && len(out) < window; {
			more = false
			for i, e := range heads {
				if e != nil && len(out) < window {
					heads[i] = take(e)
					more = true
				}
			}
		}
		for range visited {
			q.ring.MoveToBack(q.ring.Front())
		}
	}
	return out
}

func accepts(n *node, campus int64) bool {
	switch n.Scope {
	case ScopeOwn:
		return campus == n.Campus
	case ScopeOther:
		return campus != n.Campus
	}
	return true
}

func (q *queue) allowed(a, b *node, now time.Time) bool {
	if a.Pass == b.Pass || !accepts(a, b.Campus) || !accepts(b, a.Campus) ||
		a.blocked[b.Pass] || b.blocked[a.Pass] {
		return false
	}
	for _, p := range q.recent[a.Pass] {
		if p == b.Pass {
			return false
		}
	}
	for _, p := range q.recent[b.Pass] {
		if p == a.Pass {
			return false
		}
	}
	if a.Interests&b.Interests == 0 {
		for _, n := range [2]*node{a, b} {
			if n.Interests != 0 && now.Sub(n.joined) < interestGrace {
				return false
			}
		}
	}
	return true
}

// search pairs n with the best allowed candidate, if there is one.
func (q *queue) search(n *node, now time.Time) bool {
	var best *node
	var bestScore float64
	for _, c := range q.candidates(n) {
		if !q.allowed(n, c, now) {
			continue
		}
		score := float64(bits.OnesCount64(n.Interests&c.Interests))*10 + now.Sub(c.joined).Seconds()
		if best == nil || score > bestScore {
			best, bestScore = c, score
		}
	}
	if best == nil {
		return false
	}
	q.remove(n)
	q.remove(best)
	q.busy[n.Pass], q.busy[best.Pass] = true, true
	q.remember(n.Pass, best.Pass)
	q.remember(best.Pass, n.Pass)
	q.pending = append(q.pending, Match{A: best.Seeker, B: n.Seeker})
	return true
}

func (q *queue) remember(pass, partner int64) {
	r := append(q.recent[pass], partner)
	if len(r) > recentKept {
		r = r[1:]
	}
	q.recent[pass] = r
}

// abort undoes a match that never reached a room.
func (q *queue) abort(a, b int64) {
	for _, p := range [2][2]int64{{a, b}, {b, a}} {
		delete(q.busy, p[0])
		if r := q.recent[p[0]]; len(r) > 0 && r[len(r)-1] == p[1] {
			q.recent[p[0]] = r[:len(r)-1]
		}
	}
}

// schedule sets the next retry. Deadlines only grow, so a push rarely sifts.
func (q *queue) schedule(n *node, now time.Time) {
	n.deadline = now.Add(retryEvery)
	// Retry the moment the interest requirement ends.
	if end := n.joined.Add(interestGrace); n.Interests != 0 && now.Before(end) && end.Before(n.deadline) {
		n.deadline = end
	}
	heap.Push(&q.retries, retry{n.deadline, n})
}

func (q *queue) retry(now time.Time) {
	for len(q.retries) > 0 && !q.retries[0].at.After(now) {
		n := heap.Pop(&q.retries).(retry).n
		if q.nodes[n.Pass] != n {
			continue // left or matched since
		}
		if !q.search(n, now) {
			q.schedule(n, now)
		}
	}
}

func (q *queue) clear() {
	*q = *newQueue()
}

type retry struct {
	at time.Time
	n  *node
}

type deadlines []retry

func (d deadlines) Len() int           { return len(d) }
func (d deadlines) Less(i, j int) bool { return d[i].at.Before(d[j].at) }
func (d deadlines) Swap(i, j int)      { d[i], d[j] = d[j], d[i] }
func (d *deadlines) Push(x any)        { *d = append(*d, x.(retry)) }
func (d *deadlines) Pop() any {
	old := *d
	last := old[len(old)-1]
	old[len(old)-1] = retry{}
	*d = old[:len(old)-1]
	return last
}
