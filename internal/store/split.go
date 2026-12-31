package store

import (
	"context"
	"errors"
	"fmt"
	"os"
)

// SplitInto writes the part of this database for which keep says yes to a new
// file at path. The people left out never meet the others again, so blocks and
// open links between the two groups are not needed. This database is not
// changed. Only one part may be first: it keeps the totals, the audit log and
// the reports about people who have since been deleted.
func (s *SQLite) SplitInto(ctx context.Context, path string, first bool, keep func(emailHMAC []byte) bool) (kept int, err error) {
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		return 0, fmt.Errorf("%s already exists", path)
	}
	if _, err := s.db.ExecContext(ctx, `VACUUM INTO ?`, path); err != nil {
		return 0, err
	}
	defer func() {
		if err != nil {
			os.Remove(path)
		}
	}()
	part, err := Open(path)
	if err != nil {
		return 0, err
	}
	defer part.Close()

	rows, err := part.db.QueryContext(ctx, `SELECT id, email_hmac FROM passes`)
	if err != nil {
		return 0, err
	}
	var leave []int64
	for rows.Next() {
		var id int64
		var key []byte
		if err := rows.Scan(&id, &key); err != nil {
			rows.Close()
			return 0, err
		}
		if keep(key) {
			kept++
		} else {
			leave = append(leave, id)
		}
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil {
		return 0, err
	}
	tx, err := part.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	if !first {
		if _, err := tx.ExecContext(ctx, `DELETE FROM reports WHERE reported_id IS NULL; DELETE FROM stats; DELETE FROM audit`); err != nil {
			return 0, err
		}
	}
	for _, id := range leave {
		// A report goes where the reported person goes; bans, warnings, sessions and
		// blocks follow their pass.
		if _, err := tx.ExecContext(ctx, `DELETE FROM reports WHERE reported_id = ?`, id); err != nil {
			return 0, err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM passes WHERE id = ?`, id); err != nil {
			return 0, err
		}
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	// Rewritten, so nothing of the others stays in this file.
	if _, err := part.db.ExecContext(ctx, `VACUUM`); err != nil {
		return 0, err
	}
	return kept, part.emptyLog(ctx)
}
