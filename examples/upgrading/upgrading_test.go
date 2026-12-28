package upgrading_test

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptrace"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/goceleris/celeris"
	"github.com/goceleris/docs/examples/harness"
	"github.com/goceleris/docs/examples/upgrading"
)

func routes(s *celeris.Server) {
	s.GET("/ip", func(c *celeris.Context) error { return c.String(200, "%s", c.ClientIP()) })
	s.POST("/", func(c *celeris.Context) error { return c.String(200, "%d", len(c.Body())) })
}

// With nothing set, v1.6.0 answers HEAD and OPTIONS, ignores X-Forwarded-For and
// refuses a body over 4 MiB. With the settings of the page it does not.
func TestSettingsOfV15(t *testing.T) {
	harness.EachEngine(t, func(t *testing.T, e celeris.EngineType) {
		now := harness.Start(t, celeris.Config{Engine: e}, routes)
		old := upgrading.LikeV15([]string{"127.0.0.0/8"})
		old.Engine = e
		before := harness.Start(t, old, routes)
		const forwarded = "X-Forwarded-For: 203.0.113.7"

		for _, c := range []struct {
			addr, method, path string
			status             int
		}{
			{now, "HEAD", "/ip", 200},
			{now, "OPTIONS", "/ip", 200},
			{before, "HEAD", "/ip", 405},
			{before, "OPTIONS", "/ip", 405},
		} {
			if got := harness.Do(t, c.addr, c.method, c.path).Status; got != c.status {
				t.Errorf("%s %s: %d, want %d", c.method, c.path, got, c.status)
			}
		}
		if got := harness.Do(t, now, "GET", "/ip", forwarded).Body; got != "127.0.0.1" {
			t.Errorf("untrusted: ClientIP %q", got)
		}
		if got := harness.Do(t, before, "GET", "/ip", forwarded).Body; got != "203.0.113.7" {
			t.Errorf("trusted: ClientIP %q", got)
		}
		const size = 5 << 20
		if got := harness.Upload(t, now, size); got != 413 {
			t.Errorf("5 MiB: %d", got)
		}
		if got := harness.Upload(t, before, size); got != 200 {
			t.Errorf("5 MiB with the old limit: %d", got)
		}
	})
}

func TestBindErrorIsWrapped(t *testing.T) {
	harness.EachEngine(t, func(t *testing.T, e celeris.EngineType) {
		addr := harness.Start(t, celeris.Config{Engine: e}, upgrading.Search)
		if res := harness.Do(t, addr, "GET", "/search?page=2"); res.Body != "page 2" {
			t.Errorf("good value: %d %q", res.Status, res.Body)
		}
		res := harness.Do(t, addr, "GET", "/search?page=two")
		if res.Status != 400 || !strings.Contains(res.Body, "bad value for page") {
			t.Errorf("bad value: %d %q", res.Status, res.Body)
		}
	})
}

// A "-" tag on an embedded struct leaves its fields out of the source it names,
// as it would in encoding/json, and the other sources still bind them.
func TestEmbeddedStructTagLeavesFieldsOut(t *testing.T) {
	type Admin struct {
		IsAdmin bool `query:"admin" header:"X-Admin"`
	}
	harness.EachEngine(t, func(t *testing.T, e celeris.EngineType) {
		addr := harness.Start(t, celeris.Config{Engine: e}, func(s *celeris.Server) {
			s.GET("/", func(c *celeris.Context) error {
				var in struct {
					Admin `query:"-"`
				}
				if err := c.BindQuery(&in); err != nil {
					return err
				}
				fromQuery := in.IsAdmin
				if err := c.BindHeader(&in); err != nil {
					return err
				}
				return c.String(200, "query=%t header=%t", fromQuery, in.IsAdmin)
			})
		})
		if body := harness.Do(t, addr, "GET", "/?admin=true", "X-Admin: true").Body; body != "query=false header=true" {
			t.Errorf("body %q", body)
		}
	})
}

