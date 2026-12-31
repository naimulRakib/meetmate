package web

import (
	"log"
	"net/http"
	"time"
)

// pairs adds the people someone agreed to talk to again: an id, when they last
// did, and whether they are waiting right now. Nothing says who they are.
func (s *Server) pairs(r *http.Request, pass int64, body reply) {
	list, err := s.store.Pairs(r.Context(), pass)
	if err != nil {
		log.Printf("pairs: %v", err)
		return
	}
	out := []reply{}
	for _, p := range list {
		out = append(out, reply{"id": p.ID, "at": p.LastAt.Unix(), "waiting": s.hub.WaitsFor(p.Other, pass)})
	}
	if len(out) > 0 {
		body["pairs"] = out
	}
}

// keep is one side asking to talk again. The answer does not say if the other
// side has asked, unless both have.
func (s *Server) keep(w http.ResponseWriter, r *http.Request) {
	p, f, ok := s.member(w, r)
	if !ok {
		return
	}
	peer, ok := s.hub.Keep(p.ID, f.Room)
	if !ok {
		fail(w, http.StatusNotFound, "report_expired")
		return
	}
	body := reply{}
	if peer != 0 {
		id, err := s.store.KeepPair(r.Context(), p.ID, peer, time.Now())
		if err != nil {
			log.Printf("keep: %v", err)
			fail(w, http.StatusInternalServerError, "server")
			return
		}
		if id != 0 { // 0: a block or a deletion came first; it stays unsaid
			s.hub.Kept(p.ID, f.Room, id)
			body["pair"] = id
		}
	}
	send(w, http.StatusOK, body)
}

func (s *Server) dropPair(w http.ResponseWriter, r *http.Request) {
	p, f, ok := s.member(w, r)
	if !ok {
		return
	}
	if err := s.store.DropPair(r.Context(), p.ID, f.Pair); err != nil {
		log.Printf("drop pair: %v", err)
		fail(w, http.StatusInternalServerError, "server")
		return
	}
	send(w, http.StatusOK, reply{})
}
