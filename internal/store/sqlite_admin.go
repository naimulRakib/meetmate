package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"
)

const queueColumns = `r.id, r.reason, r.created_at, coalesce(r.reported_id, 0),
	EXISTS (SELECT 1 FROM bans b WHERE b.pass_id = r.reported_id AND b.kind IN ('auto', 'hold')
		AND b.lifted_at IS NULL AND b.ends_at > ?1) AS suspended`

func scanItem(scan func(...any) error, more ...any) (QueueItem, error) {
	var q QueueItem
	var created int64
	err := scan(append([]any{&q.ID, &q.Reason, &created, &q.Pass, &q.Suspended}, more...)...)
	q.Created = time.Unix(created, 0)
	return q, err
}

// Queue: threats and under-18 first, then suspended passes, then oldest.
func (s *SQLite) Queue(ctx context.Context, now time.Time) ([]QueueItem, error) {
	return s.openReports(ctx, now, "")
}

// openReports lists open reports in queue order. where may narrow them; its
// arguments start at ?2.
func (s *SQLite) openReports(ctx context.Context, now time.Time, where string, args ...any) ([]QueueItem, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+queueColumns+` FROM reports r WHERE r.status = 'open' `+where+`
		ORDER BY r.urgent DESC, suspended DESC, r.created_at, r.id LIMIT 500`, append([]any{now.Unix()}, args...)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var list []QueueItem
	for rows.Next() {
		q, err := scanItem(rows.Scan)
		if err != nil {
			return nil, err
		}
		list = append(list, q)
	}
	return list, rows.Err()
}

