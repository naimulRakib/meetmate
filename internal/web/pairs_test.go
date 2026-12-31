package web

import (
	"context"
	"fmt"
	"testing"
	"time"

	"meetmate/internal/store"
)

func (e *env) keep(p person, room string) float64 {
	e.t.Helper()
	s, m, _ := e.call("POST", "/api/keep", p.cookie, e.url, `{"room":"`+room+`"}`)
	if s != 200 {
		e.t.Fatal("keep", s, m)
	}
	id, _ := m["pair"].(float64)
	return id
}

func (e *env) pairsOf(p person) []any {
	_, m, _ := e.call("GET", "/api/me", p.cookie, "", "")
	list, _ := m["pairs"].([]any)
	return list
}

func TestTalkAgain(t *testing.T) {
	e := setup(t)
	a, b, c := e.person("a@du.ac.bd"), e.person("b@du.ac.bd"), e.person("c@du.ac.bd")
	room := match(a.client, b.client)

	// One wish alone is told to nobody; a stranger to the chat cannot add one.
	if id := e.keep(a, room); id != 0 || len(e.pairsOf(a)) != 0 || len(e.pairsOf(b)) != 0 {
		t.Fatal("one side is enough", id)
	}
	if s, _, _ := e.call("POST", "/api/keep", c.cookie, e.url, `{"room":"`+room+`"}`); s != 404 {
		t.Fatal("c kept a chat they were not in", s)
	}
	a.send(`{"t":"next","room":"` + room + `"}`)
	b.next("ended")
	id := int64(e.keep(b, room)) // still possible just after the chat
	if id == 0 || a.next("kept").Pair != id || b.next("kept").Pair != id {
		t.Fatal("both agreed", id)
	}

	// a waits for b alone: c, who takes anyone, is not matched with a.
	a.send(fmt.Sprintf(`{"t":"join","pair":%d}`, id))
	a.next("waiting")
	c.join()
	c.next("waiting")
	if list := e.pairsOf(b); len(list) != 1 || list[0].(map[string]any)["waiting"] != true {
		t.Fatal("b is not told that a waits", list)
	}
	if list := e.pairsOf(a); list[0].(map[string]any)["waiting"] != false {
		t.Fatal("a is told b waits", list)
	}
	// b searches for anyone: a comes first, though they only just talked.
	b.join()
	b.next("waiting")
	got := a.next("matched")
	if other := b.next("matched"); got.Room != other.Room || got.Pair != id || other.Pair != id {
		t.Fatal("not together", got, other)
	}
	if s, _, _ := e.call("POST", "/api/pair/drop", c.cookie, e.url, fmt.Sprintf(`{"pair":%d}`, id)); s != 200 || len(e.pairsOf(a)) != 1 {
		t.Fatal("c ended a pair of others", s)
	}

	// A block ends it, and asking for it then says so.
	if s, _, _ := e.call("POST", "/api/block", a.cookie, e.url, `{"room":"`+got.Room+`"}`); s != 200 {
		t.Fatal("block", s)
	}
	b.next("ended")
	if len(e.pairsOf(a)) != 0 || len(e.pairsOf(b)) != 0 {
		t.Fatal("a pair survived a block")
	}
	b.send(fmt.Sprintf(`{"t":"join","pair":%d}`, id))
	if got := b.next("error"); got.Code != "nopair" {
		t.Fatal(got)
	}
	e.keep(a, got.Room)
	if e.keep(b, got.Room) != 0 {
		t.Fatal("kept after a block")
	}
}

func TestWaitingForOneThenAnyone(t *testing.T) {
	e := setup(t)
	a, b, c := e.person("a@du.ac.bd"), e.person("b@du.ac.bd"), e.person("c@du.ac.bd")
	room := match(a.client, b.client)
	e.keep(a, room)
	id := int64(e.keep(b, room))
	a.next("kept")
	b.next("kept")
	a.send(`{"t":"next","room":"` + room + `"}`)
	b.next("ended")
	c.join()
	c.next("waiting")
	a.send(fmt.Sprintf(`{"t":"join","pair":%d}`, id))
	a.next("waiting")
	a.join() // gives up on b
	a.next("waiting")
	if a.next("matched").Room != c.next("matched").Room {
		t.Fatal("a and c did not meet")
	}
	// Deleting data ends it for both, at once.
	if s, _, _ := e.call("DELETE", "/api/me", b.cookie, e.url, ""); s != 200 || len(e.pairsOf(a)) != 0 {
		t.Fatal("pair kept after deletion", s)
	}
}

func TestPairLimits(t *testing.T) {
	e := setup(t)
	ctx, now := context.Background(), time.Now()
	c, _ := e.db.EnsureCampus(ctx, "du.ac.bd")
	pass := func(i int) int64 {
		id, err := e.db.SavePass(ctx, []byte(fmt.Sprintf("%032d", i)), c.ID, now.Add(200*24*time.Hour))
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	me := pass(0)
	for i := range store.MaxPairs + 3 {
		if id, err := e.db.KeepPair(ctx, me, pass(i+1), now.Add(time.Duration(i)*time.Second)); id == 0 || err != nil {
			t.Fatal(id, err)
		}
	}
	list, _ := e.db.Pairs(ctx, me)
	if len(list) != store.MaxPairs || !list[0].LastAt.After(list[len(list)-1].LastAt) {
		t.Fatal(len(list))
	}
	if oldest, _ := e.db.Pairs(ctx, pass(1)); len(oldest) != 0 {
		t.Fatal("the oldest did not make room")
	}
	e.db.Cleanup(ctx, now.Add(store.KeepPairs+time.Minute))
	if list, _ = e.db.Pairs(ctx, me); len(list) != 0 {
		t.Fatal("kept too long", len(list))
	}
}
