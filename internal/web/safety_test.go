package web

import (
	"bufio"
	"bytes"
	"context"
	"database/sql"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"meetmate/internal/admin"
	"meetmate/internal/auth"
	"meetmate/internal/config"
	"meetmate/internal/hours"
	"meetmate/internal/store"
)

type person struct {
	*client
	cookie string
}

func (e *env) person(email string) person {
	cookie := e.verify(email)
	c := e.dial(cookie)
	c.next("ready")
	return person{c, cookie}
}

func (e *env) post(who person, path, body string) (int, any) {
	status, m, _ := e.call("POST", path, who.cookie, e.url, body)
	return status, m["error"]
}

func (e *env) report(who person, room, reason string) (int, any) {
	return e.post(who, "/api/report", `{"room":"`+room+`","reason":"`+reason+`"}`)
}

func say(from, to person, room, id, text string) frame {
	from.t.Helper()
	from.msg(room, id, text)
	from.next("ack")
	return to.next("msg")
}

// silent fails if anything arrives. The connection is unusable afterwards.
func silent(c *client, why string) {
	c.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 600*time.Millisecond)
	defer cancel()
	if _, data, err := c.ws.Read(ctx); err == nil {
		c.t.Fatalf("%s: %s", why, data)
	}
}

func (e *env) sql(query string) (out string) {
	db, err := sql.Open("sqlite", e.path)
	if err != nil {
		e.t.Fatal(err)
	}
	defer db.Close()
	if err := db.QueryRow(query).Scan(&out); err != nil {
		e.t.Fatal(query, err)
	}
	return out
}

func TestOnlyMembersReportAndTranscriptIsTheServers(t *testing.T) {
	e := setup(t)
	a, b, c := e.person("a@du.ac.bd"), e.person("b@du.ac.bd"), e.person("c@du.ac.bd")
	room := match(a.client, b.client)
	say(a, b, room, "1", "from A")
	say(b, a, room, "2", "from B")
	if got := say(b, a, room, "3", "you shit"); !got.Hidden {
		t.Fatal("mild language must arrive hidden", got)
	}

	if s, code := e.report(c, room, "spam"); s != 404 || code != "report_expired" {
		t.Fatal("an outsider reported", s, code)
	}
	if s, _ := e.report(a, "nosuchroom", "spam"); s != 404 {
		t.Fatal(s)
	}
	if s, _ := e.report(a, room, "made-up"); s != 400 {
		t.Fatal("unknown reason", s)
	}
	if s, _ := e.post(a, "/api/report", `{"room":"`+room+`","reason":"spam","note":"`+strings.Repeat("ক", 301)+`"}`); s != 400 {
		t.Fatal("long note", s)
	}
	// A transcript sent by the client is ignored.
	status, _ := e.post(a, "/api/report", `{"room":"`+room+`","reason":"threat","note":"n","transcript":[{"from":"Reported","text":"FORGED"}]}`)
	if status != 200 {
		t.Fatal(status)
	}
	if b.next("ended").Reason != "left" {
		t.Fatal("the other side only sees that they left")
	}
	want := `[{"from":"Reporter","text":"from A"},{"from":"Reported","text":"from B"},{"from":"Reported","text":"you shit"}]`
	if got := e.sql(`SELECT transcript FROM reports`); got != want {
		t.Fatal(got)
	}
	if s, code := e.report(a, room, "spam"); s != 409 || code != "already_reported" {
		t.Fatal("twice", s, code)
	}
}

func TestEndedChatCanBeReportedForTwoMinutesOnly(t *testing.T) {
	e := setup(t)
	if e.hub.Linger != 2*time.Minute {
		t.Fatal("linger", e.hub.Linger)
	}
	e.hub.Linger = 500 * time.Millisecond
	a, b := e.person("a@du.ac.bd"), e.person("b@du.ac.bd")
	room := match(a.client, b.client)
	say(b, a, room, "1", "bye now")
	b.send(`{"t":"next","room":"` + room + `"}`)
	a.next("ended")
	if s, _ := e.report(a, room, "harassment"); s != 200 {
		t.Fatal("report right after they left", s)
	}
	if !strings.Contains(e.sql(`SELECT transcript FROM reports`), "bye now") {
		t.Fatal("buffer lost when the room ended")
	}
	time.Sleep(700 * time.Millisecond)
	if s, code := e.report(b, room, "spam"); s != 404 || code != "report_expired" {
		t.Fatal("buffer not freed", s, code)
	}
}

