//go:build !windows

package main

import (
	"bufio"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"meetmate/internal/auth"
	"meetmate/internal/store"
)

// checkLimits reports what this computer allows, and refuses a stage it cannot
// hold rather than running a smaller one.
func checkLimits(users int) (notes []string, err error) {
	var rl syscall.Rlimit
	if err := syscall.Getrlimit(syscall.RLIMIT_NOFILE, &rl); err != nil {
		return nil, err
	}
	files := int(min(rl.Cur, 1<<30))
	if n, ok := sysctl("kern.maxfilesperproc"); ok {
		files = min(files, n)
	}
	ports := 0
	first, ok1 := sysctl("net.inet.ip.portrange.first")
	last, ok2 := sysctl("net.inet.ip.portrange.last")
	if ok1 && ok2 {
		ports = last - first + 1
	} else if b, err := os.ReadFile("/proc/sys/net/ipv4/ip_local_port_range"); err == nil {
		var a, z int
		fmt.Sscan(string(b), &a, &z)
		ports = z - a + 1
	}
	notes = append(notes, fmt.Sprintf("open files per process: %d; local ports to 127.0.0.1: %d", files, ports))
	if users+200 > files {
		return notes, fmt.Errorf("%d users need more open files than the %d allowed (raise it with ulimit -n)", users, files)
	}
	// Reconnects leave ports in TIME_WAIT, so keep some spare.
	if ports > 0 && users+500 > ports {
		return notes, fmt.Errorf("%d users do not fit in %d local ports on one address", users, ports)
	}
	return notes, nil
}

func sysctl(name string) (int, bool) {
	out, err := exec.Command("sysctl", "-n", name).Output()
	if err != nil {
		return 0, false
	}
	n, err := strconv.Atoi(strings.TrimSpace(string(out)))
	return n, err == nil
}

func build(bin string) error {
	c := exec.Command("go", "build", "-o", bin, "./cmd/meetmate")
	c.Stdout, c.Stderr = os.Stdout, os.Stderr
	return c.Run()
}

type server struct {
	cmd         *exec.Cmd
	dir, db     string
	url, pprof  string
	exited      chan struct{}
	exitErr     error
	mu          sync.Mutex
	codes       map[string]chan string // by campus domain
	lines       []string
	codePrinted *regexp.Regexp
}

// startServer runs the real server, as small as GOMAXPROCS and GOMEMLIMIT can
// make this computer, in its own empty folder with its own database.
func startServer(bin, dir string, port int) (*server, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	root, err := os.Getwd()
	if err != nil {
		return nil, err
	}
	key := make([]byte, 32)
	rand.Read(key)
	s := &server{
		dir: dir, db: filepath.Join(dir, "loadtest.db"),
		url: fmt.Sprintf("http://127.0.0.1:%d", port), pprof: fmt.Sprintf("127.0.0.1:%d", port+1),
		exited: make(chan struct{}), codes: map[string]chan string{},
		codePrinted: regexp.MustCompile(`DEV code for a (\S+) mail: (\d{6})`),
	}
	s.cmd = exec.Command(bin)
	s.cmd.Dir = dir // so no .env of yours is read
	// Only what is listed here reaches the server, none of your settings.
	s.cmd.Env = []string{
		"PATH=" + os.Getenv("PATH"), "HOME=" + dir,
		"GOMAXPROCS=2", "GOMEMLIMIT=2500MiB",
		"MEETMATE_DEV=1", fmt.Sprintf("EMAIL_HMAC_KEY=%x", key),
		fmt.Sprintf("LISTEN_ADDR=127.0.0.1:%d", port), "DB_PATH=" + s.db,
		"FILTER_DIR=" + filepath.Join(root, "config", "filter"),
		"WEB_DIR=" + filepath.Join(root, "web", "dist"),
		"PPROF_ADDR=" + s.pprof,
	}
	// Its own group, so Ctrl+C on the tool does not reach it first.
	s.cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	pipe, err := s.cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	s.cmd.Stderr = s.cmd.Stdout
	if err := s.cmd.Start(); err != nil {
		return nil, err
	}
	ready := make(chan struct{})
	go s.read(pipe, ready)
	go func() {
		s.exitErr = s.cmd.Wait()
		close(s.exited)
	}()
	select {
	case <-ready:
		return s, nil
	case <-s.exited:
	case <-time.After(15 * time.Second):
		s.stop()
	}
	return nil, errors.New("the server did not start:\n" + s.tail())
}

func (s *server) read(r io.Reader, ready chan struct{}) {
	sc := bufio.NewScanner(r)
	for sc.Scan() {
		line := sc.Text()
		if m := s.codePrinted.FindStringSubmatch(line); m != nil {
			s.codeFor(m[1]) <- m[2]
			continue
		}
		s.mu.Lock()
		if s.lines = append(s.lines, line); len(s.lines) > 200 {
			s.lines = s.lines[1:]
		}
		s.mu.Unlock()
		if strings.Contains(line, "On this computer") {
			close(ready)
		}
	}
}

