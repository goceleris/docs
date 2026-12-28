package concepts_test

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/goceleris/celeris"
	concepts "github.com/goceleris/docs/examples/core-concepts"
	"github.com/goceleris/docs/examples/harness"
)

func TestChain(t *testing.T) {
	harness.EachEngine(t, func(t *testing.T, e celeris.EngineType) {
		addr := harness.Start(t, celeris.Config{Engine: e}, concepts.Chain)
		if got := harness.Do(t, addr, "GET", "/"); got.Status != 401 {
			t.Errorf("without the token: %d", got.Status)
		}
		// requireToken returns without writing or calling Next: the route runs.
		if got := harness.Do(t, addr, "GET", "/", "Authorization: Bearer secret"); got.Status != 200 || got.Body != "ok" {
			t.Errorf("with the token: %d %q", got.Status, got.Body)
		}
	})
}

// "Once a handler writes a response, the handlers after it do not run."
// "Abort stops the chain without writing."
func TestWhatEndsTheChain(t *testing.T) {
	harness.EachEngine(t, func(t *testing.T, e celeris.EngineType) {
		reached := make(chan string, 4)
		end := func(c *celeris.Context) error { reached <- c.Path(); return nil }
		addr := harness.Start(t, celeris.Config{Engine: e}, func(s *celeris.Server) {
			s.GET("/wrote", func(c *celeris.Context) error { return c.String(200, "first") }, end)
			s.GET("/aborted", func(c *celeris.Context) error { c.Abort(); return nil }, end)
		})
		if got := harness.Do(t, addr, "GET", "/wrote"); got.Body != "first" {
			t.Errorf("%q", got.Body)
		}
		harness.Do(t, addr, "GET", "/aborted")
		select {
		case p := <-reached:
			t.Errorf("the handler after %s ran", p)
		case <-time.After(100 * time.Millisecond):
		}
	})
}

// "Next returns the first error from further down the chain."
func TestNextReturnsError(t *testing.T) {
	harness.EachEngine(t, func(t *testing.T, e celeris.EngineType) {
		boom := errors.New("boom")
		addr := harness.Start(t, celeris.Config{Engine: e}, func(s *celeris.Server) {
			s.GET("/", func(c *celeris.Context) error {
				if err := c.Next(); errors.Is(err, boom) {
					return c.String(418, "handled")
				}
				return nil
			}, func(*celeris.Context) error { return boom })
		})
		if got := harness.Do(t, addr, "GET", "/"); got.Status != 418 || got.Body != "handled" {
			t.Errorf("%d %q", got.Status, got.Body)
		}
	})
}

func TestValues(t *testing.T) {
	harness.EachEngine(t, func(t *testing.T, e celeris.EngineType) {
		addr := harness.Start(t, celeris.Config{Engine: e}, concepts.Values)
		if got := harness.Do(t, addr, "GET", "/tenant"); got.Body != "acme" {
			t.Errorf("%d %q", got.Status, got.Body)
		}
	})
}

// The copies a handler hands to a goroutine keep their bytes after the
// connection has read another request.
func TestBackgroundCopies(t *testing.T) {
	harness.EachEngine(t, func(t *testing.T, e celeris.EngineType) {
		type record struct {
			name string
			body []byte
		}
		got := make(chan record, 2)
		addr := harness.Start(t, celeris.Config{Engine: e}, func(s *celeris.Server) {
			concepts.Background(s, func(name string, body []byte) { got <- record{name, body} })
		})
		conn, err := net.Dial("tcp", addr)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = conn.Close() }()
		var records []record
		for _, r := range []string{"alice", "mally"} {
			req := "POST /users/" + r + " HTTP/1.1\r\nHost: x\r\nContent-Length: 5\r\n\r\n" + r
			if _, err := io.WriteString(conn, req); err != nil {
				t.Fatal(err)
			}
			records = append(records, <-got)
			time.Sleep(50 * time.Millisecond)
		}
		if records[0].name != "alice" || string(records[0].body) != "alice" {
			t.Errorf("the first record now reads %q %q", records[0].name, records[0].body)
		}
	})
}

