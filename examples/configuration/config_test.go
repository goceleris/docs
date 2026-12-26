package configuration_test

import (
	"context"
	"errors"
	"net"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/goceleris/celeris"
	"github.com/goceleris/docs/examples/configuration"
	"github.com/goceleris/docs/examples/harness"
)

func ok(c *celeris.Context) error { return c.NoContent(204) }

// "A body over the limit is refused before the handler runs, with 413": the
// default, a limit you set, and -1.
func TestBodyLimit(t *testing.T) {
	const mib = 1 << 20
	harness.EachEngine(t, func(t *testing.T, e celeris.EngineType) {
		for name, tc := range map[string]struct {
			limit  int64
			ok, no int // sizes that are served and refused; 0 for none
		}{
			"default":  {0, 4 * mib, 4*mib + 1},
			"set":      {16 * mib, 16 * mib, 16*mib + 1},
			"no limit": {-1, 20 * mib, 0},
		} {
			addr := harness.Start(t, celeris.Config{Engine: e, MaxRequestBodySize: tc.limit}, func(s *celeris.Server) {
				s.POST("/", ok)
			})
			if got := harness.Upload(t, addr, tc.ok); got != 204 {
				t.Errorf("%s, %d bytes: %d", name, tc.ok, got)
			}
			if tc.no != 0 {
				if got := harness.Upload(t, addr, tc.no); got != 413 {
					t.Errorf("%s, %d bytes: %d, want 413", name, tc.no, got)
				}
			}
		}
	})
}

// "An empty Config serves, on :8080 unless you say otherwise": a server built from
// the page's example starts and answers.
func TestZeroAndExample(t *testing.T) {
	cfg := configuration.Configure()
	if cfg.Addr != ":8080" || cfg.ReadTimeout != 30*time.Second || cfg.MaxRequestBodySize != 16<<20 {
		t.Errorf("%+v", cfg)
	}
	addr := harness.Start(t, celeris.Config{}, func(s *celeris.Server) { s.GET("/", ok) })
	if got := harness.Do(t, addr, "GET", "/"); got.Status != 204 {
		t.Errorf("an empty Config: %d", got.Status)
	}
}

// "Port 0 asks for a free port, which Server.Addr reports."
func TestPortZero(t *testing.T) {
	addr := harness.Start(t, celeris.Config{}, func(s *celeris.Server) { s.GET("/", ok) })
	_, port, err := net.SplitHostPort(addr)
	if err != nil || port == "0" || port == "" {
		t.Errorf("Start reported %q, %v", addr, err)
	}
}

// "DisableAutoHEAD and DisableAutoOPTIONS stop the router answering for you: the
// request gets 405."
func TestDisableAuto(t *testing.T) {
	harness.EachEngine(t, func(t *testing.T, e celeris.EngineType) {
		on := harness.Start(t, celeris.Config{Engine: e}, func(s *celeris.Server) { s.GET("/", ok) })
		off := harness.Start(t, celeris.Config{Engine: e, DisableAutoHEAD: true, DisableAutoOPTIONS: true}, func(s *celeris.Server) { s.GET("/", ok) })
		for _, method := range []string{"HEAD", "OPTIONS"} {
			if got := harness.Do(t, on, method, "/").Status; got != 204 && got != 200 {
				t.Errorf("%s answered for you: %d", method, got)
			}
			if got := harness.Do(t, off, method, "/").Status; got != 405 {
				t.Errorf("%s disabled: %d, want 405", method, got)
			}
		}
	})
}

// "OnConnect and OnDisconnect are called with the peer address."
func TestConnectionCallbacks(t *testing.T) {
	harness.EachEngine(t, func(t *testing.T, e celeris.EngineType) {
		var open int64
		cfg := configuration.Watched(&open)
		var opened, closed atomic.Int64
		cfg.Engine = e
		cfg.OnConnect = func(addr string) {
			if strings.Contains(addr, ":") {
				opened.Add(1)
			}
		}
		cfg.OnDisconnect = func(addr string) { closed.Add(1) }
		addr := harness.Start(t, cfg, func(s *celeris.Server) { s.GET("/", ok) })
		for range 3 {
			harness.Do(t, addr, "GET", "/")
		}
		deadline := time.Now().Add(5 * time.Second)
		for closed.Load() < opened.Load() && time.Now().Before(deadline) {
			time.Sleep(20 * time.Millisecond)
		}
		// Start connects once itself, to see that the server is listening.
		if opened.Load() < 3 || closed.Load() != opened.Load() {
			t.Errorf("opened %d, closed %d", opened.Load(), closed.Load())
		}
	})
}

