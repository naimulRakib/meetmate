// Package chat runs rooms over WebSockets. Messages exist only here, in RAM.
package chat

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	mrand "math/rand/v2"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/coder/websocket"

	"meetmate/internal/alert"
	"meetmate/internal/ask"
	"meetmate/internal/campus"
	"meetmate/internal/filter"
	"meetmate/internal/hours"
	"meetmate/internal/match"
	"meetmate/internal/store"
)

const (
	historySize = 50
	holdFor     = 30 * time.Second
	lingerFor   = 2 * time.Minute         // an ended chat can still be reported
	graceFor    = 10 * time.Minute        // how long open chats go on after closing time
	typingGap   = 2500 * time.Millisecond // clients send at most every 3 s
	Icebreakers = 8                       // the page holds the texts
)

// in is what a client may send.
type in struct {
	T         string `json:"t"` // join, cancel, msg, react, unsend, seen, typing, next
	Scope     string `json:"scope"`
	Interests uint64 `json:"interests"`
	Gender    string `json:"gender"` // self-declared; used for matching only, never stored or logged
	Wants     string `json:"wants"`
	Pair      int64  `json:"pair"`    // look only for this person from before
	Checked   bool   `json:"checked"` // their camera check agreed with Gender; only their browser knows
	Show      bool   `json:"show"`    // people of other campuses may see mine, if they show theirs
	Room      string `json:"room"`
	ID        string `json:"id"`
	Text      string `json:"text"`
	Gif       int    `json:"gif"` // instead of text
	Ask       int    `json:"ask"` // instead of text: a question of the game, or a skip
	Re        string `json:"re"`  // the message this answers
	On        string `json:"on"`  // a reaction, or "" to take it back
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
	Hidden     bool    `json:"hidden,omitempty"`
	Until      int64   `json:"until,omitempty"` // when a closing chat ends
	Gif        int     `json:"gif,omitempty"`
	Ask        int     `json:"ask,omitempty"`
	Re         string  `json:"re,omitempty"`
	On         string  `json:"on,omitempty"`
	Warn       bool    `json:"warn,omitempty"`   // talks about money, codes or IDs
	Peer       string  `json:"peer,omitempty"`   // "man" or "woman", only after their camera check
	Campus     string  `json:"campus,omitempty"` // the short name of the other side's campus, from their mail
	Pair       int64   `json:"pair,omitempty"`   // they agreed to talk again; the page makes a name of it
	Seen       string  `json:"seen,omitempty"`   // the last of my messages they have seen
}

var (
	ErrNoRoom   = errors.New("no such chat, or it is too old to report")
	ErrReported = errors.New("this chat was already reported")
)

type entry struct {
	ID     string `json:"id"`
	Mine   bool   `json:"mine"`
	Text   string `json:"text"`
	Hidden bool   `json:"hidden,omitempty"`
	Gif    int    `json:"gif,omitempty"`
	Ask    int    `json:"ask,omitempty"`
	Re     string `json:"re,omitempty"`
	Warn   bool   `json:"warn,omitempty"`
	Gone   bool   `json:"gone,omitempty"` // taken back
	My     string `json:"my,omitempty"`   // my reaction
	Their  string `json:"their,omitempty"`
}

type message struct {
	from     int
	id, text string
	re       string
	gif      int
	ask      int  // a question of the game
	hidden   bool // mild language: shown only when tapped
	warn     bool
	gone     bool // taken back: the text stays for a report, but is never sent again
	react    [2]string
}

const gifs = 24 // animations the page ships with

// reactions a client may send; the page holds the pictures.
var reactions = map[string]bool{"": true, "love": true, "haha": true, "wow": true, "sad": true, "angry": true, "like": true}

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
	users      [2]*user // nil once the chat has ended
	passes     [2]int64
	reported   [2]bool
	icebreaker int
	history    []message // ring, grown as needed: most chats are short
	count      int       // messages ever put in the ring
	seen       [2]recentIDs
	pair       int64     // the two agreed to talk again
	keep       [2]bool   // who asked for that so far
	read       [2]string // the last message of the other side that each has seen
	campus     [2]string // short names, or empty when they stay hidden
	checked    [2]string // "man" or "woman" after a camera check, shown to the other side
	lastTyping [2]time.Time
}

func (r *room) side(u *user) int {
	if r.users[0] == u {
		return 0
	}
	return 1
}