func TestBlockedPairNeverRematched(t *testing.T) {
	e := setup(t)
	a, b := e.person("a@du.ac.bd"), e.person("b@du.ac.bd")
	room := match(a.client, b.client)
	if s, _ := e.post(a, "/api/block", `{"room":"`+room+`"}`); s != 200 {
		t.Fatal(s)
	}
	if b.next("ended").Reason != "left" {
		t.Fatal("block looks different from leaving")
	}
	// A restart forgets recent partners, so only the block keeps them apart.
	again := serve(t, e.db, e.path)
	a2, b2 := again.dial(a.cookie), again.dial(b.cookie)
	a2.next("ready")
	b2.next("ready")
	a2.join()
	a2.next("waiting")
	b2.join()
	b2.next("waiting")
	silent(a2, "blocked pair matched")
}

func TestBanClosesEveryTabAndSurvivesVerifyingAgain(t *testing.T) {
	e := setup(t)
	clock := time.Now()
	a, b := e.person("a@du.ac.bd"), e.person("bad.person@du.ac.bd")
	oldTab := b
	newTab := e.dial(b.cookie)
	oldTab.next("replaced")
	newTab.next("ready")
	b.client = newTab
	room := match(a.client, b.client)
	if s, _ := e.report(a, room, "harassment"); s != 200 {
		t.Fatal(s)
	}
	b.next("ended")
	b.join()
	b.next("waiting")

	o, err := e.db.Decide(context.Background(), 1, store.Ban7d, "test", clock)
	if err != nil {
		t.Fatal(err)
	}
	e.hub.Restrict(o.Pass, o.BannedUntil)
	if b.next("error").Code != "banned" {
		t.Fatal("not told")
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if _, _, err := b.ws.Read(ctx); err == nil || ctx.Err() != nil {
		t.Fatal("connection left open")
	}
	// The old tab was closed when it was replaced.
	if _, _, err := oldTab.ws.Read(ctx); err == nil || ctx.Err() != nil {
		t.Fatal("old tab left open")
	}
	// Opening another one gets nowhere.
	third := e.dial(b.cookie)
	third.next("ready")
	third.join()
	if third.next("error").Code != "banned" {
		t.Fatal("banned pass queued")
	}

	// A new browser, the same address: the same pass, still banned.
	blockCampus(t, e.path, "unused.ac.bd")
	restart := serve(t, e.db, e.path) // also clears the resend wait
	cookie := restart.verify("Bad.Person@du.ac.bd")
	_, me, _ := restart.call("GET", "/api/me", cookie, "", "")
	ban, _ := me["restriction"].(map[string]any)
	if ban == nil || ban["reason"] != "harassment" || ban["canAppeal"] != true {
		t.Fatal(me)
	}
	if len(ban) != 6 {
		t.Fatal("the page must learn nothing else", ban)
	}
	if e.sql(`SELECT count(*) FROM passes`) != "2" {
		t.Fatal("a second pass was made")
	}
	status, m, _ := restart.call("POST", "/api/appeal", cookie, restart.url, `{"text":"please"}`)
	if status != 200 {
		t.Fatal(status, m)
	}
	if status, _, _ := restart.call("POST", "/api/appeal", cookie, restart.url, `{"text":"again"}`); status != 409 {
		t.Fatal("second appeal", status)
	}
}

func TestThreeReportersSuspendAtOnce(t *testing.T) {
	e := setup(t)
	bad := e.person("bad@du.ac.bd")
	for i := range 3 {
		other := e.person(fmt.Sprintf("r%d@du.ac.bd", i))
		room := match(bad.client, other.client)
		if s, code := e.report(other, room, "spam"); s != 200 {
			t.Fatal(i, s, code)
		}
		bad.next("ended")
	}
	if bad.next("error").Code != "banned" {
		t.Fatal("not suspended")
	}
}

func TestSevereAndUnderage(t *testing.T) {
	e := setup(t)
	a, b := e.person("a@du.ac.bd"), e.person("b@du.ac.bd")
	room := match(a.client, b.client)
	a.msg(room, "1", "i will kill you")
	if got := a.next("reject"); got.Reason != "severe" {
		t.Fatal(got)
	}
	a.msg(room, "2", "I am 16")
	if a.next("underage").Held {
		t.Fatal("held at once")
	}
	b.next("ended") // and no message before it

	c := e.person("c@du.ac.bd")
	room = match(a.client, c.client)
	a.msg(room, "3", "আমার বয়স ১৬")
	c.next("ended")
	if a.next("error").Code != "banned" {
		t.Fatal("second time must hold")
	}
	if e.sql(`SELECT count(*) || ',' || max(transcript) || ',' || max(reason) FROM reports`) != "1,[],under18" {
		t.Fatal("review item wrong")
	}
}

// adminClient is a browser for the admin pages.
type adminClient struct {
	t    *testing.T
	url  string
	http *http.Client
}

func newAdmin(t *testing.T, e *env, password string) (*adminClient, string) {
	ts := httptest.NewUnstartedServer(nil)
	cfg := config.Config{Dev: true, AdminAddr: ts.Listener.Addr().String(), AdminHash: auth.HashPassword(password)}
	ts.Config.Handler = admin.New(cfg, e.db, e.hub).Handler()
	ts.Start()
	t.Cleanup(ts.Close)
	jar, _ := cookiejar.New(nil)
	return &adminClient{t, ts.URL, &http.Client{Jar: jar, CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}}}, ts.URL
}

