//go:build !windows

package main

import (
	"context"
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/coder/websocket"
)

const (
	messageEvery = 8 * time.Second
	chatLasts    = 2 * time.Minute // on average, before Next
	reportShare  = 0.01
	settleAfter  = 2 * time.Second // a message older than this when its chat ends must have arrived
)

var sentences = []string{
	"কী অবস্থা? আজকে class কেমন গেল?",
	"আমি এইমাত্র library থেকে বের হলাম।",
	"পরীক্ষা সামনে, একটুও পড়া হয়নি।",
	"তোমার campus-এর canteen-এর খাবার কেমন?",
	"রাতে ঘুম আসে না, তাই গান শুনি।",
	"সিনেমা দেখলে কোন ধরনের দেখো?",
	"বৃষ্টি হলে ক্লাসে যেতে একদম ইচ্ছা করে না।",
	"হ্যাঁ।",
}

// word makes every message a new text, as real ones are: the server refuses the
// same long text in many chats.
func word() string {
	b := make([]byte, 6)
	for i := range b {
		b[i] = "bdghjklmnprst"[rand.IntN(13)]
	}
	return string(b)
}

// A record of one message, kept by its sender's number.
type message struct {
	room     *chatRoom
	sent     time.Duration // since the test began
	received atomic.Uint32 // times it arrived live
	history  atomic.Bool   // it was in the history after a reconnect
	rejected atomic.Bool
	acked    atomic.Bool
}

type chatRoom struct {
	mu      sync.Mutex
	members []int
	ended   atomic.Int64 // when someone left it, in nanoseconds since the test began
}

func (r *chatRoom) has(i int) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, m := range r.members {
		if m == i {
			return true
		}
	}
	return false
}

// world is what every simulated user shares.
type world struct {
	srv      *server
	start    time.Time
	users    []*user
	rooms    sync.Map // id -> *chatRoom
	delay    histogram
	match    [3]histogram // by scope: all, own, other
	stopping atomic.Bool  // no more messages, joins or Next
	anySlow  bool         // set once some clients stop reading

	matches, sent, delivered, reports, reportsOK  atomic.Int64
	duplicates, misrouted, twoRooms, dialFailures atomic.Int64
	disconnects, reconnects, resumed, replaced    atomic.Int64
	banned, serverShutdown, matchedAfterShutdown  atomic.Int64
	termAt                                        atomic.Int64
	mu                                            sync.Mutex
	rejects, errors, why                          map[string]int
}

func (w *world) since() time.Duration { return time.Since(w.start) }

func (w *world) note(m map[string]int, key string) {
	w.mu.Lock()
	m[key]++
	w.mu.Unlock()
}

type user struct {
	w         *world
	i         int
	account   account
	scope     int
	interests uint64

	messages struct {
		sync.RWMutex
		list []*message
	}
	connected atomic.Bool
	slow      atomic.Bool
	everDown  atomic.Bool
	away      absences
	drop      chan struct{}
	slowDown  chan struct{}
}

var scopes = [3]string{"all", "own", "other"}

func newUser(w *world, i int, a account) *user {
	u := &user{w: w, i: i, account: a, drop: make(chan struct{}, 1), slowDown: make(chan struct{}, 1)}
	switch p := rand.IntN(100); {
	case p < 60:
		u.scope = 0
	case p < 85:
		u.scope = 1
	default:
		u.scope = 2
	}
	if rand.IntN(100) >= 40 {
		for range 1 + rand.IntN(3) {
			u.interests |= 1 << rand.IntN(12)
		}
	}
	return u
}

// absences are the times a user had no working connection.
type absences struct {
	mu   sync.Mutex
	list [][2]time.Duration // from, to; to is 0 while still away
}

func (a *absences) begin(at time.Duration) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if n := len(a.list); n == 0 || a.list[n-1][1] != 0 {
		a.list = append(a.list, [2]time.Duration{at, 0})
	}
}

func (a *absences) end(at time.Duration) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if n := len(a.list); n > 0 && a.list[n-1][1] == 0 {
		a.list[n-1][1] = at
	}
}

