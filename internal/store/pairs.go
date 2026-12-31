package store

import (
	"context"
	"database/sql"
	"errors"
	"math/rand/v2"
	"time"
)

const (
	// KeepPairs is how long two people stay findable after their last chat.
	KeepPairs = 90 * 24 * time.Hour
	MaxPairs  = 20 // for each person; the oldest makes room
)

// Pair is someone a person agreed to talk to again.
type Pair struct {
	ID     int64
	Other  int64
	LastAt time.Time
}

type PairStore interface {
	// KeepPair saves that two people want to talk again, or that they just did.
	// It returns 0 when one of them blocked the other or is gone.
	KeepPair(ctx context.Context, a, b int64, now time.Time) (id int64, err error)
	// Pairs lists them, the latest first.
	Pairs(ctx context.Context, passID int64) ([]Pair, error)
	// DropPair ends one, for both sides.
	DropPair(ctx context.Context, passID, id int64) error
}

func (s *SQLite) KeepPair(ctx context.Context, a, b int64, now time.Time) (id int64, err error) {
	low, high := min(a, b), max(a, b)
	err = s.tx(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `INSERT INTO pairs (id, low_id, high_id, last_at) SELECT ?1, ?2, ?3, ?4
			WHERE (SELECT count(*) FROM passes WHERE id IN (?2, ?3) AND verified_until IS NOT NULL) = 2
			AND NOT EXISTS (SELECT 1 FROM blocks WHERE low_id = ?2 AND high_id = ?3)
			ON CONFLICT(low_id, high_id) DO UPDATE SET last_at = excluded.last_at`,
			rand.Int64N(1<<31-1)+1, low, high, now.Unix())
		if err != nil {
			return err
		}
		err = tx.QueryRowContext(ctx, `SELECT id FROM pairs WHERE low_id = ? AND high_id = ?`, low, high).Scan(&id)
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		for _, p := range []int64{a, b} {
			if _, err := tx.ExecContext(ctx, `DELETE FROM pairs WHERE id IN (SELECT id FROM pairs
				WHERE ?1 IN (low_id, high_id) AND id <> ?3 ORDER BY last_at DESC, id LIMIT -1 OFFSET ?2)`, p, MaxPairs-1, id); err != nil {
				return err
			}
		}
		return nil
	})
	return id, err
}

func (s *SQLite) Pairs(ctx context.Context, passID int64) ([]Pair, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, high_id, last_at FROM pairs WHERE low_id = ?1
		UNION ALL SELECT id, low_id, last_at FROM pairs WHERE high_id = ?1 ORDER BY 3 DESC, 1`, passID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var list []Pair
	for rows.Next() {
		var p Pair
		var at int64
		if err := rows.Scan(&p.ID, &p.Other, &at); err != nil {
			return nil, err
		}
		p.LastAt = time.Unix(at, 0)
		list = append(list, p)
	}
	return list, rows.Err()
}

func (s *SQLite) DropPair(ctx context.Context, passID, id int64) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM pairs WHERE id = ?1 AND ?2 IN (low_id, high_id)`, id, passID)
	return err
}