func (r *room) push(m message) {
	if len(r.history) < historySize {
		r.history = append(r.history, m)
	} else {
		r.history[r.count%historySize] = m
	}
	r.count++
}

// find returns a message still in the ring.
func (r *room) find(id string) *message {
	if id == "" {
		return nil
	}
	for i := r.count - 1; i >= max(0, r.count-historySize); i-- {
		if m := &r.history[i%historySize]; m.id == id {
			return m
		}
	}
	return nil
}

func (r *room) entries(side int) []entry {
	var list []entry
	for i := max(0, r.count-historySize); i < r.count; i++ {
		m := r.history[i%historySize]
		if m.gone {
			list = append(list, entry{ID: m.id, Mine: m.from == side, Gone: true})
			continue
		}
		list = append(list, entry{ID: m.id, Mine: m.from == side, Text: m.text, Hidden: m.hidden && m.from != side,
			Gif: m.gif, Ask: m.ask, Re: m.re, Warn: m.warn && m.from != side, My: m.react[side], Their: m.react[1-side]})
	}
	return list
}

// transcript is for a report: it also has what was taken back.
func (r *room) transcript(side int, marked string) []store.Line {
	lines := []store.Line{}
	for i := max(0, r.count-historySize); i < r.count; i++ {
		m := r.history[i%historySize]
		line := store.Line{From: "Reported", Text: m.text, Unsent: m.gone, Marked: m.id == marked}
		if m.from == side {
			line.From = "Reporter"
		}
		if m.ask > 0 {
			line.Text = ask.Text(m.ask)
		}
		if m.gif > 0 {
			line.Text = fmt.Sprintf("[GIF %d]", m.gif)
		}
		lines = append(lines, line)
	}
	return lines
}

// user is everything about one pass: at most one connection, and at most one of
// a place in the queue or a room.
type user struct {
	pass   int64
	conn   *conn
	seeker match.Seeker
	badge  string // "man" or "woman" after a camera check
	campus string // short name; see open for who may see it
	show   bool   // chose to show it to other campuses too
	want   int64  // waiting only for this pass, outside the queue
	pairs  []store.Pair
	ticket uint64    // non-zero while waiting
	since  time.Time // when this search began
	room   *room
	hold   *time.Timer
}

type Hub struct {
	Hold   time.Duration // how long a room waits for a dropped user
	Linger time.Duration // how long an ended chat stays reportable
	Grace  time.Duration // how long chats go on after closing time
	Hours  hours.Hours   // when matching is allowed; set before serving
	Clock  func() time.Time
	Alerts alert.Notifier // may be nil

	store   store.Store
	filter  *filter.Filter
	matcher *match.Matcher

	mu      sync.Mutex
	users   map[int64]*user
	senders map[int64]*sender // kept across chats and connections, for the spam guard
	tickets uint64
	rooms   int                 // chats still going on
	byID    map[string]*room    // going on, or ended within Linger
	banned  map[int64]time.Time // closes the gap between a ban and a join
	closing bool
	drained chan struct{}

	night     bool      // outside opening hours, as last seen by CheckHours
	closingAt time.Time // when chats open at closing time will end
}

func NewHub(s store.Store, f *filter.Filter) *Hub {
	h := &Hub{Hold: holdFor, Linger: lingerFor, Grace: graceFor, Clock: time.Now, store: s, filter: f, byID: map[string]*room{}, banned: map[int64]time.Time{}, matcher: match.New(), users: map[int64]*user{}, senders: map[int64]*sender{}, drained: make(chan struct{})}
	go func() {
		for m := range h.matcher.Matches() {
			h.matched(m)
		}
	}()
	return h
}

// Closed reports whether it is outside opening hours, and when they start again.
func (h *Hub) Closed() (opens time.Time, closed bool) {
	now := h.Clock()
	if h.Hours.Open(now) {
		return time.Time{}, false
	}
	return h.Hours.NextOpen(now), true
}

