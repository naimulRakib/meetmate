package store

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// Deleted report text must be gone from the files, not only from the tables.
func TestDeletedTextIsErasedFromDisk(t *testing.T) {
	ctx, now := context.Background(), time.Now()
	path := filepath.Join(t.TempDir(), "p.db")
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	ids := people(t, s, 2, now)
	if _, err := s.CreateReport(ctx, NewReport{Reporter: ids[0], Reported: ids[1], Room: "r", Reason: "other",
		Note: "NOTE-7731", Transcript: []Line{{From: "Reported", Text: "SECRET-9913"}}}, now); err != nil {
		t.Fatal(err)
	}
	if !onDisk(t, path, "SECRET-9913") {
		t.Fatal("the report was never written, so this test proves nothing")
	}
	if err := s.Cleanup(ctx, now.Add(KeepReports+time.Hour)); err != nil {
		t.Fatal(err)
	}
	for _, mark := range []string{"SECRET-9913", "NOTE-7731"} {
		if onDisk(t, path, mark) {
			t.Errorf("%s is still in the database files", mark)
		}
	}
}

// Text deleted before the server erased properly goes when it is updated.
func TestUpdateErasesOldDeletions(t *testing.T) {
	path := filepath.Join(t.TempDir(), "p.db")
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{
		`PRAGMA secure_delete = 0`,
		`INSERT INTO reports (reason, transcript, created_at) VALUES ('other', 'OLD-SECRET', 1)`,
		`DELETE FROM reports`,
		`DROP TRIGGER pairs_blocked`, `DROP TABLE pairs`, // came later
		`PRAGMA user_version = 3`,
	} {
		if _, err := s.db.Exec(q); err != nil {
			t.Fatal(q, err)
		}
	}
	s.Close()
	if !onDisk(t, path, "OLD-SECRET") {
		t.Fatal("nothing was left behind, so this test proves nothing")
	}
	if s, err = Open(path); err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if onDisk(t, path, "OLD-SECRET") {
		t.Error("old deleted text is still there")
	}
}

func onDisk(t *testing.T, path, mark string) bool {
	t.Helper()
	for _, f := range []string{path, path + "-wal"} {
		data, err := os.ReadFile(f)
		if err != nil && !os.IsNotExist(err) {
			t.Fatal(err)
		}
		if bytes.Contains(data, []byte(mark)) {
			return true
		}
	}
	return false
}