func (s *SQLite) history(ctx context.Context, passID int64, now time.Time) ([]Action, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT kind, reason, created_at, ends_at, lifted_at IS NOT NULL, lifted_at IS NULL AND ends_at > ?2 FROM bans WHERE pass_id = ?1
		UNION ALL SELECT 'warning', reason, created_at, 0, 0, 0 FROM warnings WHERE pass_id = ?1
		ORDER BY 3 DESC`, passID, now.Unix())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var list []Action
	for rows.Next() {
		var a Action
		var created, ends int64
		if err := rows.Scan(&a.Kind, &a.Reason, &created, &ends, &a.Lifted, &a.Standing); err != nil {
			return nil, err
		}
		a.Created, a.Ends = time.Unix(created, 0), time.Unix(ends, 0)
		list = append(list, a)
	}
	return list, rows.Err()
}

func (s *SQLite) ReportByID(ctx context.Context, id int64, now time.Time) (ReportDetail, error) {
	var d ReportDetail
	var transcript string
	row := s.db.QueryRowContext(ctx, `SELECT `+queueColumns+`, r.status, r.note, r.transcript,
		coalesce(c.domain, ''), coalesce(p.banned_until, 0),
		(SELECT count(*) FROM reports o WHERE o.reported_id = r.reported_id AND o.id <> r.id)
		FROM reports r LEFT JOIN passes p ON p.id = r.reported_id LEFT JOIN campuses c ON c.id = p.campus_id
		WHERE r.id = ?2`, now.Unix(), id)
	var until int64
	q, err := scanItem(row.Scan, &d.Status, &d.Note, &transcript, &d.Campus, &until, &d.Earlier)
	if errors.Is(err, sql.ErrNoRows) {
		return d, ErrNotFound
	}
	if err != nil {
		return d, err
	}
	d.QueueItem = q
	if until > now.Unix() {
		d.BannedUntil = time.Unix(until, 0)
	}
	if err := json.Unmarshal([]byte(transcript), &d.Transcript); err != nil && transcript != "" {
		return d, err
	}
	if d.Pass == 0 {
		return d, nil
	}
	var holds int
	if err := s.db.QueryRowContext(ctx, `SELECT count(*) FROM bans WHERE pass_id = ? AND kind = 'hold'
		AND lifted_at IS NULL AND ends_at > ?`, d.Pass, now.Unix()).Scan(&holds); err != nil {
		return d, err
	}
	d.Held = holds > 0
	var room string
	if err := s.db.QueryRowContext(ctx, `SELECT room_id FROM reports WHERE id = ?`, id).Scan(&room); err != nil {
		return d, err
	}
	d.HoldReport = d.Held && d.Status == "open" && d.Reason == "under18" && room == ""
	if d.Others, err = s.openReports(ctx, now, `AND r.reported_id = ?2 AND r.id <> ?3`, d.Pass, id); err != nil {
		return d, err
	}
	d.History, err = s.history(ctx, d.Pass, now)
	return d, err
}

func audit(ctx context.Context, tx *sql.Tx, action, target, reason string, now time.Time) error {
	_, err := tx.ExecContext(ctx, `INSERT INTO audit (action, target, reason, created_at) VALUES (?, ?, ?, ?)`,
		action, target, reason, now.Unix())
	return err
}

func (s *SQLite) LogAudit(ctx context.Context, action, target, reason string, now time.Time) error {
	return s.tx(ctx, func(tx *sql.Tx) error { return audit(ctx, tx, action, target, reason, now) })
}

func outcome(ctx context.Context, tx *sql.Tx, passID int64, now time.Time) (Outcome, error) {
	o := Outcome{Pass: passID}
	var until sql.NullInt64
	err := tx.QueryRowContext(ctx, `SELECT banned_until FROM passes WHERE id = ?`, passID).Scan(&until)
	if errors.Is(err, sql.ErrNoRows) {
		return o, nil
	}
	if until.Int64 > now.Unix() {
		o.BannedUntil = time.Unix(until.Int64, 0)
	}
	return o, err
}

var banLength = map[string]time.Duration{Ban24h: 24 * time.Hour, Ban7d: 7 * 24 * time.Hour, Ban30d: 30 * 24 * time.Hour}

// Decide applies an admin's step to one report. It never closes another report:
// the admin has not read it. A ban replaces an automatic suspension and never
// shortens a ban already given. An under-18 hold ends only by Release, or turns
// into a permanent ban on the report the system opened for it.
func (s *SQLite) Decide(ctx context.Context, reportID int64, step, reason string, now time.Time) (o Outcome, err error) {
	err = s.tx(ctx, func(tx *sql.Tx) error {
		var pass int64
		var why, room, status string
		err := tx.QueryRowContext(ctx, `SELECT coalesce(reported_id, 0), reason, room_id, status FROM reports WHERE id = ?`,
			reportID).Scan(&pass, &why, &room, &status)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if pass == 0 && step != Dismiss && step != CloseOnly {
			return errors.New("that pass no longer exists; only dismiss is possible")
		}
		isHeld, err := held(ctx, tx, pass, now)
		if err != nil {
			return err
		}
		// The system opens a report with no room for a hold. It stays open for as
		// long as the hold is undecided.
		if isHeld && status == "open" && why == "under18" && room == "" && step != Release && step != BanAlways {
			return ErrHeld
		}
		closeAs := func(status string) error {
			_, err := tx.ExecContext(ctx, `UPDATE reports SET status = ?, resolved_at = ? WHERE id = ? AND status = 'open'`,
				status, now.Unix(), reportID)
			return err
		}
		// liftAuto ends an automatic suspension once nothing about the pass is
		// left to look at.
		liftAuto := func() error {
			open, err := count(ctx, tx, `SELECT count(*) FROM reports WHERE reported_id = ? AND status = 'open'`, pass)
			if err != nil || open > 0 {
				return err
			}
			return lift(ctx, tx, pass, now, "auto")
		}
		switch step {
		case Dismiss:
			if err := closeAs("dismissed"); err != nil {
				return err
			}
			if err := liftAuto(); err != nil {
				return err
			}
		case CloseOnly:
			if err := closeAs("closed"); err != nil {
				return err
			}
		case Warn:
			if _, err := tx.ExecContext(ctx, `INSERT INTO warnings (pass_id, reason, created_at) VALUES (?, ?, ?)`,
				pass, why, now.Unix()); err != nil {
				return err
			}
			if err := closeAs("actioned"); err != nil {
				return err
			}
			if err := liftAuto(); err != nil {
				return err
			}
		case Ban24h, Ban7d, Ban30d, BanAlways:
			kinds := []string{"auto"}
			if step == BanAlways && why == "under18" && room == "" {
				kinds = append(kinds, "hold")
			}
			if err := lift(ctx, tx, pass, now, kinds...); err != nil {
				return err
			}
			ends := Forever
			if d, ok := banLength[step]; ok {
				ends = now.Add(d)
			}
			if err := addBan(ctx, tx, pass, "ban", why, ends, now); err != nil {
				return err
			}
			if err := closeAs("actioned"); err != nil {
				return err
			}
		case Lift:
			if err := lift(ctx, tx, pass, now, "ban", "auto"); err != nil {
				return err
			}
		case Release:
			if !isHeld {
				return errors.New("there is no under-18 hold to end")
			}
			if err := release(ctx, tx, pass, now); err != nil {
				return err
			}
			// The hold's own report is answered; any other stays to be read.
			if _, err := tx.ExecContext(ctx, `UPDATE reports SET status = 'actioned', resolved_at = ?
				WHERE reported_id = ? AND reason = 'under18' AND room_id = '' AND status = 'open'`, now.Unix(), pass); err != nil {
				return err
			}
		default:
			return fmt.Errorf("unknown step %q", step)
		}
		if o, err = outcome(ctx, tx, pass, now); err != nil {
			return err
		}
		return audit(ctx, tx, step, fmt.Sprintf("report %d, pass %d", reportID, pass), reason, now)
	})
	return o, err
}

// release ends an under-18 hold and forgets the strikes behind it.
func release(ctx context.Context, tx *sql.Tx, passID int64, now time.Time) error {
	if _, err := tx.ExecContext(ctx, `DELETE FROM events WHERE pass_id = ? AND kind = 'under18'`, passID); err != nil {
		return err
	}
	return lift(ctx, tx, passID, now, "hold")
}

// Appeals lists the open ones, oldest first.
func (s *SQLite) Appeals(ctx context.Context) ([]AppealItem, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT a.id, b.pass_id, a.text, a.created_at, b.kind, b.reason, b.created_at, b.ends_at
		FROM appeals a JOIN bans b ON b.id = a.ban_id WHERE a.status = 'open' ORDER BY a.created_at, a.id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var list []AppealItem
	for rows.Next() {
		var a AppealItem
		var created, from, ends int64
		if err := rows.Scan(&a.ID, &a.Pass, &a.Text, &created, &a.Ban.Kind, &a.Ban.Reason, &from, &ends); err != nil {
			return nil, err
		}
		a.Created, a.Ban.Created, a.Ban.Ends = time.Unix(created, 0), time.Unix(from, 0), time.Unix(ends, 0)
		list = append(list, a)
	}
	return list, rows.Err()
}

func (s *SQLite) DecideAppeal(ctx context.Context, id int64, accept bool, reason string, now time.Time) (o Outcome, err error) {
	err = s.tx(ctx, func(tx *sql.Tx) error {
		var pass int64
		var kind string
		err := tx.QueryRowContext(ctx, `SELECT b.pass_id, b.kind FROM appeals a JOIN bans b ON b.id = a.ban_id
			WHERE a.id = ? AND a.status = 'open'`, id).Scan(&pass, &kind)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		status := "rejected"
		if accept {
			status = "accepted"
			if kind == "hold" {
				if err := release(ctx, tx, pass, now); err != nil {
					return err
				}
				// Its report is answered too.
				if _, err := tx.ExecContext(ctx, `UPDATE reports SET status = 'actioned', resolved_at = ?
					WHERE reported_id = ? AND reason = 'under18' AND room_id = '' AND status = 'open'`, now.Unix(), pass); err != nil {
					return err
				}
			}
			if err := lift(ctx, tx, pass, now, "ban", "auto"); err != nil {
				return err
			}
		}
		if _, err := tx.ExecContext(ctx, `UPDATE appeals SET status = ?, resolved_at = ? WHERE id = ?`, status, now.Unix(), id); err != nil {
			return err
		}
		if o, err = outcome(ctx, tx, pass, now); err != nil {
			return err
		}
		return audit(ctx, tx, "appeal "+status, fmt.Sprintf("appeal %d, pass %d", id, pass), reason, now)
	})
	return o, err
}

func (s *SQLite) Campuses(ctx context.Context) ([]CampusRow, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT c.id, c.domain, c.status,
		(SELECT count(*) FROM passes p WHERE p.campus_id = c.id AND p.verified_until IS NOT NULL)
		FROM campuses c ORDER BY c.status = 'new' DESC, c.domain`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var list []CampusRow
	for rows.Next() {
		var c CampusRow
		if err := rows.Scan(&c.ID, &c.Domain, &c.Status, &c.Passes); err != nil {
			return nil, err
		}
		list = append(list, c)
	}
	return list, rows.Err()
}