// CheckHours acts on opening and closing time; call it every second. At closing
// time nobody new is matched, open chats are warned, and they end after Grace.
// Matching is refused by the clock itself, whether or not this has run yet.
func (h *Hub) CheckHours() {
	now := h.Clock()
	open := h.Hours.Open(now)
	h.mu.Lock()
	defer h.mu.Unlock()
	if open != h.night {
		return // nothing changed
	}
	h.night = !open
	if open {
		h.closingAt = time.Time{}
		for _, u := range h.users {
			if u.room != nil && u.conn != nil {
				u.conn.send(out{T: "open"})
			}
		}
		return
	}
	at := time.Now().Add(h.Grace)
	h.closingAt = at
	for _, u := range h.users {
		if u.ticket != 0 {
			h.stopWaiting(u)
			if u.conn != nil {
				u.conn.send(out{T: "error", Code: "closed"})
			}
		} else if u.room != nil && u.conn != nil {
			u.conn.send(out{T: "closing", Until: at.Unix()})
		}
	}
	time.AfterFunc(h.Grace, func() {
		h.mu.Lock()
		defer h.mu.Unlock()
		if !h.closingAt.Equal(at) {
			return // opened again in the meantime
		}
		h.closingAt = time.Time{}
		for _, r := range h.byID {
			if r.users[0] != nil {
				h.end(r, nil, "closed")
			}
		}
	})
}

// Sweep forgets the spam guard's notes on people who have been quiet; call it
// now and then.
func (h *Hub) Sweep() {
	h.mu.Lock()
	defer h.mu.Unlock()
	now := time.Now()
	for pass, s := range h.senders {
		if s.idle(now) && !s.paused(now) {
			delete(h.senders, pass)
		}
	}
}

// Alert sends the outside alert for an urgent report, without keeping anyone
// waiting.
func (h *Hub) Alert() {
	if h.Alerts == nil {
		return
	}
	go func() {
		if err := h.Alerts.UrgentReportWaiting(context.Background()); err != nil {
			log.Printf("alert: %v", err)
		}
	}()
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
			History: r.entries(side), PeerAway: peer.conn == nil, Peer: r.checked[1-side], Campus: r.campus[1-side], Pair: r.pair, Seen: r.read[1-side]}
		if peer.conn != nil {
			peer.conn.send(out{T: "peer", State: "back"})
		}
	}
	c.send(ready)
	if u.room != nil && !h.closingAt.IsZero() {
		c.send(out{T: "closing", Until: h.closingAt.Unix()})
	}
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
			h.end(r, u, "left")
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

func genderOf(s string) match.Gender {
	switch s {
	case "man":
		return match.Man
	case "woman":
		return match.Woman
	}
	return match.Unsaid
}

// join puts a user in the queue, or changes what they are waiting for.
func (h *Hub) join(ctx context.Context, c *conn, pass int64, session []byte, m in) {
	// Read bans and blocks fresh, outside the lock.
	now := time.Now()
	p, err := h.store.SessionPass(ctx, session, now)
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		log.Printf("join: %v", err)
		c.send(out{T: "error", Code: "busy"}) // the page asks again
		return
	}
	if err != nil || p.CampusStatus == store.CampusBlocked {
		c.send(out{T: "error", Code: "unauthorized"})
		return
	}
	if p.Banned(now) {
		c.send(out{T: "error", Code: "banned"})
		return
	}
	if reason, err := h.store.Warning(ctx, pass); err == nil && reason != "" {
		c.send(out{T: "error", Code: "warning"}) // to be read before chatting on
		return
	}
	blocked, err := h.store.Blocked(ctx, pass)
	if err != nil {
		c.send(out{T: "error", Code: "busy"})
		return
	}

	pairs, err := h.store.Pairs(ctx, pass)
	if err != nil {
		c.send(out{T: "error", Code: "busy"})
		return
	}
	var want int64
	for _, p := range pairs {
		if p.ID == m.Pair {
			want = p.Other
		}
	}
	if m.Pair != 0 && want == 0 { // the other side has ended it, or it is too old
		c.send(out{T: "error", Code: "nopair"})
		return
	}

	h.mu.Lock()
	defer h.mu.Unlock()
	u := h.users[pass]
	switch {
	case u == nil || u.conn != c || u.room != nil:
		return
	case h.banned[pass].After(now):
		c.send(out{T: "error", Code: "banned"})
		return
	case h.closing:
		c.send(out{T: "error", Code: "shutting_down"})
		return
	case !h.Hours.Open(h.Clock()):
		h.stopWaiting(u)
		c.send(out{T: "error", Code: "closed"})
		return
	case u.ticket != 0 && !h.matcher.Free(pass):
		return // already matched; the room is on its way
	}
	if u.ticket == 0 {
		u.since = now
	}
	h.tickets++
	u.ticket = h.tickets
	u.seeker = match.Seeker{Pass: pass, Campus: p.CampusID, Scope: scopeOf(m.Scope),
		Interests: m.Interests, Gender: genderOf(m.Gender), Wants: genderOf(m.Wants), Blocked: blocked, Ticket: u.ticket}
	u.campus, u.badge = campus.Name(p.CampusDomain), ""
	u.show = m.Show
	if m.Checked && u.seeker.Gender != match.Unsaid {
		u.badge = m.Gender
	}
	u.want, u.pairs = want, pairs
	// Someone from before comes first: the one asked for, or one who asks for us.
	for _, p := range pairs {
		o := h.users[p.Other]
		if o != nil && o.ticket != 0 && (o.want == pass && (want == 0 || want == p.Other) || o.want == 0 && want == p.Other) &&
			h.matcher.Together(o.seeker, u.seeker) {
			c.send(out{T: "waiting"})
			return
		}
	}
	if want == 0 && h.matcher.Join(u.seeker) != nil {
		u.ticket = 0
		c.send(out{T: "error", Code: "busy"})
		return
	}
	c.send(out{T: "waiting"})
}

