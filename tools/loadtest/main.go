//go:build !windows

// Command loadtest starts a server on a temporary database, makes passes in it
// directly, and drives simulated users against it over loopback.
//
//	go run ./tools/loadtest -short              1,000 users for 2 minutes
//	go run ./tools/loadtest -full               every stage (over 2 hours)
//	go run ./tools/loadtest -users 5000 -hold 5m
//
// It never opens ./data/meetmate.db, and the server has no way in for it: each
// simulated user holds an ordinary session.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"time"
)

type stage struct {
	Name  string
	Users int
	Hold  time.Duration
	// What happens during the hold, as fractions of it.
	Drop, Slow   int // connections dropped at once; clients that barely read
	DropAt       float64
	SlowAt       float64
	Terminate    bool // SIGTERM at the end of the hold, with everyone connected
	Verification int  // codes asked for and used in one minute, nothing else
}

func main() {
	log.SetFlags(log.Ltime)
	short := flag.Bool("short", false, "1,000 users for 2 minutes")
	full := flag.Bool("full", false, "every stage in turn")
	users := flag.Int("users", 0, "one stage of this many users")
	hold := flag.Duration("hold", 30*time.Minute, "how long each stage is held")
	drop := flag.Int("drop", 0, "with -users: drop this many at once, a third of the way in")
	slow := flag.Int("slow", 0, "with -users: this many stop reading properly, two thirds in")
	term := flag.Bool("sigterm", false, "with -users: end the stage with SIGTERM")
	verify := flag.Int("verify", 0, "only this many verifications in one minute")
	out := flag.String("out", "loadtest-results", "folder for the results")
	port := flag.Int("port", 8490, "server port on 127.0.0.1 (the next one serves pprof)")
	profile := flag.Bool("profile", false, "record CPU, heap, mutex and block profiles during the hold")
	flag.IntVar(&ports.from, "local-ports", 0, "first of 10,000 local ports for the users, such as 19000, 29000 or 39000: needed to run several of these at once")
	flag.Parse()

	if _, err := os.Stat("go.mod"); err != nil {
		log.Fatal("run this from the project folder")
	}
	var stages []stage
	switch {
	case *short:
		stages = []stage{{Name: "short-1000", Users: 1000, Hold: 2 * time.Minute, Drop: 300, DropAt: 0.5}}
	case *full:
		stages = []stage{
			{Name: "1000", Users: 1000, Hold: *hold},
			{Name: "5000", Users: 5000, Hold: *hold},
			{Name: "10000", Users: 10000, Hold: *hold, Drop: 3000, DropAt: 0.33, Slow: 500, SlowAt: 0.6},
			{Name: "12000", Users: 12000, Hold: *hold},
			{Name: "sigterm-5000", Users: 5000, Hold: 3 * time.Minute, Terminate: true},
			{Name: "verify-500", Verification: 500},
		}
	case *verify > 0:
		stages = []stage{{Name: fmt.Sprintf("verify-%d", *verify), Verification: *verify}}
	case *users > 0:
		stages = []stage{{Name: fmt.Sprint(*users), Users: *users, Hold: *hold, Drop: *drop, DropAt: 0.33, Slow: *slow, SlowAt: 0.6, Terminate: *term}}
	default:
		flag.Usage()
		os.Exit(2)
	}

	most := 0
	for _, s := range stages {
		most = max(most, s.Users)
	}
	if ports.from != 0 && (ports.from < 10_000 || ports.from+portRange > 49_152 || most > portRange-1000) {
		log.Fatal("-local-ports must be 10000 to 39152, with at most 9,000 users")
	}
	limits, err := checkLimits(most)
	for _, l := range limits {
		log.Print(l)
	}
	if err != nil {
		log.Fatal(err) // never quietly run fewer than asked
	}

	dir, err := os.MkdirTemp("", "meetmate-loadtest-")
	if err != nil {
		log.Fatal(err)
	}
	defer os.RemoveAll(dir)
	bin := filepath.Join(dir, "meetmate")
	if err := build(bin); err != nil {
		log.Fatal(err)
	}
	if err := os.MkdirAll(*out, 0o755); err != nil {
		log.Fatal(err)
	}

	failed := false
	for i, s := range stages {
		if i > 0 {
			time.Sleep(40 * time.Second) // let closed ports leave TIME_WAIT
		}
		log.Printf("=== stage %s", s.Name)
		srv, err := startServer(bin, filepath.Join(dir, s.Name), *port)
		if err != nil {
			log.Fatal(err)
		}
		var result any
		var ok bool
		if s.Verification > 0 {
			result, ok = runVerification(srv, s.Verification)
		} else {
			result, ok = runStage(srv, s, *out, *profile)
		}
		srv.stop()
		failed = failed || !ok
		data, _ := json.MarshalIndent(result, "", "  ")
		file := filepath.Join(*out, s.Name+".json")
		if err := os.WriteFile(file, data, 0o644); err != nil {
			log.Fatal(err)
		}
		os.WriteFile(filepath.Join(*out, s.Name+".server.log"), []byte(srv.tail()), 0o644)
		log.Printf("%s\nwritten to %s", data, file)
	}
	if failed {
		log.Print("SOME TARGETS FAILED")
		os.RemoveAll(dir)
		os.Exit(1)
	}
	log.Print("all targets met")
}
