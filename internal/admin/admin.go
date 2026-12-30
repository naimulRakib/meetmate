// Package admin serves the review pages on their own address. They are plain
// server-rendered HTML, so report text is only ever escaped text, and nothing
// leaves this machine.
package admin

import (
	"crypto/subtle"
	"embed"
	"errors"
	"fmt"
	"html/template"
	"io/fs"
	"log"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"meetmate/internal/auth"
	"meetmate/internal/config"
	"meetmate/internal/store"
)

const (
	cookieName   = "mm_admin"
	sessionFor   = 12 * time.Hour
	loginWindow  = 15 * time.Minute
	loginTries   = 5  // wrong passwords per address per window
	loginTotal   = 20 // from everywhere
	overdueAfter = 12 * time.Hour
)

// Hub is what a decision changes in the running chat server.
type Hub interface {
	Restrict(pass int64, until time.Time)
	Unrestrict(pass int64)
	Kick(pass int64)
}

//go:embed ui
var ui embed.FS

type session struct {
	csrf    string
	expires time.Time
}

type Server struct {
	cfg   config.Config
	store store.Store
	hub   Hub
	now   func() time.Time
	pages map[string]*template.Template

	mu       sync.Mutex
	urgent   func(reason string) bool
	stop     sync.Once
	stopped  chan struct{}
	sessions map[string]session // by token hash
	window   time.Time
	failures map[string]int
}

func New(cfg config.Config, s store.Store, hub Hub) *Server {
	srv := &Server{cfg: cfg, store: s, hub: hub, now: time.Now, urgent: store.Urgent, stopped: make(chan struct{}), sessions: map[string]session{}, failures: map[string]int{},
		pages: map[string]*template.Template{}}
	funcs := template.FuncMap{
		"reason":  reasonLabel,
		"step":    stepLabel,
		"when":    func(t time.Time) string { return t.Format("2 Jan 2006, 15:04") },
		"until":   until,
		"waited":  func(t time.Time) string { return duration(srv.now().Sub(t)) },
		"overdue": func(t time.Time) bool { return srv.now().Sub(t) > overdueAfter },
		"urgent":  store.Urgent,
	}
	for _, name := range []string{"login", "queue", "report", "appeals", "campuses", "stats", "audit"} {
		srv.pages[name] = template.Must(template.New("layout.html").Funcs(funcs).ParseFS(ui, "ui/layout.html", "ui/"+name+".html"))
	}
	return srv
}

var reasons = map[string]string{
	"threat": "Threat or danger", "under18": "Under 18", "harassment": "Harassment", "obscene": "Obscene talk",
	"spam": "Spam or bot", "other": "Something else", "reports": "Reported by several people",
}

func reasonLabel(r string) string {
	if l, ok := reasons[r]; ok {
		return l
	}
	return r
}

var steps = map[string]string{
	store.Dismiss: "Dismiss", store.Warn: "Warn", store.Ban24h: "Ban 24 hours", store.Ban7d: "Ban 7 days",
	store.Ban30d: "Ban 30 days", store.BanAlways: "Ban permanently", store.Lift: "Lift ban",
	"warning": "Warning", "ban": "Ban", "auto": "Automatic suspension", "hold": "Held until review",
	store.CloseOnly: "Close without action", store.Release: "End the under-18 hold",
}

func stepLabel(s string) string {
	if l, ok := steps[s]; ok {
		return l
	}
	return s
}

func until(t time.Time) string {
	if !t.Before(store.Forever) {
		return "further notice"
	}
	return t.Format("2 Jan 2006, 15:04")
}

