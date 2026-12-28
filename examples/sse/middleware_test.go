package events_test

import (
	"io"
	"net/http"
	"testing"
	"time"

	"github.com/goceleris/celeris"
	"github.com/goceleris/celeris/middleware/cache"
	"github.com/goceleris/celeris/middleware/etag"
	"github.com/goceleris/celeris/middleware/idempotency"
	"github.com/goceleris/celeris/middleware/singleflight"
	"github.com/goceleris/celeris/middleware/sse"
	"github.com/goceleris/celeris/middleware/timeout"
	"github.com/goceleris/docs/examples/harness"
)

// quiet is a stream that sends one event and waits for its client or for the
// deadline of a middleware.
func quiet() celeris.HandlerFunc {
	return sse.New(sse.Config{
		HeartbeatInterval: -1,
		Handler: func(c *sse.Client) {
			_ = c.SendData("hi")
			<-c.Context().Done()
		},
	})
}

// "`etag`, `cache` and `singleflight` answer it with 500. Skip the route of the
// stream in each of them."
func TestBufferingMiddlewareRefusesAStream(t *testing.T) {
	harness.EachEngine(t, func(t *testing.T, e celeris.EngineType) {
		for _, tc := range []struct {
			name string
			mw   func(skip []string) celeris.HandlerFunc
		}{
			{"etag", func(skip []string) celeris.HandlerFunc { return etag.New(etag.Config{SkipPaths: skip}) }},
			{"cache", func(skip []string) celeris.HandlerFunc { return cache.New(cache.Config{SkipPaths: skip}) }},
			{"singleflight", func(skip []string) celeris.HandlerFunc {
				return singleflight.New(singleflight.Config{SkipPaths: skip})
			}},
		} {
			for _, skip := range []bool{false, true} {
				name := tc.name
				if skip {
					name += "/skipped"
				}
				t.Run(name, func(t *testing.T) {
					var paths []string
					if skip {
						paths = []string{"/e"}
					}
					addr := harness.Start(t, celeris.Config{Engine: e}, func(s *celeris.Server) {
						s.Use(tc.mw(paths))
						s.GET("/e", quiet()).Async()
					})
					s := open(t, h1(), "http://"+addr+"/e")
					want := 500
					if skip {
						want = 200
					}
					if s.res.StatusCode != want {
						t.Errorf("%d, want %d", s.res.StatusCode, want)
					}
					if skip {
						s.expect(t, "data: hi")
					}
				})
			}
		}
	})
}

// "A stream of server-sent events, or any stream that watches its request
// context, ends at the deadline. With `Preemptive` it is refused with a 500.
// Skip the routes that stream." "`timeout` ends it at the deadline".
func TestTimeoutEndsAStream(t *testing.T) {
	const deadline = 600 * time.Millisecond
	harness.EachEngine(t, func(t *testing.T, e celeris.EngineType) {
		for _, tc := range []struct {
			name       string
			cfg        timeout.Config
			status     int
			minElapsed time.Duration
			maxElapsed time.Duration
		}{
			{"cooperative", timeout.Config{Timeout: deadline}, 200, deadline - 100*time.Millisecond, 4 * time.Second},
			{"preemptive", timeout.Config{Timeout: deadline, Preemptive: true}, 500, 0, 4 * time.Second},
			{"skipped", timeout.Config{Timeout: deadline, SkipPaths: []string{"/e"}}, 200, 2 * time.Second, 0},
		} {
			t.Run(tc.name, func(t *testing.T) {
				addr := harness.Start(t, celeris.Config{Engine: e}, func(s *celeris.Server) {
					s.Use(timeout.New(tc.cfg))
					s.GET("/e", quiet()).Async()
				})
				start := time.Now()
				s := open(t, h1(), "http://"+addr+"/e")
				if s.res.StatusCode != tc.status {
					t.Fatalf("%d, want %d", s.res.StatusCode, tc.status)
				}
				if tc.maxElapsed == 0 {
					// Not ended by the deadline: still open well after it.
					done := make(chan error, 1)
					go func() { _, err := io.Copy(io.Discard, s.r); done <- err }()
					select {
					case <-done:
						t.Errorf("the stream ended after %v", time.Since(start))
					case <-time.After(tc.minElapsed):
					}
					s.cancel()
					return
				}
				_, err := io.Copy(io.Discard, s.r)
				elapsed := time.Since(start)
				if tc.status == 200 && err != nil && err != io.EOF {
					t.Logf("read: %v", err)
				}
				if elapsed < tc.minElapsed || elapsed > tc.maxElapsed {
					t.Errorf("ended after %v, want between %v and %v", elapsed, tc.minElapsed, tc.maxElapsed)
				}
			})
		}
	})
}

// "The middleware buffers the response, so a request it handles cannot stream.
// Skip the routes that stream." For idempotency, a request that carries a key.
func TestIdempotencyRefusesAStream(t *testing.T) {
	harness.EachEngine(t, func(t *testing.T, e celeris.EngineType) {
		for _, skip := range []bool{false, true} {
			name := "refused"
			if skip {
				name = "skipped"
			}
			t.Run(name, func(t *testing.T) {
				var paths []string
				if skip {
					paths = []string{"/e"}
				}
				addr := harness.Start(t, celeris.Config{Engine: e}, func(s *celeris.Server) {
					s.Use(idempotency.New(idempotency.Config{SkipPaths: paths}))
					s.POST("/e", quiet()).Async()
				})
				req, _ := http.NewRequest("POST", "http://"+addr+"/e", nil)
				req.Header.Set("Idempotency-Key", "k-"+name)
				res, err := h1().Do(req)
				if err != nil {
					t.Fatal(err)
				}
				defer res.Body.Close()
				want := 500
				if skip {
					want = 200
				}
				if res.StatusCode != want {
					t.Errorf("%d, want %d", res.StatusCode, want)
				}
			})
		}
	})
}
