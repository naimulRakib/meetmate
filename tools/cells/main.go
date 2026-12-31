// Command cells runs several cells and the front door on this computer, to try
// the setup for very many people. One server is enough for ordinary use:
// go run ./tools/start.
//
//	go run ./tools/cells -n 3
package main

import (
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"time"
)

func main() {
	log.SetFlags(0)
	n := flag.Int("n", 3, "how many cells")
	port := flag.Int("port", 8080, "port of the front door; the cells use the next ones")
	dir := flag.String("dir", "data/cells", "folder with a database for each cell")
	direct := flag.Bool("direct", false, "chat connections go straight to the cells, as online; only works on this computer")
	flag.Parse()
	if _, err := os.Stat(".env"); err != nil {
		log.Fatal("run go run ./tools/start once first: it makes .env and builds the page")
	}
	if _, err := os.Stat("web/dist/index.html"); err != nil {
		log.Fatal("no page: cd web && npm ci && npm run build")
	}
	// Changing the number would send people to cells that do not know them.
	if old, _ := filepath.Glob(filepath.Join(*dir, "*.db")); len(old) > 0 && len(old) != *n {
		log.Fatalf("%s holds %d cells. Use -n %d, or make more with go run ./tools/split", *dir, len(old), len(old))
	}
	exe := ""
	if runtime.GOOS == "windows" {
		exe = ".exe"
	}
	for _, name := range []string{"meetmate", "front"} {
		c := exec.Command("go", "build", "-o", filepath.Join("bin", name+exe), "./cmd/"+name)
		c.Stdout, c.Stderr = os.Stdout, os.Stderr
		if err := c.Run(); err != nil {
			log.Fatal(err)
		}
	}

	signals := make(chan os.Signal, 2)
	signal.Notify(signals, os.Interrupt, syscall.SIGTERM)
	door := fmt.Sprintf(":%d", *port)
	var addresses, sockets []string
	var running []*exec.Cmd
	var all sync.WaitGroup
	start := func(name string, env ...string) {
		c := exec.Command("." + string(filepath.Separator) + filepath.Join("bin", name+exe))
		c.Env = append(os.Environ(), env...)
		c.Stdout, c.Stderr = os.Stdout, os.Stderr
		if err := c.Start(); err != nil {
			log.Fatal(err)
		}
		running = append(running, c)
		all.Add(1)
		go func() { defer all.Done(); c.Wait() }()
	}
	for i := range *n {
		at := fmt.Sprintf("127.0.0.1:%d", *port+1+i)
		env := []string{
			fmt.Sprintf("CELL=%d", i), fmt.Sprintf("CELLS=%d", *n), "LISTEN_ADDR=" + at, "FRONT_ADDR=" + door, "TRUST_PROXY=1",
			"DB_PATH=" + filepath.Join(*dir, fmt.Sprintf("%d.db", i)), fmt.Sprintf("ADMIN_ADDR=127.0.0.1:%d", *port+101+i), "CELL_URL=",
		}
		if *direct {
			socket := fmt.Sprintf("ws://localhost:%d", *port+1+i)
			env[len(env)-1] += socket
			sockets = append(sockets, socket)
		}
		addresses = append(addresses, "http://"+at)
		start("meetmate", env...)
	}
	for _, a := range addresses {
		for i := 0; ; i++ {
			if res, err := http.Get(a + "/api/me"); err == nil {
				res.Body.Close()
				break
			}
			if i == 100 {
				log.Fatal(a, " did not start")
			}
			time.Sleep(100 * time.Millisecond)
		}
	}
	start("front", "FRONT_ADDR="+door, "TRUST_PROXY=", "CELL_ADDRS="+strings.Join(addresses, ","), "CELL_SOCKETS="+strings.Join(sockets, ","))
	fmt.Printf("\nOpen http://localhost:%d  (%d cells behind it)\n", *port, *n)

	// Ctrl+C reaches every program by itself; SIGTERM is passed on.
	go func() {
		for s := range signals {
			if s == syscall.SIGTERM {
				for _, c := range running {
					c.Process.Signal(s)
				}
			}
		}
	}()
	all.Wait()
}