func duration(d time.Duration) string {
	switch {
	case d < time.Minute:
		return "under 1 min"
	case d < time.Hour:
		return fmt.Sprintf("%d min", int(d.Minutes()))
	case d < 48*time.Hour:
		return fmt.Sprintf("%d h %d min", int(d.Hours()), int(d.Minutes())%60)
	}
	return fmt.Sprintf("%d days", int(d.Hours()/24))
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	static, _ := fs.Sub(ui, "ui/static")
	mux.Handle("GET /static/", http.StripPrefix("/static/", http.FileServerFS(static)))
	mux.HandleFunc("GET /login", func(w http.ResponseWriter, r *http.Request) { s.render(w, 200, "login", page{}) })
	mux.HandleFunc("POST /login", s.login)
	mux.HandleFunc("POST /logout", s.signedIn(s.logout))
	mux.HandleFunc("GET /{$}", s.signedIn(s.queue))
	mux.HandleFunc("GET /events", s.signedIn(s.events))
	mux.HandleFunc("GET /reports/{id}", s.signedIn(s.report))
	mux.HandleFunc("POST /reports/{id}", s.signedIn(s.decide))
	mux.HandleFunc("GET /appeals", s.signedIn(s.appeals))
	mux.HandleFunc("POST /appeals/{id}", s.signedIn(s.decideAppeal))
	mux.HandleFunc("GET /campuses", s.signedIn(s.campuses))
	mux.HandleFunc("POST /campuses/{id}", s.signedIn(s.setCampus))
	mux.HandleFunc("GET /stats", s.signedIn(s.stats))
	mux.HandleFunc("GET /audit", s.signedIn(s.audit))

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy", "default-src 'none'; style-src 'self'; script-src 'self'; connect-src 'self'; form-action 'self'; frame-ancestors 'none'; base-uri 'none'")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "same-origin")
		h.Set("Cache-Control", "no-store")
		// A foreign page cannot reach this through a name that points here.
		if !s.allowedHost(r.Host) {
			http.Error(w, "wrong host", http.StatusForbidden)
			return
		}
		if r.Method == http.MethodPost {
			// http is normal here: the page is opened locally or over an SSH tunnel.
			if o := r.Header.Get("Origin"); o != "http://"+r.Host && o != "https://"+r.Host {
				http.Error(w, "wrong origin", http.StatusForbidden)
				return
			}
			r.Body = http.MaxBytesReader(w, r.Body, 16<<10)
		}
		mux.ServeHTTP(w, r)
	})
}

func (s *Server) allowedHost(hostport string) bool {
	listen, _, err := net.SplitHostPort(s.cfg.AdminAddr)
	if err != nil || listen == "" || listen == "0.0.0.0" || listen == "::" {
		return true // the owner chose to listen everywhere
	}
	host, _, err := net.SplitHostPort(hostport)
	if err != nil {
		host = hostport
	}
	if ip := net.ParseIP(listen); listen == "localhost" || (ip != nil && ip.IsLoopback()) {
		return host == "localhost" || host == "127.0.0.1" || host == "::1"
	}
	return host == listen
}

type page struct {
	CSRF, Error, Notice, Nav string
	Data                     any
}

func (s *Server) render(w http.ResponseWriter, status int, name string, p page) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	if err := s.pages[name].Execute(w, p); err != nil {
		log.Printf("admin page %s: %v", name, err)
	}
}

func (s *Server) failed(w http.ResponseWriter, err error) {
	if errors.Is(err, store.ErrNotFound) {
		http.Error(w, "not found, or already decided", http.StatusNotFound)
		return
	}
	log.Printf("admin: %v", err)
	http.Error(w, "something went wrong; see the terminal", http.StatusInternalServerError)
}

// allowLogin counts a try and refuses once there have been too many.
func (s *Server) allowLogin(ip string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if now := s.now(); now.Sub(s.window) >= loginWindow {
		s.window, s.failures = now, map[string]int{}
	}
	if s.failures[ip] >= loginTries || s.failures[""] >= loginTotal {
		return false
	}
	s.failures[ip]++
	s.failures[""]++
	return true
}

func (s *Server) loginSucceeded(ip string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.failures[""] -= s.failures[ip]
	delete(s.failures, ip)
}

func (s *Server) cookie(r *http.Request, value string, maxAge int) *http.Cookie {
	return &http.Cookie{Name: cookieName, Value: value, Path: "/", MaxAge: maxAge, HttpOnly: true,
		SameSite: http.SameSiteStrictMode, Secure: !s.cfg.Dev || r.TLS != nil}
}

