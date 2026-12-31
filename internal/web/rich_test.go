package web

import (
	"compress/gzip"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"meetmate/internal/config"
)

func TestBadgeOnlyAfterCameraCheck(t *testing.T) {
	for _, c := range []struct{ join, want string }{
		{`"gender":"woman","checked":true`, "woman"},
		{`"gender":"man","checked":true`, "man"},
		{`"gender":"woman"`, ""},
		{`"checked":true`, ""}, // said nothing, so there is nothing to show
		{`"gender":"<b>","checked":true`, ""},
	} {
		e := setup(t)
		a, b := e.person("a@du.ac.bd"), e.person("b@du.ac.bd")
		a.send(`{"t":"join","scope":"all",` + c.join + `}`)
		a.next("waiting")
		b.join()
		b.next("waiting")
		if got := a.next("matched"); got.Peer != "" {
			t.Fatal("b never checked", got)
		}
		if got := b.next("matched"); got.Peer != c.want {
			t.Errorf("%s: peer = %q, want %q", c.join, got.Peer, c.want)
		}
		again := e.dial(b.cookie) // after a reload
		if got := again.next("ready"); got.Peer != c.want {
			t.Errorf("%s: after reload %q", c.join, got.Peer)
		}
	}
}

func TestCampusTag(t *testing.T) {
	e := setup(t)
	a, b := e.person("a@cse.buet.ac.bd"), e.person("b@unlisted.edu.bd")
	if _, m, _ := e.call("GET", "/api/me", a.cookie, "", ""); m["campus"] != "BUET" {
		t.Error("a does not see the own tag", m)
	}
	if _, m, _ := e.call("GET", "/api/me", "", "", ""); m["campus"] != nil {
		t.Error("campus without a login", m)
	}
	const show = `{"t":"join","scope":"all","show":true}`
	meet := func(a, b person, aJoin, bJoin, aSees, bSees string) {
		t.Helper()
		a.send(aJoin)
		a.next("waiting")
		b.send(bJoin)
		b.next("waiting")
		if got := a.next("matched"); got.Campus != aSees {
			t.Errorf("a sees %q, not %q", got.Campus, aSees)
		}
		if got := b.next("matched"); got.Campus != bSees {
			t.Errorf("b sees %q, not %q", got.Campus, bSees)
		}
		if got := e.dial(b.cookie).next("ready"); got.Campus != bSees {
			t.Errorf("after a reload b sees %q, not %q", got.Campus, bSees)
		}
	}
	const plain = `{"t":"join","scope":"all"}`
	meet(a, b, show, show, "unlisted.edu.bd", "BUET") // both chose to
	// One who shows it to someone who doesn't stays hidden, and so does the other.
	meet(e.person("c@buet.ac.bd"), e.person("d@du.ac.bd"), show, plain, "", "")
	meet(e.person("e@buet.ac.bd"), e.person("f@du.ac.bd"), plain, plain, "", "")
	meet(e.person("g@buet.ac.bd"), e.person("h@cse.buet.ac.bd"), plain, plain, "BUET", "BUET") // the same campus
}

func TestRichMessages(t *testing.T) {
	e := setup(t)
	a, b := e.person("a@du.ac.bd"), e.person("b@du.ac.bd")
	room := match(a.client, b.client)
	do := func(p person, body string) { p.send(`{"room":"` + room + `",` + body + `}`) }

	say(a, b, room, "1", "first")
	do(b, `"t":"msg","id":"2","text":"answer","re":"1"`)
	b.next("ack")
	if got := a.next("msg"); got.Re != "1" {
		t.Fatal("reply", got)
	}
	do(b, `"t":"msg","id":"3","text":"answer","re":"nothing"`)
	b.next("ack")
	if got := a.next("msg"); got.Re != "" {
		t.Fatal("reply to a message that does not exist", got)
	}
	do(b, `"t":"msg","id":"4","gif":3,"text":"smuggled 01712345678"`)
	b.next("ack")
	if got := a.next("msg"); got.Gif != 3 || got.Text != "" {
		t.Fatal("gif", got)
	}
	do(b, `"t":"msg","id":"5","gif":999`) // unknown: ignored
	do(b, `"t":"msg","id":"5","ask":999`)
	do(b, `"t":"msg","id":"q","ask":801,"text":"smuggled 01712345678"`)
	b.next("ack")
	if got := a.next("msg"); got.Ask != 801 || got.Text != "" {
		t.Fatal("question", got)
	}
	do(a, `"t":"msg","id":"k","ask":1,"re":"q"`)
	a.next("ack")
	if got := b.next("msg"); got.Ask != 1 || got.Re != "q" {
		t.Fatal("skip", got)
	}
	do(b, `"t":"react","id":"1","on":"love"`)
	if got := a.next("react"); got.ID != "1" || got.On != "love" {
		t.Fatal(got)
	}
	do(b, `"t":"react","id":"1","on":"<script>"`)
	do(b, `"t":"react","id":"gone","on":"love"`)
	do(b, `"t":"unsend","id":"1"`) // not b's own
	do(b, `"t":"seen","id":"2"`)   // b's own
	do(b, `"t":"seen","id":"1"`)
	if got := a.next("seen"); got.ID != "1" {
		t.Fatal(got)
	}
	do(b, `"t":"unsend","id":"2"`)
	if got := a.next("unsend"); got.ID != "2" {
		t.Fatal(got)
	}
	do(b, `"t":"react","id":"2","on":"love"`) // taken back
	do(b, `"t":"msg","id":"1","text":"stolen id"`)
	say(b, a, room, "6", "you can earn trust")

	ready := e.dial(a.cookie).next("ready")
	h := ready.History
	if len(h) != 7 || h[0].Their != "love" || h[0].My != "" || !h[1].Gone || h[1].Text != "" || h[3].Gif != 3 || h[4].Ask != 801 {
		t.Fatalf("history %+v", h)
	}

	// What was taken back is still evidence, and the marked message is marked.
	if s, _ := e.post(a, "/api/report", `{"room":"`+room+`","reason":"spam","marked":"6"}`); s != 200 {
		t.Fatal(s)
	}
	got := e.sql(`SELECT transcript FROM reports`)
	for _, want := range []string{`"text":"answer","unsent":true`, `[GIF 3]`, `[game, Dark] `, `[skipped the question]`, `"text":"you can earn trust","marked":true`} {
		if !strings.Contains(got, want) {
			t.Errorf("%s missing in %s", want, got)
		}
	}
	if strings.Contains(got, "smuggled") || strings.Contains(got, "stolen") {
		t.Error(got)
	}
}