// missed reports whether one single absence kept a message from arriving: it had
// begun by the time the message could arrive, and it outlasted the chat. Someone
// who came back even once before the chat ended should have been given it.
func (a *absences) missed(sent, ended time.Duration) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	for _, x := range a.list {
		if ended != 0 && x[0] <= sent+settleAfter && (x[1] == 0 || x[1] >= ended) && (x[1] == 0 || x[1] > sent) {
			return true
		}
	}
	return false
}

type frame struct {
	T, State, Room, ID, Text, Reason, Code string
	History                                []struct {
		ID   string
		Mine bool
	}
}

func jitter(d time.Duration) time.Duration { return d/2 + rand.N(d) }

// id carries who sent a message and which one it was; the server passes it on.
func msgID(user, seq int) string { return strconv.Itoa(user) + "-" + strconv.Itoa(seq) }

func (w *world) find(id string) (sender int, m *message) {
	a, b, _ := strings.Cut(id, "-")
	sender, err1 := strconv.Atoi(a)
	seq, err2 := strconv.Atoi(b)
	if err1 != nil || err2 != nil || sender >= len(w.users) {
		return 0, nil
	}
	s := w.users[sender]
	s.messages.RLock()
	defer s.messages.RUnlock()
	if seq >= len(s.messages.list) {
		return sender, nil
	}
	return sender, s.messages.list[seq]
}

var httpClient = &http.Client{Timeout: 30 * time.Second, Transport: &http.Transport{MaxIdleConns: 100, MaxIdleConnsPerHost: 100}}

const portRange = 10_000

// ports gives every connection a local port from this run's own range. The
// system's own pool is 16,384 for the whole computer, too few for several runs.
var ports struct {
	from int
	next atomic.Int64
}

func dialOwnPort(ctx context.Context, network, addr string) (c net.Conn, err error) {
	for range 50 { // some are still in use
		d := net.Dialer{LocalAddr: &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1), Port: ports.from + int(ports.next.Add(1)%portRange)}}
		if c, err = d.DialContext(ctx, network, addr); err == nil || ctx.Err() != nil {
			return c, err
		}
	}
	return nil, err
}

var ownPorts = &http.Client{Transport: &http.Transport{DialContext: dialOwnPort}}

func (u *user) dial(ctx context.Context) (*websocket.Conn, error) {
	options := &websocket.DialOptions{HTTPHeader: http.Header{"Cookie": {u.account.cookie}, "Origin": {u.w.srv.url}}}
	if ports.from != 0 {
		options.HTTPClient = ownPorts
	}
	if u.slow.Load() {
		// A small window, so the server soon finds it cannot send.
		dialer := &net.Dialer{Control: func(_, _ string, c syscall.RawConn) error {
			return c.Control(func(fd uintptr) { syscall.SetsockoptInt(int(fd), syscall.SOL_SOCKET, syscall.SO_RCVBUF, 2048) })
		}}
		options.HTTPClient = &http.Client{Transport: &http.Transport{DialContext: dialer.DialContext}}
	}
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	ws, _, err := websocket.Dial(ctx, u.w.srv.url+"/ws", options)
	if err == nil {
		ws.SetReadLimit(1 << 20)
	}
	return ws, err
}

// run keeps one person connected until ctx ends, coming back after a drop the
// way the app does: half a second, then doubling to eight.
func (u *user) run(ctx context.Context) {
	var st state
	attempt := 0
	for ctx.Err() == nil {
		ws, err := u.dial(ctx)
		if err != nil {
			if ctx.Err() != nil || (u.w.termAt.Load() != 0) {
				return
			}
			u.w.dialFailures.Add(1)
			select {
			case <-time.After(min(8*time.Second, 500*time.Millisecond<<min(attempt, 5))):
			case <-ctx.Done():
				return
			}
			attempt++
			continue
		}
		attempt = 0
		u.connected.Store(true)
		again := u.session(ctx, ws, &st)
		u.connected.Store(false)
		ws.CloseNow()
		if !again || ctx.Err() != nil {
			return
		}
		select {
		case <-time.After(500 * time.Millisecond):
		case <-ctx.Done():
			return
		}
	}
}

// state is what survives a reconnect.
type state struct {
	roomID  string
	room    *chatRoom
	left    string // a room we have left, in case the server does not know yet
	joined  time.Duration
	unsent  []int
	waiting bool
}

