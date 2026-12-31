package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log"
	"net/url"
	"os"
	"path/filepath"
	"time"

	_ "modernc.org/sqlite"
)

type SQLite struct {
	db   *sql.DB
	path string
}

// Open creates or opens the database file, in WAL mode with foreign keys on.
func Open(path string) (*SQLite, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, err
	}
	q := url.Values{}
	q.Add("_pragma", "journal_mode(WAL)")
	q.Add("_pragma", "foreign_keys(1)")
	q.Add("_pragma", "busy_timeout(5000)")
	q.Add("_pragma", "secure_delete(1)") // overwrite what is deleted
	db, err := sql.Open("sqlite", "file:"+(&url.URL{Path: filepath.ToSlash(path)}).EscapedPath()+"?"+q.Encode())
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	s := &SQLite{db, path}
	if err := s.migrate(time.Now()); err != nil {
		db.Close()
		return nil, fmt.Errorf("migration: %w", err)
	}
	return s, nil
}

const backupSuffix = ".backup-"

// migrate brings the schema up to date, copying an existing database first.
func (s *SQLite) migrate(now time.Time) error {
	var done, tables int
	if err := s.db.QueryRow(`PRAGMA user_version`).Scan(&done); err != nil {
		return err
	}
	if err := s.db.QueryRow(`SELECT count(*) FROM sqlite_master WHERE type = 'table'`).Scan(&tables); err != nil {
		return err
	}
	if done >= len(migrations) {
		return nil
	}
	if tables > 0 {
		// VACUUM INTO gives one consistent file, including what is still in the WAL.
		copyTo := fmt.Sprintf("%s%sv%d-%s", s.path, backupSuffix, done, now.Format("20060102-150405.000"))
		if _, err := s.db.Exec(`VACUUM INTO ?`, copyTo); err != nil {
			return fmt.Errorf("backup: %w", err)
		}
		log.Printf("database backed up to %s", copyTo)
	}
	for i := done; i < len(migrations); i++ {
		tx, err := s.db.Begin()
		if err != nil {
			return err
		}
		if _, err = tx.Exec(migrations[i]); err == nil {
			_, err = tx.Exec(fmt.Sprintf(`PRAGMA user_version = %d`, i+1))
		}
		if err != nil {
			tx.Rollback()
			return err
		}
		if err := tx.Commit(); err != nil {
			return err
		}
	}
	if tables > 0 && done < erasedSince {
		// Older versions left deleted text in the file's free pages.
		if _, err := s.db.Exec(`VACUUM`); err != nil {
			return fmt.Errorf("erase old deletions: %w", err)
		}
	}
	return s.emptyLog(context.Background())
}

// DailyBackup copies the database once a day, next to it. Cleanup removes the
// copies after KeepBackups, like the ones made before a migration.
func (s *SQLite) DailyBackup(ctx context.Context, now time.Time) error {
	path := s.path + backupSuffix + "daily-" + now.Format("20060102")
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		return err
	}
	part := path + ".part" // a copy cut short must not pass for a whole one
	os.Remove(part)
	if _, err := s.db.ExecContext(ctx, `VACUUM INTO ?`, part); err != nil {
		return err
	}
	if err := os.Chmod(part, 0o600); err != nil {
		return err
	}
	return os.Rename(part, path)
}

// emptyLog moves the write-ahead log into the database and truncates it: the log
// can still hold a page as it was before a deletion.
func (s *SQLite) emptyLog(ctx context.Context) error {
	_, err := s.db.ExecContext(ctx, `PRAGMA wal_checkpoint(TRUNCATE)`)
	return err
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
		ON CONFLICT(email_hmac) DO UPDATE SET campus_id = excluded.campus_id, verified_until = excluded.verified_until,
			kept_until = NULL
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
		SELECT p.id, p.campus_id, c.status, c.domain, p.banned_until
		FROM sessions s JOIN passes p ON p.id = s.pass_id JOIN campuses c ON c.id = p.campus_id
		WHERE s.token_hash = ? AND s.expires_at > ? AND p.verified_until > ?`,
		tokenHash, now.Unix(), now.Unix()).Scan(&p.ID, &p.CampusID, &p.CampusStatus, &p.CampusDomain, &banned)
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

// insertBlock records that by blocked other. Nothing is added if either side is
// gone altogether.
const insertBlock = `INSERT INTO blocks (low_id, high_id, by_low, by_high)
	SELECT min(?1, ?2), max(?1, ?2), ?1 < ?2, ?1 > ?2
	WHERE (SELECT count(*) FROM passes WHERE id IN (?1, ?2)) = 2
	ON CONFLICT(low_id, high_id) DO UPDATE SET
		by_low = max(by_low, excluded.by_low), by_high = max(by_high, excluded.by_high)`

func (s *SQLite) AddBlock(ctx context.Context, by, other int64) error {
	_, err := s.db.ExecContext(ctx, insertBlock, by, other)
	return err
}
