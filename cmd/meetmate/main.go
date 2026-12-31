// MeetMate server.
package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"meetmate/internal/admin"
	"meetmate/internal/alert"
	"meetmate/internal/auth"
	"meetmate/internal/chat"
	"meetmate/internal/config"
	"meetmate/internal/filter"
	"meetmate/internal/mail"
	"meetmate/internal/store"
	"meetmate/internal/web"
)

const drainFor = 5 * time.Minute

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	cfg, err := config.Load(".env")
	if err != nil {
		return err
	}
	db, err := store.Open(cfg.DBPath)
	if err != nil {
		return fmt.Errorf("database: %w", err)
	}
	defer db.Close()

	var sender mail.Sender = mail.SMTP{SMTP: cfg.SMTP}
	if cfg.Dev && cfg.SMTP.Host == "" {
		sender = mail.Terminal{Out: os.Stdout}
	}
	if cfg.Pprof != "" {
		if err := serveProfiles(cfg.Pprof); err != nil {
			return err
		}
	}
	words, err := filter.Load(cfg.FilterDir)
	if err != nil {
		return err
	}
	hub := chat.NewHub(db, words)
	hub.Hours, hub.Alerts = cfg.Hours, alert.Terminal{Out: os.Stdout}
	hub.CheckHours()
	app := web.New(cfg, db, sender, hub)

	listener, err := net.Listen("tcp", cfg.Listen)
	if err != nil {
		return err
	}
	server := &http.Server{Handler: app.Handler(), ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout: 30 * time.Second, IdleTimeout: 2 * time.Minute} // a WebSocket is free of these once open
	failed := make(chan error, 1)
	go func() { failed <- server.Serve(listener) }()

	if cfg.Dev {
		fmt.Printf("DEV MODE: codes are printed here.\nOn this computer: http://localhost:%s\n", cfg.Port())
		for _, ip := range config.LANAddresses() {
			fmt.Printf("On your phone (same Wi-Fi): http://%s:%s\n", ip, cfg.Port())
		}
	} else {
		fmt.Printf("MeetMate listening on %s for %s\n", cfg.Listen, cfg.Origin)
	}

	if cfg.Hours.Set() {
		fmt.Printf("Matching is open %s.\n", cfg.Hours)
	}

	var adminServer *http.Server
	if cfg.AdminHash == "" {
		fmt.Println("Admin is off. To turn it on: go run ./tools/admin-password")
	} else {
		if err := auth.ValidHash(cfg.AdminHash); err != nil {
			return err
		}
		l, err := net.Listen("tcp", cfg.AdminAddr)
		if err != nil {
			return fmt.Errorf("admin: %w", err)
		}
		pages := admin.New(cfg, db, hub)
		adminServer = &http.Server{Handler: pages.Handler(), ReadHeaderTimeout: 10 * time.Second,
			ReadTimeout: 30 * time.Second, IdleTimeout: 2 * time.Minute}
		adminServer.RegisterOnShutdown(pages.Close)
		go func() { failed <- adminServer.Serve(l) }()
		fmt.Printf("Admin: http://%s\n", l.Addr())
	}

	clean := func() {
		app.Sweep()
		if err := db.Cleanup(context.Background(), time.Now()); err != nil {
			log.Printf("cleanup: %v", err)
		}
		if cfg.DailyBackup {
			if err := db.DailyBackup(context.Background(), time.Now()); err != nil {
				log.Printf("DAILY BACKUP FAILED: %v", err)
			}
		}
	}
	clean()
	tick := time.NewTicker(time.Hour)
	defer tick.Stop()
	sweep := time.NewTicker(time.Minute)
	defer sweep.Stop()
	reload := time.NewTicker(3 * time.Second)
	defer reload.Stop()
	broken := ""
	clock := time.NewTicker(time.Second)
	defer clock.Stop()
	signals := make(chan os.Signal, 2)
	signal.Notify(signals, os.Interrupt, syscall.SIGTERM)

	for {
		select {
		case <-tick.C:
			clean()
		case <-sweep.C:
			hub.Sweep()
		case <-clock.C:
			hub.CheckHours()
		case <-reload.C:
			changed, err := words.Reload()
			switch {
			case err != nil && err.Error() != broken:
				broken = err.Error()
				log.Printf("word lists not reloaded, keeping the old ones: %v", err)
			case changed:
				broken = ""
				log.Print("word lists reloaded")
			}
		case err := <-failed:
			return err
		case <-signals:
			fmt.Println("Stopping: no new matches. Waiting up to 5 minutes for open chats (press Ctrl+C again to quit now).")
			ctx, cancel := context.WithTimeout(context.Background(), drainFor)
			defer cancel()
			go func() {
				<-signals
				cancel()
			}()
			hub.Shutdown(ctx)
			stop, done := context.WithTimeout(context.Background(), 5*time.Second)
			defer done()
			if adminServer != nil {
				adminServer.Shutdown(stop)
			}
			if err := server.Shutdown(stop); err != nil && !errors.Is(err, context.DeadlineExceeded) {
				return err
			}
			return nil
		}
	}
}