func (s *SQLite) SetCampus(ctx context.Context, id int64, status, reason string, now time.Time) (passes []int64, err error) {
	if status != CampusOK && status != CampusBlocked {
		return nil, fmt.Errorf("unknown status %q", status)
	}
	err = s.tx(ctx, func(tx *sql.Tx) error {
		var domain string
		err := tx.QueryRowContext(ctx, `UPDATE campuses SET status = ? WHERE id = ? RETURNING domain`, status, id).Scan(&domain)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if status == CampusBlocked {
			rows, err := tx.QueryContext(ctx, `SELECT id FROM passes WHERE campus_id = ?`, id)
			if err != nil {
				return err
			}
			defer rows.Close()
			for rows.Next() {
				var p int64
				if err := rows.Scan(&p); err != nil {
					return err
				}
				passes = append(passes, p)
			}
			if err := rows.Err(); err != nil {
				return err
			}
			rows.Close()
			if _, err := tx.ExecContext(ctx, `DELETE FROM sessions WHERE pass_id IN (SELECT id FROM passes WHERE campus_id = ?)`, id); err != nil {
				return err
			}
		}
		return audit(ctx, tx, "campus "+status, domain, reason, now)
	})
	return passes, err
}

// WaitStat names the daily bucket for someone matched after this many seconds.
func WaitStat(seconds int) string { return "wait:" + strconv.Itoa(min(max(seconds, 0), 600)) }

