//go:build !windows

package main

import (
	"context"
	"database/sql"
	"fmt"
	"log"
	"math/rand/v2"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"
)

const (
	rampPerSecond = 400
	sampleEvery   = 10 * time.Second
	memoryLimit   = 2500 // MiB
)

type messageCounts struct {
	Sent          int64 `json:"sent"`
	Delivered     int64 `json:"deliveredLive"`
	ViaHistory    int64 `json:"deliveredByHistoryAfterReconnect"`
	Rejected      int64 `json:"refusedByServer"`
	InEndedChat   int64 `json:"neverArrivedBecauseTheChatEnded"`
	ReceiverAway  int64 `json:"receiverWasOfflineUntilTheChatEnded"`
	Lost          int64 `json:"lost"`
	LostAcked     int64 `json:"lostAfterAck"`
	ToSlowClients int64 `json:"undeliveredToSlowClients"`
	Duplicates    int64 `json:"duplicates"`
	WrongRoom     int64 `json:"wrongRoom"`
}

type stageResult struct {
	Stage         string               `json:"stage"`
	Users         int                  `json:"users"`
	Held          string               `json:"held"`
	PeakConnected int                  `json:"peakConnected"`
	Matches       int64                `json:"matchFramesReceived"`
	Delay         quantiles            `json:"serverAddedDelay"`
	Match         map[string]quantiles `json:"matchTime"`
	Messages      messageCounts        `json:"messages"`
	TwoRooms      int64                `json:"usersInTwoRooms"`
	Reports       string               `json:"reports"`
	Banned        int64                `json:"usersSuspendedByRandomReports"`
	Disconnects   int64                `json:"disconnects"`
	DialFailures  int64                `json:"failedDials"`
	Rejects       map[string]int       `json:"rejects"`
	Errors        map[string]int       `json:"errors"`
	Why           map[string]int       `json:"lostMessageCircumstances,omitempty"`
	Drop          *dropResult          `json:"massDrop,omitempty"`
	Slow          *slowResult          `json:"slowClients,omitempty"`
	Shutdown      *shutdownResult      `json:"shutdown,omitempty"`
	Memory        memoryResult         `json:"serverMemoryMiB"`
	CPU           float64              `json:"serverCPUPercentOfOneCoreAverage"`
	Goroutines    [3]int               `json:"goroutinesBeforePeakAfter"`
	Failed        []string             `json:"failedTargets"`
	Samples       []sample             `json:"samples"`
}

type dropResult struct {
	Dropped      int     `json:"dropped"`
	Back         float64 `json:"secondsUntilAllConnectedAgain"`
	ResumedChats int64   `json:"resumedTheSameChat"`
	HadChats     int     `json:"wereInAChat"`
}

type slowResult struct {
	Slow int `json:"slow"`
	// The server's own count. A client that barely reads takes very long to
	// find out it was cut off, so its own view says nothing.
	Holds int `json:"connectionsTheServerStillHeldAtTheEnd"`
}

type shutdownResult struct {
	Told       int64   `json:"clientsTold"`
	NewMatches int64   `json:"matchesAfterwards"`
	ExitedIn   float64 `json:"exitedAfterSeconds"`
	ExitError  string  `json:"exitError"`
	Database   string  `json:"databaseQuickCheck"`
}

type memoryResult struct {
	Before     float64 `json:"rssBefore"`
	Peak       float64 `json:"rssPeak"`
	Early      float64 `json:"rssAverageSecondSixth"`
	Late       float64 `json:"rssAverageLastSixth"`
	HeapEarly  float64 `json:"heapAverageSecondSixth"`
	HeapLate   float64 `json:"heapAverageLastSixth"`
	After      float64 `json:"rssAfterEveryoneLeft"`
	HeapBefore float64 `json:"heapBefore"`
	HeapAfter  float64 `json:"heapAfterEveryoneLeft"`
}

// campusOf makes a few big campuses and some small ones.
func campusOf(i int) int {
	shares := []int{30, 20, 15, 10, 9, 7, 5, 4}
	p := (i * 37) % 100
	for c, s := range shares {
		if p -= s; p < 0 {
			return c
		}
	}
	return 0
}

