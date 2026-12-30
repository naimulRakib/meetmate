package match

import (
	"math/rand/v2"
	"sync"
	"testing"
	"time"
)

var t0 = time.Unix(1_800_000_000, 0)

func seeker(pass, campus int64, scope Scope) Seeker {
	return Seeker{Pass: pass, Campus: campus, Scope: scope}
}

// pair joins both and returns whether they were matched.
func pair(a, b Seeker) bool {
	q := newQueue()
	q.join(a, t0)
	q.join(b, t0)
	return len(q.pending) == 1
}

func TestScopeAgreement(t *testing.T) {
	scopes := []Scope{ScopeAll, ScopeOwn, ScopeOther}
	ok := func(s Scope, same bool) bool { return s == ScopeAll || (s == ScopeOwn) == same }
	for _, x := range scopes {
		for _, y := range scopes {
			for _, same := range []bool{true, false} {
				campus := int64(2)
				if same {
					campus = 1
				}
				want := ok(x, same) && ok(y, same)
				if got := pair(seeker(1, 1, x), seeker(2, campus, y)); got != want {
					t.Errorf("scopes %d,%d same=%v: matched=%v want %v", x, y, same, got, want)
				}
			}
		}
	}
}

func TestBlocks(t *testing.T) {
	for _, scope := range []Scope{ScopeAll, ScopeOwn} {
		a, b := seeker(1, 1, scope), seeker(2, 1, scope)
		a.Blocked = []int64{2}
		if pair(a, b) || pair(b, a) {
			t.Error("blocked pair matched")
		}
	}
}

func TestRecentPartners(t *testing.T) {
	q := newQueue()
	meet := func(a, b int64) bool {
		q.pending = nil
		q.join(seeker(a, 1, ScopeAll), t0)
		q.join(seeker(b, 1, ScopeAll), t0)
		matched := len(q.pending) == 1
		q.leave(a)
		q.leave(b)
		delete(q.busy, a)
		delete(q.busy, b)
		return matched
	}
	if !meet(1, 2) || meet(1, 2) || meet(2, 1) {
		t.Fatal("same partner again")
	}
	for p := int64(100); p < 100+recentKept; p++ {
		if !meet(1, p) {
			t.Fatal("new partner refused", p)
		}
	}
	if meet(1, 2) {
		t.Fatal("2 still remembers 1, so either side's list must refuse")
	}
	for p := int64(200); p < 200+recentKept; p++ {
		meet(2, p)
	}
	if !meet(1, 2) {
		t.Fatal("after 20 others on both sides they may meet again")
	}
}

func TestInterestsFirstThreeSeconds(t *testing.T) {
	q := newQueue()
	a, b := seeker(1, 1, ScopeAll), seeker(2, 1, ScopeAll)
	a.Interests, b.Interests = 1, 2
	q.join(a, t0)
	q.join(b, t0)
	q.retry(t0.Add(2 * time.Second))
	if len(q.pending) != 0 {
		t.Fatal("matched with nothing in common before 3 s")
	}
	q.retry(t0.Add(3 * time.Second))
	if len(q.pending) != 1 {
		t.Fatal("not matched at 3 s")
	}
}

func TestScorePrefersOverlapThenWaiting(t *testing.T) {
	q := newQueue()
	add := func(pass int64, interests uint64, ago time.Duration) {
		s := seeker(pass, 1, ScopeAll)
		s.Interests = interests
		q.insert(s, t0.Add(-ago))
	}
	add(1, 0b001, 9*time.Second)
	add(2, 0b011, 4*time.Second)
	me := seeker(3, 1, ScopeAll)
	me.Interests = 0b011
	q.join(me, t0)
	if q.pending[0].A.Pass != 2 { // 2*10+4 beats 1*10+9
		t.Fatal(q.pending[0])
	}
}

// Many people from the searcher's own campus must not hide the other campuses.
func TestNoStarvationForOtherCampus(t *testing.T) {
	q := newQueue()
	id := int64(10)
	for range 500 {
		for _, scope := range []Scope{ScopeOwn, ScopeAll, ScopeOther} {
			id++
			q.insert(seeker(id, 1, scope), t0)
		}
		id++
		q.insert(seeker(id, 2, ScopeOwn), t0) // a big campus that will not cross
	}
	q.insert(seeker(2, 3, ScopeAll), t0.Add(time.Second)) // newest of all
	q.join(seeker(1, 1, ScopeOther), t0.Add(2*time.Second))
	if len(q.pending) != 1 || q.pending[0].A.Pass != 2 {
		t.Fatal("other-campus seeker starved", q.pending)
	}
}

func TestOtherRotatesAcrossCampuses(t *testing.T) {
	q := newQueue()
	// Campus 2 has a long queue that this seeker blocks; campus 3 has one.
	var blocked []int64
	for p := int64(100); p < 200; p++ {
		q.insert(seeker(p, 2, ScopeAll), t0)
		blocked = append(blocked, p)
	}
	q.insert(seeker(2, 3, ScopeAll), t0.Add(time.Second))
	me := seeker(1, 1, ScopeOther)
	me.Blocked = blocked
	q.join(me, t0.Add(2*time.Second))
	if len(q.pending) != 1 || q.pending[0].A.Pass != 2 {
		t.Fatal("campus 3 never reached", q.pending)
	}
}

func TestOnlyOnePlaceAtATime(t *testing.T) {
	q := newQueue()
	q.join(seeker(1, 1, ScopeAll), t0)
	if q.join(seeker(1, 1, ScopeAll), t0) != ErrBusy {
		t.Fatal("queued twice")
	}
	q.join(seeker(2, 1, ScopeAll), t0)
	if q.join(seeker(1, 1, ScopeAll), t0) != ErrBusy {
		t.Fatal("queued while in a room")
	}
}

