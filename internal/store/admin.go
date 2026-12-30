package store

import (
	"context"
	"errors"
	"time"
)

type QueueItem struct {
	ID        int64
	Reason    string
	Created   time.Time
	Suspended bool // the reported pass is suspended and waits for a decision
	Pass      int64
}

// Action is one past decision about a pass.
type Action struct {
	Kind, Reason     string // Kind: "warning", "ban", "auto" or "hold"
	Created, Ends    time.Time
	Lifted, Standing bool
}

type ReportDetail struct {
	QueueItem
	Status      string
	Note        string
	Transcript  []Line
	Campus      string
	Earlier     int // other reports about the same pass
	History     []Action
	BannedUntil time.Time   // zero when not banned
	Others      []QueueItem // other open reports about the same pass
	Held        bool        // an under-18 hold stands
	HoldReport  bool        // this report is the one the system opened for it
}

type AppealItem struct {
	ID      int64
	Pass    int64
	Text    string
	Created time.Time
	Ban     Action
}

type CampusRow struct {
	ID     int64
	Domain string
	Status string
	Passes int
}

type DayStats struct {
	Day                      string
	Verified, Chats, Reports int
	MedianMatchSeconds       int // -1 when there was no match
}

type AuditEntry struct {
	Action, Target, Reason string
	Created                time.Time
}

// Steps an admin can take on a report.
const (
	Dismiss   = "dismiss"
	Warn      = "warn"
	Ban24h    = "ban24h"
	Ban7d     = "ban7d"
	Ban30d    = "ban30d"
	BanAlways = "permanent"
	Lift      = "lift"
	CloseOnly = "close"   // dealt with already; nothing changes
	Release   = "release" // end an under-18 hold, and only that way
)

// ErrHeld refuses a step that would leave a held pass with nothing to review.
var ErrHeld = errors.New("an under-18 hold needs its own decision: end the hold, or ban permanently")

// Outcome says what the running server must do after a decision.
type Outcome struct {
	Pass        int64
	BannedUntil time.Time // zero: not banned
}

// Admin is used only by the admin server. Every change writes the audit log.
type Admin interface {
	Queue(ctx context.Context, now time.Time) ([]QueueItem, error)
	ReportByID(ctx context.Context, id int64, now time.Time) (ReportDetail, error)
	Decide(ctx context.Context, reportID int64, step, reason string, now time.Time) (Outcome, error)
	Appeals(ctx context.Context) ([]AppealItem, error)
	DecideAppeal(ctx context.Context, id int64, accept bool, reason string, now time.Time) (Outcome, error)
	Campuses(ctx context.Context) ([]CampusRow, error)
	// SetCampus sets "ok" or "blocked". Blocking ends its sessions and returns
	// the passes to disconnect.
	SetCampus(ctx context.Context, id int64, status, reason string, now time.Time) ([]int64, error)
	Stats(ctx context.Context, days int) ([]DayStats, error)
	Audit(ctx context.Context, limit int) ([]AuditEntry, error)
	LogAudit(ctx context.Context, action, target, reason string, now time.Time) error
}
