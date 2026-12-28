package routing_test

import (
	"bufio"
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/goceleris/celeris"
	"github.com/goceleris/celeris/middleware/sse"
	"github.com/goceleris/celeris/middleware/websocket"
	"github.com/goceleris/docs/examples/harness"
)

// What the probes below measure. A handler on /block sleeps dispatchBlock.
// harness.Stalled starts 8 requests on /block, waits 100 ms, then times 16
// quick requests on /quick, each on its own connection. A quick request that
// lands on an event loop that is inside a /block handler waits for it, so the
// worst time is at least dispatchBlock minus those 100 ms (about 500 ms) and,
// with several blocked requests queued on the loop, more. One that is never
// held back takes a few milliseconds. The two thresholds leave 200 ms of
// margin on each side.
const (
	dispatchBlock   = 600 * time.Millisecond
	dispatchDelayed = 300 * time.Millisecond // at or above: the loop was held
	dispatchFree    = 300 * time.Millisecond // below: nothing held the loop
)

// dispatchRegister registers /quick and the blocking route on s. mark is "" (no
// mark), "async" or "sync". A handler must not call t.Fatal or t.Error: on a
// native engine an inline handler runs on the loop and a Goexit ends the loop.
func dispatchRegister(s *celeris.Server, mark string) {
	s.GET("/quick", func(c *celeris.Context) error { return c.String(200, "quick") })
	r := s.GET("/block", func(c *celeris.Context) error {
		time.Sleep(dispatchBlock)
		return c.String(200, "blocked")
	})
	switch mark {
	case "async":
		r.Async()
	case "sync":
		r.Sync()
	}
}

// dispatchStart starts a server with two loops (Workers 1 is refused: the
// minimum of a Workers that is set is 2), so the 8 blocked requests of
// harness.Stalled cover both loops.
func dispatchStart(t *testing.T, e celeris.EngineType, asyncHandlers bool, mark string) string {
	t.Helper()
	return harness.Start(t, celeris.Config{Engine: e, Workers: 2, AsyncHandlers: asyncHandlers}, func(s *celeris.Server) {
		dispatchRegister(s, mark)
	})
}

// dispatchQuickWorks fails unless /quick answers 200: harness.Stalled drops the
// error of a failed request and records the short time of the failure, which
// would read as "not delayed".
func dispatchQuickWorks(t *testing.T, addr string) {
	t.Helper()
	if got := harness.Do(t, addr, "GET", "/quick"); got.Status != 200 || got.Body != "quick" {
		t.Fatalf("GET /quick = %d %q", got.Status, got.Body)
	}
}

// dispatchHeld runs harness.Stalled up to attempts times (3 on a native engine, 1 on Std) and reports whether any
// run held a quick request for dispatchDelayed or more, with every time seen.
// A quick request can miss a held loop only if all 8 blocked requests hash to
// the other of the two loops, which is rare; the repeat makes it negligible.
func dispatchHeld(t *testing.T, addr string, attempts int) (held bool, seen []time.Duration) {
	t.Helper()
	for i := range attempts {
		d := harness.Stalled(t, addr, "/block", "/quick")
		seen = append(seen, d)
		if d >= dispatchDelayed {
			held = true
			break
		}
		if i < attempts-1 {
			time.Sleep(3 * time.Second) // let the blocked requests of this run end
		}
	}
	return held, seen
}

