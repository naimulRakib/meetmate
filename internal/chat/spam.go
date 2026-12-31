package chat

import (
	"hash/maphash"
	"strings"
	"time"
	"unicode"
)

const (
	spamWindow   = 10 * time.Minute
	spamRooms    = 5 // the same long text may reach this many chats, and no more
	spamInRoom   = 3 // the same text may be sent this often in a row
	spamLong     = 25
	strikesOut   = 5 // refused scams or threats within spamWindow
	strikesPause = 5 * time.Minute
)

// sender is what is remembered, in RAM only, to notice copy-paste spam: hashes
// under a key that changes with every start, never the text. There is one for
// everybody who wrote lately, so it is kept small.
type sender struct {
	last     uint64
	room     uint64 // where last was sent
	repeats  int
	sent     []longText // the last few, oldest first
	strikes  []time.Time
	pausedTo time.Time
	touched  time.Time
}

type longText struct {
	sum, room uint64 // room is the latest it went to
	rooms     int
}

const longTexts = 12

var spamSeed = maphash.MakeSeed()

// fingerprint ignores case, spaces and signs, and digits unless they are kept,
// so small edits do not make a new text. It also says how long the text is.
func fingerprint(text string, digits bool) (uint64, int) {
	n := 0
	s := strings.Map(func(r rune) rune {
		if !unicode.IsLetter(r) && !unicode.IsMark(r) && !(digits && unicode.IsNumber(r)) {
			return -1
		}
		n++
		return unicode.ToLower(r)
	}, text)
	if n == 0 {
		s, n = text, 0
	}
	return maphash.String(spamSeed, s), n
}

// paused reports whether the sender must wait after too many refusals.
func (s *sender) paused(now time.Time) bool { return now.Before(s.pausedTo) }

// spam reports whether this message repeats earlier ones too often, and
// remembers it.
func (s *sender) spam(text, room string, now time.Time) bool {
	if now.Sub(s.touched) > spamWindow {
		s.sent, s.repeats = nil, 0
	}
	s.touched = now
	in := maphash.String(spamSeed, room)
	sum, long := fingerprint(text, true) // "part 1", "part 2" are not repeats
	if sum == s.last && in == s.room {
		s.repeats++
	} else {
		s.last, s.room, s.repeats = sum, in, 1
	}
	if s.repeats > spamInRoom && long > 3 { // "haha" and emoji may repeat
		return true
	}
	if long < spamLong {
		return false
	}
	sum, _ = fingerprint(text, false) // an advert with a changing number is
	for i := range s.sent {
		t := &s.sent[i]
		if t.sum != sum {
			continue
		}
		if t.room == in {
			return false
		}
		if t.rooms >= spamRooms {
			return true
		}
		t.room = in
		t.rooms++
		return false
	}
	if len(s.sent) == longTexts {
		copy(s.sent, s.sent[1:])
		s.sent = s.sent[:longTexts-1]
	}
	s.sent = append(s.sent, longText{sum, in, 1})
	return false
}

// strike counts a refused message; too many pause the sender.
func (s *sender) strike(now time.Time) {
	kept := s.strikes[:0]
	for _, t := range s.strikes {
		if now.Sub(t) < spamWindow {
			kept = append(kept, t)
		}
	}
	s.strikes = append(kept, now)
	s.touched = now
	if len(s.strikes) >= strikesOut {
		s.strikes, s.pausedTo = nil, now.Add(strikesPause)
	}
}

func (s *sender) idle(now time.Time) bool { return now.Sub(s.touched) > spamWindow }
