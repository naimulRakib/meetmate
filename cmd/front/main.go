// The front door of a MeetMate made of several cells. It serves the page, sends
// every request to the cell of the person making it, and keeps nothing, so any
// number of copies can run side by side.
package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os/signal"
	"syscall"
	"time"

	"meetmate/internal/config"
	"meetmate/internal/front"
)

func main() {
	cfg, err := config.LoadFront(".env")
	if err != nil {
		log.Fatal(err)
	}
	server := &http.Server{Addr: cfg.Listen, Handler: front.New(cfg), ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout: 30 * time.Second, IdleTimeout: 2 * time.Minute}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	go func() {
		<-ctx.Done()
		wait, done := context.WithTimeout(context.Background(), 5*time.Second)
		defer done()
		server.Shutdown(wait)
	}()
	fmt.Printf("Front door on %s for %d cells\n", cfg.Listen, len(cfg.Cells))
	if err := server.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
		log.Fatal(err)
	}
}
