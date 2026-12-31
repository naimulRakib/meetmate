// Package match pairs waiting users. All state is owned by one goroutine (see
// Matcher); this file is the plain data structure it runs on.
package match

import (
	"container/heap"
	"container/list"
	"errors"
	"math/bits"
	"slices"
	"time"
)

type Scope uint8

const (
	ScopeAll   Scope = iota // any campus
	ScopeOwn                // only my campus
	ScopeOther              // only other campuses
)

// Gender is what someone says about themselves. Nobody checks it.
type Gender uint8

const (
	Unsaid Gender = iota // or, as a wish: anyone
	Man
	Woman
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
	Gender    Gender
	Wants     Gender // Unsaid means anyone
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
	group, anywhere *list.Element
}

// kinds is one list for each pair of own gender and wished gender. A search
// opens only the lists that fit, so the crowded ones hide nobody.
type kinds [9]list.List

func (n *node) kind() int { return int(n.Gender)*3 + int(n.Wants) }

// fronts adds the first person of every list that fits n: they are who n wants,
// and want anyone or n.
func (k *kinds) fronts(n *node, to *cursor) {
	for g := Unsaid; g <= Woman; g++ {
		if n.Wants != Unsaid && n.Wants != g {
			continue
		}
		to.add(k[g*3].Front())
		if n.Gender != Unsaid {
			to.add(k[g*3+n.Gender].Front())
		}
	}
}

// cursor walks several lists as one, longest-waiting first.
type cursor struct {
	at  [12]*list.Element
	len int
}

func (c *cursor) add(e *list.Element) {
	if e != nil {
		c.at[c.len] = e
		c.len++
	}
}

func (c *cursor) next() *node {
	var first *node
	from := 0
	for i := range c.len {
		if n := c.at[i].Value.(*node); first == nil || n.joined.Before(first.joined) {
			first, from = n, i
		}
	}
	if first == nil {
		return nil
	}
	if e := c.at[from].Next(); e != nil {
		c.at[from] = e
	} else {
		c.len--
		c.at[from] = c.at[c.len]
	}
	return first
}

// A campus keeps its people by who they accept, so no search ever has to skip
// over a long run of others.
type campusQueue struct {
	id              int64
	own, all, other kinds         // by scope
	waiting, open   int           // people here; those who accept another campus
	ring            *list.Element // position in queue.ring while open > 0
}

func (c *campusQueue) list(n *node) *list.List {
	switch n.Scope {
	case ScopeOwn:
		return &c.own[n.kind()]
	case ScopeOther:
		return &c.other[n.kind()]
	}
	return &c.all[n.kind()]
}

type queue struct {
	nodes    map[int64]*node // waiting, by pass
	busy     map[int64]bool  // in a room
	recent   map[int64][]int64
	campuses map[int64]*campusQueue
	anywhere kinds     // everyone with scope all
	ring     list.List // campuses with someone who accepts another, rotated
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
	n.group = c.list(n).PushBack(n)
	c.waiting++
	if s.Scope == ScopeAll {
		n.anywhere = q.anywhere[n.kind()].PushBack(n)
	}
	if s.Scope != ScopeOwn {
		if c.open++; c.ring == nil {
			c.ring = q.ring.PushBack(c)
		}
	}
	q.nodes[s.Pass] = n
	return n
}

// remove takes a node out of every list. O(1); its heap entry is dropped later.
func (q *queue) remove(n *node) {
	c := q.campuses[n.Campus]
	c.list(n).Remove(n.group)
	if n.anywhere != nil {
		q.anywhere[n.kind()].Remove(n.anywhere)
	}
	if n.Scope != ScopeOwn {
		if c.open--; c.open == 0 {
			q.ring.Remove(c.ring)
			c.ring = nil
		}
	}
	if c.waiting--; c.waiting == 0 {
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

// candidates returns at most window of the longest-waiting people whose scope,
// campus and gender wishes fit n. People who could never fit are not looked at,
// so however many there are, they hide nobody.
func (q *queue) candidates(n *node) []*node {
	c := q.campuses[n.Campus]
	var near cursor
	out := make([]*node, 0, 2*window)
	switch n.Scope {
	case ScopeOwn:
		if c != nil {
			c.own.fronts(n, &near)
			c.all.fronts(n, &near)
		}
		return near.take(out)
	case ScopeOther:
		return q.elsewhere(n, out)
	}
	// Everyone open to all, own-campus-only people here, and those from other
	// campuses who want to meet another campus.
	q.anywhere.fronts(n, &near)
	if c != nil {
		c.own.fronts(n, &near)
	}
	out = q.elsewhere(n, near.take(out))
	slices.SortStableFunc(out, func(a, b *node) int { return a.joined.Compare(b.joined) })
	return out[:min(len(out), window)]
}

// take adds up to window people to out.
func (c *cursor) take(out []*node) []*node {
	for range window {
		n := c.next()
		if n == nil {
			break
		}
		out = append(out, n)
	}
	return out
}

// elsewhere adds up to window people from other campuses, one from each campus
// in turn, so no campus fills the window. The campuses rotate, so every one gets
// its turn. Someone with scope all has met the others with scope all already.
func (q *queue) elsewhere(n *node, out []*node) []*node {
	var from [window]cursor
	campuses, visited := 0, 0
	for e := q.ring.Front(); e != nil && campuses < window; e = e.Next() {
		visited++
		c := e.Value.(*campusQueue)
		if c.id == n.Campus {
			continue
		}
		c.other.fronts(n, &from[campuses])
		if n.Scope == ScopeOther {
			c.all.fronts(n, &from[campuses])
		}
		if from[campuses].len > 0 {
			campuses++
		}
	}
	for left, more := window, true; more && left > 0; {
		more = false
		for i := range campuses {
			if left == 0 {
				break
			}
			if p := from[i].next(); p != nil {
				out = append(out, p)
				left--
				more = true
			}
		}
	}
	for range visited {
		q.ring.MoveToBack(q.ring.Front())
	}
	return out
}

func wants(a, b *node) bool { return a.Wants == Unsaid || a.Wants == b.Gender }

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
	if a.Pass == b.Pass || !accepts(a, b.Campus) || !accepts(b, a.Campus) || !wants(a, b) || !wants(b, a) ||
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
	q.pair(best.Seeker, n.Seeker)
	return true
}

func (q *queue) pair(a, b Seeker) {
	q.busy[a.Pass], q.busy[b.Pass] = true, true
	q.remember(b.Pass, a.Pass)
	q.remember(a.Pass, b.Pass)
	q.pending = append(q.pending, Match{A: a, B: b})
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
