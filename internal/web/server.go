// Package web is the HTTP side: the JSON API, the WebSocket and the built page.
package web

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"log"
	"math"
	"net"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"github.com/coder/websocket"

	"meetmate/internal/auth"
	"meetmate/internal/campus"
	"meetmate/internal/cell"
	"meetmate/internal/chat"
	"meetmate/internal/config"
	"meetmate/internal/mail"
	"meetmate/internal/store"
)

const (
	CookieName       = "mm_session"
	showOnlineFrom   = 100
	codeRequestsHour = 600  // per IP: loose, a campus may share one
	codeChecksHour   = 3000 // per IP
)

type Server struct {
	cfg     config.Config
	store   store.Store
	sender  mail.Sender
	hub     *chat.Hub
	otp     *auth.OTP
	origins map[string]bool
	asks    *auth.IPLimit
	checks  *auth.IPLimit
}

func New(cfg config.Config, s store.Store, sender mail.Sender, hub *chat.Hub) *Server {
	return &Server{
		cfg: cfg, store: s, sender: sender, hub: hub,
		otp: auth.NewOTP(time.Now), origins: cfg.AllowedOrigins(),
		asks:   auth.NewIPLimit(codeRequestsHour, time.Now),
		checks: auth.NewIPLimit(codeChecksHour, time.Now),
	}
}

// Sweep forgets old codes; call it now and then.
func (s *Server) Sweep() { s.otp.Sweep() }

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/me", s.me)
	mux.HandleFunc("DELETE /api/me", s.sameOrigin(s.deleteMe))
	mux.HandleFunc("POST /api/otp/request", s.sameOrigin(s.requestCode))
	mux.HandleFunc("POST /api/otp/verify", s.sameOrigin(s.verifyCode))
	if s.cfg.Dev && s.cfg.TestLogin {
		mux.HandleFunc("POST /api/test-login", s.sameOrigin(s.testLogin))
	}
	mux.HandleFunc("POST /api/report", s.sameOrigin(s.report))
	mux.HandleFunc("POST /api/block", s.sameOrigin(s.block))
	mux.HandleFunc("POST /api/keep", s.sameOrigin(s.keep))
	mux.HandleFunc("POST /api/pair/drop", s.sameOrigin(s.dropPair))
	mux.HandleFunc("POST /api/appeal", s.sameOrigin(s.appeal))
	mux.HandleFunc("POST /api/warning/seen", s.sameOrigin(s.seeWarning))
	mux.HandleFunc("GET /ws", s.sameOrigin(s.socket))
	mux.HandleFunc("GET /api/", http.NotFound)
	mux.Handle("GET /", Page(s.cfg.WebDir))
	return Headers(nil, mux)
}

// Headers sets what every answer carries. sockets are the other addresses the
// page may open a chat connection to.
func Headers(sockets []string, next http.Handler) http.Handler {
	policy := "default-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; frame-ancestors 'none'; base-uri 'none'"
	if len(sockets) > 0 {
		policy += "; connect-src 'self' " + strings.Join(sockets, " ")
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy", policy)
		// The camera is only for the optional check, which stays in the browser.
		h.Set("Permissions-Policy", "camera=(self), microphone=(), geolocation=()")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "no-referrer")
		next.ServeHTTP(w, r)
	})
}

type reply map[string]any

func send(w http.ResponseWriter, status int, body reply) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(body)
}

func fail(w http.ResponseWriter, status int, code string) { send(w, status, reply{"error": code}) }

func (s *Server) sameOrigin(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !s.origins[r.Header.Get("Origin")] {
			fail(w, http.StatusForbidden, "origin")
			return
		}
		next(w, r)
	}
}

func (s *Server) clientIP(r *http.Request) string { return ClientIP(r, s.cfg.TrustProxy) }

