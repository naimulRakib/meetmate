// The one command: go run ./tools/start
// It creates .env on first run, builds the page and the server, and runs it.
package main

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"log"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
)

func main() {
	log.SetFlags(0)
	if _, err := os.Stat("go.mod"); err != nil {
		log.Fatal("run this from the project folder")
	}
	if err := createEnv(); err != nil {
		log.Fatal(err)
	}
	if _, err := os.Stat("web/node_modules"); err != nil {
		must(run("web", "npm", "ci"))
	}
	must(run("web", "npm", "run", "build"))

	bin := filepath.Join("bin", "meetmate")
	if runtime.GOOS == "windows" {
		bin += ".exe"
	}
	must(run(".", "go", "build", "-o", bin, "./cmd/meetmate"))

	server := exec.Command("." + string(filepath.Separator) + bin)
	server.Stdin, server.Stdout, server.Stderr = os.Stdin, os.Stdout, os.Stderr
	// Ctrl+C reaches the server by itself; we only wait for it. SIGTERM does not.
	signals := make(chan os.Signal, 2)
	signal.Notify(signals, os.Interrupt, syscall.SIGTERM)
	must(server.Start())
	go func() {
		for s := range signals {
			if s == syscall.SIGTERM {
				server.Process.Signal(s)
			}
		}
	}()
	if err := server.Wait(); err != nil {
		os.Exit(1)
	}
}

func createEnv() error {
	if _, err := os.Stat(".env"); !errors.Is(err, os.ErrNotExist) {
		return err
	}
	example, err := os.ReadFile(".env.example")
	if err != nil {
		return err
	}
	key := make([]byte, 32)
	rand.Read(key)
	env := strings.Replace(string(example), "EMAIL_HMAC_KEY=", "EMAIL_HMAC_KEY="+hex.EncodeToString(key), 1)
	log.Print("Created .env with a new EMAIL_HMAC_KEY (dev mode).")
	return os.WriteFile(".env", []byte(env), 0o600)
}

func run(dir, name string, args ...string) error {
	c := exec.Command(name, args...)
	c.Dir, c.Stdout, c.Stderr = dir, os.Stdout, os.Stderr
	return c.Run()
}

func must(err error) {
	if err != nil {
		log.Fatal(err)
	}
}
