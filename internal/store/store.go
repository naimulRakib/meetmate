// Package store is the only place that talks to the database. Another backend
// (PostgreSQL) only has to implement Store.
package store

import (
	"context"
	"errors"
	"time"
)

var ErrNotFound = errors.New("not found")

const (
	CampusNew     = "new"
	CampusBlocked = "blocked"
	CampusOK      = "ok"
)

type Campus struct {
	ID     int64
	Domain string
	Status string
}

type Pass struct {
	ID           int64
	CampusID     int64
	CampusStatus string
	CampusDomain string
	BannedUntil  time.Time // zero when not banned
}

// Banned reports whether a ban is active at now.
func (p Pass) Banned(now time.Time) bool { return p.BannedUntil.After(now) }

type Store interface {
	// Campus looks a campus up without creating it.
	Campus(ctx context.Context, domain string) (Campus, error)
	// EnsureCampus returns the campus, saving an unknown one with status "new".
	EnsureCampus(ctx context.Context, domain string) (Campus, error)
	// SavePass creates the pass for an email key, or renews it. A ban survives.
	SavePass(ctx context.Context, emailHMAC []byte, campusID int64, verifiedUntil time.Time) (int64, error)
	CreateSession(ctx context.Context, tokenHash []byte, passID int64, expires time.Time) error
	// SessionPass returns the pass behind an unexpired session.
	SessionPass(ctx context.Context, tokenHash []byte, now time.Time) (Pass, error)
	// Blocked lists every pass blocked by, or blocking, passID.
	Blocked(ctx context.Context, passID int64) ([]int64, error)
	AddBlock(ctx context.Context, by, other int64) error
	// DeleteData removes sessions and the blocks this pass made. Blocks others made
	// against it, its under-18 statements, warnings and bans stay with the email key
	// and campus for KeepHistory, and come back if the address verifies again. An
	// active ban or an open report keeps the pass until it is over. With none of
	// these, ForgetDeleted removes the pass after DeleteGrace.
	DeleteData(ctx context.Context, passID int64, now time.Time) error
	// ForgetDeleted removes deleted passes that nothing holds any more.
	ForgetDeleted(ctx context.Context, now time.Time) error
	// Cleanup applies the retention rules.
	Cleanup(ctx context.Context, now time.Time) error
	Close() error

	PairStore
	Safety
	Admin
}
