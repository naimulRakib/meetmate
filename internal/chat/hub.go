// Package chat runs rooms over WebSockets. Messages exist only here, in RAM.
package chat

import (
	"context"
	"crypto/rand"
	"encoding/json"
	mrand "math/rand/v2"
	"sync"
	"time"

	"github.com/coder/websocket"

	"meetmate/internal/match"
	"meetmate/internal/store"
)

const (
	historySize = 50
	holdFor     = 30 * time.Second
	typingGap   = 2500 * time.Millisecond // clients send at most every 3 s
	Icebreakers = 8                       // the page holds the texts
)

// in is what a client may send.
type in struct {
	T         string `json:"t"` // join, cancel, msg, typing, next
	Scope     string `json:"scope"`
	Interests uint64 `json:"interests"`
	Room      string `json:"room"`
	ID        string `json:"id"`
	Text      string `json:"text"`
}

// out is what the server sends.
type out struct {
	T          string  `json:"t"`
	State      string  `json:"state,omitempty"`
	Room       string  `json:"room,omitempty"`
	Icebreaker int     `json:"icebreaker"`
	History    []entry `json:"history,omitempty"`
	PeerAway   bool    `json:"peerAway,omitempty"`
	ID         string  `json:"id,omitempty"`
	Text       string  `json:"text,omitempty"`
	Reason     string  `json:"reason,omitempty"`
	Code       string  `json:"code,omitempty"`
	Until      int64   `json:"until,omitempty"`
}

type entry struct {
	ID   string `json:"id"`
	Mine bool   `json:"mine"`
	Text string `json:"text"`
}

type message struct {
	from     int
	id, text string
}

// recentIDs remembers a sender's last message ids, so a resend is not repeated.
type recentIDs struct {
	set   map[string]bool
	order []string
}

func (r *recentIDs) add(id string) {
	if r.set == nil {
		r.set = map[string]bool{}
	}
	r.set[id] = true
	r.order = append(r.order, id)
	if len(r.order) > historySize*2 {
		delete(r.set, r.order[0])
		r.order = r.order[1:]
	}
}

type room struct {
	id         string
	users      [2]*user
	icebreaker int
	history    [historySize]message // ring
	count      int                  // messages ever put in the ring
	seen       [2]recentIDs
	lastTyping [2]time.Time
}

func (r *room) side(u *user) int {
	if r.users[0] == u {
		return 0
	}
	return 1
}

func (r *room) push(m message) {
	r.history[r.count%historySize] = m
	r.count++
}

func (r *room) entries(side int) []entry {
	var list []entry
	for i := max(0, r.count-historySize); i < r.count; i++ {
		m := r.history[i%historySize]
		list = append(list, entry{ID: m.id, Mine: m.from == side, Text: m.text})
	}
	return list
}

// user is everything about one pass: at most one connection, and at most one of
// a place in the queue or a room.
type user struct {
	pass   int64
	conn   *conn
	seeker match.Seeker
	ticket uint64 // non-zero while waiting
	room   *room
	hold   *time.Timer
}

type Hub struct {
	Hold time.Duration // how long a room waits for a dropped user

	store   store.Store
	matcher *match.Matcher

	mu      sync.Mutex
	users   map[int64]*user
	tickets uint64
	rooms   int
	closing bool
	drained chan struct{}
}

func NewHub(s store.Store) *Hub {
	h := &Hub{Hold: holdFor, store: s, matcher: match.New(), users: map[int64]*user{}, drained: make(chan struct{})}
	go func() {
		for m := range h.matcher.Matches() {
			h.matched(m)
		}
	}()
	return h
}

// Online counts connected people.
func (h *Hub) Online() (n int) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, u := range h.users {
		if u.conn != nil {
			n++
		}
	}
	return n
}

func (h *Hub) InRoom(pass int64) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	u := h.users[pass]
	return u != nil && u.room != nil
}

// Serve runs one authenticated connection until it closes.
func (h *Hub) Serve(ctx context.Context, ws *websocket.Conn, pass int64, session []byte) {
	c := newConn(ws)
	h.attach(c, pass)
	defer h.detach(c, pass)

	now := time.Now()
	frames := newBucket(40, 10, now) // anything at all
	messages := newBucket(8, 1, now) // chat messages
	for {
		_, data, err := ws.Read(ctx)
		if err != nil {
			return
		}
		var m in
		if !frames.take(time.Now()) || json.Unmarshal(data, &m) != nil {
			c.close()
			return
		}
		if m.T == "join" {
			h.join(ctx, c, pass, session, m)
		} else {
			h.handle(c, pass, m, &messages)
		}
	}
}