// session serves one connection and reports whether to open another.
func (u *user) session(ctx context.Context, ws *websocket.Conn, st *state) (again bool) {
	w := u.w
	frames := make(chan frame, 64)
	closed := make(chan struct{})
	quit := make(chan struct{})
	defer close(quit)
	go func() {
		defer close(closed)
		for {
			if u.slow.Load() {
				select {
				case <-time.After(15 * time.Second):
				case <-quit:
					return
				}
			}
			_, data, err := ws.Read(ctx)
			if err != nil {
				return
			}
			var f frame
			if json.Unmarshal(data, &f) != nil {
				continue
			}
			// Delivery is timed here, the moment it is read.
			if f.T == "msg" {
				u.receive(f)
			}
			select {
			case frames <- f:
			case <-quit:
				return
			}
		}
	}()

	write := func(v map[string]any) bool {
		data, _ := json.Marshal(v)
		wctx, cancel := context.WithTimeout(ctx, 10*time.Second)
		defer cancel()
		return ws.Write(wctx, websocket.MessageText, data) == nil
	}
	join := func() {
		if w.stopping.Load() {
			return
		}
		st.joined, st.waiting = w.since(), true
		write(map[string]any{"t": "join", "scope": scopes[u.scope], "interests": u.interests})
	}

	next := time.NewTimer(time.Hour)
	talk := time.NewTimer(time.Hour)
	rejoin := time.NewTimer(time.Hour)
	next.Stop()
	talk.Stop()
	rejoin.Stop()
	chatting := func() {
		next.Reset(max(5*time.Second, min(10*time.Minute, time.Duration(rand.ExpFloat64()*float64(chatLasts)))))
		talk.Reset(jitter(messageEvery))
	}
	leave := func() {
		if st.room != nil {
			st.room.ended.CompareAndSwap(0, int64(w.since()))
		}
		st.left, st.roomID, st.room, st.unsent = st.roomID, "", nil, nil
		next.Stop()
		talk.Stop()
	}
	say := func(seq int) {
		if seq%10 == 9 {
			write(map[string]any{"t": "msg", "room": st.roomID, "id": msgID(u.i, seq), "gif": 1 + seq%24})
			return
		}
		write(map[string]any{"t": "msg", "room": st.roomID, "id": msgID(u.i, seq), "text": sentences[rand.IntN(len(sentences))] + " " + word()})
	}
	typing := false

	for {
		select {
		case <-ctx.Done():
			return false
		case <-u.drop:
			u.everDown.Store(true)
			u.away.begin(w.since())
			w.disconnects.Add(1)
			ws.CloseNow()
			return true
		case <-u.slowDown:
			u.everDown.Store(true)
			u.away.begin(w.since())
			u.slow.Store(true)
			return true
		case <-closed:
			if w.termAt.Load() != 0 {
				return false
			}
			u.everDown.Store(true)
			u.away.begin(w.since())
			w.disconnects.Add(1)
			return true
		case <-next.C:
			if st.room == nil || w.stopping.Load() {
				continue
			}
			if rand.Float64() < reportShare {
				// The room ends the moment the report is taken.
				st.room.ended.CompareAndSwap(0, int64(w.since()))
				w.reports.Add(1)
				if u.report(ctx, st.roomID) {
					w.reportsOK.Add(1)
				}
				leave()
			} else {
				write(map[string]any{"t": "next", "room": st.roomID})
				leave()
			}
			rejoin.Reset(jitter(time.Second))
		case <-rejoin.C:
			if st.room == nil {
				join()
			}
		case <-talk.C:
			if st.room == nil || w.stopping.Load() {
				continue
			}
			// Type for a second, then send.
			if !typing {
				typing = true
				write(map[string]any{"t": "typing", "room": st.roomID})
				talk.Reset(time.Second)
				continue
			}
			typing = false
			m := &message{room: st.room, sent: w.since()}
			u.messages.Lock()
			seq := len(u.messages.list)
			u.messages.list = append(u.messages.list, m)
			u.messages.Unlock()
			st.unsent = append(st.unsent, seq)
			w.sent.Add(1)
			say(seq)
			talk.Reset(jitter(messageEvery - time.Second))
		case f := <-frames:
			if f.T == "msg" && f.Room == st.roomID {
				write(map[string]any{"t": "seen", "room": f.Room, "id": f.ID})
				if rand.IntN(5) == 0 {
					write(map[string]any{"t": "react", "room": f.Room, "id": f.ID, "on": "haha"})
				}
			}
			switch f.T {
			case "ready":
				if f.State == "chat" && f.Room != st.left {
					if st.roomID == f.Room {
						w.resumed.Add(1)
					}
					st.roomID = f.Room
					st.room = w.room(f.Room, u.i)
					st.waiting = false
					for _, e := range f.History {
						if !e.Mine {
							if sender, m := w.find(e.ID); m != nil && st.room.has(sender) {
								m.history.Store(true)
							}
						}
					}
					// The same ids again, as the app does.
					for _, seq := range st.unsent {
						say(seq)
					}
					chatting()
					u.away.end(w.since())
					continue
				}
				if f.State == "chat" {
					write(map[string]any{"t": "next", "room": f.Room})
				}
				if st.room != nil {
					leave() // the server gave up holding it
				}
				u.away.end(w.since())
				rejoin.Reset(jitter(time.Second))
			case "matched":
				if st.room != nil {
					w.twoRooms.Add(1)
				}
				if w.termAt.Load() != 0 && int64(w.since()) > w.termAt.Load()+int64(time.Second) {
					w.matchedAfterShutdown.Add(1)
				}
				w.matches.Add(1)
				if st.waiting {
					w.match[u.scope].add(w.since() - st.joined)
				}
				st.roomID, st.room, st.waiting, st.unsent, typing = f.Room, w.room(f.Room, u.i), false, nil, false
				chatting()
			case "ack":
				if _, m := w.find(f.ID); m != nil {
					m.acked.Store(true)
				}
				for i, seq := range st.unsent {
					if msgID(u.i, seq) == f.ID {
						st.unsent = append(st.unsent[:i], st.unsent[i+1:]...)
						break
					}
				}
			case "reject":
				w.note(w.rejects, f.Reason)
				if _, m := w.find(f.ID); m != nil {
					m.rejected.Store(true)
				}
			case "ended":
				if f.Room == st.roomID {
					leave()
					rejoin.Reset(jitter(2 * time.Second))
				}
			case "shutdown":
				w.serverShutdown.Add(1)
				rejoin.Stop()
			case "replaced":
				w.replaced.Add(1)
				return false
			case "error":
				w.note(w.errors, f.Code)
				switch f.Code {
				case "banned":
					// Three random reports did this; the person is gone.
					w.banned.Add(1)
					leave()
					return false
				case "busy":
					rejoin.Reset(jitter(2 * time.Second))
				}
			}
		}
	}
}