func runStage(srv *server, s stage, out string, profile bool) (stageResult, bool) {
	res := stageResult{Stage: s.Name, Users: s.Users, Held: s.Hold.String(), Match: map[string]quantiles{}, Failed: []string{}}
	accounts, err := srv.makeAccounts(s.Users, campusOf)
	if err != nil {
		log.Fatal(err)
	}
	w := &world{srv: srv, start: time.Now(), users: make([]*user, s.Users), rejects: map[string]int{}, errors: map[string]int{}, why: map[string]int{}}
	for i, a := range accounts {
		w.users[i] = newUser(w, i, a)
	}
	time.Sleep(3 * time.Second)
	before, lastCPU := srv.measure(true)
	firstCPU, lastAt := lastCPU, time.Now()
	res.Memory.Before, res.Memory.HeapBefore = before.RSS, before.Heap
	res.Goroutines[0] = before.Goroutines

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var wg sync.WaitGroup
	log.Printf("connecting %d users at %d a second", s.Users, rampPerSecond)
	for i, u := range w.users {
		wg.Add(1)
		go func() { defer wg.Done(); u.run(ctx) }()
		if i%(rampPerSecond/20) == 0 {
			time.Sleep(50 * time.Millisecond)
		}
	}

	connected := func(list []*user) (n int) {
		for _, u := range list {
			if u.connected.Load() {
				n++
			}
		}
		return n
	}
	chosen := rand.Perm(s.Users)
	pick := func(n, from int) []*user {
		list := make([]*user, 0, n)
		for _, i := range chosen[from : from+n] {
			list = append(list, w.users[i])
		}
		return list
	}
	var dropped, slow []*user
	var droppedAt time.Time
	var resumedBefore int64
	tick := time.NewTicker(sampleEvery)
	defer tick.Stop()
	fast := time.NewTicker(200 * time.Millisecond)
	defer fast.Stop()
	held := time.Now()
	lastLog := held
	profiled := false
	for time.Since(held) < s.Hold {
		select {
		case <-fast.C:
			if res.Drop != nil && res.Drop.Back == 0 && time.Since(droppedAt) > 600*time.Millisecond && connected(dropped) == len(dropped) {
				res.Drop.Back = time.Since(droppedAt).Seconds()
				log.Printf("all %d back after %.1f s", len(dropped), res.Drop.Back)
			}
		case <-tick.C:
			// Counted once everyone has had time to get their room back.
			if res.Drop != nil && res.Drop.ResumedChats == 0 && res.Drop.Back > 0 {
				res.Drop.ResumedChats = w.resumed.Load() - resumedBefore
			}
			m, cpu := srv.measure(false)
			m.At = w.since().Seconds()
			m.CPU = 100 * (cpu - lastCPU).Seconds() / time.Since(lastAt).Seconds()
			lastCPU, lastAt = cpu, time.Now()
			res.Samples = append(res.Samples, m)
			n := connected(w.users)
			res.PeakConnected = max(res.PeakConnected, n)
			res.Memory.Peak = max(res.Memory.Peak, m.RSS)
			res.Goroutines[1] = max(res.Goroutines[1], m.Goroutines)
			if time.Since(lastLog) >= time.Minute {
				lastLog = time.Now()
				q := w.delay.summary()
				log.Printf("%.0fs: %d connected, %d matches, %d messages, delay p95 %.1f ms, RSS %.0f MiB, heap %.0f MiB, CPU %.0f%%",
					m.At, n, w.matches.Load()/2, w.sent.Load(), q.P95, m.RSS, m.Heap, m.CPU)
			}
		}
		at := float64(time.Since(held)) / float64(s.Hold)
		if s.Drop > 0 && dropped == nil && at >= s.DropAt {
			dropped = pick(s.Drop, 0)
			res.Drop = &dropResult{Dropped: s.Drop, HadChats: inChats(w, dropped)}
			resumedBefore = w.resumed.Load()
			droppedAt = time.Now()
			log.Printf("dropping %d connections at once", s.Drop)
			for _, u := range dropped {
				u.drop <- struct{}{}
			}
		}
		if s.Slow > 0 && slow == nil && at >= s.SlowAt {
			slow = pick(s.Slow, s.Drop)
			w.anySlow = true
			log.Printf("%d clients stop reading properly", s.Slow)
			for _, u := range slow {
				u.slowDown <- struct{}{}
			}
		}
		if profile && !profiled && at >= 0.45 {
			profiled = true
			go takeProfiles(srv, filepath.Join(out, s.Name))
		}
	}
	if slow != nil {
		res.Slow = &slowResult{Slow: len(slow), Holds: srv.online()}
	}

	if s.Terminate {
		res.Shutdown = &shutdownResult{}
		log.Print("SIGTERM")
		w.termAt.Store(int64(w.since()))
		at := time.Now()
		srv.cmd.Process.Signal(syscall.SIGTERM)
		select {
		case <-srv.exited:
		case <-time.After(6 * time.Minute):
			res.Failed = append(res.Failed, "the server did not exit")
		}
		// The server ended the chats that were still open.
		exited := int64(w.since())
		w.rooms.Range(func(_, v any) bool {
			v.(*chatRoom).ended.CompareAndSwap(0, exited)
			return true
		})
		res.Shutdown.ExitedIn = time.Since(at).Seconds()
		if srv.exitErr != nil {
			res.Shutdown.ExitError = srv.exitErr.Error()
		}
		res.Shutdown.Told, res.Shutdown.NewMatches = w.serverShutdown.Load(), w.matchedAfterShutdown.Load()
		res.Shutdown.Database = quickCheck(srv.db)
	}

	// Stop talking, let what is in flight arrive, then everyone leaves.
	w.stopping.Store(true)
	time.Sleep(5 * time.Second)
	cancel()
	wg.Wait()
	res.CPU = 100 * (lastCPU - firstCPU).Seconds() / max(1, lastAt.Sub(w.start).Seconds())

	if !s.Terminate {
		// Past the two minutes an ended chat is kept.
		log.Print("everyone has left; waiting for the server to settle")
		time.Sleep(150 * time.Second)
		after, _ := srv.measure(true)
		time.Sleep(5 * time.Second)
		after, _ = srv.measure(true)
		res.Memory.After, res.Memory.HeapAfter, res.Goroutines[2] = after.RSS, after.Heap, after.Goroutines
	}

	sixth := len(res.Samples) / 6
	if sixth > 0 {
		res.Memory.Early, res.Memory.HeapEarly = average(res.Samples[sixth : 2*sixth])
		res.Memory.Late, res.Memory.HeapLate = average(res.Samples[len(res.Samples)-sixth:])
	}
	res.Matches, res.Delay = w.matches.Load(), w.delay.summary()
	for i, name := range scopes {
		res.Match[name] = w.match[i].summary()
	}
	res.Messages = count(w)
	res.TwoRooms, res.Banned = w.twoRooms.Load(), w.banned.Load()
	res.Reports = fmt.Sprintf("%d sent, %d accepted", w.reports.Load(), w.reportsOK.Load())
	res.Disconnects, res.DialFailures = w.disconnects.Load(), w.dialFailures.Load()
	res.Rejects, res.Errors, res.Why = w.rejects, w.errors, w.why

	fail := func(bad bool, format string, args ...any) {
		if bad {
			res.Failed = append(res.Failed, fmt.Sprintf(format, args...))
		}
	}
	all := res.Match["all"]
	fail(res.PeakConnected < s.Users*99/100, "only %d of %d connected", res.PeakConnected, s.Users)
	fail(res.Delay.P95 >= 50, "delay p95 %.1f ms (target under 50)", res.Delay.P95)
	fail(all.P50 >= 2000, "median match %.0f ms (target under 2000)", all.P50)
	fail(all.P95 >= 8000, "match p95 %.0f ms (target under 8000)", all.P95)
	fail(res.Memory.Peak >= memoryLimit, "memory peak %.0f MiB (target under %d)", res.Memory.Peak, memoryLimit)
	fail(res.Messages.Lost > 0, "%d messages lost", res.Messages.Lost)
	fail(res.Messages.Duplicates > 0, "%d duplicates", res.Messages.Duplicates)
	fail(res.Messages.WrongRoom > 0, "%d messages in the wrong room", res.Messages.WrongRoom)
	fail(res.TwoRooms > 0, "%d users in two rooms", res.TwoRooms)
	if s.Hold >= 10*time.Minute {
		fail(res.Memory.HeapLate > res.Memory.HeapEarly*1.15+20, "heap grew from %.0f to %.0f MiB", res.Memory.HeapEarly, res.Memory.HeapLate)
	}
	if !s.Terminate {
		fail(res.Memory.HeapAfter > res.Memory.HeapBefore+100, "heap after everyone left is %.0f MiB, began at %.0f", res.Memory.HeapAfter, res.Memory.HeapBefore)
	}
	if res.Drop != nil {
		fail(res.Drop.Back == 0, "not everyone reconnected")
	}
	if res.Shutdown != nil {
		fail(res.Shutdown.ExitError != "" || res.Shutdown.Database != "ok" || res.Shutdown.NewMatches > 0, "shutdown was not clean")
	}
	return res, len(res.Failed) == 0
}