func (s *Server) login(w http.ResponseWriter, r *http.Request) {
	ip, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		ip = r.RemoteAddr
	}
	if !s.allowLogin(ip) {
		s.render(w, http.StatusTooManyRequests, "login", page{Error: "Too many tries. Wait 15 minutes."})
		return
	}
	if !auth.CheckPassword(s.cfg.AdminHash, r.PostFormValue("password")) {
		s.log(r, "login failed", "admin", "wrong password")
		s.render(w, http.StatusUnauthorized, "login", page{Error: "Wrong password."})
		return
	}
	s.loginSucceeded(ip)
	token, hash := auth.NewToken()
	csrf, _ := auth.NewToken()
	now := s.now()
	s.mu.Lock()
	for k, v := range s.sessions {
		if !now.Before(v.expires) {
			delete(s.sessions, k)
		}
	}
	s.sessions[string(hash)] = session{csrf: csrf, expires: now.Add(sessionFor)}
	s.mu.Unlock()
	s.log(r, "login", "admin", "signed in")
	http.SetCookie(w, s.cookie(r, token, int(sessionFor.Seconds())))
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

func (s *Server) log(r *http.Request, action, target, reason string) {
	if err := s.store.LogAudit(r.Context(), action, target, reason, s.now()); err != nil {
		log.Printf("audit: %v", err)
	}
}

// signedIn requires a live session, and on POST its CSRF token.
func (s *Server) signedIn(next func(http.ResponseWriter, *http.Request, session)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var sess session
		ok := false
		if c, err := r.Cookie(cookieName); err == nil {
			s.mu.Lock()
			sess, ok = s.sessions[string(auth.HashToken(c.Value))]
			s.mu.Unlock()
		}
		if !ok || !s.now().Before(sess.expires) {
			http.Redirect(w, r, "/login", http.StatusSeeOther)
			return
		}
		if r.Method == http.MethodPost && subtle.ConstantTimeCompare([]byte(r.PostFormValue("csrf")), []byte(sess.csrf)) != 1 {
			http.Error(w, "this form has expired; go back and reload the page", http.StatusForbidden)
			return
		}
		next(w, r, sess)
	}
}

func (s *Server) logout(w http.ResponseWriter, r *http.Request, _ session) {
	if c, err := r.Cookie(cookieName); err == nil {
		s.mu.Lock()
		delete(s.sessions, string(auth.HashToken(c.Value)))
		s.mu.Unlock()
	}
	s.log(r, "logout", "admin", "signed out")
	http.SetCookie(w, s.cookie(r, "", -1))
	http.Redirect(w, r, "/login", http.StatusSeeOther)
}

func (s *Server) queue(w http.ResponseWriter, r *http.Request, sess session) {
	list, err := s.store.Queue(r.Context(), s.now())
	if err != nil {
		s.failed(w, err)
		return
	}
	s.render(w, 200, "queue", page{CSRF: sess.csrf, Nav: "queue", Data: list, Notice: r.URL.Query().Get("done")})
}

func id(r *http.Request) int64 {
	n, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	return n
}

func (s *Server) report(w http.ResponseWriter, r *http.Request, sess session) {
	s.showReport(w, r, sess, 200, "")
}

func (s *Server) showReport(w http.ResponseWriter, r *http.Request, sess session, status int, problem string) {
	d, err := s.store.ReportByID(r.Context(), id(r), s.now())
	if err != nil {
		s.failed(w, err)
		return
	}
	s.render(w, status, "report", page{CSRF: sess.csrf, Nav: "queue", Data: d, Error: problem,
		Notice: r.URL.Query().Get("done")})
}

// why is the admin's reason, which every action needs.
func why(r *http.Request) (string, bool) {
	text := strings.TrimSpace(r.PostFormValue("why"))
	return text, text != "" && len(text) <= 1000
}