// ClientIP is the address a request came from; behind a proxy, the one the proxy
// saw.
func ClientIP(r *http.Request, trustProxy bool) string {
	if trustProxy {
		if f := r.Header.Get("X-Forwarded-For"); f != "" {
			return strings.TrimSpace(f[strings.LastIndex(f, ",")+1:])
		}
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

// session returns the pass behind the request's cookie, or ok false when there is
// none. An error means the database could not say.
func (s *Server) session(r *http.Request) (p store.Pass, hash []byte, ok bool, err error) {
	c, err := r.Cookie(CookieName)
	if err != nil {
		return p, nil, false, nil
	}
	hash = auth.HashToken(c.Value)
	p, err = s.store.SessionPass(r.Context(), hash, time.Now())
	if errors.Is(err, store.ErrNotFound) {
		return p, nil, false, nil
	}
	if err != nil {
		log.Printf("session lookup: %v", err)
		return p, nil, false, err
	}
	return p, hash, p.CampusStatus != store.CampusBlocked, nil
}

// signedIn is session for handlers that need one; it answers the request itself
// when there is none.
func (s *Server) signedIn(w http.ResponseWriter, r *http.Request) (store.Pass, []byte, bool) {
	p, hash, ok, err := s.session(r)
	if err != nil {
		fail(w, http.StatusInternalServerError, "server")
	} else if !ok {
		fail(w, http.StatusUnauthorized, "unauthorized")
	}
	return p, hash, ok
}

func (s *Server) cookie(r *http.Request, value string, maxAge int) *http.Cookie {
	return &http.Cookie{
		Name: CookieName, Value: value, Path: "/", MaxAge: maxAge,
		HttpOnly: true, SameSite: http.SameSiteLaxMode,
		Domain: s.cfg.CookieDomain,
		Secure: !s.cfg.Dev || r.TLS != nil, // only dev mode on plain http may omit it
	}
}

func (s *Server) me(w http.ResponseWriter, r *http.Request) {
	body := reply{"verified": false}
	p, _, ok, err := s.session(r)
	if err != nil {
		fail(w, http.StatusInternalServerError, "server")
		return
	}
	if ok {
		body["verified"] = true
		body["campus"] = campus.Name(p.CampusDomain) // shown to the same campus, or if both choose so
		body["inChat"] = s.hub.InRoom(p.ID)
		s.standing(r, p.ID, body)
		s.pairs(r, p.ID, body)
		if s.cfg.CellURL != "" {
			body["socket"] = s.cfg.CellURL // the chat goes straight to this cell
		}
	}
	if opens, closed := s.hub.Closed(); closed {
		body["opensAt"], body["timeZone"] = opens.Unix(), s.cfg.Hours.Zone()
	}
	if s.cfg.Operator != "" || s.cfg.Contact != "" {
		body["operator"] = reply{"name": s.cfg.Operator, "email": s.cfg.Contact}
	}
	if s.cfg.Dev && s.cfg.TestLogin {
		body["testLogin"] = true
	}
	if n := s.hub.Online(); n >= showOnlineFrom {
		body["online"] = n
	}
	send(w, http.StatusOK, body)
}

func (s *Server) deleteMe(w http.ResponseWriter, r *http.Request) {
	p, _, ok := s.signedIn(w, r)
	if !ok {
		return
	}
	now := time.Now()
	if err := s.store.DeleteData(r.Context(), p.ID, now); err != nil {
		log.Printf("delete data: %v", err)
		fail(w, http.StatusInternalServerError, "server")
		return
	}
	s.hub.Kick(p.ID)
	// The last chat can be reported for as long as this. If the server stops
	// first, the cleanup at the next start does it.
	time.AfterFunc(store.DeleteGrace+time.Second, func() {
		if err := s.store.ForgetDeleted(context.Background(), time.Now()); err != nil {
			log.Printf("forget deleted: %v", err)
		}
	})
	body := reply{}
	if p.Banned(now) {
		body["bannedUntil"] = p.BannedUntil.Unix()
	}
	http.SetCookie(w, s.cookie(r, "", -1))
	send(w, http.StatusOK, body)
}

type codeForm struct {
	Email   string `json:"email"`
	Consent bool   `json:"consent"`
	Code    string `json:"code"`
}

func readForm(w http.ResponseWriter, r *http.Request) (f codeForm, ok bool) {
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&f) != nil {
		fail(w, http.StatusBadRequest, "bad_request")
		return f, false
	}
	return f, true
}

func (s *Server) blocked(r *http.Request, domain string) bool {
	c, err := s.store.Campus(r.Context(), domain)
	return err == nil && c.Status == store.CampusBlocked
}

func (s *Server) requestCode(w http.ResponseWriter, r *http.Request) {
	f, ok := readForm(w, r)
	if !ok {
		return
	}
	email, domain, ok := campus.Parse(f.Email)
	switch {
	case !f.Consent:
		fail(w, http.StatusBadRequest, "consent")
		return
	case !ok:
		fail(w, http.StatusBadRequest, "personal_mail")
		return
	case !s.asks.Allow(s.clientIP(r)):
		fail(w, http.StatusTooManyRequests, "ip_limit")
		return
	case s.blocked(r, domain):
		fail(w, http.StatusForbidden, "blocked_campus")
		return
	}
	key := auth.PassKey(s.cfg.HMACKey, email)
	if !s.ours(key) {
		fail(w, http.StatusMisdirectedRequest, "wrong_cell")
		return
	}
	code, retry, res := s.otp.Issue(key)
	seconds := int(math.Ceil(retry.Seconds()))
	switch res {
	case auth.Wait:
		send(w, http.StatusTooManyRequests, reply{"error": "wait", "retry": seconds})
		return
	case auth.DailyLimit:
		send(w, http.StatusTooManyRequests, reply{"error": "daily_limit", "retry": seconds})
		return
	}
	if err := s.sender.SendCode(r.Context(), email, domain, code); err != nil {
		s.otp.Undo(key)
		log.Printf("send code: %v", err) // ErrSend never carries the address
		fail(w, http.StatusBadGateway, "send_failed")
		return
	}
	send(w, http.StatusOK, reply{"retry": seconds})
}

func (s *Server) verifyCode(w http.ResponseWriter, r *http.Request) {
	f, ok := readForm(w, r)
	if !ok {
		return
	}
	email, domain, ok := campus.Parse(f.Email)
	if !ok {
		fail(w, http.StatusBadRequest, "personal_mail")
		return
	}
	if !s.checks.Allow(s.clientIP(r)) {
		fail(w, http.StatusTooManyRequests, "ip_limit")
		return
	}
	key := auth.PassKey(s.cfg.HMACKey, email)
	if !s.ours(key) {
		fail(w, http.StatusMisdirectedRequest, "wrong_cell")
		return
	}
	switch left, res := s.otp.Check(key, f.Code); res {
	case auth.Wrong:
		send(w, http.StatusBadRequest, reply{"error": "wrong_code", "left": left})
		return
	case auth.Expired:
		fail(w, http.StatusBadRequest, "expired")
		return
	case auth.TooMany:
		fail(w, http.StatusTooManyRequests, "too_many")
		return
	}

	s.enter(w, r, key, domain)
}

// ours reports whether a pass key belongs to this cell. A pass made in another
// cell would have no bans, so it is refused.
func (s *Server) ours(key []byte) bool { return cell.Of(key, s.cfg.Cells) == s.cfg.Cell }

// testLogin lets the owner try the app without a mail: a new person each time, on
// a campus that cannot exist. The route is there only in dev mode with TEST_LOGIN.
func (s *Server) testLogin(w http.ResponseWriter, r *http.Request) {
	key := auth.PassKey(s.cfg.HMACKey, "test:"+rand.Text())
	for !s.ours(key) {
		key = auth.PassKey(s.cfg.HMACKey, "test:"+rand.Text())
	}
	s.enter(w, r, key, "test.invalid")
}

// enter gives a verified person their pass and session.
func (s *Server) enter(w http.ResponseWriter, r *http.Request, key []byte, domain string) {
	now := time.Now()
	c, err := s.store.EnsureCampus(r.Context(), domain)
	if err == nil && c.Status == store.CampusBlocked {
		fail(w, http.StatusForbidden, "blocked_campus")
		return
	}
	var pass int64
	token, _ := auth.NewToken()
	token = cell.Tag(key, token)
	hash := auth.HashToken(token)
	expires := now.Add(auth.SessionLifetime)
	if err == nil {
		pass, err = s.store.SavePass(r.Context(), key, c.ID, expires)
	}
	if err == nil {
		err = s.store.CreateSession(r.Context(), hash, pass, expires)
	}
	if err != nil {
		log.Printf("verify: %v", err)
		fail(w, http.StatusInternalServerError, "server")
		return
	}
	s.stat(r, "verified")
	if s.cfg.CookieDomain != "" {
		// A cookie from before the change to cells belongs to this host alone and
		// would be read first, so the person would stay signed out.
		old := s.cookie(r, "", -1)
		old.Domain = ""
		http.SetCookie(w, old)
	}
	http.SetCookie(w, s.cookie(r, token, int(auth.SessionLifetime.Seconds())))
	send(w, http.StatusOK, reply{})
}

func (s *Server) socket(w http.ResponseWriter, r *http.Request) {
	p, hash, ok := s.signedIn(w, r)
	if !ok {
		return
	}
	// The Origin was checked against our exact list by sameOrigin.
	ws, err := websocket.Accept(w, r, &websocket.AcceptOptions{InsecureSkipVerify: true})
	if err != nil {
		return
	}
	s.hub.Serve(r.Context(), ws, p.ID, hash)
}

// Page serves the built page from dir.
func Page(dir string) http.Handler { return &page{dir: dir} }

type page struct {
	dir string
	zip zipped
}

func (s *page) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	name := path.Clean("/" + r.URL.Path)
	file := filepath.Join(s.dir, filepath.FromSlash(name))
	if info, err := os.Stat(file); err != nil || info.IsDir() {
		if name != "/" && path.Ext(name) != "" {
			http.NotFound(w, r)
			return
		}
		file = filepath.Join(s.dir, "index.html")
	}
	if strings.HasPrefix(name, "/assets/") {
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	} else {
		w.Header().Set("Cache-Control", "no-cache")
	}
	if strings.HasSuffix(file, ".webmanifest") {
		w.Header().Set("Content-Type", "application/manifest+json")
	}
	if !s.zip.serve(w, r, file) {
		http.ServeFile(w, r, file)
	}
}
