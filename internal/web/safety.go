package web

import (
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"meetmate/internal/chat"
	"meetmate/internal/store"
)

const (
	maxNote   = 300
	maxAppeal = 500
)

// standing adds a pass's ban or unread warning to /api/me. It says why and until
// when, never who reported.
func (s *Server) standing(r *http.Request, pass int64, body reply) {
	ban, err := s.store.Restriction(r.Context(), pass, time.Now())
	if err != nil {
		log.Printf("restriction: %v", err)
		return
	}
	if ban != nil {
		body["restriction"] = reply{
			"reason": ban.Reason, "kind": ban.Kind, "until": ban.Until.Unix(),
			"forever": !ban.Until.Before(store.Forever), "appeal": ban.Appeal, "canAppeal": ban.BanID != 0 && ban.Appeal == "",
		}
		return
	}
	if reason, err := s.store.Warning(r.Context(), pass); err != nil {
		log.Printf("warning: %v", err)
	} else if reason != "" {
		body["warning"] = reason
	}
}

func (s *Server) stat(r *http.Request, name string) {
	if err := s.store.AddStat(r.Context(), store.Day(time.Now()), name, 1); err != nil {
		log.Printf("stats: %v", err)
	}
}

type safetyForm struct {
	Room   string `json:"room"`
	Pair   int64  `json:"pair"`
	Marked string `json:"marked"` // id of one message the report is about
	Reason string `json:"reason"`
	Note   string `json:"note"`
	Text   string `json:"text"`
}

// member reads the form of a signed-in person.
func (s *Server) member(w http.ResponseWriter, r *http.Request) (store.Pass, safetyForm, bool) {
	var f safetyForm
	p, _, ok := s.signedIn(w, r)
	if !ok {
		return p, f, false
	}
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 8<<10)).Decode(&f) != nil {
		fail(w, http.StatusBadRequest, "bad_request")
		return p, f, false
	}
	return p, f, true
}

func (s *Server) report(w http.ResponseWriter, r *http.Request) {
	p, f, ok := s.member(w, r)
	if !ok {
		return
	}
	f.Note = strings.TrimSpace(f.Note)
	if !slices.Contains(store.Reasons, f.Reason) || utf8.RuneCountInString(f.Note) > maxNote {
		fail(w, http.StatusBadRequest, "bad_request")
		return
	}
	// The transcript is the server's own copy; nothing from the client is used.
	peer, lines, err := s.hub.Claim(p.ID, f.Room, f.Marked)
	switch {
	case errors.Is(err, chat.ErrReported):
		fail(w, http.StatusConflict, "already_reported")
		return
	case err != nil:
		fail(w, http.StatusNotFound, "report_expired")
		return
	}
	suspended, err := s.store.CreateReport(r.Context(), store.NewReport{
		Reporter: p.ID, Reported: peer, Room: f.Room, Reason: f.Reason, Note: f.Note, Transcript: lines,
	}, time.Now())
	switch {
	case errors.Is(err, store.ErrAlreadyReported):
		fail(w, http.StatusConflict, "already_reported")
		return
	case errors.Is(err, store.ErrReportLimit):
		s.hub.Unclaim(p.ID, f.Room)
		fail(w, http.StatusTooManyRequests, "report_limit")
		return
	case err != nil:
		s.hub.Unclaim(p.ID, f.Room)
		log.Printf("report: %v", err)
		fail(w, http.StatusInternalServerError, "server")
		return
	}
	s.hub.Leave(p.ID, f.Room)
	if !suspended.IsZero() {
		s.hub.Restrict(peer, suspended)
	}
	if store.Urgent(f.Reason) {
		s.hub.Alert()
	}
	s.stat(r, "reports")
	send(w, http.StatusOK, reply{})
}

func (s *Server) block(w http.ResponseWriter, r *http.Request) {
	p, f, ok := s.member(w, r)
	if !ok {
		return
	}
	peer, found := s.hub.Peer(p.ID, f.Room)
	if !found {
		fail(w, http.StatusNotFound, "report_expired")
		return
	}
	// Stored first, so the other side's next search already sees it.
	if err := s.store.AddBlock(r.Context(), p.ID, peer); err != nil {
		log.Printf("block: %v", err)
		fail(w, http.StatusInternalServerError, "server")
		return
	}
	s.hub.Leave(p.ID, f.Room)
	send(w, http.StatusOK, reply{})
}

func (s *Server) appeal(w http.ResponseWriter, r *http.Request) {
	p, f, ok := s.member(w, r)
	if !ok {
		return
	}
	text := strings.TrimSpace(f.Text)
	if text == "" || utf8.RuneCountInString(text) > maxAppeal {
		fail(w, http.StatusBadRequest, "bad_request")
		return
	}
	switch err := s.store.Appeal(r.Context(), p.ID, text, time.Now()); {
	case errors.Is(err, store.ErrNoAppeal):
		fail(w, http.StatusConflict, "no_appeal")
	case err != nil:
		log.Printf("appeal: %v", err)
		fail(w, http.StatusInternalServerError, "server")
	default:
		send(w, http.StatusOK, reply{})
	}
}

func (s *Server) seeWarning(w http.ResponseWriter, r *http.Request) {
	p, _, ok := s.member(w, r)
	if !ok {
		return
	}
	if err := s.store.SeeWarning(r.Context(), p.ID, time.Now()); err != nil {
		log.Printf("warning seen: %v", err)
		fail(w, http.StatusInternalServerError, "server")
		return
	}
	send(w, http.StatusOK, reply{})
}
