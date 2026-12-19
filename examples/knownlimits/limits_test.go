package knownlimits_test

import (
	"context"
	"crypto/tls"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/goceleris/celeris"
	"github.com/goceleris/celeris/middleware/compress"
	"github.com/goceleris/docs/examples/harness"
	"github.com/goceleris/docs/examples/knownlimits"
)

// certificate borrows the test certificate of net/http, with a client that
// trusts it.
func certificate(t *testing.T) (*tls.Config, *http.Client) {
	t.Helper()
	ts := httptest.NewTLSServer(http.NotFoundHandler())
	t.Cleanup(ts.Close)
	client := ts.Client()
	client.Timeout = 5 * time.Second
	return &tls.Config{Certificates: ts.TLS.Certificates}, client
}

func listen(t *testing.T) net.Listener {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	return ln
}

// get waits for the server to answer url and returns the body.
func get(t *testing.T, client *http.Client, url string, done <-chan error) string {
	t.Helper()
	var last error
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); {
		select {
		case err := <-done:
			t.Fatalf("the server did not start: %v", err)
		default:
		}
		res, err := client.Get(url)
		if err == nil {
			defer res.Body.Close()
			body, err := io.ReadAll(res.Body)
			if err != nil {
				t.Fatal(err)
			}
			if res.StatusCode == 200 {
				return string(body)
			}
			t.Fatalf("GET %s: %d %q", url, res.StatusCode, body)
		}
		last = err
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("GET %s: %v", url, last)
	return ""
}

func TestHTTPSOnStd(t *testing.T) {
	cfg, client := certificate(t)
	ln := listen(t)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- knownlimits.HTTPS(ctx, ln, cfg) }()
	if body := get(t, client, "https://"+ln.Addr().String()+"/", done); body != "hello" {
		t.Errorf("body %q", body)
	}
	cancel()
	if err := <-done; err != nil {
		t.Error(err)
	}
}

// A Linux engine refuses the address of a TLS listener before it starts, names
// its type, closes it and serves nothing on its port.
func TestTLSListenerRefusedOnLinuxEngines(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("the Linux engines need Linux")
	}
	for _, e := range []celeris.EngineType{celeris.Epoll, celeris.IOUring, celeris.Adaptive} {
		t.Run(e.String(), func(t *testing.T) {
			cfg, _ := certificate(t)
			ln := listen(t)
			addr := ln.Addr().String()
			s := celeris.New(celeris.Config{Engine: e})
			s.GET("/", func(c *celeris.Context) error { return c.String(200, "hello") })
			done := make(chan error, 1)
			go func() { done <- s.StartWithListenerAndContext(context.Background(), tls.NewListener(ln, cfg)) }()
			select {
			case err := <-done:
				if err == nil || !strings.Contains(err.Error(), "cannot serve a listener of type *tls.listener") {
					t.Errorf("the start returned %v", err)
				}
			case <-time.After(5 * time.Second):
				t.Fatal("the server started")
			}
			if conn, err := net.DialTimeout("tcp", addr, time.Second); err == nil {
				conn.Close()
				t.Error("the port still accepts connections")
			}
		})
	}
}

// On one connection the next request gets the same Context.
func TestKeptContextIsTheNextRequests(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("the Linux engines need Linux")
	}
	for _, e := range []celeris.EngineType{celeris.Epoll, celeris.IOUring, celeris.Adaptive} {
		t.Run(e.String(), func(t *testing.T) {
			var kept *celeris.Context
			addr := harness.Start(t, celeris.Config{Engine: e}, func(s *celeris.Server) {
				s.GET("/first", func(c *celeris.Context) error {
					kept = c
					return c.String(200, "ok")
				})
				s.GET("/second", func(c *celeris.Context) error {
					return c.String(200, "same=%t path=%s", kept == c, kept.Path())
				})
			})
			client := &http.Client{Transport: &http.Transport{MaxConnsPerHost: 1}, Timeout: 5 * time.Second}
			done := make(chan error)
			get(t, client, "http://"+addr+"/first", done)
			if body := get(t, client, "http://"+addr+"/second", done); body != "same=true path=/second" {
				t.Errorf("body %q", body)
			}
		})
	}
}

