package behaviour_test

import (
	"io"
	"net/http"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/goceleris/celeris"
	"github.com/goceleris/celeris/middleware/cache"
	"github.com/goceleris/celeris/middleware/singleflight"
	"github.com/goceleris/docs/examples/harness"
)

// What the coalescing middleware (singleflight, and cache with its default
// coalescing of misses) does with a leader that takes 600 ms, eight followers that
// arrive 100 ms later and 24 requests to an instant route 100 ms after that, each on
// a new connection, on a server with two loops.
type coalescing struct {
	runs int32 // handler runs for the eight followers and the leader
	fast int   // instant requests answered within 150 ms, of 24
}

func coalesce(t *testing.T, e celeris.EngineType, mw celeris.HandlerFunc, async bool) coalescing {
	t.Helper()
	var runs atomic.Int32
	addr := harness.Start(t, celeris.Config{Engine: e, Workers: 2}, func(s *celeris.Server) {
		r := s.GET("/slow", mw, func(c *celeris.Context) error {
			runs.Add(1)
			time.Sleep(600 * time.Millisecond)
			return c.String(200, "done")
		})
		if async {
			r.Async()
		}
		s.GET("/ping", func(c *celeris.Context) error { return c.String(200, "pong") })
	})
	get := func(path string) time.Duration {
		client := &http.Client{Transport: &http.Transport{DisableKeepAlives: true}}
		start := time.Now()
		if res, err := client.Get("http://" + addr + path); err == nil {
			_, _ = io.Copy(io.Discard, res.Body)
			_ = res.Body.Close()
		}
		return time.Since(start)
	}
	all := func(n int, path string) []time.Duration {
		out := make([]time.Duration, n)
		var wg sync.WaitGroup
		for i := range out {
			wg.Add(1)
			go func() { defer wg.Done(); out[i] = get(path) }()
		}
		wg.Wait()
		return out
	}
	var wg sync.WaitGroup
	wg.Add(2)
	go func() { defer wg.Done(); get("/slow") }()
	time.Sleep(100 * time.Millisecond)
	go func() { defer wg.Done(); all(8, "/slow") }()
	time.Sleep(100 * time.Millisecond)
	var got coalescing
	for _, d := range all(24, "/ping") {
		if d < 150*time.Millisecond {
			got.fast++
		}
	}
	wg.Wait()
	got.runs = runs.Load()
	t.Logf("handler runs %d of 9, %d of 24 instant requests fast", got.runs, got.fast)
	return got
}

func coalescers() map[string]func() celeris.HandlerFunc {
	return map[string]func() celeris.HandlerFunc{
		"singleflight": func() celeris.HandlerFunc { return singleflight.New() },
		"cache":        func() celeris.HandlerFunc { return cache.New(cache.Config{TTL: time.Minute}) },
	}
}

// "On an Async route the followers wait for the leader and take its response, and the
// server goes on serving other requests."
func TestCoalescingAsync(t *testing.T) {
	for name, mw := range coalescers() {
		t.Run(name, func(t *testing.T) {
			harness.EachEngine(t, func(t *testing.T, e celeris.EngineType) {
				got := coalesce(t, e, mw(), true)
				if got.runs != 1 || got.fast < 22 {
					t.Errorf("handler runs %d (want 1), fast %d of 24", got.runs, got.fast)
				}
			})
		})
	}
}

// "On a native engine, a route without Async waits on the event loop: a follower
// holds the loop that read it, and one on the leader's loop runs its own handler
// after the leader."
func TestCoalescingInlineHoldsLoops(t *testing.T) {
	for name, mw := range coalescers() {
		t.Run(name, func(t *testing.T) {
			harness.EachEngine(t, func(t *testing.T, e celeris.EngineType) {
				got := coalesce(t, e, mw(), false)
				// A follower on the leader's loop runs its own handler after the
				// leader, so nine runs mean that all eight followers reached that
				// loop and the other held none (one draw in 256 of the kernel's
				// spread). Such a draw says nothing of a loop that holds a
				// follower: draw again.
				for try := 1; e != celeris.Std && got.runs == 9 && try < 4; try++ {
					t.Logf("no follower on the second loop; again")
					got = coalesce(t, e, mw(), false)
				}
				if e != celeris.Std && got.runs == 9 {
					t.Fatal("four draws, and in each no follower reached the second loop")
				}
				if e == celeris.Std {
					if got.runs != 1 || got.fast < 22 {
						t.Errorf("std: handler runs %d (want 1), fast %d of 24", got.runs, got.fast)
					}
					return
				}
				if got.fast > 3 {
					t.Errorf("%d of 24 instant requests were fast", got.fast)
				}
			})
		})
	}
}