// WaitsFor reports whether other is waiting for pass and nobody else.
func (h *Hub) WaitsFor(other, pass int64) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	u := h.users[other]
	return u != nil && u.ticket != 0 && u.want == pass
}

// Keep notes that pass wants to talk to the other side of a chat again. Only
// when both do is peer set; until then nobody is told.
func (h *Hub) Keep(pass int64, roomID string) (peer int64, ok bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	r, side, ok := h.member(pass, roomID)
	if !ok {
		return 0, false
	}
	r.keep[side] = true
	if !r.keep[1-side] {
		return 0, true
	}
	return r.passes[1-side], true
}

// Kept tells both sides of a chat that they can find each other again.
func (h *Hub) Kept(pass int64, roomID string, pair int64) {
	h.mu.Lock()
	defer h.mu.Unlock()
	r, _, ok := h.member(pass, roomID)
	if !ok {
		return
	}
	r.pair = pair
	for _, p := range r.passes {
		if u := h.users[p]; u != nil && u.conn != nil {
			u.conn.send(out{T: "kept", Room: r.id, Pair: pair})
		}
	}
}

func (h *Hub) matched(m match.Match) {
	waits, again := h.open(m)
	if waits == nil {
		return
	}
	if again {
		if _, err := h.store.KeepPair(context.Background(), m.A.Pass, m.B.Pass, time.Now()); err != nil {
			log.Printf("pair: %v", err)
		}
	}
	// Daily totals only; nothing says who.
	ctx, day := context.Background(), store.Day(time.Now())
	err := h.store.AddStat(ctx, day, "chats", 1)
	for _, w := range waits {
		err = errors.Join(err, h.store.AddStat(ctx, day, store.WaitStat(int(w.Seconds())), 1))
	}
	if err != nil {
		log.Printf("stats: %v", err)
	}
}

// open makes the room for a match and returns how long each side waited, and
// whether they had agreed to talk again.
func (h *Hub) open(m match.Match) (waits []time.Duration, again bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	var users [2]*user
	open := h.Hours.Open(h.Clock())
	ok := !h.closing && open
	for i, s := range [2]match.Seeker{m.A, m.B} {
		if u := h.users[s.Pass]; u != nil && u.ticket == s.Ticket {
			users[i] = u
		} else {
			ok = false
		}
	}
	if !ok { // someone cancelled or left in the meantime, or time is up
		h.matcher.Abort(m.A.Pass, m.B.Pass)
		for _, u := range users {
			switch {
			case u == nil || h.closing:
			case !open:
				u.ticket = 0
				if u.conn != nil {
					u.conn.send(out{T: "error", Code: "closed"})
				}
			case u.want == 0: // one who waits for someone just goes on waiting
				h.matcher.Join(u.seeker)
			}
		}
		return nil, false
	}
	r := &room{id: rand.Text(), users: users, passes: [2]int64{m.A.Pass, m.B.Pass}, icebreaker: mrand.IntN(Icebreakers)}
	h.rooms++
	h.byID[r.id] = r
	r.checked = [2]string{users[0].badge, users[1].badge}
	// A campus is shown to one's own campus, or when both chose to show it.
	if m.A.Campus == m.B.Campus || users[0].show && users[1].show {
		r.campus = [2]string{users[0].campus, users[1].campus}
	}
	for _, p := range users[1].pairs {
		if p.Other == users[0].pass {
			r.pair = p.ID
		}
	}
	for side, u := range users {
		waits = append(waits, time.Since(u.since))
		u.ticket, u.room = 0, r
		u.conn.send(out{T: "matched", Room: r.id, Icebreaker: r.icebreaker, Peer: r.checked[1-side], Campus: r.campus[1-side], Pair: r.pair})
	}
	return waits, r.pair != 0
}

