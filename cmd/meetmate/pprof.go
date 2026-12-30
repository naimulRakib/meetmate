package main

import (
	"fmt"
	"log"
	"net"
	"net/http"
	"net/http/pprof"
	"runtime"
)

// serveProfiles listens apart from the app. config has already made sure this is
// dev mode and 127.0.0.1.
func serveProfiles(addr string) error {
	l, err := net.Listen("tcp", addr)
	if err != nil {
		return fmt.Errorf("pprof: %w", err)
	}
	runtime.SetMutexProfileFraction(100)
	runtime.SetBlockProfileRate(1_000_000) // about one sample per millisecond blocked
	mux := http.NewServeMux()
	mux.HandleFunc("/debug/pprof/", pprof.Index)
	mux.HandleFunc("/debug/pprof/profile", pprof.Profile)
	mux.HandleFunc("/debug/pprof/symbol", pprof.Symbol)
	mux.HandleFunc("/debug/pprof/trace", pprof.Trace)
	go func() {
		if err := http.Serve(l, mux); err != nil {
			log.Printf("pprof: %v", err)
		}
	}()
	fmt.Printf("Profiles: http://%s/debug/pprof/\n", l.Addr())
	return nil
}