func (a *adminClient) do(method, path, origin string, form url.Values) (int, string, *http.Response) {
	req, _ := http.NewRequest(method, a.url+path, strings.NewReader(form.Encode()))
	if method == "POST" {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.Header.Set("Origin", origin)
	}
	res, err := a.http.Do(req)
	if err != nil {
		a.t.Fatal(err)
	}
	defer res.Body.Close()
	body, _ := io.ReadAll(res.Body)
	return res.StatusCode, string(body), res
}

var csrfField = regexp.MustCompile(`name="csrf" value="([^"]+)"`)

const password = "correct horse battery"

func TestAdminCSRFAndLogin(t *testing.T) {
	e := setup(t)
	a, b := e.person("a@du.ac.bd"), e.person("b@du.ac.bd")
	room := match(a.client, b.client)
	say(b, a, room, "1", `<script>alert("x")</script>`)
	e.report(a, room, "spam")
	ad, origin := newAdmin(t, e, password)

	for _, path := range []string{"/", "/reports/1", "/appeals", "/campuses", "/stats", "/audit"} {
		if s, body, _ := ad.do("GET", path, "", nil); s != 303 || strings.Contains(body, "alert") {
			t.Fatal("open without signing in", path, s)
		}
	}
	if s, _, _ := ad.do("POST", "/login", "https://evil.example", url.Values{"password": {password}}); s != 403 {
		t.Fatal("login from a foreign origin", s)
	}
	s, _, res := ad.do("POST", "/login", origin, url.Values{"password": {password}})
	c := res.Cookies()
	if s != 303 || len(c) != 1 || !c[0].HttpOnly || c[0].SameSite != http.SameSiteStrictMode || c[0].MaxAge != 12*3600 {
		t.Fatal("login cookie", s, c)
	}
	_, body, _ := ad.do("GET", "/reports/1", "", nil)
	if strings.Contains(body, "<script>alert") || !strings.Contains(body, "&lt;script&gt;alert") {
		t.Fatal("transcript not escaped")
	}
	token := csrfField.FindStringSubmatch(body)[1]
	ban := func(token, origin string) int {
		s, _, _ := ad.do("POST", "/reports/1", origin, url.Values{"csrf": {token}, "step": {"permanent"}, "why": {"r"}})
		return s
	}
	if ban("", origin) != 403 || ban("wrong", origin) != 403 || ban(token, "https://evil.example") != 403 {
		t.Fatal("forged action accepted")
	}
	for _, path := range []string{"/appeals/1", "/campuses/1", "/logout"} {
		if s, _, _ := ad.do("POST", path, origin, url.Values{"why": {"r"}}); s != 403 {
			t.Fatal("no CSRF token", path, s)
		}
	}
	if e.sql(`SELECT count(*) FROM bans`) != "0" {
		t.Fatal("banned by a forged request")
	}
	if s, _, _ := ad.do("POST", "/reports/1", origin, url.Values{"csrf": {token}, "step": {"ban24h"}}); s != 400 {
		t.Fatal("action without a reason", s)
	}
	if s := ban(token, origin); s != 303 {
		t.Fatal(s)
	}
	b.next("ended")
	if got := e.sql(`SELECT action || ':' || reason FROM audit ORDER BY id DESC`); got != "permanent:r" {
		t.Fatal(got)
	}

	// A name that merely points here is refused.
	req, _ := http.NewRequest("GET", ad.url+"/login", nil)
	req.Host = "rebind.example"
	if res, _ := ad.http.Do(req); res.StatusCode != 403 {
		t.Fatal("foreign host", res.StatusCode)
	}
}