func (s *server) codeFor(domain string) chan string {
	s.mu.Lock()
	defer s.mu.Unlock()
	c := s.codes[domain]
	if c == nil {
		c = make(chan string, 16)
		s.codes[domain] = c
	}
	return c
}

func (s *server) tail() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return strings.Join(s.lines, "\n") + "\n"
}

func (s *server) stop() {
	select {
	case <-s.exited:
		return
	default:
	}
	s.cmd.Process.Signal(os.Interrupt)
	s.cmd.Process.Signal(os.Interrupt) // twice: do not wait for chats
	select {
	case <-s.exited:
	case <-time.After(10 * time.Second):
		s.cmd.Process.Kill()
		<-s.exited
	}
}

type account struct {
	cookie string
	campus int
}

// makeAccounts writes campuses, passes and sessions straight into the temporary
// database, exactly as verifying would have.
func (s *server) makeAccounts(n int, campusOf func(i int) int) ([]account, error) {
	if !strings.HasPrefix(s.db, os.TempDir()) {
		return nil, errors.New("refusing to write to a database outside the temporary folder")
	}
	db, err := store.Open(s.db)
	if err != nil {
		return nil, err
	}
	defer db.Close()
	ctx := context.Background()
	until := time.Now().Add(auth.SessionLifetime)
	campuses := map[int]int64{}
	list := make([]account, n)
	for i := range list {
		c := campusOf(i)
		if campuses[c] == 0 {
			row, err := db.EnsureCampus(ctx, fmt.Sprintf("load%d.ac.bd", c))
			if err != nil {
				return nil, err
			}
			campuses[c] = row.ID
		}
		key := make([]byte, 32)
		rand.Read(key)
		pass, err := db.SavePass(ctx, key, campuses[c], until)
		if err != nil {
			return nil, err
		}
		token, hash := auth.NewToken()
		if err := db.CreateSession(ctx, hash, pass, until); err != nil {
			return nil, err
		}
		list[i] = account{cookie: "mm_session=" + token, campus: c}
	}
	return list, nil
}

type sample struct {
	At         float64 `json:"atSeconds"`
	RSS        float64 `json:"rssMiB"`
	CPU        float64 `json:"cpuPercent"` // of one core, since the sample before
	Heap       float64 `json:"heapInUseMiB"`
	Goroutines int     `json:"goroutines"`
}

var (
	heapInUse  = regexp.MustCompile(`# HeapInuse = (\d+)`)
	goroutines = regexp.MustCompile(`goroutine profile: total (\d+)`)
)

func (s *server) get(path string, timeout time.Duration) ([]byte, error) {
	res, err := (&http.Client{Timeout: timeout}).Get("http://" + s.pprof + path)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	return io.ReadAll(res.Body)
}

// online asks the server how many people are connected to it.
func (s *server) online() int {
	res, err := (&http.Client{Timeout: 10 * time.Second}).Get(s.url + "/api/me")
	if err != nil {
		return -1
	}
	defer res.Body.Close()
	var me struct{ Online int }
	json.NewDecoder(res.Body).Decode(&me)
	return me.Online
}

// measure reads the server's size from outside (ps) and inside (pprof).
func (s *server) measure(gc bool) (m sample, cpuTime time.Duration) {
	out, err := exec.Command("ps", "-o", "rss=,time=", "-p", strconv.Itoa(s.cmd.Process.Pid)).Output()
	if f := strings.Fields(string(out)); err == nil && len(f) == 2 {
		kib, _ := strconv.ParseFloat(f[0], 64)
		m.RSS = kib / 1024
		cpuTime = parseCPU(f[1])
	}
	path := "/debug/pprof/heap?debug=1"
	if gc {
		path += "&gc=1"
	}
	if body, err := s.get(path, 10*time.Second); err == nil {
		if f := heapInUse.FindSubmatch(body); f != nil {
			n, _ := strconv.ParseFloat(string(f[1]), 64)
			m.Heap = n / (1 << 20)
		}
	}
	if body, err := s.get("/debug/pprof/goroutine?debug=1", 10*time.Second); err == nil {
		if f := goroutines.FindSubmatch(body); f != nil {
			m.Goroutines, _ = strconv.Atoi(string(f[1]))
		}
	}
	return m, cpuTime
}

// parseCPU reads ps's [[dd-]hh:]mm:ss.ss.
func parseCPU(s string) (d time.Duration) {
	var days int
	if a, rest, ok := strings.Cut(s, "-"); ok {
		days, _ = strconv.Atoi(a)
		s = rest
	}
	var seconds float64
	for _, part := range strings.Split(s, ":") {
		v, _ := strconv.ParseFloat(part, 64)
		seconds = seconds*60 + v
	}
	return time.Duration((float64(days*86400) + seconds) * float64(time.Second))
}
