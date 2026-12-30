package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"
)

var ctx = context.Background()

// people makes n passes on one campus and returns their ids.
func people(t *testing.T, s *SQLite, n int, now time.Time) []int64 {
	c, err := s.EnsureCampus(ctx, "du.ac.bd")
	if err != nil {
		t.Fatal(err)
	}
	ids := make([]int64, n)
	for i := range ids {
		ids[i], err = s.SavePass(ctx, fmt.Appendf(nil, "p%d", i), c.ID, now.Add(400*24*time.Hour))
		if err != nil {
			t.Fatal(err)
		}
	}
	return ids
}

func report(s *SQLite, from, about int64, room string, now time.Time) (time.Time, error) {
	return s.CreateReport(ctx, NewReport{Reporter: from, Reported: about, Room: room, Reason: "harassment",
		Transcript: []Line{{"Reported", "x"}}}, now)
}

func TestThreeDifferentReporters(t *testing.T) {
	s, now := open(t), time.Now()
	p := people(t, s, 5, now)
	bad := p[0]
	// One person, three times: never enough.
	for i := range 3 {
		if until, err := report(s, p[1], bad, fmt.Sprint("r", i), now); err != nil || !until.IsZero() {
			t.Fatal(until, err)
		}
	}
	if until, _ := report(s, p[2], bad, "r3", now); !until.IsZero() {
		t.Fatal("two people are not three")
	}
	until, err := report(s, p[3], bad, "r4", now)
	if err != nil || !until.Equal(now.Add(24*time.Hour)) {
		t.Fatal("third person", until, err)
	}
	r, _ := s.Restriction(ctx, bad, now)
	if r == nil || r.Kind != "auto" || r.Reason != "reports" {
		t.Fatal(r)
	}
	if until, _ := report(s, p[4], bad, "r5", now); !until.IsZero() {
		t.Fatal("suspended twice")
	}
	if r, _ := s.Restriction(ctx, bad, now.Add(25*time.Hour)); r != nil {
		t.Fatal("suspension must end after 24 h")
	}
}

func TestReportersSpreadOverMoreThanADay(t *testing.T) {
	s, now := open(t), time.Now()
	p := people(t, s, 4, now)
	report(s, p[1], p[0], "a", now)
	report(s, p[2], p[0], "b", now.Add(2*time.Hour))
	if until, _ := report(s, p[3], p[0], "c", now.Add(25*time.Hour)); !until.IsZero() {
		t.Fatal("the first report is more than 24 h old")
	}
}

func TestReportOnceAndDailyLimit(t *testing.T) {
	s, now := open(t), time.Now()
	p := people(t, s, 14, now)
	report(s, p[0], p[1], "same", now)
	if _, err := report(s, p[0], p[1], "same", now); !errors.Is(err, ErrAlreadyReported) {
		t.Fatal(err)
	}
	if got, _ := s.Blocked(ctx, p[1]); len(got) != 1 {
		t.Fatal("a report must block the pair", got)
	}
	for i := 2; i <= ReportsPerDay; i++ {
		if _, err := report(s, p[0], p[i], fmt.Sprint(i), now); err != nil {
			t.Fatal(i, err)
		}
	}
	if _, err := report(s, p[0], p[12], "eleven", now); !errors.Is(err, ErrReportLimit) {
		t.Fatal("11th report in a day", err)
	}
	if _, err := report(s, p[0], p[12], "eleven", now.Add(25*time.Hour)); err != nil {
		t.Fatal("next day", err)
	}
}

func TestQueueOrderAndDecisions(t *testing.T) {
	s, now := open(t), time.Now()
	p := people(t, s, 8, now)
	add := func(from, about int64, reason string, ago time.Duration) {
		if _, err := s.CreateReport(ctx, NewReport{Reporter: from, Reported: about, Room: reason + fmt.Sprint(from, about), Reason: reason}, now.Add(-ago)); err != nil {
			t.Fatal(err)
		}
	}
	add(p[0], p[1], "spam", 20*time.Hour) // oldest, ordinary
	add(p[0], p[2], "other", time.Hour)
	add(p[3], p[2], "other", time.Hour)
	add(p[4], p[2], "other", time.Hour) // p[2] is now suspended
	add(p[0], p[5], "threat", time.Minute)
	q, err := s.Queue(ctx, now)
	if err != nil || len(q) != 5 {
		t.Fatal(q, err)
	}
	if q[0].Reason != "threat" || q[1].Pass != p[2] || !q[1].Suspended || q[4].Pass != p[1] {
		t.Fatalf("order: %+v", q)
	}

	// Ban: the pass is banned, its reports close, the audit log has the reason.
	o, err := s.Decide(ctx, q[1].ID, Ban7d, "repeated abuse", now)
	if err != nil || !o.BannedUntil.Equal(time.Unix(now.Add(7*24*time.Hour).Unix(), 0)) {
		t.Fatal(o, err)
	}
	if q, _ = s.Queue(ctx, now); len(q) != 2 {
		t.Fatal("reports about a decided pass stay open", q)
	}
	d, _ := s.ReportByID(ctx, 2, now)
	if d.Earlier != 2 || len(d.History) != 2 || d.Status != "actioned" {
		t.Fatalf("%+v", d)
	}
	o, _ = s.Decide(ctx, d.ID, Lift, "mistake", now)
	if !o.BannedUntil.IsZero() {
		t.Fatal("lift", o)
	}
	log, _ := s.Audit(ctx, 10)
	if len(log) != 2 || log[1].Reason != "repeated abuse" {
		t.Fatal(log)
	}
}