func TestAdminLoginLimit(t *testing.T) {
	e := setup(t)
	ad, origin := newAdmin(t, e, password)
	login := func(p string) int {
		s, _, _ := ad.do("POST", "/login", origin, url.Values{"password": {p}})
		return s
	}
	for i := range 5 {
		if s := login("guess"); s != 401 {
			t.Fatal(i, s)
		}
	}
	if s := login(password); s != 429 {
		t.Fatal("sixth try allowed", s)
	}
}

func TestBlockingACampus(t *testing.T) {
	e := setup(t)
	a := e.person("a@bad.ac.bd")
	ad, origin := newAdmin(t, e, password)
	ad.do("POST", "/login", origin, url.Values{"password": {password}})
	_, body, _ := ad.do("GET", "/campuses", "", nil)
	token := csrfField.FindStringSubmatch(body)[1]
	if s, _, _ := ad.do("POST", "/campuses/1", origin, url.Values{"csrf": {token}, "status": {"blocked"}, "why": {"spam"}}); s != 303 {
		t.Fatal(s)
	}
	a.next("replaced")
	if _, me, _ := e.call("GET", "/api/me", a.cookie, "", ""); me["verified"] != false {
		t.Fatal("session survived")
	}
	if s, m, _ := e.call("POST", "/api/otp/request", "", e.url, `{"email":"new@bad.ac.bd","consent":true}`); s != 403 {
		t.Fatal(s, m)
	}
}