// A Use middleware sees the request that matches no route, the one with the
// wrong method and the automatic OPTIONS answer.
func TestUseSeesEveryRequest(t *testing.T) {
	harness.EachEngine(t, func(t *testing.T, e celeris.EngineType) {
		var mu sync.Mutex
		var seen []string
		addr := harness.Start(t, celeris.Config{Engine: e}, func(s *celeris.Server) {
			s.Use(func(c *celeris.Context) error {
				mu.Lock()
				seen = append(seen, c.Method()+" "+c.Path())
				mu.Unlock()
				return c.Next()
			})
			s.GET("/ping", func(c *celeris.Context) error { return c.String(200, "pong") })
		})
		for _, c := range []struct {
			method, path string
			status       int
		}{{"GET", "/nope", 404}, {"POST", "/ping", 405}, {"OPTIONS", "/ping", 200}} {
			if got := harness.Do(t, addr, c.method, c.path).Status; got != c.status {
				t.Errorf("%s %s: %d, want %d", c.method, c.path, got, c.status)
			}
		}
		mu.Lock()
		defer mu.Unlock()
		if got := strings.Join(seen, ", "); got != "GET /nope, POST /ping, OPTIONS /ping" {
			t.Errorf("the middleware saw %q", got)
		}
	})
}

// OPTIONS on a path with routes gets 200 and an Allow header that lists HEAD,
// and DisableAutoOPTIONS turns the answer off.
func TestAutoOptionsAllow(t *testing.T) {
	harness.EachEngine(t, func(t *testing.T, e celeris.EngineType) {
		on := harness.Start(t, celeris.Config{Engine: e}, routes)
		off := harness.Start(t, celeris.Config{Engine: e, DisableAutoOPTIONS: true}, routes)
		res := harness.Do(t, on, "OPTIONS", "/ip")
		var methods []string
		for _, m := range strings.Split(res.Header.Get("Allow"), ",") {
			methods = append(methods, strings.TrimSpace(m))
		}
		slices.Sort(methods)
		if res.Status != 200 || strings.Join(methods, " ") != "GET HEAD OPTIONS" {
			t.Errorf("OPTIONS: %d, Allow %q", res.Status, res.Header.Get("Allow"))
		}
		if got := harness.Do(t, off, "OPTIONS", "/ip").Status; got != 405 {
			t.Errorf("with DisableAutoOPTIONS: %d, want 405", got)
		}
	})
}

// A handler that sets a connection-specific field gets a response over HTTP/2
// without it, in any letter case, and without a field a Connection value names.
func TestHTTP2ResponseDropsConnectionFields(t *testing.T) {
	harness.EachEngine(t, func(t *testing.T, e celeris.EngineType) {
		addr := harness.Start(t, celeris.Config{Engine: e}, func(s *celeris.Server) {
			s.GET("/fields", func(c *celeris.Context) error {
				c.SetHeader("Connection", "X-Hop")
				c.SetHeader("X-Hop", "1")
				c.SetHeader("Keep-Alive", "timeout=5")
				c.SetHeader("Proxy-Connection", "keep-alive")
				c.SetHeader("Upgrade", "websocket")
				c.SetHeader("te", "gzip")
				c.SetHeader("X-Kept", "yes")
				return c.String(200, "ok")
			})
		})
		res, err := harness.H2C().Get("http://" + addr + "/fields")
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		if res.ProtoMajor != 2 || res.StatusCode != 200 {
			t.Fatalf("%s, status %d", res.Proto, res.StatusCode)
		}
		for _, name := range []string{"Connection", "Keep-Alive", "Proxy-Connection", "Upgrade", "Te", "X-Hop"} {
			if got := res.Header.Values(name); len(got) != 0 {
				t.Errorf("%s came back as %q", name, got)
			}
		}
		if got := res.Header.Get("X-Kept"); got != "yes" {
			t.Errorf("X-Kept = %q", got)
		}
	})
}