// "A route with no mark runs inline on the event loop of its connection unless
// AsyncHandlers is set; Route.Async never holds the loop whatever the server
// default; with AsyncHandlers a route with no mark is inline until a timed run
// of it blocks, and Route.Sync keeps a route on the loop." On Std every request
// has its own goroutine, so nothing is held.
func TestAsyncHandlersAndDispatch(t *testing.T) {
	harness.EachEngine(t, func(t *testing.T, e celeris.EngineType) {
		native := e != celeris.Std
		attempts := 1
		if native {
			attempts = 3
		}

		// A fresh server per case: the classifier of one case must not leak into
		// the next.
		t.Run("(a) no mark, AsyncHandlers false: inline", func(t *testing.T) {
			addr := dispatchStart(t, e, false, "")
			dispatchQuickWorks(t, addr)
			held, seen := dispatchHeld(t, addr, attempts)
			t.Logf("PROBE dispatch engine=%s case=a asyncHandlers=false mark=none native=%v held=%v quick_worst=%v", e, native, held, seen)
			if native && !held {
				t.Errorf("a route with no mark did not hold the loop: quick requests took %v", seen)
			}
			if !native && held {
				t.Errorf("Std held a quick request for %v: every request has its own goroutine", seen)
			}
			dispatchQuickWorks(t, addr)
		})

		for _, asyncHandlers := range []bool{false, true} {
			name := "(b) Async route, AsyncHandlers false: off the loop"
			if asyncHandlers {
				name = "(b) Async route, AsyncHandlers true: off the loop"
			}
			t.Run(name, func(t *testing.T) {
				addr := dispatchStart(t, e, asyncHandlers, "async")
				dispatchQuickWorks(t, addr)
				worst := harness.Stalled(t, addr, "/block", "/quick")
				t.Logf("PROBE dispatch engine=%s case=b asyncHandlers=%v mark=async quick_worst=%v", e, asyncHandlers, worst)
				if worst >= dispatchFree {
					t.Errorf("a quick request waited %v behind an Async route", worst)
				}
				dispatchQuickWorks(t, addr)
			})
		}

		t.Run("(d) Sync route, AsyncHandlers true: inline", func(t *testing.T) {
			addr := dispatchStart(t, e, true, "sync")
			dispatchQuickWorks(t, addr)
			held, seen := dispatchHeld(t, addr, attempts)
			t.Logf("PROBE dispatch engine=%s case=d asyncHandlers=true mark=sync native=%v held=%v quick_worst=%v", e, native, held, seen)
			if native && !held {
				t.Errorf("a Sync route did not hold the loop: quick requests took %v", seen)
			}
			if !native && held {
				t.Errorf("Std held a quick request for %v: every request has its own goroutine", seen)
			}
			dispatchQuickWorks(t, addr)
		})

		// What the godoc says: with AsyncHandlers a route with no mark runs inline
		// until a timed run of it blocks, then is promoted for a few seconds, and
		// goes back to inline when the promotion expires. Logged, not asserted.
		t.Run("(c) no mark, AsyncHandlers true: promoted after a blocking run", func(t *testing.T) {
			addr := dispatchStart(t, e, true, "")
			dispatchQuickWorks(t, addr)
			first := harness.Stalled(t, addr, "/block", "/quick")
			// Run 1 is over for the quick requests; its blocked requests end within
			// about 2 x dispatchBlock of their start. Wait for that, well inside
			// the promotion (adaptivePromoteTTL is 5 s).
			const gap = 1500 * time.Millisecond
			time.Sleep(gap)
			second := harness.Stalled(t, addr, "/block", "/quick")
			t.Logf("PROBE dispatch engine=%s case=c asyncHandlers=true mark=none run1_quick_worst=%v gap_before_run2=%v run2_quick_worst=%v", e, first, gap, second)
			if native {
				// After the promotion has expired (adaptivePromoteTTL, 5 s) the
				// route is timed inline again.
				const expiry = 8 * time.Second
				time.Sleep(expiry)
				third := harness.Stalled(t, addr, "/block", "/quick")
				t.Logf("PROBE dispatch engine=%s case=c asyncHandlers=true mark=none wait_before_run3=%v run3_quick_worst=%v", e, expiry, third)
			}
			dispatchQuickWorks(t, addr)
		})
	})
}

// dispatchClient opens a connection for every request, as harness.Stalled does.
func dispatchClient() *http.Client {
	return &http.Client{Transport: &http.Transport{DisableKeepAlives: true}, Timeout: 5 * time.Second}
}

// dispatchQuickBurst sends 16 quick requests one after the other, each on its
// own connection, and returns the worst time. Every one must answer 200: a
// request that hangs behind a held loop fails by the 5 s timeout of the client.
func dispatchQuickBurst(t *testing.T, addr string) time.Duration {
	t.Helper()
	var worst time.Duration
	for i := range 16 {
		start := time.Now()
		res, err := dispatchClient().Get("http://" + addr + "/quick")
		if err != nil {
			t.Fatalf("quick request %d: %v (after %v)", i, err, time.Since(start))
		}
		_, _ = io.Copy(io.Discard, res.Body)
		_ = res.Body.Close()
		if res.StatusCode != 200 {
			t.Fatalf("quick request %d: %d", i, res.StatusCode)
		}
		worst = max(worst, time.Since(start))
	}
	return worst
}