func inChats(w *world, list []*user) (n int) {
	want := map[int]bool{}
	for _, u := range list {
		want[u.i] = true
	}
	w.rooms.Range(func(_, v any) bool {
		r := v.(*chatRoom)
		if r.ended.Load() == 0 {
			r.mu.Lock()
			for _, m := range r.members {
				if want[m] {
					n++
				}
			}
			r.mu.Unlock()
		}
		return true
	})
	return n
}

// count sorts every message sent into what became of it. A message may only go
// missing because its chat ended before it could arrive.
func count(w *world) messageCounts {
	c := messageCounts{Sent: w.sent.Load(), Duplicates: w.duplicates.Load(), WrongRoom: w.misrouted.Load()}
	for _, u := range w.users {
		for _, m := range u.messages.list {
			switch {
			case m.received.Load() > 0:
				c.Delivered++
			case m.history.Load():
				c.ViaHistory++
			case m.rejected.Load():
				c.Rejected++
			default:
				ended := time.Duration(m.room.ended.Load())
				peer := -1
				m.room.mu.Lock()
				for _, i := range m.room.members {
					if i != u.i {
						peer = i
					}
				}
				m.room.mu.Unlock()
				slowSide := false
				switch {
				case u.slow.Load() && !m.acked.Load():
					slowSide = true // still waiting to be sent by a client that barely reads
				case peer >= 0:
					slowSide = w.users[peer].slow.Load()
				default:
					// The partner never got as far as reading "matched". Only a
					// client that barely reads explains that.
					slowSide = w.anySlow
				}
				switch {
				case slowSide:
					c.ToSlowClients++
				case ended != 0 && ended-m.sent < settleAfter:
					c.InEndedChat++
				case peer >= 0 && w.users[peer].away.missed(m.sent, ended):
					c.ReceiverAway++
				default:
					when := "never ended"
					if ended != 0 {
						when = fmt.Sprintf("ended %ds+ later", int((ended-m.sent)/(5*time.Second))*5)
					}
					w.note(w.why, fmt.Sprintf("acked=%t senderWentDown=%t receiverWentDown=%t %s sentAt=%ds",
						m.acked.Load(), u.everDown.Load(), peer >= 0 && w.users[peer].everDown.Load(), when, int(m.sent.Seconds())/30*30))
					c.Lost++
					if m.acked.Load() {
						c.LostAcked++
					}
				}
			}
		}
	}
	return c
}