func (h *Hub) handle(c *conn, pass int64, m in, limit *bucket) {
	// Filtering needs no lock.
	level, warn := filter.Clean, false
	if m.T == "msg" && m.Text != "" && utf8.RuneCountInString(m.Text) <= maxChars {
		level = h.filter.Check(m.Text)
		warn = h.filter.Caution(m.Text)
	}
	if h.locked(c, pass, m, level, warn, limit) {
		h.underage(c, pass)
	}
}

// locked handles a frame and reports whether an under-18 statement still has to
// be recorded.
func (h *Hub) locked(c *conn, pass int64, m in, level filter.Level, warn bool, limit *bucket) (underage bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	u := h.users[pass]
	if u == nil || u.conn != c {
		return false
	}
	if m.T == "cancel" {
		h.stopWaiting(u)
		return false
	}
	r := u.room
	if r == nil || m.Room != r.id {
		// Never let a message meant for one room reach another.
		if m.T == "msg" {
			c.send(out{T: "reject", ID: m.ID, Reason: "noroom"})
		}
		return false
	}
	side := r.side(u)
	peer := r.users[1-side]
	switch m.T {
	case "msg":
		if m.ID == "" || len(m.ID) > 64 || r.seen[1-side].set[m.ID] {
			return false
		}
		ack := out{T: "ack", ID: m.ID, Room: r.id}
		if r.seen[side].set[m.ID] {
			c.send(ack)
			return false
		}
		now := time.Now()
		s := h.senders[pass]
		if s == nil {
			s = &sender{}
			h.senders[pass] = s
		}
		reason := ""
		switch {
		case m.Gif != 0: // one of ours, by number; nothing from outside
			m.Text = ""
			if m.Ask = 0; m.Gif < 1 || m.Gif > gifs {
				return false
			}
			level, warn = filter.Clean, false
		case m.Ask != 0: // the same, a question of the game
			m.Text = ""
			if ask.Text(m.Ask) == "" {
				return false
			}
			level, warn = filter.Clean, false
		default:
			reason = check(m.Text)
		}
		if reason != "empty" && reason != "long" {
			switch level {
			case filter.Underage: // never delivered, and the chat is over
				h.end(r, u, "left")
				return true
			case filter.Severe:
				reason = "severe"
			case filter.Scam:
				reason = "scam"
			}
		}
		if s.paused(now) {
			reason = "paused"
		}
		if reason == "" && !limit.take(now) {
			reason = "rate"
		}
		if reason == "" && m.Gif == 0 && m.Ask == 0 && s.spam(m.Text, r.id, now) {
			reason = "spam"
		}
		switch reason {
		case "severe", "scam":
			s.strike(now)
		}
		if reason != "" {
			c.send(out{T: "reject", ID: m.ID, Reason: reason})
			return false
		}
		r.seen[side].add(m.ID)
		hidden := level == filter.Mild
		if r.find(m.Re) == nil {
			m.Re = ""
		}
		r.push(message{from: side, id: m.ID, text: m.Text, hidden: hidden, gif: m.Gif, ask: m.Ask, re: m.Re, warn: warn})
		c.send(ack)
		if peer.conn != nil {
			peer.conn.send(out{T: "msg", ID: m.ID, Text: m.Text, Room: r.id, Hidden: hidden, Gif: m.Gif, Ask: m.Ask, Re: m.Re, Warn: warn})
		}
	case "react":
		if to := r.find(m.ID); to != nil && !to.gone && reactions[m.On] && to.react[side] != m.On {
			to.react[side] = m.On
			if peer.conn != nil {
				peer.conn.send(out{T: "react", ID: m.ID, On: m.On, Room: r.id})
			}
		}
	case "unsend":
		if to := r.find(m.ID); to != nil && !to.gone && to.from == side {
			to.gone, to.react = true, [2]string{}
			if peer.conn != nil {
				peer.conn.send(out{T: "unsend", ID: m.ID, Room: r.id})
			}
		}
	case "seen":
		if to := r.find(m.ID); to != nil && to.from != side && r.read[side] != m.ID {
			r.read[side] = m.ID
			if peer.conn != nil {
				peer.conn.send(out{T: "seen", ID: m.ID, Room: r.id})
			}
		}
	case "typing":
		if now := time.Now(); now.Sub(r.lastTyping[side]) >= typingGap {
			r.lastTyping[side] = now
			if peer.conn != nil {
				peer.conn.send(out{T: "typing", Room: r.id})
			}
		}
	case "next":
		h.end(r, u, "left")
	}
	return false
}