// Message text and addresses must not reach the logs, or the database except
// inside a report.
func TestNoTextOrAddressLeaks(t *testing.T) {
	var logs bytes.Buffer
	log.SetOutput(&logs)
	read, write, _ := os.Pipe()
	stdout, stderr := os.Stdout, os.Stderr
	os.Stdout, os.Stderr = write, write
	printed := make(chan []byte)
	go func() { all, _ := io.ReadAll(read); printed <- all }()

	e := setup(t)
	a, b := e.person("secretname.a@du.ac.bd"), e.person("secretname.b@du.ac.bd")
	room := match(a.client, b.client)
	say(a, b, room, "1", "PLAINMARK hello")
	say(a, b, room, "2", "MILDMARK shit")
	for i, text := range []string{"SEVEREMARK i will kill you", "LINKMARK http://x.com", "PHONEMARK 01712345678"} {
		a.msg(room, fmt.Sprint(3+i), text)
		a.next("reject")
	}
	a.msg(room, "9", "AGEMARK i am 16")
	a.next("underage")
	b.next("ended")

	secrets := []string{"MARK", "secretname"}
	onDisk := func() (all []byte) {
		files, _ := filepath.Glob(e.path + "*")
		for _, f := range files {
			data, _ := os.ReadFile(f)
			all = append(all, data...)
		}
		return all
	}
	for _, s := range secrets {
		if bytes.Contains(onDisk(), []byte(s)) {
			t.Error("on disk before any report:", s)
		}
	}
	if s, _ := e.report(b, room, "harassment"); s != 200 {
		t.Fatal(s)
	}
	// Now the delivered messages are in the report, and nowhere else.
	db, _ := sql.Open("sqlite", e.path)
	defer db.Close()
	tables, _ := db.Query(`SELECT name FROM sqlite_master WHERE type = 'table' AND name <> 'reports'`)
	var names []string
	for tables.Next() {
		var n string
		tables.Scan(&n)
		names = append(names, n)
	}
	for _, name := range names {
		rows, _ := db.Query(`SELECT * FROM ` + name)
		cols, _ := rows.Columns()
		for rows.Next() {
			values := make([]any, len(cols))
			for i := range values {
				values[i] = new(sql.RawBytes)
			}
			rows.Scan(values...)
			for _, v := range values {
				text := string(*v.(*sql.RawBytes))
				for _, s := range secrets {
					if strings.Contains(text, s) {
						t.Error("in table", name, s)
					}
				}
			}
		}
		rows.Close()
	}
	transcript := e.sql(`SELECT transcript FROM reports`)
	if !strings.Contains(transcript, "PLAINMARK") || strings.Contains(transcript, "SEVEREMARK") || strings.Contains(transcript, "AGEMARK") {
		t.Error("transcript holds the wrong messages", transcript)
	}

	write.Close()
	os.Stdout, os.Stderr = stdout, stderr
	log.SetOutput(os.Stderr)
	output := string(<-printed) + logs.String()
	for _, s := range secrets {
		if strings.Contains(output, s) {
			t.Error("in the output:", s)
		}
	}
}

// Aliases share the pass, the code limits and the inbox.
func TestAliasesShareOnePass(t *testing.T) {
	e := setup(t)
	e.verify("name@du.ac.bd")
	status, m, _ := e.call("POST", "/api/otp/request", "", e.url, `{"email":"name+2@du.ac.bd","consent":true}`)
	if status != 429 || m["error"] != "wait" {
		t.Fatal("an alias got its own code limit", status, m)
	}
	other := setup(t)
	status, _, _ = other.call("POST", "/api/otp/request", "", other.url, `{"email":"name+1@du.ac.bd","consent":true}`)
	code := other.mail.codes["name@du.ac.bd"]
	if status != 200 || code == "" {
		t.Fatal("the code must go to the plain address", status, other.mail.codes)
	}
	if status, m, _ := other.call("POST", "/api/otp/verify", "", other.url, `{"email":"name+1@du.ac.bd","code":"`+code+`"}`); status != 200 {
		t.Fatal(status, m)
	}
	// A second verification under another alias, after a restart of the limits.
	next := serve(t, other.db, other.path)
	next.verify("name+2@du.ac.bd")
	if n := next.sql(`SELECT count(*) FROM passes`); n != "1" {
		t.Fatal("passes", n)
	}
}