func TestAppealOncePerBan(t *testing.T) {
	s, now := open(t), time.Now()
	p := people(t, s, 2, now)
	if err := s.Appeal(ctx, p[1], "why", now); !errors.Is(err, ErrNoAppeal) {
		t.Fatal("appeal without a ban", err)
	}
	report(s, p[0], p[1], "r", now)
	s.Decide(ctx, 1, BanAlways, "x", now)
	if err := s.Appeal(ctx, p[1], "please", now); err != nil {
		t.Fatal(err)
	}
	if err := s.Appeal(ctx, p[1], "again", now); !errors.Is(err, ErrNoAppeal) {
		t.Fatal("second appeal", err)
	}
	list, _ := s.Appeals(ctx)
	if len(list) != 1 || list[0].Text != "please" {
		t.Fatal(list)
	}
	o, err := s.DecideAppeal(ctx, list[0].ID, true, "fair", now)
	if err != nil || !o.BannedUntil.IsZero() {
		t.Fatal(o, err)
	}
}

func TestUnderageTwiceHolds(t *testing.T) {
	s, now := open(t), time.Now()
	p := people(t, s, 1, now)
	if held, err := s.Underage(ctx, p[0], now); held || err != nil {
		t.Fatal(held, err)
	}
	if held, err := s.Underage(ctx, p[0], now); !held || err != nil {
		t.Fatal(held, err)
	}
	r, _ := s.Restriction(ctx, p[0], now.Add(1000*24*time.Hour))
	if r == nil || r.Kind != "hold" || !r.Until.Equal(Forever) {
		t.Fatal("must last until someone looks", r)
	}
	q, _ := s.Queue(ctx, now)
	if len(q) != 1 || q[0].Reason != "under18" || !q[0].Suspended {
		t.Fatal(q)
	}
	// Dismissing it lets the person back and forgets the strikes.
	o, _ := s.Decide(ctx, q[0].ID, Dismiss, "false alarm", now)
	if !o.BannedUntil.IsZero() {
		t.Fatal(o)
	}
	if held, _ := s.Underage(ctx, p[0], now); held {
		t.Fatal("strikes kept after being cleared")
	}
}

func TestDeleteDataKeepsOpenReports(t *testing.T) {
	s, now := open(t), time.Now()
	p := people(t, s, 3, now)
	report(s, p[0], p[1], "a", now)
	report(s, p[1], p[2], "b", now)
	if err := s.DeleteData(ctx, p[1], now); err != nil {
		t.Fatal(err)
	}
	if rows(t, s, `SELECT count(*) FROM reports`) != 2 || rows(t, s, `SELECT count(*) FROM reports WHERE reporter_id IS NULL`) != 1 {
		t.Fatal("open report about them stays; the one they made loses their name")
	}
	if rows(t, s, `SELECT count(*) FROM passes WHERE verified_until IS NULL`) != 1 || rows(t, s, `SELECT count(*) FROM blocks`) != 0 {
		t.Fatal("remnant or blocks wrong")
	}
	s.Cleanup(ctx, now.Add(time.Hour))
	if rows(t, s, `SELECT count(*) FROM passes`) != 3 {
		t.Fatal("remnant dropped while its report is open")
	}
	s.Decide(ctx, 1, Dismiss, "nothing", now)
	s.Cleanup(ctx, now.Add(time.Hour))
	if rows(t, s, `SELECT count(*) FROM passes`) != 2 {
		t.Fatal("remnant kept after review")
	}
}

