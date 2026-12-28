package traffic_test

import (
	"errors"
	"io"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/goceleris/celeris"
	"github.com/goceleris/celeris/middleware/idempotency"
	"github.com/goceleris/celeris/middleware/singleflight"
	"github.com/goceleris/celeris/middleware/timeout"
	"github.com/goceleris/docs/examples/harness"
)

// herd sends n requests at once to path and returns their status codes and
// bodies, and how many carried x-singleflight: HIT.
func herd(addr, path string, n int) (codes []int, bodies []string, hits int) {
	var mu sync.Mutex
	var wg sync.WaitGroup
	for range n {
		wg.Go(func() {
			res, err := (&http.Client{Transport: &http.Transport{DisableKeepAlives: true}, Timeout: 10 * time.Second}).Get("http://" + addr + path)
			mu.Lock()
			defer mu.Unlock()
			if err != nil {
				codes, bodies = append(codes, 0), append(bodies, err.Error())
				return
			}
			defer res.Body.Close()
			b, _ := io.ReadAll(res.Body)
			codes, bodies = append(codes, res.StatusCode), append(bodies, string(b))
			if res.Header.Get("X-Singleflight") == "HIT" {
				hits++
			}
		})
	}
	wg.Wait()
	return
}

// "If the first request fails, the others get the same error."
func TestSingleflightFailureReachesTheOthers(t *testing.T) {
	harness.EachEngine(t, func(t *testing.T, e celeris.EngineType) {
		var runs atomic.Int32
		addr := harness.Start(t, celeris.Config{Engine: e}, func(s *celeris.Server) {
			s.GET("/x", singleflight.New(), func(*celeris.Context) error {
				runs.Add(1)
				time.Sleep(400 * time.Millisecond)
				return celeris.NewHTTPError(418, "teapot")
			}).Async()
		})
		codes, _, _ := herd(addr, "/x", 6)
		for _, c := range codes {
			if c != 418 {
				t.Errorf("a request got %d, want the error of the first, 418 (%v)", c, codes)
				break
			}
		}
		if runs.Load() != 1 {
			t.Errorf("the handler ran %d times, want 1", runs.Load())
		}
	})
}

// "... unless it failed because its own client left or its deadline passed. Then
// each of them runs the handler."
func TestSingleflightFirstDeadlinePassed(t *testing.T) {
	harness.EachEngine(t, func(t *testing.T, e celeris.EngineType) {
		var runs atomic.Int32
		addr := harness.Start(t, celeris.Config{Engine: e}, func(s *celeris.Server) {
			s.Use(timeout.New(timeout.Config{Timeout: 500 * time.Millisecond}))
			s.GET("/x", singleflight.New(), func(c *celeris.Context) error {
				if runs.Add(1) == 1 {
					<-c.Context().Done() // the first request runs until its deadline
					return c.Context().Err()
				}
				return c.String(200, "mine")
			}).Async()
		})
		first := make(chan int, 1)
		go func() { codes, _, _ := herd(addr, "/x", 1); first <- codes[0] }()
		time.Sleep(150 * time.Millisecond)
		codes, bodies, hits := herd(addr, "/x", 4)
		<-first
		for i, c := range codes {
			if c != 200 || bodies[i] != "mine" {
				t.Errorf("a waiter got %d %q, want 200 from its own run of the handler", c, bodies[i])
			}
		}
		if hits != 0 || runs.Load() != 5 {
			t.Errorf("%d hits and %d runs, want none and 5", hits, runs.Load())
		}
	})
}

// "They also do when the first one sent its response itself or took over the
// connection."
func TestSingleflightFirstSentItself(t *testing.T) {
	harness.EachEngine(t, func(t *testing.T, e celeris.EngineType) {
		for _, tc := range []struct {
			name  string
			serve celeris.HandlerFunc
		}{
			{"flushed", func(c *celeris.Context) error {
				if err := c.String(200, "sent"); err != nil {
					return err
				}
				err := c.FlushResponse()
				time.Sleep(400 * time.Millisecond)
				return err
			}},
			{"took over", func(c *celeris.Context) error {
				conn, err := c.Hijack()
				if err != nil {
					return err
				}
				time.Sleep(400 * time.Millisecond)
				_, _ = io.WriteString(conn, "HTTP/1.1 200 OK\r\nContent-Length: 4\r\nConnection: close\r\n\r\nsent")
				return conn.Close()
			}},
		} {
			t.Run(tc.name, func(t *testing.T) {
				if tc.name == "took over" && e == celeris.IOUring {
					t.Skip("known limit: Hijack returns an error on io_uring once a route is Async")
				}
				var runs atomic.Int32
				addr := harness.Start(t, celeris.Config{Engine: e}, func(s *celeris.Server) {
					s.GET("/x", singleflight.New(), func(c *celeris.Context) error {
						runs.Add(1)
						return tc.serve(c)
					}).Async()
				})
				codes, bodies, hits := herd(addr, "/x", 4)
				for i, c := range codes {
					if c != 200 || bodies[i] != "sent" {
						t.Errorf("a request got %d %q, want 200 and the body of its own run", c, bodies[i])
					}
				}
				if hits != 0 || runs.Load() != 4 {
					t.Errorf("%d hits and %d runs, want none and 4", hits, runs.Load())
				}
			})
		}
	})
}

