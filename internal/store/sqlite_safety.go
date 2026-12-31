package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// tx runs f in a transaction.
func (s *SQLite) tx(ctx context.Context, f func(*sql.Tx) error) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := f(tx); err != nil {
		return err
	}
	return tx.Commit()
}

// run executes statements that share their arguments.
func run(ctx context.Context, tx *sql.Tx, args []any, queries ...string) error {
	for _, q := range queries {
		if _, err := tx.ExecContext(ctx, q, args...); err != nil {
			return err
		}
	}
	return nil
}

func count(ctx context.Context, tx *sql.Tx, query string, args ...any) (n int, err error) {
	err = tx.QueryRowContext(ctx, query, args...).Scan(&n)
	return n, err
}

// enforce copies the latest end of the standing bans onto the pass.
func enforce(ctx context.Context, tx *sql.Tx, passID int64, now time.Time) error {
	_, err := tx.ExecContext(ctx, `UPDATE passes SET banned_until =
		(SELECT max(ends_at) FROM bans WHERE pass_id = ?1 AND lifted_at IS NULL AND ends_at > ?2)
		WHERE id = ?1`, passID, now.Unix())
	return err
}

func addBan(ctx context.Context, tx *sql.Tx, passID int64, kind, reason string, ends, now time.Time) error {
	_, err := tx.ExecContext(ctx, `INSERT INTO bans (pass_id, kind, reason, created_at, ends_at) VALUES (?, ?, ?, ?, ?)`,
		passID, kind, reason, now.Unix(), ends.Unix())
	if err != nil {
		return err
	}
	return enforce(ctx, tx, passID, now)
}

// lift ends the standing bans of the given kinds.
func lift(ctx context.Context, tx *sql.Tx, passID int64, now time.Time, kinds ...string) error {
	for _, kind := range kinds {
		if _, err := tx.ExecContext(ctx, `UPDATE bans SET lifted_at = ?2
			WHERE pass_id = ?1 AND kind = ?3 AND lifted_at IS NULL AND ends_at > ?2`, passID, now.Unix(), kind); err != nil {
			return err
		}
	}
	return enforce(ctx, tx, passID, now)
}

// held reports whether an under-18 hold stands.
func held(ctx context.Context, tx *sql.Tx, passID int64, now time.Time) (bool, error) {
	n, err := count(ctx, tx, `SELECT count(*) FROM bans WHERE pass_id = ? AND kind = 'hold' AND lifted_at IS NULL AND ends_at > ?`,
		passID, now.Unix())
	return n > 0, err
}

func banned(ctx context.Context, tx *sql.Tx, passID int64, now time.Time) (bool, error) {
	n, err := count(ctx, tx, `SELECT count(*) FROM passes WHERE id = ? AND banned_until > ?`, passID, now.Unix())
	return n > 0, err
}

func nullID(id int64) any {
	if id == 0 {
		return nil
	}
	return id
}

func (s *SQLite) CreateReport(ctx context.Context, r NewReport, now time.Time) (suspended time.Time, err error) {
	transcript, err := json.Marshal(r.Transcript)
	if err != nil {
		return suspended, err
	}
	err = s.tx(ctx, func(tx *sql.Tx) error {
		n, err := count(ctx, tx, `SELECT count(*) FROM reports WHERE reporter_id = ? AND created_at > ?`,
			r.Reporter, now.Add(-24*time.Hour).Unix())
		if err != nil {
			return err
		}
		if n >= ReportsPerDay {
			return ErrReportLimit
		}
		// The reported pass may have deleted itself since the chat.
		if n, err = count(ctx, tx, `SELECT count(*) FROM passes WHERE id = ?`, r.Reported); err != nil {
			return err
		}
		if n == 0 {
			r.Reported = 0
		}
		_, err = tx.ExecContext(ctx, `INSERT INTO reports
			(reporter_id, reported_id, reason, note, transcript, room_id, urgent, status, created_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, 'open', ?)`,
			r.Reporter, nullID(r.Reported), r.Reason, r.Note, string(transcript), r.Room, Urgent(r.Reason), now.Unix())
		if err != nil {
			if strings.Contains(err.Error(), "UNIQUE") {
				return ErrAlreadyReported
			}
			return err
		}
		if r.Reported == 0 {
			return nil
		}
		if _, err = tx.ExecContext(ctx, insertBlock, r.Reporter, r.Reported); err != nil {
			return err
		}

		// Different people, lately, and only since an admin last let them go.
		reporters, err := count(ctx, tx, `SELECT count(DISTINCT reporter_id) FROM reports
			WHERE reported_id = ?1 AND status <> 'dismissed' AND created_at > ?2
			AND created_at > coalesce((SELECT max(lifted_at) FROM bans WHERE pass_id = ?1), 0)`,
			r.Reported, now.Add(-ReportWindow).Unix())
		if err != nil || reporters < ReportersToStop {
			return err
		}
		if already, err := banned(ctx, tx, r.Reported, now); err != nil || already {
			return err
		}
		suspended = now.Add(AutoSuspension)
		return addBan(ctx, tx, r.Reported, "auto", "reports", suspended, now)
	})
	if err != nil {
		suspended = time.Time{}
	}
	return suspended, err
}

