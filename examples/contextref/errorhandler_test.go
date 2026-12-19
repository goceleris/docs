package contextref_test

import (
	"bufio"
	"errors"
	"io"
	"net"
	"net/http"
	"testing"
	"time"

	"github.com/goceleris/celeris"
	"github.com/goceleris/docs/examples/harness"
)

// peerCloses serves one request on a route that installs SetWSErrorHandler and
// does not detach, closes the client side after the response, and returns what
// the handler was called with, or nil if it was not called within wait.
func peerCloses(t *testing.T, e celeris.EngineType, wait time.Duration) error {
	t.Helper()
	errs := make(chan error, 8)
	addr := harness.Start(t, celeris.Config{Engine: e, Protocol: celeris.HTTP1}, func(s *celeris.Server) {
		s.GET("/", func(c *celeris.Context) error {
			c.SetWSErrorHandler(func(err error) {
				select {
				case errs <- err:
				default:
				}
			})
			return c.String(200, "ok")
		})
	})
	conn, err := net.DialTimeout("tcp", addr, 2*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	if _, err := conn.Write([]byte("GET / HTTP/1.1\r\nHost: x\r\n\r\n")); err != nil {
		t.Fatal(err)
	}
	_ = conn.SetReadDeadline(time.Now().Add(5 * time.Second))
	res, err := http.ReadResponse(bufio.NewReader(conn), nil)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = io.Copy(io.Discard, res.Body)
	_ = res.Body.Close()
	select {
	case err := <-errs:
		t.Fatalf("called with %v while the client was still connected", err)
	default:
	}
	_ = conn.Close()
	select {
	case err := <-errs:
		return err
	case <-time.After(wait):
		return nil
	}
}

// "On epoll and io_uring it is called for the peer's EOF, whether or not the
// connection has detached." The route here never detaches. "The Std engine has
// no hook, and the handler is never called there."
func TestErrorHandlerWithoutDetach(t *testing.T) {
	harness.EachEngine(t, func(t *testing.T, e celeris.EngineType) {
		if e == celeris.Std {
			if err := peerCloses(t, e, time.Second); err != nil {
				t.Errorf("Std called the handler with %v", err)
			}
			return
		}
		err := peerCloses(t, e, 8*time.Second)
		if !errors.Is(err, io.EOF) {
			t.Errorf("the client closed, the handler got %v, want an error that matches io.EOF", err)
		}
	})
}