// "c.Copy() returns a read-only copy of the request", which keeps its values
// after the connection has read another request.
func TestCopyKeepsTheRequest(t *testing.T) {
	harness.EachEngine(t, func(t *testing.T, e celeris.EngineType) {
		type record struct {
			r    *celeris.RequestCopy
			body []byte
		}
		got := make(chan record, 2)
		stored := &struct{ n int }{7}
		addr := harness.Start(t, celeris.Config{Engine: e}, func(s *celeris.Server) {
			s.Use(func(c *celeris.Context) error {
				c.Set("tenant", "acme")
				c.Set("shared", stored)
				return c.Next()
			})
			concepts.Keep(s, func(r *celeris.RequestCopy, body []byte) { got <- record{r, body} })
		})
		conn, err := net.Dial("tcp", addr)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = conn.Close() }()
		var records []record
		for _, who := range []string{"alice", "mally"} {
			req := "POST /users/" + who + "?q=" + who + " HTTP/1.1\r\nHost: x\r\nX-Id: id-" + who + "\r\nCookie: sid=" + who + "\r\nContent-Length: 5\r\n\r\n" + who
			if _, err := io.WriteString(conn, req); err != nil {
				t.Fatal(err)
			}
			records = append(records, <-got)
			time.Sleep(50 * time.Millisecond)
		}
		r, body := records[0].r, records[0].body
		sid, _ := r.Cookie("sid")
		shared, _ := r.Get("shared")
		tenant, _ := r.Get("tenant")
		if r.Method() != "POST" || r.Path() != "/users/alice" || r.FullPath() != "/users/:name" || r.Query("q") != "alice" ||
			r.Param("name") != "alice" || r.Header("X-Id") != "id-alice" || sid != "alice" || tenant != "acme" || r.Context() == nil {
			t.Errorf("the first copy now reads %s %s %s q=%s name=%s x-id=%s sid=%s tenant=%v", r.Method(), r.Path(), r.FullPath(), r.Query("q"), r.Param("name"), r.Header("X-Id"), sid, tenant)
		}
		if shared != stored {
			t.Error("a value stored with Set that is not a string is not the one the handler stored")
		}
		if string(body) != "alice" {
			t.Errorf("the first body now reads %q", body)
		}
	})
}

func TestBlocking(t *testing.T) {
	harness.EachEngine(t, func(t *testing.T, e celeris.EngineType) {
		addr := harness.Start(t, celeris.Config{Engine: e}, func(s *celeris.Server) {
			concepts.Blocking(s, func() (string, error) { return "report", nil })
		})
		if got := harness.Do(t, addr, "GET", "/report"); got.Body != "report" {
			t.Errorf("%d %q", got.Status, got.Body)
		}
	})
}

// "Start returns ErrAlreadyStarted on a server that has been started."
// "OnShutdown hooks run before the Start call returns."
func TestLifecycle(t *testing.T) {
	harness.EachEngine(t, func(t *testing.T, e celeris.EngineType) {
		s := celeris.New(celeris.Config{Addr: "127.0.0.1:0", Engine: e})
		hooked := make(chan struct{})
		s.OnShutdown(func(context.Context) { time.Sleep(100 * time.Millisecond); close(hooked) })
		ctx, cancel := context.WithCancel(context.Background())
		returned := make(chan error, 1)
		go func() { returned <- s.StartWithContext(ctx) }()
		for s.Addr() == nil {
			select {
			case err := <-returned:
				t.Fatalf("the server did not start: %v", err)
			case <-time.After(5 * time.Millisecond):
			}
		}
		time.Sleep(50 * time.Millisecond)
		if err := s.Start(); !errors.Is(err, celeris.ErrAlreadyStarted) {
			t.Errorf("second Start: %v", err)
		}
		select {
		case err := <-returned:
			t.Fatalf("StartWithContext returned while the context was live: %v", err)
		case <-time.After(50 * time.Millisecond):
		}
		cancel()
		<-returned
		select {
		case <-hooked:
		default:
			t.Error("Start returned before the OnShutdown hook finished")
		}
	})
}