func (s *SQLite) Stats(ctx context.Context, days int) ([]DayStats, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT day, name, value FROM stats
		WHERE day IN (SELECT DISTINCT day FROM stats ORDER BY day DESC LIMIT ?) ORDER BY day DESC`, days)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var list []DayStats
	waits := map[int]int{}
	finish := func() {
		if len(list) == 0 {
			return
		}
		list[len(list)-1].MedianMatchSeconds = median(waits)
		waits = map[int]int{}
	}
	for rows.Next() {
		var day, name string
		var value int
		if err := rows.Scan(&day, &name, &value); err != nil {
			return nil, err
		}
		if len(list) == 0 || list[len(list)-1].Day != day {
			finish()
			list = append(list, DayStats{Day: day})
		}
		d := &list[len(list)-1]
		switch {
		case name == "verified":
			d.Verified = value
		case name == "chats":
			d.Chats = value
		case name == "reports":
			d.Reports = value
		case strings.HasPrefix(name, "wait:"):
			sec, _ := strconv.Atoi(name[5:])
			waits[sec] += value
		}
	}
	finish()
	return list, rows.Err()
}

// median of a histogram of whole seconds, or -1 when it is empty.
func median(counts map[int]int) int {
	total, keys := 0, make([]int, 0, len(counts))
	for k, n := range counts {
		total += n
		keys = append(keys, k)
	}
	sort.Ints(keys)
	seen := 0
	for _, k := range keys {
		if seen += counts[k]; seen*2 >= total {
			return k
		}
	}
	return -1
}

func (s *SQLite) Audit(ctx context.Context, limit int) ([]AuditEntry, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT action, target, reason, created_at FROM audit ORDER BY id DESC LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var list []AuditEntry
	for rows.Next() {
		var a AuditEntry
		var created int64
		if err := rows.Scan(&a.Action, &a.Target, &a.Reason, &created); err != nil {
			return nil, err
		}
		a.Created = time.Unix(created, 0)
		list = append(list, a)
	}
	return list, rows.Err()
}
