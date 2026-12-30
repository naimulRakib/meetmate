//go:build !windows

package main

import (
	"math"
	"sync/atomic"
	"time"
)

// histogram counts durations in 100 µs steps up to a minute.
type histogram struct {
	buckets [600_001]atomic.Uint32
	max     atomic.Int64
}

func (h *histogram) add(d time.Duration) {
	i := min(max(int(d/(100*time.Microsecond)), 0), len(h.buckets)-1)
	h.buckets[i].Add(1)
	for {
		old := h.max.Load()
		if int64(d) <= old || h.max.CompareAndSwap(old, int64(d)) {
			return
		}
	}
}

type quantiles struct {
	Count int     `json:"count"`
	P50   float64 `json:"p50ms"`
	P95   float64 `json:"p95ms"`
	P99   float64 `json:"p99ms"`
	Max   float64 `json:"maxms"`
}

func (h *histogram) summary() quantiles {
	total := 0
	for i := range h.buckets {
		total += int(h.buckets[i].Load())
	}
	q := quantiles{Count: total, Max: math.Round(float64(h.max.Load())/1e5) / 10}
	seen := 0
	for i := range h.buckets {
		n := int(h.buckets[i].Load())
		if n == 0 {
			continue
		}
		before := seen
		seen += n
		at := float64(i+1) / 10 // upper edge, in ms
		for _, p := range []struct {
			q float64
			v *float64
		}{{0.50, &q.P50}, {0.95, &q.P95}, {0.99, &q.P99}} {
			if want := int(math.Ceil(p.q * float64(total))); before < want && seen >= want {
				*p.v = at
			}
		}
	}
	return q
}
