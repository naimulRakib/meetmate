package admin

import (
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"meetmate/internal/auth"
)

const (
	checkEvery = 2 * time.Second
	beatEvery  = 5 * time.Second // so a silent line is noticed
)

// status is all an open page is told: how many reports wait, and which of them
// cannot.
type status struct {
	Open   int     `json:"open"`
	Urgent []int64 `json:"urgent"`
}

// events keeps a page up to date. The server pushes, because a browser slows
// the timers of a tab nobody is looking at, which is when an alert matters.
func (s *Server) events(w http.ResponseWriter, r *http.Request, _ session) {
	flush := http.NewResponseController(w)
	w.Header().Set("Content-Type", "text/event-stream")
	cookie, _ := r.Cookie(cookieName)
	tick := time.NewTicker(checkEvery)
	defer tick.Stop()
	var last string
	var sent time.Time
	for {
		// Signing out or expiry ends the stream too.
		s.mu.Lock()
		sess, live := s.sessions[string(auth.HashToken(cookie.Value))]
		s.mu.Unlock()
		if !live || !s.now().Before(sess.expires) {
			return
		}
		list, err := s.store.Queue(r.Context(), s.now())
		if err != nil {
			return // the page shows that it has lost us
		}
		st := status{Open: len(list), Urgent: []int64{}}
		for _, q := range list {
			if s.urgent(q.Reason) {
				st.Urgent = append(st.Urgent, q.ID)
			}
		}
		data, _ := json.Marshal(st)
		if string(data) != last || time.Since(sent) >= beatEvery {
			if _, err := fmt.Fprintf(w, "data: %s\n\n", data); err != nil || flush.Flush() != nil {
				return
			}
			last, sent = string(data), time.Now()
		}
		select {
		case <-r.Context().Done():
			return
		case <-s.stopped:
			return
		case <-tick.C:
		}
	}
}

// Close ends the open streams, so the server can shut down.
func (s *Server) Close() { s.stop.Do(func() { close(s.stopped) }) }
