package store

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"
)

func open(t *testing.T) *SQLite {
	s, err := Open(filepath.Join(t.TempDir(), "data dir", "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

func rows(t *testing.T, s *SQLite, query string) (n int) {
	if err := s.db.QueryRow(query).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestPragmasAndCampus(t *testing.T) {
	s, ctx := open(t), context.Background()
	var mode string
	s.db.QueryRow(`PRAGMA journal_mode`).Scan(&mode)
	if mode != "wal" || rows(t, s, `PRAGMA foreign_keys`) != 1 {
		t.Fatalf("journal_mode=%s", mode)
	}
	c, err := s.EnsureCampus(ctx, "buet.ac.bd")
	if err != nil || c.Status != CampusNew {
		t.Fatal(c, err)
	}
	s.db.Exec(`UPDATE campuses SET status = 'blocked'`)
	if c, _ = s.EnsureCampus(ctx, "buet.ac.bd"); c.Status != CampusBlocked {
		t.Fatal("status was overwritten", c)
	}
}

func TestSessionsBlocksAndDelete(t *testing.T) {
	s, ctx, now := open(t), context.Background(), time.Now()
	c, _ := s.EnsureCampus(ctx, "du.ac.bd")
	a, _ := s.SavePass(ctx, []byte("a"), c.ID, now.Add(time.Hour))
	b, _ := s.SavePass(ctx, []byte("b"), c.ID, now.Add(time.Hour))
	if again, _ := s.SavePass(ctx, []byte("a"), c.ID, now.Add(2*time.Hour)); again != a {
		t.Fatal("same email key must keep one pass")
	}
	s.CreateSession(ctx, []byte("ta"), a, now.Add(time.Hour))
	s.CreateSession(ctx, []byte("tb"), b, now.Add(time.Hour))
	if _, err := s.SessionPass(ctx, []byte("ta"), now.Add(2*time.Hour)); !errors.Is(err, ErrNotFound) {
		t.Fatal("expired session accepted")
	}
	s.AddBlock(ctx, b, a) // b made it
	for _, id := range []int64{a, b} {
		if got, _ := s.Blocked(ctx, id); len(got) != 1 {
			t.Fatal("block must count both ways", got)
		}
	}

	// b is banned: deleting keeps only the key, campus and ban date.
	s.db.Exec(`UPDATE passes SET banned_until = ? WHERE id = ?`, now.Add(24*time.Hour).Unix(), b)
	if err := s.DeleteData(ctx, a, now); err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteData(ctx, b, now); err != nil {
		t.Fatal(err)
	}
	// a was remembered for b's block, until b took it with them.
	if rows(t, s, `SELECT count(*) FROM sessions`) != 0 || rows(t, s, `SELECT count(*) FROM blocks`) != 0 {
		t.Fatal("sessions or blocks left behind")
	}
	s.Cleanup(ctx, now.Add(DeleteGrace))
	if rows(t, s, `SELECT count(*) FROM passes`) != 1 ||
		rows(t, s, `SELECT count(*) FROM passes WHERE verified_until IS NULL AND banned_until IS NOT NULL`) != 1 {
		t.Fatal("ban remnant wrong")
	}
	back, _ := s.SavePass(ctx, []byte("b"), c.ID, now.Add(time.Hour))
	s.CreateSession(ctx, []byte("tb2"), back, now.Add(time.Hour))
	if p, err := s.SessionPass(ctx, []byte("tb2"), now); err != nil || !p.Banned(now) {
		t.Fatal("ban lost after re-verify", p, err)
	}
	s.DeleteData(ctx, back, now)
	s.Cleanup(ctx, now.Add(48*time.Hour))
	if rows(t, s, `SELECT count(*) FROM passes`) != 0 {
		t.Fatal("remnant kept after the ban ended")
	}
}