func (h *Hub) attach(c *conn, pass int64) {
	h.mu.Lock()
	defer h.mu.Unlock()
	u := h.users[pass]
	if u == nil {
		u = &user{pass: pass}
		h.users[pass] = u
	}
	if u.conn != nil { // another tab: the newest one wins
		u.conn.send(out{T: "replaced"})
		u.conn.close()
		h.stopWaiting(u)
	}
	u.conn = c
	if u.hold != nil {
		u.hold.Stop()
		u.hold = nil
	}
	ready := out{T: "ready", State: "idle"}
	if r := u.room; r != nil {
		side := r.side(u)
		peer := r.users[1-side]
		ready = out{T: "ready", State: "chat", Room: r.id, Icebreaker: r.icebreaker,
			History: r.entries(side), PeerAway: peer.conn == nil}
		if peer.conn != nil {
			peer.conn.send(out{T: "peer", State: "back"})
		}
	}
	c.send(ready)
	if h.closing {
		c.send(out{T: "shutdown"})
	}
}

func (h *Hub) detach(c *conn, pass int64) {
	c.close()
	h.mu.Lock()
	defer h.mu.Unlock()
	u := h.users[pass]
	if u == nil || u.conn != c {
		return // already replaced
	}
	u.conn = nil
	h.stopWaiting(u)
	r := u.room
	if r == nil {
		delete(h.users, pass)
		return
	}
	if peer := r.users[1-r.side(u)]; peer.conn != nil {
		peer.conn.send(out{T: "peer", State: "away"})
	}
	var hold *time.Timer
	hold = time.AfterFunc(h.Hold, func() {
		h.mu.Lock()
		defer h.mu.Unlock()
		if u.room == r && u.hold == hold {
			h.end(r, u)
		}
	})
	u.hold = hold
}

// stopWaiting must be called with mu held.
func (h *Hub) stopWaiting(u *user) {
	if u.ticket != 0 {
		h.matcher.Leave(u.pass)
		u.ticket = 0
	}
}

func scopeOf(s string) match.Scope {
	switch s {
	case "own":
		return match.ScopeOwn
	case "other":
		return match.ScopeOther
	}
	return match.ScopeAll
}

// join puts a user in the queue, or changes what they are waiting for.
func (h *Hub) join(ctx context.Context, c *conn, pass int64, session []byte, m in) {
	// Read bans and blocks fresh, outside the lock.
	now := time.Now()
	p, err := h.store.SessionPass(ctx, session, now)
	if err != nil || p.CampusStatus == store.CampusBlocked {
		c.send(out{T: "error", Code: "unauthorized"})
		return
	}
	if p.Banned(now) {
		c.send(out{T: "error", Code: "banned", Until: p.BannedUntil.Unix()})
		return
	}
	blocked, err := h.store.Blocked(ctx, pass)
	if err != nil {
		c.send(out{T: "error", Code: "busy"})
		return
	}

	h.mu.Lock()
	defer h.mu.Unlock()
	u := h.users[pass]
	switch {
	case u == nil || u.conn != c || u.room != nil:
		return
	case h.closing:
		c.send(out{T: "error", Code: "shutting_down"})
		return
	case u.ticket != 0 && !h.matcher.Leave(pass):
		return // already matched; the room is on its way
	}
	h.tickets++
	u.ticket = h.tickets
	u.seeker = match.Seeker{Pass: pass, Campus: p.CampusID, Scope: scopeOf(m.Scope),
		Interests: m.Interests, Blocked: blocked, Ticket: u.ticket}
	if h.matcher.Join(u.seeker) != nil {
		u.ticket = 0
		c.send(out{T: "error", Code: "busy"})
		return
	}
	c.send(out{T: "waiting"})
}

