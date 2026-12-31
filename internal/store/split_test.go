package store

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestSplit(t *testing.T) {
	ctx, now := context.Background(), time.Now()
	dir := t.TempDir()
	s, err := Open(filepath.Join(dir, "old.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	c, _ := s.EnsureCampus(ctx, "du.ac.bd")
	key := func(i int) []byte { return bytes.Repeat([]byte{byte(i)}, 32) }
	ids := make([]int64, 6)
	for i := range ids {
		ids[i], err = s.SavePass(ctx, key(i), c.ID, now.Add(time.Hour))
		if err == nil {
			err = s.CreateSession(ctx, append([]byte("session"), byte(i)), ids[i], now.Add(time.Hour))
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	report := func(by, about int, text string) {
		if _, err := s.CreateReport(ctx, NewReport{Reporter: ids[by], Reported: ids[about], Room: text, Reason: "spam",
			Transcript: []Line{{From: "Reported", Text: text}}}, now); err != nil {
			t.Fatal(err)
		}
	}
	report(0, 2, "ABOUT-EVEN") // both in the even part
	report(0, 1, "ABOUT-ODD")  // the reporter goes elsewhere, the report follows 1
	s.AddBlock(ctx, ids[1], ids[3])
	s.AddStat(ctx, "2026-01-01", "chats", 7)

	parts := make([]*SQLite, 2)
	for p := range parts {
		path := filepath.Join(dir, []string{"even.db", "odd.db"}[p])
		n, err := s.SplitInto(ctx, path, p == 0, func(k []byte) bool { return int(k[0])%2 == p })
		if err != nil || n != 3 {
			t.Fatal(n, err)
		}
		raw, _ := os.ReadFile(path)
		if other := []string{"ABOUT-ODD", "ABOUT-EVEN"}[p]; bytes.Contains(raw, []byte(other)) {
			t.Errorf("%s left in the other part's file", other)
		}
		if parts[p], err = Open(path); err != nil {
			t.Fatal(err)
		}
		defer parts[p].Close()
	}
	one := func(s *SQLite, q string) (n int) {
		if err := s.db.QueryRow(q).Scan(&n); err != nil {
			t.Fatal(q, err)
		}
		return n
	}
	for i := range ids {
		for p, part := range parts {
			got, err := part.SessionPass(ctx, append([]byte("session"), byte(i)), now)
			if (err == nil) != (i%2 == p) || (err == nil && got.ID != ids[i]) {
				t.Errorf("session %d in part %d: %v %v", i, p, got, err)
			}
		}
	}
	if a, b := one(parts[0], `SELECT count(*) FROM reports`), one(parts[1], `SELECT count(*) FROM reports`); a != 1 || b != 1 {
		t.Error("reports", a, b)
	}
	if n, _ := parts[1].Blocked(ctx, ids[3]); len(n) != 2 && len(n) != 1 {
		t.Error("block lost", n)
	}
	if a, b := one(parts[0], `SELECT count(*) FROM stats WHERE name = 'chats'`), one(parts[1], `SELECT count(*) FROM stats`); a != 1 || b != 0 {
		t.Error("totals counted twice", a, b)
	}
	if one(s, `SELECT count(*) FROM passes`) != 6 {
		t.Error("the old database changed")
	}
	if _, err := s.SplitInto(ctx, filepath.Join(dir, "odd.db"), false, func([]byte) bool { return true }); err == nil {
		t.Error("overwrote a file")
	}
}