// Hammer the real goroutine from many sides and watch every match.
func TestNobodyInTwoRooms(t *testing.T) {
	m := New()
	defer m.Close()
	const people = 60
	var mu sync.Mutex
	inRoom := map[int64]bool{}
	rooms := make(chan Match, 1000)
	stop := make(chan struct{})
	var readers, joiners sync.WaitGroup
	matched := 0
	readers.Add(2)
	go func() {
		defer readers.Done()
		for {
			select {
			case x := <-m.Matches():
				mu.Lock()
				if x.A.Pass == x.B.Pass || inRoom[x.A.Pass] || inRoom[x.B.Pass] {
					t.Error("pass in two rooms", x)
				}
				inRoom[x.A.Pass], inRoom[x.B.Pass] = true, true
				matched++
				mu.Unlock()
				rooms <- x
			case <-stop:
				return
			}
		}
	}()
	go func() {
		defer readers.Done()
		for {
			select {
			case x := <-rooms:
				mu.Lock()
				delete(inRoom, x.A.Pass)
				delete(inRoom, x.B.Pass)
				mu.Unlock()
				m.Release(x.A.Pass, x.B.Pass)
			case <-stop:
				return
			}
		}
	}()
	for range 8 {
		joiners.Add(1)
		go func() {
			defer joiners.Done()
			for range 2000 {
				p := rand.Int64N(people) + 1
				if rand.IntN(4) == 0 {
					m.Leave(p)
				} else {
					m.Join(seeker(p, p%5, Scope(rand.IntN(3))))
				}
			}
		}()
	}
	joiners.Wait()
	close(stop)
	readers.Wait()
	if matched == 0 {
		t.Fatal("nothing matched")
	}
}

// People who can never be matched with a searcher must not use up the places
// that searcher looks at.
func TestNoStarvationForAll(t *testing.T) {
	crowd := func(campus int64) *queue {
		q := newQueue()
		for i := int64(1); i <= 200; i++ {
			q.join(seeker(i, campus, ScopeOther), t0)
		}
		return q
	}
	q := crowd(1)
	q.join(seeker(1000, 1, ScopeAll), t0.Add(time.Second))
	q.join(seeker(1001, 1, ScopeAll), t0.Add(time.Second))
	if len(q.pending) != 1 {
		t.Error("two people open to every campus did not meet on one campus")
	}
	// Someone from elsewhere can meet that crowd at once, longest waiting first.
	q = crowd(1)
	q.join(seeker(1000, 2, ScopeAll), t0.Add(time.Second))
	if len(q.pending) != 1 || q.pending[0].A.Pass != 1 {
		t.Errorf("the other campus was not met: %+v", q.pending)
	}
	// Own-campus-only people are found behind the crowd too.
	q = crowd(1)
	q.join(seeker(1000, 1, ScopeOwn), t0)
	q.join(seeker(1001, 1, ScopeAll), t0)
	if len(q.pending) != 1 {
		t.Error("someone wanting only this campus was not found")
	}
}

func TestGenderAgreement(t *testing.T) {
	ok := func(wish, is Gender) bool { return wish == Unsaid || wish == is }
	for g1 := Unsaid; g1 <= Woman; g1++ {
		for w1 := Unsaid; w1 <= Woman; w1++ {
			for g2 := Unsaid; g2 <= Woman; g2++ {
				for w2 := Unsaid; w2 <= Woman; w2++ {
					for _, c := range []struct {
						scope  Scope
						campus int64
					}{{ScopeAll, 1}, {ScopeAll, 2}, {ScopeOwn, 1}, {ScopeOther, 2}} {
						a, b := seeker(1, 1, c.scope), seeker(2, c.campus, c.scope)
						a.Gender, a.Wants, b.Gender, b.Wants = g1, w1, g2, w2
						if got, want := pair(a, b), ok(w1, g2) && ok(w2, g1); got != want {
							t.Errorf("is %d wants %d, is %d wants %d, %+v: matched=%v want %v", g1, w1, g2, w2, c, got, want)
						}
					}
				}
			}
		}
	}
}

// With nine men for each woman, women who want women, or anyone at all, must
// still be found at once behind the crowd, in every scope.
func TestNoStarvationByGender(t *testing.T) {
	for _, scope := range []Scope{ScopeAll, ScopeOwn, ScopeOther} {
		q := newQueue()
		for i := int64(1); i <= 900; i++ { // cannot match each other
			s := seeker(i, i%3, scope)
			s.Gender, s.Wants = Man, Woman
			q.join(s, t0)
		}
		if len(q.pending) != 0 {
			t.Fatal("men who want women were matched together")
		}
		campus := map[Scope]int64{ScopeAll: 1, ScopeOwn: 0, ScopeOther: 1}[scope]
		for i, want := range []Gender{Woman, Woman} {
			s := seeker(1000+int64(i), int64(i)*campus, scope)
			s.Gender, s.Wants = Woman, want
			q.join(s, t0.Add(time.Second))
		}
		if len(q.pending) != 1 || q.pending[0].A.Pass != 1000 {
			t.Errorf("scope %d: two women who want women did not meet", scope)
		}
		q.pending = nil
		s := seeker(2000, 1, scope)
		s.Gender = Woman
		q.join(s, t0.Add(time.Second))
		if len(q.pending) != 1 || q.pending[0].A.Pass > 3 {
			t.Errorf("scope %d: the longest-waiting man was not found: %+v", scope, q.pending)
		}
	}
}