// "On HTTP/1 the request context is not cancelled when the client goes away."
func TestContextHTTP1(t *testing.T) {
	harness.EachEngine(t, func(t *testing.T, e celeris.EngineType) {
		result := make(chan error, 1)
		addr := harness.Start(t, celeris.Config{Engine: e}, func(s *celeris.Server) {
			s.GET("/", func(c *celeris.Context) error {
				ctx := c.Context()
				time.Sleep(600 * time.Millisecond)
				result <- ctx.Err()
				return c.NoContent(204)
			}).Async()
		})
		conn, err := net.Dial("tcp", addr)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = io.WriteString(conn, "GET / HTTP/1.1\r\nHost: x\r\n\r\n")
		time.Sleep(150 * time.Millisecond)
		_ = conn.Close()
		if err := <-result; err != nil {
			t.Errorf("the context of an HTTP/1 request was cancelled: %v", err)
		}
	})
}

// "On HTTP/2 it is cancelled when the client resets the stream or goes away."
func TestContextHTTP2(t *testing.T) {
	harness.EachEngine(t, func(t *testing.T, e celeris.EngineType) {
		result := make(chan bool, 1)
		entered := make(chan struct{}, 1)
		addr := harness.Start(t, celeris.Config{Engine: e}, func(s *celeris.Server) {
			s.GET("/", func(c *celeris.Context) error {
				ctx := c.Context()
				entered <- struct{}{}
				select {
				case <-ctx.Done():
					result <- true
				case <-time.After(2 * time.Second):
					result <- false
				}
				return nil
			}).Async()
		})
		ctx, cancel := context.WithCancel(context.Background())
		req, _ := http.NewRequestWithContext(ctx, "GET", "http://"+addr+"/", nil)
		go func() {
			if res, err := harness.H2C().Do(req); err == nil {
				_ = res.Body.Close()
			}
		}()
		<-entered
		cancel()
		if !<-result {
			t.Error("the context was not cancelled when the client gave up")
		}
	})
}

// "Config.Protocol restricts the server to one of the two."
func TestProtocolRestricts(t *testing.T) {
	served := func(client *http.Client, addr string) bool {
		res, err := client.Get("http://" + addr + "/")
		if err != nil {
			return false
		}
		_ = res.Body.Close()
		return res.StatusCode == 204
	}
	harness.EachEngine(t, func(t *testing.T, e celeris.EngineType) {
		for _, protocol := range []celeris.Protocol{celeris.HTTP1, celeris.H2C} {
			addr := harness.Start(t, celeris.Config{Engine: e, Protocol: protocol}, func(s *celeris.Server) {
				s.GET("/", func(c *celeris.Context) error { return c.NoContent(204) })
			})
			h1 := &http.Client{Timeout: 2 * time.Second, Transport: &http.Transport{DisableKeepAlives: true}}
			gotH1, gotH2 := served(h1, addr), served(harness.H2C(), addr)
			wantH1 := protocol == celeris.HTTP1 || e == celeris.Std
			if gotH1 != wantH1 || gotH2 != (protocol == celeris.H2C) {
				t.Errorf("%v: HTTP/1.1 %t, HTTP/2 %t", protocol, gotH1, gotH2)
			}
		}
	})
}

// The curl line the page shows.
func TestChainCurl(t *testing.T) {
	harness.EachEngine(t, func(t *testing.T, e celeris.EngineType) {
		data, err := os.ReadFile("curl.txt")
		if err != nil {
			t.Fatal(err)
		}
		command, want, _ := strings.Cut(strings.TrimSuffix(string(data), "\n"), "\n")
		header := strings.Split(command, "'")[1]
		addr := harness.Start(t, celeris.Config{Engine: e}, concepts.Chain)
		if got := harness.Do(t, addr, "GET", "/", header); got.Body != want {
			t.Errorf("%d %q, the page shows %q", got.Status, got.Body, want)
		}
	})
}

// "After Detach, the writes can go on from a goroutine once the handler has returned."
func TestDetachThenWrite(t *testing.T) {
	harness.EachEngine(t, func(t *testing.T, e celeris.EngineType) {
		addr := harness.Start(t, celeris.Config{Engine: e}, func(s *celeris.Server) { concepts.Later(s) })
		got := harness.Do(t, addr, "GET", "/ticks")
		if got.Status != 200 || !strings.Contains(got.Body, "tick 0") || !strings.Contains(got.Body, "tick 2") {
			t.Errorf("%d %q", got.Status, got.Body)
		}
	})
}
