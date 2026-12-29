package store

import (
	"context"
	"database/sql"
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"time"

	_ "modernc.org/sqlite"
)

const schema = `
CREATE TABLE IF NOT EXISTS campuses (
  id     INTEGER PRIMARY KEY,
  domain TEXT NOT NULL UNIQUE,
  name   TEXT NOT NULL DEFAULT '',
  status TEXT NOT NULL DEFAULT 'new'
);
CREATE TABLE IF NOT EXISTS passes (
  id             INTEGER PRIMARY KEY AUTOINCREMENT,
  email_hmac     BLOB NOT NULL UNIQUE,
  campus_id      INTEGER NOT NULL REFERENCES campuses(id),
  verified_until INTEGER,
  banned_until   INTEGER
);
CREATE TABLE IF NOT EXISTS sessions (
  token_hash BLOB PRIMARY KEY,
  pass_id    INTEGER NOT NULL REFERENCES passes(id) ON DELETE CASCADE,
  expires_at INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS sessions_pass ON sessions(pass_id);
CREATE TABLE IF NOT EXISTS blocks (
  low_id  INTEGER NOT NULL REFERENCES passes(id) ON DELETE CASCADE,
  high_id INTEGER NOT NULL REFERENCES passes(id) ON DELETE CASCADE,
  PRIMARY KEY (low_id, high_id),
  CHECK (low_id < high_id)
);
CREATE INDEX IF NOT EXISTS blocks_high ON blocks(high_id);
CREATE TABLE IF NOT EXISTS reports (
  id          INTEGER PRIMARY KEY,
  reporter_id INTEGER REFERENCES passes(id) ON DELETE SET NULL,
  reported_id INTEGER REFERENCES passes(id) ON DELETE SET NULL,
  reason      TEXT NOT NULL,
  transcript  TEXT NOT NULL DEFAULT '',
  status      TEXT NOT NULL DEFAULT 'open',
  created_at  INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS reports_open ON reports(created_at) WHERE status = 'open';
`

type SQLite struct{ db *sql.DB }

// Open creates or opens the database file, in WAL mode with foreign keys on.
func Open(path string) (*SQLite, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, err
	}
	q := url.Values{}
	q.Add("_pragma", "journal_mode(WAL)")
	q.Add("_pragma", "foreign_keys(1)")
	q.Add("_pragma", "busy_timeout(5000)")
	db, err := sql.Open("sqlite", "file:"+(&url.URL{Path: filepath.ToSlash(path)}).EscapedPath()+"?"+q.Encode())
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	if _, err := db.Exec(schema); err != nil {
		db.Close()
		return nil, err
	}
	return &SQLite{db}, nil
}

func (s *SQLite) Close() error { return s.db.Close() }

func (s *SQLite) Campus(ctx context.Context, domain string) (Campus, error) {
	c := Campus{Domain: domain}
	err := s.db.QueryRowContext(ctx, `SELECT id, status FROM campuses WHERE domain = ?`, domain).Scan(&c.ID, &c.Status)
	if errors.Is(err, sql.ErrNoRows) {
		return c, ErrNotFound
	}
	return c, err
}

func (s *SQLite) EnsureCampus(ctx context.Context, domain string) (Campus, error) {
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO campuses (domain, status) VALUES (?, ?) ON CONFLICT(domain) DO NOTHING`, domain, CampusNew)
	if err != nil {
		return Campus{}, err
	}
	return s.Campus(ctx, domain)
}

func (s *SQLite) SavePass(ctx context.Context, emailHMAC []byte, campusID int64, until time.Time) (int64, error) {
	var id int64
	err := s.db.QueryRowContext(ctx, `
		INSERT INTO passes (email_hmac, campus_id, verified_until) VALUES (?, ?, ?)
		ON CONFLICT(email_hmac) DO UPDATE SET campus_id = excluded.campus_id, verified_until = excluded.verified_until
		RETURNING id`, emailHMAC, campusID, until.Unix()).Scan(&id)
	return id, err
}

func (s *SQLite) CreateSession(ctx context.Context, tokenHash []byte, passID int64, expires time.Time) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO sessions (token_hash, pass_id, expires_at) VALUES (?, ?, ?)`,
		tokenHash, passID, expires.Unix())
	return err
}

func (s *SQLite) SessionPass(ctx context.Context, tokenHash []byte, now time.Time) (Pass, error) {
	var p Pass
	var banned sql.NullInt64
	err := s.db.QueryRowContext(ctx, `
		SELECT p.id, p.campus_id, c.status, p.banned_until
		FROM sessions s JOIN passes p ON p.id = s.pass_id JOIN campuses c ON c.id = p.campus_id
		WHERE s.token_hash = ? AND s.expires_at > ? AND p.verified_until > ?`,
		tokenHash, now.Unix(), now.Unix()).Scan(&p.ID, &p.CampusID, &p.CampusStatus, &banned)
	if errors.Is(err, sql.ErrNoRows) {
		return p, ErrNotFound
	}
	if banned.Valid {
		p.BannedUntil = time.Unix(banned.Int64, 0)
	}
	return p, err
}

func (s *SQLite) Blocked(ctx context.Context, passID int64) ([]int64, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT high_id FROM blocks WHERE low_id = ?1
		UNION ALL SELECT low_id FROM blocks WHERE high_id = ?1`, passID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

func (s *SQLite) AddBlock(ctx context.Context, a, b int64) error {
	_, err := s.db.ExecContext(ctx, `INSERT OR IGNORE INTO blocks (low_id, high_id) VALUES (?, ?)`, min(a, b), max(a, b))
	return err
}

func (s *SQLite) DeleteData(ctx context.Context, passID int64, now time.Time) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, q := range []string{
		`DELETE FROM sessions WHERE pass_id = ?1`,
		`DELETE FROM blocks WHERE low_id = ?1 OR high_id = ?1`,
	} {
		if _, err := tx.ExecContext(ctx, q, passID); err != nil {
			return err
		}
	}
	if _, err := tx.ExecContext(ctx,
		`DELETE FROM passes WHERE id = ? AND (banned_until IS NULL OR banned_until <= ?)`, passID, now.Unix()); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE passes SET verified_until = NULL WHERE id = ?`, passID); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *SQLite) Cleanup(ctx context.Context, now time.Time) error {
	if _, err := s.db.ExecContext(ctx, `DELETE FROM sessions WHERE expires_at <= ?`, now.Unix()); err != nil {
		return err
	}
	_, err := s.db.ExecContext(ctx,
		`DELETE FROM passes WHERE verified_until IS NULL AND (banned_until IS NULL OR banned_until <= ?)`, now.Unix())
	return err
}