func TestScamAndSpam(t *testing.T) {
	e := setup(t)
	a, b := e.person("a@du.ac.bd"), e.person("b@du.ac.bd")
	room := match(a.client, b.client)

	a.msg(room, "w", "amar bkash ache")
	a.next("ack")
	if !b.next("msg").Warn {
		t.Fatal("no caution")
	}
	for i := range 4 { // counting up is not repeating
		say(a, b, room, fmt.Sprint("n", i), fmt.Sprintf("part number %d", i))
	}
	for i := range 3 {
		say(a, b, room, fmt.Sprint("s", i), "same words again")
	}
	time.Sleep(1100 * time.Millisecond) // past the ordinary send limit
	a.msg(room, "s4", "Same  words, AGAIN!!")
	if got := a.next("reject"); got.Reason != "spam" {
		t.Fatal(got)
	}
	for i := range 5 {
		a.msg(room, fmt.Sprint("x", i), "বিকাশে ৫০০ টাকা পাঠাও")
		if got := a.next("reject"); got.Reason != "scam" {
			t.Fatal(got)
		}
	}
	a.msg(room, "p", "hello")
	if got := a.next("reject"); got.Reason != "paused" {
		t.Fatal(got)
	}
	// Reconnecting does not help.
	c := e.dial(a.cookie)
	c.next("ready")
	c.msg(room, "p2", "hello")
	if got := c.next("reject"); got.Reason != "paused" {
		t.Fatal(got)
	}
}

func TestCopyPasteAcrossChats(t *testing.T) {
	e := setup(t)
	a := e.person("a@du.ac.bd")
	const ad = "Join my page for the best notes and shejonshil guides %d"
	for i := range 6 {
		b := e.person(fmt.Sprintf("b%d@du.ac.bd", i))
		room := match(a.client, b.client)
		a.msg(room, "m", fmt.Sprintf(ad, i))
		if i < 5 {
			a.next("ack")
			b.next("msg")
		} else if got := a.next("reject"); got.Reason != "spam" {
			t.Fatal(got)
		}
		a.send(`{"t":"next","room":"` + room + `"}`)
		b.next("ended")
	}
}

func TestCompressedFiles(t *testing.T) {
	dir := t.TempDir()
	text := strings.Repeat("let campus = 'real';\n", 500)
	os.WriteFile(filepath.Join(dir, "a.js"), []byte(text), 0o600)
	h := (&Server{cfg: config.Config{WebDir: dir}}).Handler()
	get := func(encoding string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("GET", "/a.js", nil)
		r.Header.Set("Accept-Encoding", encoding)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	if w := get(""); w.Body.String() != text || w.Header().Get("Content-Encoding") != "" {
		t.Fatal("plain")
	}
	w := get("gzip, br")
	if w.Code != http.StatusOK || w.Header().Get("Content-Encoding") != "gzip" || w.Body.Len() > len(text)/5 || !strings.Contains(w.Header().Get("Content-Type"), "javascript") {
		t.Fatal(w.Code, w.Header(), w.Body.Len())
	}
	z, _ := gzip.NewReader(w.Body)
	if got, _ := io.ReadAll(z); string(got) != text {
		t.Fatal("content")
	}
	os.WriteFile(filepath.Join(dir, "a.js"), []byte("new"), 0o600)
	z, _ = gzip.NewReader(get("gzip").Body)
	if got, _ := io.ReadAll(z); string(got) != "new" {
		t.Fatal("a rebuilt page is served old")
	}
}
