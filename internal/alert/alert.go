// Package alert tells the people who review reports that something cannot wait.
// The admin page does this by itself; a Notifier is for reaching them elsewhere
// (email or phone, when going online).
package alert

import (
	"context"
	"fmt"
	"io"
)

// Notifier sends an outside alert. It is told nothing but that an urgent report
// is waiting, so it cannot pass on a message or anything about a person.
type Notifier interface {
	UrgentReportWaiting(context.Context) error
}

// Terminal writes the alert where the server's owner can see it.
type Terminal struct{ Out io.Writer }

func (t Terminal) UrgentReportWaiting(context.Context) error {
	_, err := fmt.Fprintln(t.Out, "ALERT: an urgent report is waiting. Open the admin page.")
	return err
}
