// Package hours answers when the chat is open. The zero value is always open.
package hours

import (
	"errors"
	"fmt"
	"strings"
	"time"
	_ "time/tzdata" // Windows has no zone database of its own
)

const DefaultZone = "Asia/Dhaka"

type Hours struct {
	from, to int // minutes after midnight; equal means always open
	loc      *time.Location
}

// Parse reads "21:00-23:00" in the named zone. A window may cross midnight.
// An empty spec is always open.
func Parse(spec, zone string) (Hours, error) {
	if strings.TrimSpace(spec) == "" {
		return Hours{}, nil
	}
	if zone == "" {
		zone = DefaultZone
	}
	loc, err := time.LoadLocation(zone)
	if err != nil {
		return Hours{}, fmt.Errorf("OPEN_TIMEZONE: unknown zone %q", zone)
	}
	a, b, ok := strings.Cut(spec, "-")
	from, err1 := minutes(a)
	to, err2 := minutes(b)
	if !ok || err1 != nil || err2 != nil {
		return Hours{}, errors.New(`OPEN_HOURS must look like 21:00-23:00 (the zone goes in OPEN_TIMEZONE)`)
	}
	if from == to {
		return Hours{}, errors.New("OPEN_HOURS opens and closes at the same time; leave it empty to stay open all day")
	}
	return Hours{from, to, loc}, nil
}

func minutes(s string) (int, error) {
	t, err := time.Parse("15:04", strings.TrimSpace(s))
	return t.Hour()*60 + t.Minute(), err
}

// Set reports whether there are any hours at all.
func (h Hours) Set() bool { return h.from != h.to }

func (h Hours) Open(t time.Time) bool {
	if !h.Set() {
		return true
	}
	t = t.In(h.loc)
	m := t.Hour()*60 + t.Minute()
	if h.from < h.to {
		return m >= h.from && m < h.to
	}
	return m >= h.from || m < h.to
}

// NextOpen is the next opening after t.
func (h Hours) NextOpen(t time.Time) time.Time {
	y, month, d := t.In(h.location()).Date()
	for ; ; d++ {
		if next := time.Date(y, month, d, h.from/60, h.from%60, 0, 0, h.location()); next.After(t) {
			return next
		}
	}
}

func (h Hours) location() *time.Location {
	if h.loc == nil {
		return time.UTC
	}
	return h.loc
}

// Zone is the name of the zone, for showing times to people.
func (h Hours) Zone() string { return h.location().String() }

func (h Hours) String() string {
	if !h.Set() {
		return "all day"
	}
	return fmt.Sprintf("%02d:%02d-%02d:%02d %s", h.from/60, h.from%60, h.to/60, h.to%60, h.Zone())
}