func average(list []sample) (rss, heap float64) {
	for _, s := range list {
		rss += s.RSS
		heap += s.Heap
	}
	n := float64(len(list))
	return rss / n, heap / n
}

func quickCheck(path string) string {
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return err.Error()
	}
	defer db.Close()
	var out string
	if err := db.QueryRow(`PRAGMA quick_check`).Scan(&out); err != nil {
		return err.Error()
	}
	return out
}

func takeProfiles(srv *server, prefix string) {
	for name, path := range map[string]string{
		"cpu": "/debug/pprof/profile?seconds=30", "heap": "/debug/pprof/heap",
		"mutex": "/debug/pprof/mutex", "block": "/debug/pprof/block", "goroutine": "/debug/pprof/goroutine",
	} {
		body, err := srv.get(path, time.Minute)
		if err != nil {
			log.Printf("profile %s: %v", name, err)
			continue
		}
		os.WriteFile(prefix+"."+name+".pprof", body, 0o644)
	}
}

type verifyResult struct {
	Asked   int       `json:"verifications"`
	Done    int       `json:"succeeded"`
	Took    float64   `json:"seconds"`
	Request quantiles `json:"askForCode"`
	Check   quantiles `json:"useCode"`
	Errors  []string  `json:"errors"`
}

// runVerification signs new addresses up through the real endpoints, reading
// the codes where the dev sender prints them.
func runVerification(srv *server, n int) (verifyResult, bool) {
	res := verifyResult{Asked: n, Errors: []string{}}
	var request, check histogram
	var mu sync.Mutex
	var wg sync.WaitGroup
	client := &http.Client{Timeout: 30 * time.Second}
	post := func(path, body string) (int, error) {
		req, _ := http.NewRequest("POST", srv.url+path, strings.NewReader(body))
		req.Header.Set("Origin", srv.url)
		r, err := client.Do(req)
		if err != nil {
			return 0, err
		}
		r.Body.Close()
		return r.StatusCode, nil
	}
	start := time.Now()
	for i := range n {
		// Spread evenly over the minute.
		time.Sleep(time.Until(start.Add(time.Duration(i) * time.Minute / time.Duration(n))))
		wg.Add(1)
		go func() {
			defer wg.Done()
			domain := fmt.Sprintf("v%d.ac.bd", i) // one each, so a printed code has one owner
			email := "student@" + domain
			problem := func(what string) {
				mu.Lock()
				res.Errors = append(res.Errors, fmt.Sprintf("%d: %s", i, what))
				mu.Unlock()
			}
			t := time.Now()
			status, err := post("/api/otp/request", `{"email":"`+email+`","consent":true}`)
			request.add(time.Since(t))
			if err != nil || status != 200 {
				problem(fmt.Sprint("request ", status, err))
				return
			}
			select {
			case code := <-srv.codeFor(domain):
				t = time.Now()
				status, err = post("/api/otp/verify", `{"email":"`+email+`","code":"`+code+`"}`)
				check.add(time.Since(t))
				if err != nil || status != 200 {
					problem(fmt.Sprint("verify ", status, err))
					return
				}
				mu.Lock()
				res.Done++
				mu.Unlock()
			case <-time.After(20 * time.Second):
				problem("no code printed")
			}
		}()
	}
	wg.Wait()
	res.Took, res.Request, res.Check = time.Since(start).Seconds(), request.summary(), check.summary()
	return res, res.Done == n
}