func TestMatchingIsRefusedWhenClosed(t *testing.T) {
	e := setup(t)
	window, err := hours.Parse("21:00-23:00", "Asia/Dhaka")
	if err != nil {
		t.Fatal(err)
	}
	dhaka, _ := time.LoadLocation("Asia/Dhaka")
	var now atomic.Int64
	clock := func(hour, minute int) { now.Store(time.Date(2026, 5, 5, hour, minute, 0, 0, dhaka).Unix()) }
	clock(22, 0)
	e.hub.Hours, e.hub.Grace = window, 600*time.Millisecond
	e.hub.Clock = func() time.Time { return time.Unix(now.Load(), 0) }

	a, b, c := e.person("a@du.ac.bd"), e.person("b@du.ac.bd"), e.person("c@du.ac.bd")
	room := match(a.client, b.client)
	c.join()
	c.next("waiting")

	clock(23, 0) // the clock alone refuses, before anything has noticed
	d := e.person("d@du.ac.bd")
	d.join()
	if d.next("error").Code != "closed" {
		t.Fatal("matched after closing time")
	}
	e.hub.CheckHours()
	if c.next("error").Code != "closed" {
		t.Fatal("waiting people are not told")
	}
	a.next("closing")
	b.next("closing")
	if _, m, _ := e.call("GET", "/api/me", a.cookie, "", ""); m["opensAt"] != float64(time.Date(2026, 5, 6, 21, 0, 0, 0, dhaka).Unix()) {
		t.Fatal("when it opens next", m)
	}
	say(a, b, room, "1", "still talking") // open chats go on for a while
	// Verifying and reporting keep working.
	e.verify("late@du.ac.bd")
	if f := a.next("ended"); f.Reason != "closed" {
		t.Fatal(f)
	}
	b.next("ended")
	if s, _ := e.report(a, room, "spam"); s != 200 {
		t.Fatal("report after closing", s)
	}
}

type alerts chan struct{}

func (a alerts) UrgentReportWaiting(context.Context) error { a <- struct{}{}; return nil }

func TestOutsideAlertForUrgentReportsOnly(t *testing.T) {
	e := setup(t)
	got := make(alerts, 4)
	e.hub.Alerts = got
	a, b := e.person("a@du.ac.bd"), e.person("b@du.ac.bd")
	room := match(a.client, b.client)
	if s, _ := e.report(a, room, "spam"); s != 200 {
		t.Fatal(s)
	}
	c, d := e.person("c@du.ac.bd"), e.person("d@du.ac.bd")
	room = match(c.client, d.client)
	if s, _ := e.report(c, room, "threat"); s != 200 {
		t.Fatal(s)
	}
	select {
	case <-got:
	case <-time.After(2 * time.Second):
		t.Fatal("no alert for a threat")
	}
	select {
	case <-got:
		t.Fatal("alert for an ordinary report")
	case <-time.After(200 * time.Millisecond):
	}
}

