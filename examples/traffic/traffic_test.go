package traffic_test

import (
	"bytes"
	"io"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/goceleris/celeris"
	"github.com/goceleris/docs/examples/harness"
	ex "github.com/goceleris/docs/examples/traffic"
)

func ok(c *celeris.Context) error { return c.String(200, "ok") }

// "The first Burst requests pass, with the X-RateLimit headers, and the next is 429
// with Retry-After. Each client address has its own bucket."
func TestRateLimit(t *testing.T) {
	harness.EachEngine(t, func(t *testing.T, e celeris.EngineType) {
		addr := harness.Start(t, celeris.Config{Engine: e}, func(s *celeris.Server) { ex.Limited(s); s.GET("/", ok) })
		var last harness.Response
		for i := range 3 {
			last = harness.Do(t, addr, "GET", "/")
			if last.Status != 200 || last.Header.Get("X-RateLimit-Limit") == "" || last.Header.Get("X-RateLimit-Remaining") != string(rune('2'-i)) {
				t.Fatalf("request %d: %d %v", i+1, last.Status, last.Header)
			}
		}
		if last.Header.Get("X-RateLimit-Reset") == "" {
			t.Error("no X-RateLimit-Reset")
		}
		denied := harness.Do(t, addr, "GET", "/")
		if denied.Status != 429 || denied.Header.Get("Retry-After") == "" {
			t.Errorf("fourth request: %d %v", denied.Status, denied.Header)
		}
	})
}

// "After enough failures the breaker opens and answers 503 without calling the
// handler. After the cooldown a success closes it."
func TestCircuitBreaker(t *testing.T) {
	harness.EachEngine(t, func(t *testing.T, e celeris.EngineType) {
		var calls atomic.Int32
		var failing atomic.Bool
		failing.Store(true)
		addr := harness.Start(t, celeris.Config{Engine: e}, func(s *celeris.Server) {
			ex.Protected(s)
			s.GET("/", func(c *celeris.Context) error {
				calls.Add(1)
				if failing.Load() {
					return celeris.NewHTTPError(500, "down")
				}
				return c.String(200, "up")
			})
		})
		for range 4 {
			if got := harness.Do(t, addr, "GET", "/"); got.Status != 500 {
				t.Fatalf("a failing call: %d", got.Status)
			}
		}
		before := calls.Load()
		if got := harness.Do(t, addr, "GET", "/"); got.Status != 503 || calls.Load() != before {
			t.Errorf("open: %d, the handler ran = %v", got.Status, calls.Load() != before)
		}
		failing.Store(false)
		time.Sleep(1200 * time.Millisecond)
		if got := harness.Do(t, addr, "GET", "/"); got.Status != 200 {
			t.Errorf("after the cooldown: %d", got.Status)
		}
		if got := harness.Do(t, addr, "GET", "/"); got.Status != 200 {
			t.Errorf("closed again: %d", got.Status)
		}
	})
}

// "A handler that does not finish before the deadline is answered with 503."
func TestTimeout(t *testing.T) {
	harness.EachEngine(t, func(t *testing.T, e celeris.EngineType) {
		addr := harness.Start(t, celeris.Config{Engine: e}, func(s *celeris.Server) { ex.Bounded(s) })
		begin := time.Now()
		got := harness.Do(t, addr, "GET", "/slow")
		if got.Status != 503 || time.Since(begin) > time.Second {
			t.Errorf("%d after %v", got.Status, time.Since(begin))
		}
	})
}

// "A body over the limit is 413. With ContentLengthRequired, a request without a
// length is 411."
func TestBodyLimit(t *testing.T) {
	harness.EachEngine(t, func(t *testing.T, e celeris.EngineType) {
		addr := harness.Start(t, celeris.Config{Engine: e}, func(s *celeris.Server) { ex.Capped(s); s.POST("/", ok) })
		if got := harness.Upload(t, addr, 512); got != 200 {
			t.Errorf("under the limit: %d", got)
		}
		if got := harness.Upload(t, addr, 2048); got != 413 {
			t.Errorf("over the limit: %d", got)
		}
	})
}

// "Concurrent identical requests run the handler once, and the waiters carry
// x-singleflight: HIT."
func TestSingleflight(t *testing.T) {
	harness.EachEngine(t, func(t *testing.T, e celeris.EngineType) {
		var loads atomic.Int32
		addr := harness.Start(t, celeris.Config{Engine: e}, func(s *celeris.Server) {
			ex.Coalesced(s, func() string { loads.Add(1); time.Sleep(300 * time.Millisecond); return "report" })
		})
		var wg sync.WaitGroup
		var hits atomic.Int32
		for range 6 {
			wg.Go(func() {
				res, err := http.Get("http://" + addr + "/report")
				if err != nil {
					return
				}
				defer res.Body.Close()
				if res.Header.Get("X-Singleflight") == "HIT" {
					hits.Add(1)
				}
			})
		}
		wg.Wait()
		if loads.Load() != 1 || hits.Load() < 1 {
			t.Errorf("the handler ran %d times, %d responses were hits", loads.Load(), hits.Load())
		}
	})
}

// "A request with a key runs once, a retry gets the same response, a duplicate while the
// first is running is 409, and a request without a key passes through."
func TestIdempotency(t *testing.T) {
	harness.EachEngine(t, func(t *testing.T, e celeris.EngineType) {
		var runs atomic.Int32
		addr := harness.Start(t, celeris.Config{Engine: e}, func(s *celeris.Server) {
			ex.Once(s)
			s.POST("/pay", func(c *celeris.Context) error {
				n := runs.Add(1)
				time.Sleep(300 * time.Millisecond)
				return c.String(201, "paid %d", n)
			}).Async()
		})
		post := func(key string) (int, string) {
			req, _ := http.NewRequest("POST", "http://"+addr+"/pay", bytes.NewReader([]byte("x")))
			if key != "" {
				req.Header.Set("Idempotency-Key", key)
			}
			res, err := http.DefaultClient.Do(req)
			if err != nil {
				t.Fatal(err)
			}
			defer res.Body.Close()
			b, _ := io.ReadAll(res.Body)
			return res.StatusCode, strings.TrimSpace(string(b))
		}
		first := make(chan [2]any, 1)
		go func() { s, b := post("k1"); first <- [2]any{s, b} }()
		time.Sleep(100 * time.Millisecond)
		if s, _ := post("k1"); s != 409 {
			t.Errorf("a duplicate in flight: %d", s)
		}
		if r := <-first; r[0].(int) != 201 || r[1].(string) != "paid 1" {
			t.Errorf("the first: %v", r)
		}
		if s, b := post("k1"); s != 201 || b != "paid 1" || runs.Load() != 1 {
			t.Errorf("the retry: %d %q after %d runs", s, b, runs.Load())
		}
		if s, b := post(""); s != 201 || b != "paid 2" {
			t.Errorf("without a key: %d %q", s, b)
		}
	})
}
