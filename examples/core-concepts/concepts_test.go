package concepts_test

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/goceleris/celeris"
	concepts "github.com/goceleris/docs/examples/core-concepts"
	"github.com/goceleris/docs/examples/harness"
	"github.com/goceleris/docs/examples/pagetable"
)

const page = "../../src/content/docs/core-concepts.md"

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
			time.Sleep(5 * time.Millisecond)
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

// The page's table of protocol values, row by row.
func TestPageProtocolTable(t *testing.T) {
	values := map[string]celeris.Protocol{"celeris.Auto": celeris.Auto, "celeris.HTTP1": celeris.HTTP1, "celeris.H2C": celeris.H2C}
	rows := pagetable.Read(t, page, "`Config.Protocol`", "HTTP/1.1", "HTTP/2 without TLS")
	if len(rows) != len(values) {
		t.Fatalf("%d rows", len(rows))
	}
	for _, row := range rows {
		name := strings.Split(row[0], "`")[1]
		protocol, ok := values[name]
		if !ok {
			t.Fatalf("unknown value %q", row[0])
		}
		harness.EachEngine(t, func(t *testing.T, e celeris.EngineType) {
			addr := harness.Start(t, celeris.Config{Engine: e, Protocol: protocol}, func(s *celeris.Server) {
				s.GET("/", func(c *celeris.Context) error { return c.NoContent(204) })
			})
			h1 := &http.Client{Timeout: 2 * time.Second, Transport: &http.Transport{DisableKeepAlives: true}}
			for column, client := range map[int]*http.Client{1: h1, 2: harness.H2C()} {
				res, err := client.Get("http://" + addr + "/")
				served := err == nil && res.StatusCode == 204
				if err == nil {
					_ = res.Body.Close()
				}
				if served != (row[column] == "Yes" || row[column] == "Only on `Std`" && e == celeris.Std) {
					t.Errorf("%s, column %d: served = %t, the page says %q (%v)", name, column, served, row[column], err)
				}
			}
		})
	}
}