// apply carries a decision into the running server, at once.
func (s *Server) apply(o store.Outcome) {
	switch {
	case o.Pass == 0:
	case o.BannedUntil.IsZero():
		s.hub.Unrestrict(o.Pass)
	default:
		s.hub.Restrict(o.Pass, o.BannedUntil)
	}
}

func (s *Server) decide(w http.ResponseWriter, r *http.Request, sess session) {
	reason, ok := why(r)
	if !ok {
		s.showReport(w, r, sess, http.StatusBadRequest, "Write a short reason for the audit log.")
		return
	}
	step := r.PostFormValue("step")
	if _, known := steps[step]; !known {
		http.Error(w, "unknown step", http.StatusBadRequest)
		return
	}
	o, err := s.store.Decide(r.Context(), id(r), step, reason, s.now())
	if errors.Is(err, store.ErrHeld) {
		s.showReport(w, r, sess, http.StatusConflict,
			"This person is held for being under 18. Choose “End the under-18 hold” or “Ban permanently”.")
		return
	}
	if err != nil {
		s.failed(w, err)
		return
	}
	// A warning must not disturb anyone who is chatting.
	s.apply(o)
	// Stay here while there is more to read about the same pass.
	if d, err := s.store.ReportByID(r.Context(), id(r), s.now()); err == nil && len(d.Others) > 0 {
		http.Redirect(w, r, fmt.Sprintf("/reports/%d?done=%s", d.ID, step), http.StatusSeeOther)
		return
	}
	http.Redirect(w, r, "/?done="+step, http.StatusSeeOther)
}

func (s *Server) appeals(w http.ResponseWriter, r *http.Request, sess session) {
	list, err := s.store.Appeals(r.Context())
	if err != nil {
		s.failed(w, err)
		return
	}
	s.render(w, 200, "appeals", page{CSRF: sess.csrf, Nav: "appeals", Data: list})
}

func (s *Server) decideAppeal(w http.ResponseWriter, r *http.Request, _ session) {
	reason, ok := why(r)
	decision := r.PostFormValue("decision")
	if !ok || (decision != "accept" && decision != "reject") {
		http.Error(w, "a decision and a reason are needed", http.StatusBadRequest)
		return
	}
	o, err := s.store.DecideAppeal(r.Context(), id(r), decision == "accept", reason, s.now())
	if err != nil {
		s.failed(w, err)
		return
	}
	if decision == "accept" {
		s.apply(o)
	}
	http.Redirect(w, r, "/appeals", http.StatusSeeOther)
}

func (s *Server) campuses(w http.ResponseWriter, r *http.Request, sess session) {
	list, err := s.store.Campuses(r.Context())
	if err != nil {
		s.failed(w, err)
		return
	}
	s.render(w, 200, "campuses", page{CSRF: sess.csrf, Nav: "campuses", Data: list})
}

func (s *Server) setCampus(w http.ResponseWriter, r *http.Request, _ session) {
	reason, ok := why(r)
	status := r.PostFormValue("status")
	if !ok || (status != store.CampusOK && status != store.CampusBlocked) {
		http.Error(w, "a status and a reason are needed", http.StatusBadRequest)
		return
	}
	passes, err := s.store.SetCampus(r.Context(), id(r), status, reason, s.now())
	if err != nil {
		s.failed(w, err)
		return
	}
	for _, p := range passes {
		s.hub.Kick(p)
	}
	http.Redirect(w, r, "/campuses", http.StatusSeeOther)
}

func (s *Server) stats(w http.ResponseWriter, r *http.Request, sess session) {
	list, err := s.store.Stats(r.Context(), 30)
	if err != nil {
		s.failed(w, err)
		return
	}
	s.render(w, 200, "stats", page{CSRF: sess.csrf, Nav: "stats", Data: list})
}

func (s *Server) audit(w http.ResponseWriter, r *http.Request, sess session) {
	list, err := s.store.Audit(r.Context(), 200)
	if err != nil {
		s.failed(w, err)
		return
	}
	s.render(w, 200, "audit", page{CSRF: sess.csrf, Nav: "audit", Data: list})
}
