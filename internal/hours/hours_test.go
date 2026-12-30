package hours

import (
	"testing"
	"time"
)

var dhaka, _ = time.LoadLocation("Asia/Dhaka")

func at(day, hour, minute int) time.Time { return time.Date(2026, 3, day, hour, minute, 0, 0, dhaka) }

func TestAcrossMidnight(t *testing.T) {
	h, err := Parse("22:30-01:15", "")
	if err != nil {
		t.Fatal(err)
	}
	for when, want := range map[time.Time]bool{
		at(5, 22, 29): false, at(5, 22, 30): true, at(5, 23, 59): true, at(6, 0, 0): true,
		at(6, 1, 14): true, at(6, 1, 15): false, at(6, 12, 0): false,
		at(5, 23, 0).UTC(): true, // the zone decides, not the caller's clock
	} {
		if h.Open(when) != want {
			t.Error(when, "open should be", want)
		}
	}
	if got := h.NextOpen(at(6, 1, 15)); !got.Equal(at(6, 22, 30)) {
		t.Error("after closing", got)
	}
	if got := h.NextOpen(at(6, 23, 0)); !got.Equal(at(7, 22, 30)) {
		t.Error("while open", got)
	}
}

func TestSameDayAndOff(t *testing.T) {
	h, _ := Parse("21:00-23:00", "Asia/Dhaka")
	if h.Open(at(1, 20, 59)) || !h.Open(at(1, 21, 0)) || h.Open(at(1, 23, 0)) {
		t.Error("window")
	}
	if off, err := Parse("", ""); err != nil || off.Set() || !off.Open(at(1, 3, 0)) {
		t.Error("off by default", err)
	}
	for _, bad := range []string{"21-23", "21:00", "25:00-26:00", "09:00-09:00", "21:00-23:00 Asia/Dhaka"} {
		if _, err := Parse(bad, ""); err == nil {
			t.Error("accepted", bad)
		}
	}
	if _, err := Parse("21:00-23:00", "Mars/Olympus"); err == nil {
		t.Error("accepted an unknown zone")
	}
}
