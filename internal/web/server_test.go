package web

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/coder/websocket"

	"meetmate/internal/campus"
	"meetmate/internal/chat"
	"meetmate/internal/config"
	"meetmate/internal/store"
)

type inbox struct {
	mu    sync.Mutex
	codes map[string]string
}

func (i *inbox) SendCode(_ context.Context, to, _, code string) error {
	i.mu.Lock()
	defer i.mu.Unlock()
	i.codes[to] = code
	return nil
}

type env struct {
	t    *testing.T
	url  string
	mail *inbox
	hub  *chat.Hub
	db   *store.SQLite
	path string
}

func setup(t *testing.T) *env {
	path := filepath.Join(t.TempDir(), "meetmate.db")
	db, err := store.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	return serve(t, db, path)
}

// serve starts a server on an open database, as after a restart.
func serve(t *testing.T, db *store.SQLite, path string) *env {
	ts := httptest.NewUnstartedServer(nil)
	url := "http://" + ts.Listener.Addr().String()
	cfg := config.Config{Dev: true, Origin: url, HMACKey: bytes.Repeat([]byte("k"), 32), WebDir: t.TempDir()}
	hub := chat.NewHub(db, words(t))
	hub.Hold = 400 * time.Millisecond
	mail := &inbox{codes: map[string]string{}}
	ts.Config.Handler = New(cfg, db, mail, hub).Handler()
	ts.Start()
	t.Cleanup(func() { ts.Close(); db.Close() })
	return &env{t, url, mail, hub, db, path}
}

func (e *env) call(method, path, cookie, origin, body string) (int, map[string]any, *http.Response) {
	req, _ := http.NewRequest(method, e.url+path, strings.NewReader(body))
	if origin != "" {
		req.Header.Set("Origin", origin)
	}
	if cookie != "" {
		req.Header.Set("Cookie", cookie)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		e.t.Fatal(err)
	}
	defer res.Body.Close()
	m := map[string]any{}
	json.NewDecoder(res.Body).Decode(&m)
	return res.StatusCode, m, res
}

// verify signs an address in and returns its cookie.
func (e *env) verify(email string) string {
	status, body, _ := e.call("POST", "/api/otp/request", "", e.url, `{"email":"`+email+`","consent":true}`)
	if status != 200 {
		e.t.Fatal("request code", status, body)
	}
	to, _, _ := campus.Parse(email) // where the code really goes
	code := e.mail.codes[to]
	status, body, res := e.call("POST", "/api/otp/verify", "", e.url, `{"email":"`+email+`","code":"`+code+`"}`)
	if status != 200 {
		e.t.Fatal("verify", status, body)
	}
	c := res.Cookies()[0]
	if !c.HttpOnly || c.SameSite != http.SameSiteLaxMode || c.MaxAge != 180*24*3600 {
		e.t.Fatal("cookie attributes", c)
	}
	return c.Name + "=" + c.Value
}

type client struct {
	t  *testing.T
	ws *websocket.Conn
}

type frame struct {
	T, State, Room, ID, Text, Reason, Code string
	Re, On, Peer, Campus, Seen             string
	Gif, Ask                               int
	Pair                                   int64
	Warn                                   bool
	PeerAway, Hidden, Held                 bool
	History                                []struct {
		ID, Text, Re, My, Their string
		Mine, Hidden, Gone      bool
		Gif, Ask                int
	}
}

func (e *env) dial(cookie string) *client {
	ws, _, err := websocket.Dial(context.Background(), e.url+"/ws", &websocket.DialOptions{
		HTTPHeader: http.Header{"Cookie": {cookie}, "Origin": {e.url}},
	})
	if err != nil {
		e.t.Fatal(err)
	}
	e.t.Cleanup(func() { ws.CloseNow() })
	return &client{e.t, ws}
}

func (c *client) send(v string) {
	if err := c.ws.Write(context.Background(), websocket.MessageText, []byte(v)); err != nil {
		c.t.Fatal(err)
	}
}

// next returns the next frame, which must be of type want.
func (c *client) next(want string) frame {
	c.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	_, data, err := c.ws.Read(ctx)
	if err != nil {
		c.t.Fatal("waiting for", want, err)
	}
	var f frame
	json.Unmarshal(data, &f)
	if f.T != want {
		c.t.Fatalf("got %s, want %s", data, want)
	}
	return f
}

func (c *client) join() { c.send(`{"t":"join","scope":"all"}`) }
func (c *client) msg(room, id, text string) {
	b, _ := json.Marshal(map[string]string{"t": "msg", "room": room, "id": id, "text": text})
	c.send(string(b))
}

func match(a, b *client) string {
	a.join()
	a.next("waiting")
	b.join()
	b.next("waiting")
	room := a.next("matched").Room
	b.next("matched")
	return room
}

