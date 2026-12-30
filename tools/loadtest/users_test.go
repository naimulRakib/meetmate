//go:build !windows

package main

import (
	"testing"
	"time"
)

func TestOnlyAnAbsenceThatOutlastsTheChatExcusesAMissingMessage(t *testing.T) {
	const s = time.Second
	for _, c := range []struct {
		name        string
		away        [][2]time.Duration
		sent, ended time.Duration
		excused     bool
	}{
		{"never away", nil, 10 * s, 60 * s, false},
		{"away from before it was sent until after the end", [][2]time.Duration{{9 * s, 70 * s}}, 10 * s, 60 * s, true},
		{"never came back", [][2]time.Duration{{10 * s, 0}}, 10 * s, 30 * s, true},
		{"came back before the end, so it must have arrived", [][2]time.Duration{{9 * s, 20 * s}}, 10 * s, 60 * s, false},
		{"back, then away again at the end", [][2]time.Duration{{9 * s, 20 * s}, {50 * s, 70 * s}}, 10 * s, 60 * s, false},
		{"was connected long after it was sent", [][2]time.Duration{{30 * s, 70 * s}}, 10 * s, 60 * s, false},
		{"away only before it was sent", [][2]time.Duration{{1 * s, 5 * s}}, 10 * s, 11 * s, false},
		{"the chat never ended", [][2]time.Duration{{9 * s, 0}}, 10 * s, 0, false},
	} {
		if got := (&absences{list: c.away}).missed(c.sent, c.ended); got != c.excused {
			t.Errorf("%s: excused = %t, want %t", c.name, got, c.excused)
		}
	}
}
