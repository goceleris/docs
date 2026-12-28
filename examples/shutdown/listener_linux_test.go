package shutdown_test

import (
	"context"
	"errors"
	"net"
	"syscall"
	"testing"

	"github.com/goceleris/celeris"
	"github.com/goceleris/docs/examples/harness"
)

var natives = []celeris.EngineType{celeris.Epoll, celeris.IOUring, celeris.Adaptive}

// reusable listens on addr with SO_REUSEPORT, so that a second socket can
// listen on the same address, as another process taking the port would.
func reusable(t *testing.T, addr string) net.Listener {
	t.Helper()
	lc := net.ListenConfig{Control: func(_, _ string, c syscall.RawConn) error {
		var err error
		_ = c.Control(func(fd uintptr) {
			err = syscall.SetsockoptInt(int(fd), syscall.SOL_SOCKET, syscall.SO_REUSEPORT, 1)
		})
		return err
	}}
	ln, err := lc.Listen(context.Background(), "tcp", addr)
	if err != nil {
		t.Fatal(err)
	}
	return ln
}

// startWith hands ln to a server of engine e and returns the server and the
// channel its start returns on.
func startWith(t *testing.T, e celeris.EngineType, ln net.Listener) (*celeris.Server, chan error) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	s := celeris.New(celeris.Config{Engine: e})
	s.GET("/", func(c *celeris.Context) error { return c.String(200, "mine") })
	done := make(chan error, 1)
	stopped := make(chan struct{})
	go func() { done <- s.StartWithListenerAndContext(ctx, ln); close(stopped) }()
	t.Cleanup(func() { cancel(); <-stopped })
	return s, done
}

// "On the Linux engines StartWithListener closes the listener it is given and
// binds the address again."
func TestNativeClosesTheListener(t *testing.T) {
	for _, e := range natives {
		t.Run(e.String(), func(t *testing.T) {
			ln, err := net.Listen("tcp", "127.0.0.1:0")
			if err != nil {
				t.Fatal(err)
			}
			s, done := startWith(t, e, ln)
			addr := own(t, s, done)
			if addr != ln.Addr().String() {
				t.Errorf("serves on %s, the listener was on %s", addr, ln.Addr())
			}
			if got := harness.Do(t, addr, "GET", "/"); got.Body != "mine" {
				t.Errorf("%d %q", got.Status, got.Body)
			}
			if _, err := ln.Accept(); !errors.Is(err, net.ErrClosed) {
				t.Errorf("Accept on the given listener: %v, want it closed", err)
			}
		})
	}
}

// "Another socket that takes the port in that moment makes the start fail
// with ErrAddrInUse." The second socket listens before the hand-over, which
// is the moment made certain.
func TestNativePortTakenAtTheHandOver(t *testing.T) {
	for _, e := range natives {
		t.Run(e.String(), func(t *testing.T) {
			ln := reusable(t, "127.0.0.1:0")
			other := reusable(t, ln.Addr().String())
			defer other.Close()
			_, done := startWith(t, e, ln)
			if err := <-done; !errors.Is(err, celeris.ErrAddrInUse) {
				t.Errorf("start: %v, want ErrAddrInUse", err)
			}
		})
	}
}

// "A listener whose socket is still open in another process, as with systemd
// socket activation or a descriptor passed from a parent, is served by Std
// only: the Linux engines refuse it, and the start fails with ErrAddrInUse."
// A copy made with File stands for the other process's descriptor.
func TestSharedSocketOnStdOnly(t *testing.T) {
	shared := func(t *testing.T) net.Listener {
		ln, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		copied, err := ln.(*net.TCPListener).File()
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = copied.Close() })
		return ln
	}
	for _, e := range natives {
		t.Run(e.String(), func(t *testing.T) {
			_, done := startWith(t, e, shared(t))
			if err := <-done; !errors.Is(err, celeris.ErrAddrInUse) {
				t.Errorf("start: %v, want ErrAddrInUse", err)
			}
		})
	}
	t.Run("std", func(t *testing.T) {
		s, done := startWith(t, celeris.Std, shared(t))
		if got := harness.Do(t, own(t, s, done), "GET", "/"); got.Body != "mine" {
			t.Errorf("%d %q", got.Status, got.Body)
		}
	})
}