// With an Async route, a middleware that blocks on unmatched requests does not
// stop a sync route: the router moves the chain to the worker pool. Two workers
// is the least the engines take, and enough blocked requests keep both busy.
func TestBlockingUnmatchedChainLeavesTheWorker(t *testing.T) {
	harness.EachEngine(t, func(t *testing.T, e celeris.EngineType) {
		if e == celeris.Std {
			t.Skip("Std has no worker to hold")
		}
		addr := harness.Start(t, celeris.Config{Engine: e, Workers: 2}, func(s *celeris.Server) {
			s.Use(func(c *celeris.Context) error {
				if strings.HasPrefix(c.Path(), "/nope") {
					time.Sleep(150 * time.Millisecond)
				}
				return c.Next()
			})
			s.GET("/ping", func(c *celeris.Context) error { return c.String(200, "pong") })
			s.GET("/slow", func(c *celeris.Context) error { return c.String(200, "slow") }).Async()
		})
		harness.Do(t, addr, "GET", "/nope") // the first run holds a worker and moves the chain
		var wg sync.WaitGroup
		for i := range 16 {
			wg.Add(1)
			go func() {
				defer wg.Done()
				harness.Do(t, addr, "GET", "/nope"+strconv.Itoa(i))
			}()
		}
		time.Sleep(50 * time.Millisecond)
		for range 4 {
			start := time.Now()
			if got := harness.Do(t, addr, "GET", "/ping").Status; got != 200 {
				t.Errorf("/ping: %d", got)
			}
			if took := time.Since(start); took > 100*time.Millisecond {
				t.Errorf("/ping waited %v behind the unmatched chain", took)
			}
		}
		wg.Wait()
	})
}

// A handler's own Connection: close over HTTP/2 does not end the connection: the
// client reuses it for the next request. On Std it used to start a GOAWAY.
func TestHandlerConnectionCloseKeepsTheHTTP2Connection(t *testing.T) {
	harness.EachEngine(t, func(t *testing.T, e celeris.EngineType) {
		addr := harness.Start(t, celeris.Config{Engine: e}, func(s *celeris.Server) {
			s.GET("/close", func(c *celeris.Context) error {
				c.SetHeader("Connection", "close")
				return c.String(200, "ok")
			})
		})
		client := harness.H2C()
		var reused []bool
		for range 3 {
			trace := &httptrace.ClientTrace{GotConn: func(i httptrace.GotConnInfo) { reused = append(reused, i.Reused) }}
			req, err := http.NewRequestWithContext(httptrace.WithClientTrace(context.Background(), trace), "GET", "http://"+addr+"/close", nil)
			if err != nil {
				t.Fatal(err)
			}
			res, err := client.Do(req)
			if err != nil {
				t.Fatal(err)
			}
			_, _ = io.Copy(io.Discard, res.Body)
			_ = res.Body.Close()
			if res.ProtoMajor != 2 || res.StatusCode != 200 {
				t.Fatalf("%s, status %d", res.Proto, res.StatusCode)
			}
		}
		if len(reused) != 3 || reused[0] || !reused[1] || !reused[2] {
			t.Errorf("connection reused per request: %v, want [false true true]", reused)
		}
	})
}

// leave requests path, reads the first bytes of the answer and closes the client side.
func leave(t *testing.T, addr, path string) {
	t.Helper()
	conn, err := net.Dial("tcp", addr)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = io.WriteString(conn, "GET "+path+" HTTP/1.1\r\nHost: x\r\n\r\n")
	_, _ = conn.Read(make([]byte, 128))
	_ = conn.Close()
}

// "On epoll, io_uring and Adaptive over HTTP/1.1, Write and Close return an
// error once the client has gone." After Detach, Flush reports it too.
func TestWriteAndCloseReportAGoneClient(t *testing.T) {
	harness.EachEngine(t, func(t *testing.T, e celeris.EngineType) {
		if e == celeris.Std {
			t.Skip("the sentence is about the native engines")
		}
		type verdict struct{ write, flush, closed error }
		out := make(chan verdict, 1)
		addr := harness.Start(t, celeris.Config{Engine: e}, func(s *celeris.Server) {
			s.GET("/gone", func(c *celeris.Context) error {
				sw := c.StreamWriter()
				done := c.Detach()
				go func() {
					defer done()
					var v verdict
					defer func() { out <- v }()
					if sw.WriteHeader(200, nil) != nil {
						return
					}
					for range 100 {
						if _, v.write = sw.Write([]byte("x\n")); v.write != nil {
							break
						}
						time.Sleep(50 * time.Millisecond)
					}
					v.flush = sw.Flush()
					v.closed = sw.Close()
				}()
				return nil
			}).Async()
		})
		leave(t, addr, "/gone")
		select {
		case v := <-out:
			if !errors.Is(v.write, net.ErrClosed) {
				t.Errorf("Write after the client left: %v, want an error wrapping net.ErrClosed", v.write)
			}
			if v.flush == nil {
				t.Error("Flush after Detach returned nil once the client had gone")
			}
			if !errors.Is(v.closed, net.ErrClosed) {
				t.Errorf("Close after the client left: %v, want an error wrapping net.ErrClosed", v.closed)
			}
		case <-time.After(10 * time.Second):
			t.Fatal("the stream did not notice that the client had gone")
		}
	})
}