// key sends one POST with an Idempotency-Key and returns the status and body.
func key(t *testing.T, addr, k string) (int, string) {
	t.Helper()
	req, _ := http.NewRequest("POST", "http://"+addr+"/pay", strings.NewReader("x"))
	req.Header.Set("Idempotency-Key", k)
	res, err := (&http.Client{Transport: &http.Transport{DisableKeepAlives: true}, Timeout: 10 * time.Second}).Do(req)
	if err != nil {
		return 0, err.Error()
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	return res.StatusCode, string(b)
}

// "If the first request fails, its key is released, and a retry runs the handler
// again. The same holds for a response larger than `MaxBodyBytes`, which is sent
// and not stored."
func TestIdempotencyReleasesTheKey(t *testing.T) {
	harness.EachEngine(t, func(t *testing.T, e celeris.EngineType) {
		var runs atomic.Int32
		addr := harness.Start(t, celeris.Config{Engine: e}, func(s *celeris.Server) {
			s.Use(idempotency.New(idempotency.Config{MaxBodyBytes: 16}))
			s.POST("/pay", func(c *celeris.Context) error {
				switch c.Header("idempotency-key") {
				case "fails":
					if runs.Add(1) == 1 {
						return celeris.NewHTTPError(500, "first attempt")
					}
					return c.String(201, "second")
				default: // large
					runs.Add(1)
					return c.String(201, "%s", strings.Repeat("L", 100))
				}
			}).Async()
		})
		if c, _ := key(t, addr, "fails"); c != 500 {
			t.Fatalf("the first request: %d", c)
		}
		if c, b := key(t, addr, "fails"); c != 201 || b != "second" || runs.Load() != 2 {
			t.Errorf("the retry: %d %q after %d runs, want 201 \"second\" and 2", c, b, runs.Load())
		}
		runs.Store(0)
		for i := range 2 {
			if c, b := key(t, addr, "large"); c != 201 || len(b) != 100 {
				t.Errorf("request %d: %d, %d bytes, want 201 and the whole body", i+1, c, len(b))
			}
		}
		if runs.Load() != 2 {
			t.Errorf("the handler of the large response ran %d times, want 2: it is not stored", runs.Load())
		}
	})
}

// "When the first response cannot be given again, because it was streamed or the
// handler took over the connection, a retry gets the `OnConflict` answer."
func TestIdempotencyRetryOfAResponseThatCannotBeGivenAgain(t *testing.T) {
	harness.EachEngine(t, func(t *testing.T, e celeris.EngineType) {
		for _, tc := range []struct {
			name  string
			serve celeris.HandlerFunc
		}{
			{"took over", func(c *celeris.Context) error {
				conn, err := c.Hijack()
				if err != nil {
					return err
				}
				_, _ = io.WriteString(conn, "HTTP/1.1 200 OK\r\nContent-Length: 4\r\nConnection: close\r\n\r\nsent")
				return conn.Close()
			}},
			{"streamed", func(c *celeris.Context) error {
				c.DiscardBufferedResponse()
				sw := c.StreamWriter()
				if sw == nil {
					return errors.New("no StreamWriter")
				}
				if err := sw.WriteHeader(200, [][2]string{{"content-type", "text/plain"}}); err != nil {
					return err
				}
				if _, err := sw.Write([]byte("sent")); err != nil {
					return err
				}
				return sw.Close()
			}},
		} {
			for _, custom := range []bool{false, true} {
				name, want := tc.name+"/default", 409
				if custom {
					name, want = tc.name+"/OnConflict", 418
				}
				t.Run(name, func(t *testing.T) {
					if tc.name == "took over" && e == celeris.IOUring {
						t.Skip("known limit: Hijack returns an error on io_uring once a route is Async")
					}
					var runs atomic.Int32
					addr := harness.Start(t, celeris.Config{Engine: e}, func(s *celeris.Server) {
						cfg := idempotency.Config{}
						if custom {
							cfg.OnConflict = func(c *celeris.Context) error { return c.String(418, "conflict") }
						}
						s.Use(idempotency.New(cfg))
						s.POST("/pay", func(c *celeris.Context) error { runs.Add(1); return tc.serve(c) }).Async()
					})
					if c, b := key(t, addr, "k"); c != 200 || b != "sent" {
						t.Fatalf("the first request: %d %q", c, b)
					}
					if c, _ := key(t, addr, "k"); c != want || runs.Load() != 1 {
						t.Errorf("the retry: %d after %d runs, want %d and 1", c, runs.Load(), want)
					}
				})
			}
		}
	})
}