func TestOTPEndpoints(t *testing.T) {
	e := setup(t)
	req := func(body string) (int, any) {
		status, m, _ := e.call("POST", "/api/otp/request", "", e.url, body)
		return status, m["error"]
	}
	if s, c := req(`{"email":"a@buet.ac.bd"}`); s != 400 || c != "consent" {
		t.Fatal(s, c)
	}
	if s, c := req(`{"email":"a@gmail.com","consent":true}`); s != 400 || c != "personal_mail" {
		t.Fatal(s, c)
	}
	req(`{"email":"a@buet.ac.bd","consent":true}`)
	if s, c := req(`{"email":" A@BUET.AC.BD ","consent":true}`); s != 429 || c != "wait" {
		t.Fatal("same address, other case", s, c)
	}
	if s, m, _ := e.call("POST", "/api/otp/verify", "", e.url, `{"email":"a@buet.ac.bd","code":"x"}`); s != 400 || m["left"] != 4.0 {
		t.Fatal(s, m)
	}
	e.db.EnsureCampus(context.Background(), "bad.ac.bd")
	// A blocked campus is refused.
	blockCampus(t, e.path, "bad.ac.bd")
	if s, c := req(`{"email":"a@bad.ac.bd","consent":true}`); s != 403 || c != "blocked_campus" {
		t.Fatal(s, c)
	}
}

func TestOriginIsChecked(t *testing.T) {
	e := setup(t)
	cookie := e.verify("a@du.ac.bd")
	for _, origin := range []string{"", "https://evil.example", e.url + ".evil.example"} {
		if s, _, _ := e.call("POST", "/api/otp/request", "", origin, `{}`); s != 403 {
			t.Error("post", origin, s)
		}
		_, res, err := websocket.Dial(context.Background(), e.url+"/ws", &websocket.DialOptions{
			HTTPHeader: http.Header{"Cookie": {cookie}, "Origin": {origin}},
		})
		if err == nil || res.StatusCode != 403 {
			t.Error("socket opened from", origin)
		}
	}
}

func TestChat(t *testing.T) {
	e := setup(t)
	ca, cb := e.verify("Alice.Secret@ugrad.cse.buet.ac.bd"), e.verify("bob.secret@du.ac.bd")
	a, b := e.dial(ca), e.dial(cb)
	a.next("ready")
	b.next("ready")
	room := match(a, b)

	a.msg(room, "1", "hello <b>")
	a.next("ack")
	if got := b.next("msg"); got.Text != "hello <b>" {
		t.Fatal(got)
	}
	a.msg(room, "1", "hello <b>") // resend: acked again, not delivered again
	a.next("ack")
	a.msg(room, "2", "call ০১৭১২৩৪৫৬৭৮")
	if a.next("reject").Reason != "phone" {
		t.Fatal("phone allowed")
	}
	a.msg("otherroom", "3", "hi")
	if a.next("reject").Reason != "noroom" {
		t.Fatal("wrong room")
	}
	a.send(`{"t":"typing","room":"` + room + `"}`)
	b.next("typing") // also proves the resend was not delivered

	// Drop b: a is told, b comes back to the same room with the history.
	b.ws.CloseNow()
	if a.next("peer").State != "away" {
		t.Fatal("no away")
	}
	a.msg(room, "4", "still there?")
	a.next("ack")
	b = e.dial(cb)
	ready := b.next("ready")
	if ready.Room != room || len(ready.History) != 2 || ready.History[1].Text != "still there?" || ready.History[0].Mine {
		t.Fatal(ready)
	}
	if a.next("peer").State != "back" {
		t.Fatal("no back")
	}

	// A second tab takes over the same room; the pass is never in two places.
	b2 := e.dial(cb)
	b.next("replaced")
	if b2.next("ready").Room != room {
		t.Fatal("new tab not in the room")
	}
	a.next("peer")
	b2.join() // ignored while in a room
	b2.send(`{"t":"next","room":"` + room + `"}`)
	if a.next("ended").Reason != "left" {
		t.Fatal("no ended")
	}
	// Recent partners are not matched again.
	a.join()
	a.next("waiting")
	b2.join()
	b2.next("waiting")
	ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
	defer cancel()
	if _, data, err := a.ws.Read(ctx); err == nil {
		t.Fatal("matched the same partner again", string(data))
	}
}

func TestHoldExpiresAndDeleteData(t *testing.T) {
	e := setup(t)
	ca, cb := e.verify("a@du.ac.bd"), e.verify("b@du.ac.bd")
	a, b := e.dial(ca), e.dial(cb)
	a.next("ready")
	b.next("ready")
	match(a, b)
	b.ws.CloseNow()
	a.next("peer")
	a.next("ended") // after the hold

	if s, _, _ := e.call("DELETE", "/api/me", ca, e.url, ""); s != 200 {
		t.Fatal("delete", s)
	}
	a.next("replaced")
	if _, m, _ := e.call("GET", "/api/me", ca, "", ""); m["verified"] != false {
		t.Fatal("session survived deletion")
	}
}