// "Before Detach, Flush returns only an error that an earlier write returned."
// An Async route runs off the engine's thread, so it can see the difference: the
// Flush that follows the client leaving returns nil, and the next Write reports it.
func TestFlushBeforeDetachReportsOnlyAnEarlierError(t *testing.T) {
	harness.EachEngine(t, func(t *testing.T, e celeris.EngineType) {
		if e == celeris.Std {
			t.Skip("the sentence is about the native engines")
		}
		type verdict struct{ flush, write error }
		out := make(chan verdict, 1)
		left := make(chan struct{})
		addr := harness.Start(t, celeris.Config{Engine: e}, func(s *celeris.Server) {
			s.GET("/early", func(c *celeris.Context) error {
				sw := c.StreamWriter()
				if err := sw.WriteHeader(200, nil); err != nil {
					return err
				}
				if _, err := sw.Write([]byte("x\n")); err != nil {
					return err
				}
				select {
				case <-left:
				case <-time.After(5 * time.Second):
				}
				time.Sleep(500 * time.Millisecond)
				var v verdict
				v.flush = sw.Flush()
				_, v.write = sw.Write([]byte("y\n"))
				out <- v
				return nil
			}).Async()
		})
		conn, err := net.Dial("tcp", addr)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = io.WriteString(conn, "GET /early HTTP/1.1\r\nHost: x\r\n\r\n")
		_ = conn.SetReadDeadline(time.Now().Add(5 * time.Second))
		_, _ = conn.Read(make([]byte, 128))
		_ = conn.Close()
		close(left)
		select {
		case v := <-out:
			if v.flush != nil {
				t.Errorf("Flush before Detach, after the client left: %v, want nil", v.flush)
			}
			if !errors.Is(v.write, net.ErrClosed) {
				t.Errorf("the next Write: %v, want an error wrapping net.ErrClosed", v.write)
			}
		case <-time.After(10 * time.Second):
			t.Fatal("the handler did not finish")
		}
	})
}

// "A write to a StreamWriter after the handler returned without Detach returns
// ErrStreamEnded and sends nothing, on every engine." It does not reach the next
// response on the connection.
func TestKeptStreamWriterIsRefused(t *testing.T) {
	harness.EachEngine(t, func(t *testing.T, e celeris.EngineType) {
		kept := make(chan *celeris.StreamWriter, 1)
		addr := harness.Start(t, celeris.Config{Engine: e}, func(s *celeris.Server) {
			s.GET("/keep", func(c *celeris.Context) error {
				sw := c.StreamWriter()
				if err := sw.WriteHeader(200, nil); err != nil {
					return err
				}
				if _, err := sw.Write([]byte("first")); err != nil {
					return err
				}
				kept <- sw
				return nil
			})
			s.GET("/next", func(c *celeris.Context) error { return c.String(200, "next") })
		})
		client := &http.Client{Transport: &http.Transport{MaxConnsPerHost: 1}, Timeout: 5 * time.Second}
		get := func(path string) string {
			res, err := client.Get("http://" + addr + path)
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = res.Body.Close() }()
			b, _ := io.ReadAll(res.Body)
			return string(b)
		}
		if body := get("/keep"); body != "first" {
			t.Fatalf("the first response reads %q", body)
		}
		sw := <-kept
		if _, err := sw.Write([]byte("late")); !errors.Is(err, celeris.ErrStreamEnded) {
			t.Errorf("a write after the handler returned: %v, want ErrStreamEnded", err)
		}
		if body := get("/next"); body != "next" {
			t.Errorf("the next response reads %q", body)
		}
	})
}
