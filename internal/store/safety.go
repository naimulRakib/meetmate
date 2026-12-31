package store

import (
	"context"
	"errors"
	"time"
)

var (
	ErrReportLimit     = errors.New("too many reports today")
	ErrAlreadyReported = errors.New("this chat was already reported")
	ErrNoAppeal        = errors.New("no appeal is possible")
)

const (
	ReportsPerDay   = 10
	ReportersToStop = 3
	ReportWindow    = 24 * time.Hour
	AutoSuspension  = 24 * time.Hour

	KeepReports = 90 * 24 * time.Hour
	KeepAudit   = 365 * 24 * time.Hour
	KeepBackups = 30 * 24 * time.Hour
	KeepHistory = 365 * 24 * time.Hour // of a deleted pass

	// DeleteGrace is how long a deleted pass is kept whatever its history: as long
	// as its last chat can still be reported.
	DeleteGrace = 2 * time.Minute
)

// Forever is the end of a permanent ban, or of one that waits for review.
var Forever = time.Date(9999, 1, 1, 0, 0, 0, 0, time.UTC)

// Reasons a person can pick. The first two matter most in the queue.
var Reasons = []string{"threat", "under18", "harassment", "obscene", "spam", "other"}

func Urgent(reason string) bool { return reason == "threat" || reason == "under18" }

// Line is one message of a reported chat.
type Line struct {
	From string `json:"from"` // "Reporter" or "Reported"
	Text string `json:"text"`
	// Unsent was taken back by its writer; Marked is what the report points at.
	Unsent bool `json:"unsent,omitempty"`
	Marked bool `json:"marked,omitempty"`
}

type NewReport struct {
	Reporter, Reported int64
	Room, Reason, Note string
	Transcript         []Line // from the server's buffer
}

// Restriction is what a banned person may know about their ban.
type Restriction struct {
	BanID  int64 // 0 when there is no record to appeal
	Kind   string
	Reason string
	Until  time.Time
	Appeal string // "", "open", "rejected" or "accepted"
}

type Safety interface {
	// CreateReport stores a report, blocks the pair, and suspends the reported
	// pass once enough different people have reported it. suspended is zero
	// unless this report caused a suspension.
	CreateReport(ctx context.Context, r NewReport, now time.Time) (suspended time.Time, err error)
	// Underage records that a pass said it is under 18. The second time holds it
	// until an admin has looked.
	Underage(ctx context.Context, passID int64, now time.Time) (held bool, err error)
	// Restriction returns nil when the pass is free to chat.
	Restriction(ctx context.Context, passID int64, now time.Time) (*Restriction, error)
	Appeal(ctx context.Context, passID int64, text string, now time.Time) error
	// Warning returns the reason of a warning not yet seen, or "".
	Warning(ctx context.Context, passID int64) (string, error)
	SeeWarning(ctx context.Context, passID int64, now time.Time) error
	// AddStat adds to a daily total.
	AddStat(ctx context.Context, day, name string, n int) error
}

// Day is the key of the daily totals.
func Day(t time.Time) string { return t.Format("2006-01-02") }