func (h *Hub) matched(m match.Match) {
	h.mu.Lock()
	defer h.mu.Unlock()
	var users [2]*user
	ok := !h.closing
	for i, s := range [2]match.Seeker{m.A, m.B} {
		if u := h.users[s.Pass]; u != nil && u.ticket == s.Ticket {
			users[i] = u
		} else {
			ok = false
		}
	}
	if !ok { // someone cancelled or left in the meantime
		h.matcher.Abort(m.A.Pass, m.B.Pass)
		for _, u := range users {
			if u != nil && !h.closing {
				h.matcher.Join(u.seeker)
			}
		}
		return
	}
	r := &room{id: rand.Text(), users: users, icebreaker: mrand.IntN(Icebreakers)}
	h.rooms++
	for _, u := range users {
		u.ticket, u.room = 0, r
		u.conn.send(out{T: "matched", Room: r.id, Icebreaker: r.icebreaker})
	}
}

func (h *Hub) handle(c *conn, pass int64, m in, limit *bucket) {
	h.mu.Lock()
	defer h.mu.Unlock()
	u := h.users[pass]
	if u == nil || u.conn != c {
		return
	}
	if m.T == "cancel" {
		h.stopWaiting(u)
		return
	}
	r := u.room
	if r == nil || m.Room != r.id {
		// Never let a message meant for one room reach another.
		if m.T == "msg" {
			c.send(out{T: "reject", ID: m.ID, Reason: "noroom"})
		}
		return
	}
	side := r.side(u)
	peer := r.users[1-side]
	switch m.T {
	case "msg":
		if m.ID == "" || len(m.ID) > 64 {
			return
		}
		ack := out{T: "ack", ID: m.ID, Room: r.id}
		if r.seen[side].set[m.ID] {
			c.send(ack)
			return
		}
		reason := check(m.Text)
		if reason == "" && !limit.take(time.Now()) {
			reason = "rate"
		}
		if reason != "" {
			c.send(out{T: "reject", ID: m.ID, Reason: reason})
			return
		}
		r.seen[side].add(m.ID)
		r.push(message{from: side, id: m.ID, text: m.Text})
		c.send(ack)
		if peer.conn != nil {
			peer.conn.send(out{T: "msg", ID: m.ID, Text: m.Text, Room: r.id})
		}
	case "typing":
		if now := time.Now(); now.Sub(r.lastTyping[side]) >= typingGap {
			r.lastTyping[side] = now
			if peer.conn != nil {
				peer.conn.send(out{T: "typing", Room: r.id})
			}
		}
	case "next":
		h.end(r, u)
	}
}

// end closes a room that leaver walked out of. Call with mu held.
func (h *Hub) end(r *room, leaver *user) {
	for _, u := range r.users {
		if u.hold != nil {
			u.hold.Stop()
			u.hold = nil
		}
		u.room = nil
		if u.conn == nil {
			delete(h.users, u.pass)
		} else if u != leaver {
			u.conn.send(out{T: "ended", Reason: "left", Room: r.id})
		}
	}
	h.matcher.Release(r.users[0].pass, r.users[1].pass)
	r.history = [historySize]message{}
	h.rooms--
	h.drainedLocked()
}

// Kick removes a pass completely, after its data was deleted.
func (h *Hub) Kick(pass int64) {
	h.mu.Lock()
	defer h.mu.Unlock()
	u := h.users[pass]
	if u == nil {
		return
	}
	h.stopWaiting(u)
	if u.room != nil {
		h.end(u.room, u)
	}
	if u.conn != nil {
		u.conn.send(out{T: "replaced"})
		u.conn.close()
	}
	delete(h.users, pass)
}

func (h *Hub) drainedLocked() {
	if h.closing && h.rooms == 0 {
		select {
		case <-h.drained:
		default:
			close(h.drained)
		}
	}
}

// Shutdown stops new matches, tells everyone, and waits for rooms to finish or
// ctx to end.
func (h *Hub) Shutdown(ctx context.Context) {
	h.mu.Lock()
	h.closing = true
	for _, u := range h.users {
		h.stopWaiting(u)
		if u.conn != nil {
			u.conn.send(out{T: "shutdown"})
		}
	}
	h.drainedLocked()
	h.mu.Unlock()

	select {
	case <-h.drained:
	case <-ctx.Done():
	}

	h.mu.Lock()
	defer h.mu.Unlock()
	var last sync.WaitGroup
	for _, u := range h.users {
		if c := u.conn; c != nil {
			c.close()
			last.Add(1)
			time.AfterFunc(500*time.Millisecond, last.Done) // let the close frame leave
		}
	}
	last.Wait()
}