// compress names Accept-Encoding in Vary before the handler of a request it will
// not encode, and the handler's own Vary replaces it.
func TestVaryReplaced(t *testing.T) {
	harness.EachEngine(t, func(t *testing.T, e celeris.EngineType) {
		addr := harness.Start(t, celeris.Config{Engine: e}, func(s *celeris.Server) {
			s.Use(compress.New())
			s.GET("/", func(c *celeris.Context) error {
				c.SetHeader("vary", "origin")
				return c.String(200, "%s", strings.Repeat("hello ", 200))
			})
		})
		vary := func(header ...string) string {
			return strings.ToLower(strings.Join(harness.Do(t, addr, "GET", "/", header...).Header.Values("Vary"), ", "))
		}
		if got := vary(); got != "origin" {
			t.Errorf("no encoding accepted: Vary %q", got)
		}
		if got := vary("Accept-Encoding: gzip"); !strings.Contains(got, "accept-encoding") {
			t.Errorf("gzip accepted: Vary %q", got)
		}
	})
}

// One Async route is enough for io_uring to refuse Hijack on every route.
func TestHijackRefusedOnIOUring(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("io_uring needs Linux")
	}
	refused := make(chan error, 1)
	addr := harness.Start(t, celeris.Config{Engine: celeris.IOUring}, func(s *celeris.Server) {
		s.GET("/hijack", func(c *celeris.Context) error {
			conn, err := c.Hijack()
			refused <- err
			if err != nil {
				return c.NoContent(204)
			}
			return conn.Close()
		})
		s.GET("/other", func(c *celeris.Context) error { return c.NoContent(204) }).Async()
	})
	harness.Do(t, addr, "GET", "/hijack")
	select {
	case err := <-refused:
		if err == nil {
			t.Error("Hijack worked")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the handler did not run")
	}
}

// "A client that keeps the bound satisfied can hold a detached stream, and up to
// 64 MiB queued for it, for as long as it does." The send buffer is small, so
// what the stream writes stays queued in the engine. A client that reads 64 KiB
// in each quarter of WriteTimeout is held, and one that reads nothing is cut.
func TestSlowReaderHoldsADetachedStream(t *testing.T) {
	const bound = time.Second
	harness.EachEngine(t, func(t *testing.T, e celeris.EngineType) {
		if e != celeris.Epoll && e != celeris.IOUring {
			t.Skip("the limit is about the epoll and io_uring engines")
		}
		stream := func(t *testing.T) (net.Conn, chan error) {
			ended := make(chan error, 1)
			addr := harness.Start(t, celeris.Config{Engine: e, WriteTimeout: bound, SocketSendBuf: 64 << 10}, func(s *celeris.Server) {
				s.GET("/s", func(c *celeris.Context) error {
					sw := c.StreamWriter()
					done := c.Detach()
					go func() {
						var err error
						defer func() { done(); ended <- err }()
						if err = sw.WriteHeader(200, nil); err != nil {
							return
						}
						chunk := make([]byte, 32<<10)
						for end := time.Now().Add(12 * time.Second); time.Now().Before(end); {
							if _, err = sw.Write(chunk); err != nil {
								return
							}
							time.Sleep(20 * time.Millisecond)
						}
					}()
					return nil
				}).Async()
			})
			conn, err := net.Dial("tcp", addr)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = conn.Close() })
			_ = conn.(*net.TCPConn).SetReadBuffer(32 << 10)
			_ = conn.SetDeadline(time.Now().Add(30 * time.Second))
			if _, err := io.WriteString(conn, "GET /s HTTP/1.1\r\nHost: x\r\n\r\n"); err != nil {
				t.Fatal(err)
			}
			return conn, ended
		}
		t.Run("reads slowly", func(t *testing.T) {
			conn, ended := stream(t)
			// The client's receive buffer is 32 KiB, and it takes 64 KiB in
			// each quarter of WriteTimeout, so its acknowledgements move.
			buf := make([]byte, 64<<10)
			for end := time.Now().Add(4 * bound); time.Now().Before(end); {
				if _, err := conn.Read(buf); err != nil {
					t.Fatalf("the connection was cut: %v", err)
				}
				time.Sleep(bound / 4)
			}
			select {
			case err := <-ended:
				t.Fatalf("the stream ended after four times WriteTimeout: %v", err)
			default:
			}
		})
		t.Run("takes nothing", func(t *testing.T) {
			conn, ended := stream(t)
			if _, err := conn.Read(make([]byte, 1024)); err != nil {
				t.Fatal(err)
			}
			select {
			case err := <-ended:
				if err == nil {
					t.Error("the stream ended without an error")
				}
			case <-time.After(6 * bound):
				t.Error("a client that took nothing was not cut")
			}
		})
	})
}