// "On Std WriteTimeout bounds the whole response; on the Linux engines it is how
// long a client may take nothing, so a long download to a client that keeps
// reading is not cut."
func TestWriteTimeoutByEngine(t *testing.T) {
	body := make([]byte, 8<<20)
	harness.EachEngine(t, func(t *testing.T, e celeris.EngineType) {
		addr := harness.Start(t, celeris.Config{Engine: e, WriteTimeout: time.Second}, func(s *celeris.Server) {
			s.GET("/big", func(c *celeris.Context) error { return c.Blob(200, "application/octet-stream", body) })
		})
		// A small receive buffer, so that the kernel cannot take the whole
		// response from the server before the deadline: the buffers it grows
		// by itself can hold 8 MiB between them.
		client := &http.Client{Transport: &http.Transport{DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
			var d net.Dialer
			conn, err := d.DialContext(ctx, network, addr)
			if err == nil {
				_ = conn.(*net.TCPConn).SetReadBuffer(64 << 10)
			}
			return conn, err
		}}}
		res, err := client.Get("http://" + addr + "/big")
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		buf := make([]byte, 256<<10)
		got := 0
		for {
			n, err := res.Body.Read(buf)
			got += n
			if err != nil {
				break
			}
			time.Sleep(100 * time.Millisecond) // about 2.5 MiB a second: 3 s in all
		}
		t.Logf("%s: %d of %d bytes", e, got, len(body))
		if e == celeris.Std {
			if got == len(body) {
				t.Error("std: the whole response arrived after its WriteTimeout")
			}
			return
		}
		if got != len(body) {
			t.Errorf("%s: %d of %d bytes", e, got, len(body))
		}
	})
}

// "Each byte the client takes restarts the clock." A response that ends the
// connection is cut once its client has taken nothing for WriteTimeout (epoll)
// or max(5 s, WriteTimeout) (io_uring). A client that keeps reading for longer
// than that is not cut, and one that stops for it is. The send buffer is small,
// so the response stays queued in the engine while the client reads.
func TestClosingResponseRestartsTheClock(t *testing.T) {
	body := make([]byte, 16<<20)
	open := func(t *testing.T, e celeris.EngineType) net.Conn {
		addr := harness.Start(t, celeris.Config{Engine: e, WriteTimeout: time.Second, SocketSendBuf: 64 << 10}, func(s *celeris.Server) {
			s.GET("/big", func(c *celeris.Context) error { return c.Blob(200, "application/octet-stream", body) })
		})
		conn, err := net.Dial("tcp", addr)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = conn.Close() })
		_ = conn.(*net.TCPConn).SetReadBuffer(32 << 10)
		_ = conn.SetDeadline(time.Now().Add(30 * time.Second))
		if _, err := conn.Write([]byte("GET /big HTTP/1.1\r\nHost: x\r\nConnection: close\r\n\r\n")); err != nil {
			t.Fatal(err)
		}
		return conn
	}
	harness.EachEngine(t, func(t *testing.T, e celeris.EngineType) {
		if e == celeris.Std {
			t.Skip("the sentence is about the native engines")
		}
		t.Run("keeps reading", func(t *testing.T) {
			conn := open(t, e)
			buf := make([]byte, 128<<10)
			got := 0
			// Longer than the 5 seconds of io_uring, in pieces that are small
			// beside the response.
			for end := time.Now().Add(6500 * time.Millisecond); time.Now().Before(end); {
				n, err := conn.Read(buf)
				got += n
				if err != nil {
					t.Fatalf("the connection was cut after %d bytes: %v", got, err)
				}
				time.Sleep(100 * time.Millisecond)
			}
			t.Logf("%s: read %d of %d bytes in 6.5 s without a cut", e, got, len(body))
			if got >= len(body) {
				t.Errorf("the whole response arrived, so nothing stayed queued")
			}
		})
		if e != celeris.Epoll {
			return
		}
		t.Run("stops reading", func(t *testing.T) {
			conn := open(t, e)
			buf := make([]byte, 128<<10)
			if _, err := conn.Read(buf); err != nil {
				t.Fatal(err)
			}
			time.Sleep(3 * time.Second)
			got := 0
			for {
				n, err := conn.Read(buf)
				got += n
				if err != nil {
					break
				}
			}
			if got >= len(body) {
				t.Error("a client that took nothing for 3 seconds still got the whole response")
			}
		})
	})
}

// "A server refuses to start on an address that already has a listener, with an
// error that matches ErrAddrInUse, on every engine."
func TestAddrInUse(t *testing.T) {
	harness.EachEngine(t, func(t *testing.T, e celeris.EngineType) {
		ln, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		defer ln.Close()
		s := celeris.New(celeris.Config{Engine: e, Addr: ln.Addr().String()})
		s.GET("/", ok)
		done := make(chan error, 1)
		go func() { done <- s.Start() }()
		select {
		case err := <-done:
			if !errors.Is(err, celeris.ErrAddrInUse) {
				t.Errorf("%v", err)
			}
		case <-time.After(5 * time.Second):
			t.Error("the server started on an address in use")
			_ = s.Shutdown(context.Background())
		}
	})
}