// "A WebSocket route and an SSE route need no Async over HTTP/1.1: the
// middleware hands the connection to a goroutine of its own and returns at
// once, so a long-lived connection does not hold the event loop."
func TestWebSocketAndSSERoutesNeedNoAsync(t *testing.T) {
	const (
		streams = 6 // Workers is 2: with 6 held connections both loops very likely own one
		limit   = 2 * time.Second
	)
	harness.EachEngine(t, func(t *testing.T, e celeris.EngineType) {
		t.Run("websocket", func(t *testing.T) {
			addr := harness.Start(t, celeris.Config{Engine: e, Workers: 2}, func(s *celeris.Server) {
				s.GET("/quick", func(c *celeris.Context) error { return c.String(200, "quick") })
				// No Async call.
				s.GET("/ws", websocket.New(websocket.Config{
					Handler: func(c *websocket.Conn) {
						for {
							kind, msg, err := c.ReadMessage()
							if err != nil {
								return
							}
							if err := c.WriteMessage(kind, msg); err != nil {
								return
							}
						}
					},
					IdleTimeout: time.Minute,
				}))
			})
			var held []*harness.WS
			for i := range streams {
				ws, res := harness.DialWS(t, addr, "/ws")
				if ws == nil {
					t.Fatalf("upgrade %d: status %d", i, res.StatusCode)
				}
				held = append(held, ws)
			}
			for i, ws := range held {
				if err := ws.Send(harness.Text, []byte("hello")); err != nil {
					t.Fatalf("send on %d: %v", i, err)
				}
				if op, got, err := ws.Read(); err != nil || op != harness.Text || string(got) != "hello" {
					t.Fatalf("echo on %d: %d %q %v", i, op, got, err)
				}
			}
			worst := dispatchQuickBurst(t, addr)
			t.Logf("PROBE ws_sse engine=%s kind=websocket open=%d quick_worst=%v limit=%v", e, len(held), worst, limit)
			if worst >= limit {
				t.Errorf("a quick request took %v while %d WebSockets were open", worst, len(held))
			}
			// The connections are still served after the burst.
			if err := held[0].Send(harness.Text, []byte("again")); err != nil {
				t.Fatal(err)
			}
			if op, got, err := held[0].Read(); err != nil || op != harness.Text || string(got) != "again" {
				t.Errorf("echo after the burst: %d %q %v", op, got, err)
			}
		})

		t.Run("sse", func(t *testing.T) {
			addr := harness.Start(t, celeris.Config{Engine: e, Workers: 2}, func(s *celeris.Server) {
				s.GET("/quick", func(c *celeris.Context) error { return c.String(200, "quick") })
				// No Async call.
				s.GET("/events", sse.New(sse.Config{
					HeartbeatInterval: -1,
					Handler: func(c *sse.Client) {
						_ = c.SendData("hi")
						<-c.Context().Done()
					},
				}))
			})
			open := 0
			for i := range streams {
				ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
				t.Cleanup(cancel)
				req, _ := http.NewRequestWithContext(ctx, "GET", "http://"+addr+"/events", nil)
				res, err := (&http.Client{Transport: &http.Transport{DisableKeepAlives: true}}).Do(req)
				if err != nil {
					t.Fatalf("stream %d: %v", i, err)
				}
				t.Cleanup(func() { _ = res.Body.Close() })
				if ct := res.Header.Get("Content-Type"); res.StatusCode != 200 || !strings.HasPrefix(ct, "text/event-stream") {
					t.Fatalf("stream %d: %d %q", i, res.StatusCode, ct)
				}
				r := bufio.NewReader(res.Body)
				if line, err := r.ReadString('\n'); err != nil || line != "data: hi\n" {
					t.Fatalf("stream %d: first line %q %v", i, line, err)
				}
				open++
			}
			worst := dispatchQuickBurst(t, addr)
			t.Logf("PROBE ws_sse engine=%s kind=sse open=%d quick_worst=%v limit=%v", e, open, worst, limit)
			if worst >= limit {
				t.Errorf("a quick request took %v while %d streams were open", worst, open)
			}
		})
	})
}