func TestCleanupDates(t *testing.T) {
	s, now := open(t), time.Now()
	p := people(t, s, 3, now)
	report(s, p[0], p[1], "old", now.Add(-90*24*time.Hour))
	report(s, p[0], p[2], "new", now.Add(-89*24*time.Hour))
	s.LogAudit(ctx, "a", "t", "old", now.Add(-365*24*time.Hour))
	s.LogAudit(ctx, "a", "t", "new", now.Add(-364*24*time.Hour))
	s.CreateSession(ctx, []byte("gone"), p[0], now)
	s.CreateSession(ctx, []byte("live"), p[0], now.Add(time.Hour))
	// A permanent ban lifted long ago goes; a standing one keeps its appeal row.
	s.db.Exec(`INSERT INTO bans (pass_id, kind, reason, created_at, ends_at, lifted_at) VALUES (?1,'ban','x',0,?2,?3)`,
		p[1], Forever.Unix(), now.Add(-KeepAudit).Unix())
	s.db.Exec(`INSERT INTO bans (pass_id, kind, reason, created_at, ends_at) VALUES (?,'ban','x',0,?)`, p[2], Forever.Unix())
	s.db.Exec(`INSERT INTO appeals (ban_id, text, status, created_at) VALUES (2,'words','rejected',?)`, now.Add(-KeepReports).Unix())
	// A permanent ban lifted long ago goes; a standing one keeps its appeal row,
	// without the words, so there is no second appeal.
	s.db.Exec(`INSERT INTO bans (pass_id, kind, reason, created_at, ends_at, lifted_at) VALUES (?,'ban','x',0,?,?)`,
		p[1], Forever.Unix(), now.Add(-KeepAudit).Unix())
	s.db.Exec(`INSERT INTO bans (id, pass_id, kind, reason, created_at, ends_at) VALUES (50,?,'ban','x',0,?)`, p[2], Forever.Unix())
	s.db.Exec(`INSERT INTO appeals (ban_id, text, status, created_at) VALUES (50,'words','rejected',?)`, now.Add(-KeepReports).Unix())
	old := s.path + backupSuffix + "old"
	fresh := s.path + backupSuffix + "fresh"
	for file, age := range map[string]time.Duration{old: KeepBackups, fresh: KeepBackups - time.Hour} {
		os.WriteFile(file, []byte("x"), 0o600)
		os.Chtimes(file, now.Add(-age), now.Add(-age))
	}
	if err := s.Cleanup(ctx, now); err != nil {
		t.Fatal(err)
	}
	for query, want := range map[string]int{
		`SELECT count(*) FROM reports`:                     1,
		`SELECT count(*) FROM reports WHERE room_id='new'`: 1,
		`SELECT count(*) FROM audit`:                       1,
		`SELECT count(*) FROM audit WHERE reason = 'new'`:  1,
		`SELECT count(*) FROM sessions`:                    1,
		`SELECT count(*) FROM bans`:                        1,
		`SELECT count(*) FROM appeals WHERE text = ''`:     1,
	} {
		if got := rows(t, s, query); got != want {
			t.Error(query, got, want)
		}
	}
	if _, err := os.Stat(old); err == nil {
		t.Error("old backup kept")
	}
	if _, err := os.Stat(fresh); err != nil {
		t.Error("recent backup removed")
	}
}

// A database made by phase 1 is copied, then migrated, without losing anything.
func TestMigratingPhaseOne(t *testing.T) {
	path := filepath.Join(t.TempDir(), "meetmate.db")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(schema1 + `INSERT INTO campuses (domain) VALUES ('du.ac.bd');
		INSERT INTO passes (email_hmac, campus_id, verified_until, banned_until) VALUES (x'01', 1, 2000000000, 2000000000);`); err != nil {
		t.Fatal(err)
	}
	db.Close()
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if rows(t, s, `PRAGMA user_version`) != 2 || rows(t, s, `SELECT count(*) FROM passes`) != 1 {
		t.Fatal("migration")
	}
	backups, _ := filepath.Glob(path + backupSuffix + "*")
	if len(backups) != 1 {
		t.Fatal("no backup", backups)
	}
	copyDB, _ := sql.Open("sqlite", backups[0])
	defer copyDB.Close()
	var n, version int
	copyDB.QueryRow(`SELECT count(*) FROM passes`).Scan(&n)
	copyDB.QueryRow(`PRAGMA user_version`).Scan(&version)
	if n != 1 || version != 0 {
		t.Fatal("backup is not the old database", n, version)
	}
	// A ban made before phase 2 has no record but still holds.
	if r, _ := s.Restriction(ctx, 1, time.Unix(1_900_000_000, 0)); r == nil || r.BanID != 0 {
		t.Fatal(r)
	}
	s.Close()
	again, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	again.Close()
	if backups, _ = filepath.Glob(path + backupSuffix + "*"); len(backups) != 1 {
		t.Fatal("backed up with nothing to migrate")
	}
}