// underage records the event, never the message. The second time, the pass is
// held until an admin has looked.
func (h *Hub) underage(c *conn, pass int64) {
	held, err := h.store.Underage(context.Background(), pass, time.Now())
	if err != nil {
		log.Printf("underage event: %v", err)
	}
	if held {
		h.Alert()
		h.Restrict(pass, store.Forever)
		return
	}
	c.send(out{T: "underage"})
}

// end closes a chat that leaver walked out of, or with no leaver, one that was
// closed for why. Its messages stay in memory for Linger, so it can still be
// reported. Call with mu held.
func (h *Hub) end(r *room, leaver *user, why string) {
	for _, u := range r.users {
		if u.hold != nil {
			u.hold.Stop()
			u.hold = nil
		}
		u.room = nil
		if u.conn == nil {
			delete(h.users, u.pass)
		} else if u != leaver {
			u.conn.send(out{T: "ended", Reason: why, Room: r.id})
		}
	}
	h.matcher.Release(r.passes[0], r.passes[1])
	r.users = [2]*user{}
	time.AfterFunc(h.Linger, func() {
		h.mu.Lock()
		defer h.mu.Unlock()
		r.history, r.count = nil, 0
		delete(h.byID, r.id)
	})
	h.rooms--
	h.drainedLocked()
}

// member finds a chat that pass was in. Call with mu held.
func (h *Hub) member(pass int64, roomID string) (*room, int, bool) {
	r := h.byID[roomID]
	if r != nil {
		for side, p := range r.passes {
			if p == pass {
				return r, side, true
			}
		}
	}
	return nil, 0, false
}

// Claim takes pass's one report of a chat: the other side and the transcript as
// the server holds it. marked is the message the report is about, if any.
func (h *Hub) Claim(pass int64, roomID, marked string) (peer int64, lines []store.Line, err error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	r, side, ok := h.member(pass, roomID)
	if !ok {
		return 0, nil, ErrNoRoom
	}
	if r.reported[side] {
		return 0, nil, ErrReported
	}
	r.reported[side] = true
	return r.passes[1-side], r.transcript(side, marked), nil
}

// Unclaim gives the report back after it could not be saved.
func (h *Hub) Unclaim(pass int64, roomID string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if r, side, ok := h.member(pass, roomID); ok {
		r.reported[side] = false
	}
}

// Peer is the other side of a chat pass was in.
func (h *Hub) Peer(pass int64, roomID string) (int64, bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	r, side, ok := h.member(pass, roomID)
	if !ok {
		return 0, false
	}
	return r.passes[1-side], true
}

// Leave ends the chat on pass's behalf, if it is still going. The other side
// only learns that they left.
func (h *Hub) Leave(pass int64, roomID string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if u := h.users[pass]; u != nil && u.room != nil && u.room.id == roomID {
		h.end(u.room, u, "left")
	}
}

// Restrict takes a banned pass out of the queue and its chat and closes its
// connection, at once.
func (h *Hub) Restrict(pass int64, until time.Time) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.banned[pass] = until
	h.drop(pass, out{T: "error", Code: "banned"})
}

// Unrestrict forgets a lifted ban.
func (h *Hub) Unrestrict(pass int64) {
	h.mu.Lock()
	defer h.mu.Unlock()
	delete(h.banned, pass)
}

// Kick removes a pass completely, after its data was deleted or its campus
// blocked.
func (h *Hub) Kick(pass int64) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.drop(pass, out{T: "replaced"})
}

// drop must be called with mu held.
func (h *Hub) drop(pass int64, last out) {
	u := h.users[pass]
	if u == nil {
		return
	}
	h.stopWaiting(u)
	if u.room != nil {
		h.end(u.room, u, "left")
	}
	if u.conn != nil {
		u.conn.send(last)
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