// An open admin page hears of a new report without asking, for longer than the
// server's read timeout, and stops hearing once signed out.
func TestAdminStream(t *testing.T) {
	e := setup(t)
	a, b := e.person("a@du.ac.bd"), e.person("b@du.ac.bd")
	room := match(a.client, b.client)

	hash := auth.HashPassword("a long password")
	pages := admin.New(config.Config{Dev: true, AdminAddr: "127.0.0.1:0", AdminHash: hash}, e.db, e.hub)
	ts := httptest.NewUnstartedServer(pages.Handler())
	ts.Config.ReadTimeout = time.Second
	ts.Start()
	t.Cleanup(func() { pages.Close(); ts.Close() })
	jar, _ := cookiejar.New(nil)
	browser := &http.Client{Jar: jar, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	if res, err := browser.Get(ts.URL + "/events"); err != nil || res.StatusCode != 303 {
		t.Fatal("a stranger got the stream", res, err)
	}
	req, _ := http.NewRequest("POST", ts.URL+"/login", strings.NewReader("password=a+long+password"))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Origin", ts.URL)
	if res, err := browser.Do(req); err != nil || res.StatusCode != 303 {
		t.Fatal(res, err)
	}
	res, err := browser.Get(ts.URL + "/events")
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	lines := make(chan string)
	go func() {
		sc := bufio.NewScanner(res.Body)
		for sc.Scan() {
			if sc.Text() != "" {
				lines <- sc.Text()
			}
		}
		close(lines)
	}()
	wait := func(want string) {
		t.Helper()
		deadline := time.After(10 * time.Second)
		for {
			select {
			case l, ok := <-lines:
				if !ok {
					t.Fatal("stream ended waiting for", want)
				}
				if l == want {
					return
				}
			case <-deadline:
				t.Fatal("never got", want)
			}
		}
	}
	wait(`data: {"open":0,"urgent":[]}`)
	time.Sleep(1500 * time.Millisecond) // past the read timeout
	e.report(a, room, "threat")
	wait(`data: {"open":1,"urgent":[1]}`)
}

// Behind a proxy the public site is https, but the admin page is still opened
// over a local tunnel as http.
func TestAdminThroughTunnelWithTrustProxy(t *testing.T) {
	e := setup(t)
	ts := httptest.NewUnstartedServer(nil)
	cfg := config.Config{TrustProxy: true, AdminAddr: ts.Listener.Addr().String(), AdminHash: auth.HashPassword(password)}
	ts.Config.Handler = admin.New(cfg, e.db, e.hub).Handler()
	ts.Start()
	defer ts.Close()
	ad := &adminClient{t, ts.URL, ts.Client()}
	ad.http.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	form := url.Values{"password": {password}}
	if s, _, _ := ad.do("POST", "/login", ts.URL, form); s != 303 {
		t.Error("refused over the tunnel", s)
	}
	if s, _, _ := ad.do("POST", "/login", "http://evil.example", form); s != 403 {
		t.Error("foreign origin accepted", s)
	}
}

// Both wishes must fit, and neither side, the admin nor the database learns what
// anyone said about themselves.
func TestGenderWishes(t *testing.T) {
	e := setup(t)
	a, b, c := e.person("a@du.ac.bd"), e.person("b@du.ac.bd"), e.person("c@buet.ac.bd")
	a.send(`{"t":"join","scope":"all","gender":"man","wants":"woman"}`)
	a.next("waiting")
	b.send(`{"t":"join","scope":"all","gender":"man"}`)
	b.next("waiting")
	c.send(`{"t":"join","scope":"all","gender":"woman","wants":"man"}`)
	c.next("waiting")
	c.next("matched")
	fa := a.next("matched") // the longest waiting of the two
	say(c, a, fa.Room, "1", "hello")
	if s, _ := e.report(a, fa.Room, "spam"); s != 200 {
		t.Fatal("report", s)
	}
	b.send(`{"t":"join","scope":"all","gender":"nonsense","wants":"<b>"}`) // counts as not said
	b.next("waiting")
	for _, f := range []string{e.path, e.path + "-wal"} {
		data, _ := os.ReadFile(f)
		if bytes.Contains(data, []byte("woman")) || bytes.Contains(data, []byte("gender")) {
			t.Error("a gender was written to", filepath.Base(f))
		}
	}
}

func TestDeletingRightAfterAbuse(t *testing.T) {
	e := setup(t)
	victim, bad := e.person("a@du.ac.bd"), e.person("b@du.ac.bd")
	room := match(victim.client, bad.client)
	say(bad, victim, room, "1", "nasty words")
	if s, _, _ := e.call("DELETE", "/api/me", bad.cookie, e.url, ""); s != 200 {
		t.Fatal("delete", s)
	}
	victim.next("ended")
	if s, m := e.report(victim, room, "harassment"); s != 200 {
		t.Fatal("report", s, m)
	}
	if e.sql(`SELECT count(*) FROM reports WHERE reported_id IS NOT NULL`) != "1" || e.sql(`SELECT count(*) FROM blocks`) != "1" {
		t.Fatal("the report or block lost its target")
	}
	// The same address verified again; through the store, as a second code within
	// a minute is refused.
	ctx, later := context.Background(), time.Now().Add(time.Hour)
	c, _ := e.db.EnsureCampus(ctx, "du.ac.bd")
	pass, err := e.db.SavePass(ctx, auth.PassKey(bytes.Repeat([]byte("k"), 32), "b@du.ac.bd"), c.ID, later)
	if err != nil {
		t.Fatal(err)
	}
	token, hash := auth.NewToken()
	if err := e.db.CreateSession(ctx, hash, pass, later); err != nil {
		t.Fatal(err)
	}
	again := person{e.dial(CookieName + "=" + token), ""}
	again.next("ready")
	victim.join()
	victim.next("waiting")
	again.join()
	again.next("waiting")
	silent(again.client, "matched with the person who blocked them")
}