func (s *SQLite) Underage(ctx context.Context, passID int64, now time.Time) (held bool, err error) {
	err = s.tx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `INSERT INTO events (pass_id, kind, created_at) VALUES (?, 'under18', ?)`,
			passID, now.Unix()); err != nil {
			return err
		}
		n, err := count(ctx, tx, `SELECT count(*) FROM events WHERE pass_id = ? AND kind = 'under18'`, passID)
		if err != nil || n < 2 {
			return err
		}
		held = true
		n, err = count(ctx, tx, `SELECT count(*) FROM bans WHERE pass_id = ? AND kind = 'hold' AND lifted_at IS NULL`, passID)
		if err != nil || n > 0 {
			return err
		}
		// A report with no reporter and no text puts it in the admin queue.
		if _, err := tx.ExecContext(ctx, `INSERT INTO reports (reported_id, reason, transcript, urgent, status, created_at)
			VALUES (?, 'under18', '[]', 1, 'open', ?)`, passID, now.Unix()); err != nil {
			return err
		}
		return addBan(ctx, tx, passID, "hold", "under18", Forever, now)
	})
	return held && err == nil, err
}

func (s *SQLite) Restriction(ctx context.Context, passID int64, now time.Time) (*Restriction, error) {
	var until sql.NullInt64
	err := s.db.QueryRowContext(ctx, `SELECT banned_until FROM passes WHERE id = ?`, passID).Scan(&until)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && until.Int64 <= now.Unix()) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	r := &Restriction{Kind: "ban", Reason: "other", Until: time.Unix(until.Int64, 0)}
	err = s.db.QueryRowContext(ctx, `
		SELECT b.id, b.kind, b.reason, coalesce(a.status, '') FROM bans b LEFT JOIN appeals a ON a.ban_id = b.id
		WHERE b.pass_id = ? AND b.lifted_at IS NULL AND b.ends_at > ? ORDER BY b.ends_at DESC, b.id DESC LIMIT 1`,
		passID, now.Unix()).Scan(&r.BanID, &r.Kind, &r.Reason, &r.Appeal)
	if errors.Is(err, sql.ErrNoRows) {
		return r, nil
	}
	return r, err
}

func (s *SQLite) Appeal(ctx context.Context, passID int64, text string, now time.Time) error {
	r, err := s.Restriction(ctx, passID, now)
	if err != nil {
		return err
	}
	if r == nil || r.BanID == 0 || r.Appeal != "" {
		return ErrNoAppeal
	}
	_, err = s.db.ExecContext(ctx, `INSERT INTO appeals (ban_id, text, created_at) VALUES (?, ?, ?)`, r.BanID, text, now.Unix())
	return err
}

func (s *SQLite) Warning(ctx context.Context, passID int64) (reason string, err error) {
	err = s.db.QueryRowContext(ctx, `SELECT reason FROM warnings WHERE pass_id = ? AND seen_at IS NULL ORDER BY id DESC LIMIT 1`,
		passID).Scan(&reason)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return reason, err
}

func (s *SQLite) SeeWarning(ctx context.Context, passID int64, now time.Time) error {
	_, err := s.db.ExecContext(ctx, `UPDATE warnings SET seen_at = ? WHERE pass_id = ? AND seen_at IS NULL`, now.Unix(), passID)
	return err
}

