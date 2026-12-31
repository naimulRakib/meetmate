package front

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/coder/websocket"

	"meetmate/internal/auth"
	"meetmate/internal/cell"
	"meetmate/internal/chat"
	"meetmate/internal/config"
	"meetmate/internal/filter"
	"meetmate/internal/store"
	"meetmate/internal/web"
)

type inbox struct {
	sync.Mutex
	codes map[string]string
}

func (i *inbox) SendCode(_ context.Context, to, _, code string) error {
	i.Lock()
	defer i.Unlock()
	i.codes[to] = code
	return nil
}

var key = bytes.Repeat([]byte("k"), 32)

const cells = 3

type world struct {
	t     *testing.T
	url   string
	mail  *inbox
	dbs   []*store.SQLite
	cells []*httptest.Server
}

func setup(t *testing.T, sockets bool) *world {
	w := &world{t: t, mail: &inbox{codes: map[string]string{}}}
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "index.html"), []byte("<title>page</title>"), 0o600)
	door := httptest.NewUnstartedServer(nil)
	w.url = "http://" + door.Listener.Addr().String()
	words, err := filter.Load("../../config/filter")
	if err != nil {
		t.Fatal(err)
	}
	cfg := config.Front{WebDir: dir, HMACKey: key}
	for i := range cells {
		db, err := store.Open(filepath.Join(t.TempDir(), "cell.db"))
		if err != nil {
			t.Fatal(err)
		}
		ts := httptest.NewUnstartedServer(nil)
		addr := ts.Listener.Addr().String()
		c := config.Config{Dev: true, TestLogin: true, Origin: w.url, HMACKey: key, WebDir: dir, TrustProxy: true, Cell: i, Cells: cells}
		if sockets {
			c.CellURL = "ws://" + addr
			cfg.Sockets = append(cfg.Sockets, c.CellURL)
		}
		ts.Config.Handler = web.New(c, db, w.mail, chat.NewHub(db, words)).Handler()
		ts.Start()
		t.Cleanup(func() { ts.Close(); db.Close() })
		u, _ := url.Parse("http://" + addr)
		cfg.Cells = append(cfg.Cells, u)
		w.dbs, w.cells = append(w.dbs, db), append(w.cells, ts)
	}
	door.Config.Handler = New(cfg)
	door.Start()
	t.Cleanup(door.Close)
	return w
}

func (w *world) call(base, method, path, cookie, body string) (int, map[string]any, *http.Response) {
	r, _ := http.NewRequest(method, base+path, strings.NewReader(body))
	r.Header.Set("Origin", w.url)
	if cookie != "" {
		r.Header.Set("Cookie", cookie)
	}
	res, err := http.DefaultClient.Do(r)
	if err != nil {
		w.t.Fatal(err)
	}
	defer res.Body.Close()
	m := map[string]any{}
	json.NewDecoder(res.Body).Decode(&m)
	return res.StatusCode, m, res
}

func (w *world) signIn(email string) string {
	if s, b, _ := w.call(w.url, "POST", "/api/otp/request", "", `{"email":"`+email+`","consent":true}`); s != 200 {
		w.t.Fatal(s, b)
	}
	s, b, res := w.call(w.url, "POST", "/api/otp/verify", "", `{"email":"`+email+`","code":"`+w.mail.codes[email]+`"}`)
	if s != 200 {
		w.t.Fatal(s, b)
	}
	c := res.Cookies()[0]
	return c.Name + "=" + c.Value
}

func home(email string) int { return cell.Of(auth.PassKey(key, email), cells) }

// mates returns n addresses of one cell, and one of another.
func mates(n int) (same []string, other string) {
	for i := 0; len(same) < n || other == ""; i++ {
		email := fmt.Sprintf("s%d@du.ac.bd", i)
		if home(email) == home("s0@du.ac.bd") {
			same = append(same, email)
		} else {
			other = email
		}
	}
	return same[:n], other
}

type client struct {
	t  *testing.T
	ws *websocket.Conn
}

func (w *world) dial(base, cookie string) client {
	ws, _, err := websocket.Dial(context.Background(), strings.Replace(base, "http", "ws", 1)+"/ws",
		&websocket.DialOptions{HTTPHeader: http.Header{"Cookie": {cookie}, "Origin": {w.url}}})
	if err != nil {
		w.t.Fatal(err)
	}
	w.t.Cleanup(func() { ws.CloseNow() })
	return client{w.t, ws}
}

