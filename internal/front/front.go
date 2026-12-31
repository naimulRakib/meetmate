// Package front sends each request to the cell of the person making it.
package front

import (
	"bytes"
	"encoding/json"
	"io"
	"log"
	"math/rand/v2"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"strings"
	"time"

	"meetmate/internal/auth"
	"meetmate/internal/campus"
	"meetmate/internal/cell"
	"meetmate/internal/config"
	"meetmate/internal/web"
)

type front struct {
	cfg   config.Front
	cells []*httputil.ReverseProxy
}

func New(cfg config.Front) http.Handler {
	f := &front{cfg: cfg}
	transport := &http.Transport{
		DialContext:         (&net.Dialer{Timeout: 5 * time.Second}).DialContext,
		MaxIdleConnsPerHost: 200, IdleConnTimeout: time.Minute, ResponseHeaderTimeout: 30 * time.Second,
	}
	for i, u := range cfg.Cells {
		f.cells = append(f.cells, f.proxy(i, u, transport))
	}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/otp/request", f.byEmail)
	mux.HandleFunc("POST /api/otp/verify", f.byEmail)
	mux.HandleFunc("POST /api/test-login", func(w http.ResponseWriter, r *http.Request) {
		f.cells[rand.IntN(len(f.cells))].ServeHTTP(w, r) // the cell has this route only in dev mode
	})
	mux.HandleFunc("/api/", f.bySession)
	mux.HandleFunc("GET /ws", f.bySession)
	mux.Handle("/", web.Page(cfg.WebDir))
	return web.Headers(cfg.Sockets, mux)
}

func (f *front) proxy(i int, to *url.URL, transport http.RoundTripper) *httputil.ReverseProxy {
	return &httputil.ReverseProxy{
		Transport: transport,
		Rewrite: func(p *httputil.ProxyRequest) {
			p.SetURL(to)
			// One address, the one seen here: a client cannot invent its own.
			p.Out.Header.Set("X-Forwarded-For", web.ClientIP(p.In, f.cfg.TrustProxy))
		},
		ModifyResponse: func(r *http.Response) error {
			// This server sets these itself.
			for _, h := range []string{"Content-Security-Policy", "Permissions-Policy", "X-Content-Type-Options", "Referrer-Policy"} {
				r.Header.Del(h)
			}
			return nil
		},
		ErrorHandler: func(w http.ResponseWriter, r *http.Request, err error) {
			if r.Context().Err() == nil {
				log.Printf("cell %d: %v", i, err)
			}
			unavailable(w)
		},
	}
}

func unavailable(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusServiceUnavailable)
	io.WriteString(w, `{"error":"server"}`)
}

// byEmail handles the two requests made before there is a session. The address
// is only used to work out the cell.
func (f *front) byEmail(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 4<<10))
	if err != nil {
		w.WriteHeader(http.StatusRequestEntityTooLarge)
		return
	}
	var form struct{ Email string }
	to := 0 // a bad address is refused the same way by any cell
	if json.Unmarshal(body, &form) == nil {
		if email, _, ok := campus.Parse(form.Email); ok {
			to = cell.Of(auth.PassKey(f.cfg.HMACKey, email), len(f.cells))
		}
	}
	r.Body = io.NopCloser(bytes.NewReader(body))
	r.ContentLength = int64(len(body))
	f.cells[to].ServeHTTP(w, r)
}

func (f *front) bySession(w http.ResponseWriter, r *http.Request) {
	to, known := 0, false
	if c, err := r.Cookie(web.CookieName); err == nil {
		to, known = cell.FromToken(c.Value, len(f.cells))
	}
	if !known { // nobody yet: every cell answers alike
		to = rand.IntN(len(f.cells))
	}
	if strings.HasPrefix(r.URL.Path, "/ws") && !known {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	f.cells[to].ServeHTTP(w, r)
}