func TestShutdown(t *testing.T) {
	e := setup(t)
	a, b := e.dial(e.verify("a@du.ac.bd")), e.dial(e.verify("b@du.ac.bd"))
	a.next("ready")
	b.next("ready")
	room := match(a, b)
	done := make(chan struct{})
	go func() { e.hub.Shutdown(context.Background()); close(done) }()
	a.next("shutdown")
	b.next("shutdown")
	c := e.dial(e.verify("c@du.ac.bd"))
	c.next("ready")
	c.next("shutdown")
	c.join()
	if c.next("error").Code != "shutting_down" {
		t.Fatal("new match allowed")
	}
	a.msg(room, "1", "bye") // open chats keep working
	a.next("ack")
	b.next("msg")
	select {
	case <-done:
		t.Fatal("did not wait for the open chat")
	case <-time.After(200 * time.Millisecond):
	}
	a.send(`{"t":"next","room":"` + room + `"}`)
	b.next("ended")
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("did not finish")
	}
}

func TestNothingPrivateOnDisk(t *testing.T) {
	e := setup(t)
	ca, cb := e.verify("very.private@du.ac.bd"), e.verify("other.private@du.ac.bd")
	a, b := e.dial(ca), e.dial(cb)
	a.next("ready")
	b.next("ready")
	room := match(a, b)
	a.msg(room, "1", "SECRET-MESSAGE-TEXT")
	a.next("ack")
	files, _ := filepath.Glob(e.path + "*")
	for _, f := range files {
		data, _ := os.ReadFile(f)
		for _, secret := range []string{"very.private", "other.private", "SECRET-MESSAGE-TEXT", strings.TrimPrefix(ca, "mm_session=")} {
			if bytes.Contains(data, []byte(secret)) {
				t.Errorf("%s holds %q", filepath.Base(f), secret)
			}
		}
	}
	if len(files) == 0 {
		t.Fatal("no database files")
	}
}

// A database that cannot be read is our problem: nobody is told they are signed
// out, or that their data is deleted.
func TestDatabaseErrorIsNotSignedOut(t *testing.T) {
	e := setup(t)
	a := e.person("a@du.ac.bd")
	exec := func(query string) {
		db, err := sql.Open("sqlite", e.path)
		if err == nil {
			_, err = db.Exec(query)
			db.Close()
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	exec(`ALTER TABLE sessions RENAME TO hidden`)
	if s, body, _ := e.call("GET", "/api/me", a.cookie, "", ""); s != 500 {
		t.Error("me", s, body)
	}
	if s, body, _ := e.call("DELETE", "/api/me", a.cookie, e.url, ""); s != 500 {
		t.Error("delete", s, body)
	}
	a.join()
	if f := a.next("error"); f.Code != "busy" {
		t.Error("join", f)
	}
	exec(`ALTER TABLE hidden RENAME TO sessions`)
	a.join()
	a.next("waiting")
}

func TestLoginWithoutMail(t *testing.T) {
	e := setup(t)
	if s, _, _ := e.call("POST", "/api/test-login", "", e.url, ""); s == 200 {
		t.Fatal("open without the setting")
	}
	if _, m, _ := e.call("GET", "/api/me", "", "", ""); m["testLogin"] != nil {
		t.Fatal("offered without the setting")
	}
	for _, c := range []struct{ dev, on bool }{{true, true}, {false, true}, {true, false}} {
		cfg := config.Config{Dev: c.dev, TestLogin: c.on, Origin: "http://x.example", HMACKey: bytes.Repeat([]byte("k"), 32), WebDir: t.TempDir()}
		h := New(cfg, e.db, nil, e.hub).Handler()
		enter := func(origin string) *httptest.ResponseRecorder {
			r := httptest.NewRequest("POST", "/api/test-login", nil)
			r.Header.Set("Origin", origin)
			w := httptest.NewRecorder()
			h.ServeHTTP(w, r)
			return w
		}
		want := c.dev && c.on
		if w := enter("http://x.example"); (w.Code == 200) != want || (len(w.Result().Cookies()) == 1) != want {
			t.Error(c, w.Code)
		}
		if w := enter("http://evil.example"); w.Code == 200 {
			t.Error("foreign origin let in", c)
		}
	}
}

func TestCameraOnlyForThisSite(t *testing.T) {
	rec := httptest.NewRecorder()
	(&Server{}).Handler().ServeHTTP(rec, httptest.NewRequest("GET", "/none.js", nil))
	if got := rec.Header().Get("Permissions-Policy"); got != "camera=(self), microphone=(), geolocation=()" {
		t.Errorf("Permissions-Policy = %q", got)
	}
}

// After the change from one server to cells, a browser still holds the old cookie
// for the bare host. It would be sent first, so signing in must remove it.
func TestOldCookieIsClearedForCells(t *testing.T) {
	db, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	cfg := config.Config{Dev: true, TestLogin: true, Origin: "http://x.example", HMACKey: bytes.Repeat([]byte("k"), 32),
		WebDir: t.TempDir(), CookieDomain: "x.example"}
	h := New(cfg, db, nil, chat.NewHub(db, nil)).Handler()
	r := httptest.NewRequest("POST", "http://x.example/api/test-login", nil)
	r.Header.Set("Origin", cfg.Origin)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	got := w.Result().Cookies()
	if len(got) != 2 || got[0].MaxAge >= 0 || got[0].Domain != "" || got[1].Domain != "x.example" || got[1].Value == "" {
		t.Fatal(w.Code, got)
	}
}