func (c client) send(s string) { c.ws.Write(context.Background(), websocket.MessageText, []byte(s)) }
func (c client) next(want string) map[string]any {
	c.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_, data, err := c.ws.Read(ctx)
	m := map[string]any{}
	json.Unmarshal(data, &m)
	if err != nil || m["t"] != want {
		c.t.Fatalf("got %s %v, want %s", data, err, want)
	}
	return m
}

func TestPeopleOfOneCellMeet(t *testing.T) {
	for _, direct := range []bool{false, true} {
		w := setup(t, direct)
		same, _ := mates(2)
		var c [2]client
		for i, email := range same {
			cookie := w.signIn(email)
			_, me, _ := w.call(w.url, "GET", "/api/me", cookie, "")
			if me["verified"] != true {
				t.Fatal("front door sent them to a cell that does not know them", me)
			}
			base := w.url
			if direct {
				base = me["socket"].(string)
				if base != "ws"+strings.TrimPrefix(w.cells[home(email)].URL, "http") {
					t.Fatal("wrong socket", base)
				}
			} else if me["socket"] != nil {
				t.Fatal(me)
			}
			c[i] = w.dial(base, cookie)
			c[i].next("ready")
			c[i].send(`{"t":"join","scope":"all"}`)
			c[i].next("waiting")
		}
		room := c[0].next("matched")["room"].(string)
		c[1].next("matched")
		c[0].send(`{"t":"msg","room":"` + room + `","id":"1","text":"hello from the same cell"}`)
		c[0].next("ack")
		if got := c[1].next("msg"); got["text"] != "hello from the same cell" {
			t.Fatal(got)
		}
	}
}

func TestOneAddressOneCell(t *testing.T) {
	w := setup(t, false)
	same, other := mates(1)
	mine := home(same[0])
	w.signIn(same[0])
	// Another cell must not make a second pass, which would shed a ban.
	elsewhere := w.cells[(mine+1)%cells].URL
	for _, path := range []string{"/api/otp/request", "/api/otp/verify"} {
		if s, b, _ := w.call(elsewhere, "POST", path, "", `{"email":"`+same[0]+`","consent":true,"code":"123456"}`); s != 421 || b["error"] != "wrong_cell" {
			t.Fatal(path, s, b)
		}
	}
	// A cookie with someone else's tag, or none, opens nothing.
	cookie := w.signIn(other)
	tag := fmt.Sprintf("%04x", cell.Bucket(auth.PassKey(key, same[0])))
	_, token, _ := strings.Cut(cookie, ".")
	for _, bad := range []string{web.CookieName + "=" + tag + "." + token, web.CookieName + "=" + token} {
		if _, me, _ := w.call(w.url, "GET", "/api/me", bad, ""); me["verified"] != false {
			t.Error("accepted", bad)
		}
	}
	for range 12 { // test logins land in the cell their cookie names
		_, _, res := w.call(w.url, "POST", "/api/test-login", "", "")
		c := res.Cookies()[0]
		if _, me, _ := w.call(w.url, "GET", "/api/me", c.Name+"="+c.Value, ""); me["verified"] != true {
			t.Fatal("test login lost")
		}
	}
}

func TestFrontDoor(t *testing.T) {
	w := setup(t, true)
	res, err := http.Get(w.url + "/")
	if err != nil {
		t.Fatal(err)
	}
	policy := res.Header.Get("Content-Security-Policy")
	if res.StatusCode != 200 || !strings.Contains(policy, "connect-src 'self' ws://") {
		t.Error(res.StatusCode, policy)
	}
	_, _, api := w.call(w.url, "GET", "/api/me", "", "")
	if n := len(api.Header.Values("Content-Security-Policy")); n != 1 {
		t.Error("policy sent", n, "times")
	}
	// One cell down: its people get an answer, the others notice nothing.
	same, other := mates(1)
	a, b := w.signIn(same[0]), w.signIn(other)
	w.cells[home(same[0])].Close()
	if s, body, _ := w.call(w.url, "GET", "/api/me", a, ""); s != 503 || body["error"] != "server" {
		t.Error(s, body)
	}
	if s, body, _ := w.call(w.url, "GET", "/api/me", b, ""); s != 200 || body["verified"] != true {
		t.Error(s, body)
	}
}