func (s *SQLite) AddStat(ctx context.Context, day, name string, n int) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO stats (day, name, value) VALUES (?, ?, ?)
		ON CONFLICT(day, name) DO UPDATE SET value = value + excluded.value`, day, name, n)
	return err
}

// hasHistory is what makes a deleted pass worth remembering: a block someone
// else made against it, an under-18 statement, a warning or a ban.
const hasHistory = `(EXISTS (SELECT 1 FROM warnings w WHERE w.pass_id = passes.id)
	OR EXISTS (SELECT 1 FROM events e WHERE e.pass_id = passes.id)
	OR EXISTS (SELECT 1 FROM bans b WHERE b.pass_id = passes.id)
	OR EXISTS (SELECT 1 FROM blocks k WHERE (k.low_id = passes.id AND k.by_high) OR (k.high_id = passes.id AND k.by_low)))`

func (s *SQLite) DeleteData(ctx context.Context, passID int64, now time.Time) error {
	return s.tx(ctx, func(tx *sql.Tx) error {
		id := []any{passID}
		if err := run(ctx, tx, id,
			`DELETE FROM sessions WHERE pass_id = ?1`,
			`DELETE FROM pairs WHERE low_id = ?1 OR high_id = ?1`,
			// Their own blocks go; a block the other side also made stays theirs.
			`UPDATE blocks SET by_low = 0 WHERE low_id = ?1`,
			`UPDATE blocks SET by_high = 0 WHERE high_id = ?1`,
			`DELETE FROM blocks WHERE NOT by_low AND NOT by_high AND (low_id = ?1 OR high_id = ?1)`,
			`UPDATE reports SET reporter_id = NULL WHERE reporter_id = ?1`,
		); err != nil {
			return err
		}
		active, err := banned(ctx, tx, passID, now)
		if err != nil {
			return err
		}
		if !active {
			// A running ban keeps its appeal and the reports behind it. Otherwise
			// their words go, and only the fact of an appeal stays with its ban.
			if err := run(ctx, tx, id,
				`UPDATE appeals SET text = '', status = CASE status WHEN 'open' THEN 'rejected' ELSE status END
					WHERE ban_id IN (SELECT id FROM bans WHERE pass_id = ?1)`,
				`DELETE FROM reports WHERE reported_id = ?1 AND status <> 'open'`,
			); err != nil {
				return err
			}
		}
		// Not gone yet, even with no history: the other side of the last chat may
		// be about to block or report. ForgetDeleted finishes this.
		return run(ctx, tx, []any{passID, now.Add(KeepHistory).Unix()},
			`UPDATE passes SET verified_until = NULL, kept_until = ?2 WHERE id = ?1`)
	})
}

// forgetDeleted removes what is left of a deleted pass once no ban or report
// holds it, and its year is over, or there is nothing to remember and the grace
// has passed. kept_until is always KeepHistory after the deletion.
func forgetDeleted(ctx context.Context, tx *sql.Tx, now time.Time) error {
	return run(ctx, tx, []any{now.Unix(), now.Add(KeepHistory - DeleteGrace).Unix()},
		`DELETE FROM passes WHERE verified_until IS NULL AND (banned_until IS NULL OR banned_until <= ?1)
			AND NOT EXISTS (SELECT 1 FROM reports r WHERE r.reported_id = passes.id AND r.status = 'open')
			AND (coalesce(kept_until, 0) <= ?1 OR (kept_until <= ?2 AND NOT `+hasHistory+`))`)
}

func (s *SQLite) ForgetDeleted(ctx context.Context, now time.Time) error {
	if err := s.tx(ctx, func(tx *sql.Tx) error { return forgetDeleted(ctx, tx, now) }); err != nil {
		return err
	}
	return s.emptyLog(ctx)
}

func (s *SQLite) Cleanup(ctx context.Context, now time.Time) error {
	old := now.Add(-KeepReports).Unix()
	year := now.Add(-KeepAudit).Unix()
	err := s.tx(ctx, func(tx *sql.Tx) error {
		for _, step := range []struct {
			query  string
			before int64
		}{
			{`DELETE FROM sessions WHERE expires_at <= ?`, now.Unix()},
			{`DELETE FROM pairs WHERE last_at <= ?`, now.Add(-KeepPairs).Unix()},
			// An undecided under-18 hold keeps its report: it has no text, and
			// without it nobody would ever look.
			{`DELETE FROM reports WHERE created_at <= ? AND NOT (status = 'open' AND reason = 'under18' AND room_id = ''
				AND EXISTS (SELECT 1 FROM bans b WHERE b.pass_id = reports.reported_id AND b.kind = 'hold' AND b.lifted_at IS NULL))`, old},
			// The row stays with its ban, so nobody gets a second appeal; the words go.
			{`UPDATE appeals SET text = '' WHERE created_at <= ? AND status <> 'open'`, old},
			{`DELETE FROM audit WHERE created_at <= ?`, year},
			{`DELETE FROM events WHERE created_at <= ?`, year},
			{`DELETE FROM warnings WHERE created_at <= ?`, year},
			{`DELETE FROM bans WHERE min(ends_at, coalesce(lifted_at, ends_at)) <= ?`, year},
		} {
			if _, err := tx.ExecContext(ctx, step.query, step.before); err != nil {
				return err
			}
		}
		return forgetDeleted(ctx, tx, now)
	})
	if err != nil {
		return err
	}
	if err := s.emptyLog(ctx); err != nil {
		return err
	}
	// Backups hold the same data, so they do not live for ever either.
	files, _ := os.ReadDir(filepath.Dir(s.path))
	for _, f := range files {
		if !strings.HasPrefix(f.Name(), filepath.Base(s.path)+backupSuffix) {
			continue
		}
		if info, err := f.Info(); err == nil && now.Sub(info.ModTime()) >= KeepBackups {
			os.Remove(filepath.Join(filepath.Dir(s.path), f.Name()))
		}
	}
	return nil
}