func (w *world) room(id string, member int) *chatRoom {
	v, _ := w.rooms.LoadOrStore(id, &chatRoom{})
	r := v.(*chatRoom)
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, m := range r.members {
		if m == member {
			return r
		}
	}
	r.members = append(r.members, member)
	if len(r.members) > 2 {
		w.misrouted.Add(1)
	}
	return r
}

// receive checks a delivery is for this room and from the other person in it,
// and times it.
func (u *user) receive(f frame) {
	w := u.w
	now := w.since()
	sender, m := w.find(f.ID)
	v, ok := w.rooms.Load(f.Room)
	// The room may not be recorded for us yet: "matched" is still in the queue
	// ahead of this message. The sender's record is what must agree.
	if m == nil || sender == u.i || !ok || v.(*chatRoom) != m.room {
		w.misrouted.Add(1)
		return
	}
	if m.received.Add(1) > 1 {
		w.duplicates.Add(1)
		return
	}
	w.delivered.Add(1)
	if !u.slow.Load() && !w.users[sender].slow.Load() {
		w.delay.add(now - m.sent)
	}
}

func (u *user) report(ctx context.Context, room string) bool {
	body := fmt.Sprintf(`{"room":%q,"reason":"spam"}`, room)
	req, _ := http.NewRequestWithContext(ctx, "POST", u.w.srv.url+"/api/report", strings.NewReader(body))
	req.Header.Set("Origin", u.w.srv.url)
	req.Header.Set("Cookie", u.account.cookie)
	res, err := httpClient.Do(req)
	if err != nil {
		u.w.note(u.w.errors, "report: no answer")
		return false
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		u.w.note(u.w.errors, "report: "+res.Status)
	}
	return res.StatusCode == 200
}
