package behaviour_test

import (
	"net"
	"runtime"
	"sync/atomic"
	"testing"
	"time"

	"context"
	"github.com/goceleris/celeris"
	"net/http"
)

// Helpers and the defects still open in the library.

func ok(name string) celeris.HandlerFunc {
	return func(c *celeris.Context) error { return c.String(200, "%s %s", name, c.Param("id")) }
}

// ---- Looks like a defect: the shutdown deadline on the native engines ----

// ShutdownTimeout does not bound a request in flight on the native engines: after
// the context is cancelled, StartWithContext returns only when the handler does,
// where Std returns at the deadline.
func TestDefectShutdownTimeoutNative(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("native engines are Linux only")
	}
	for _, e := range []celeris.EngineType{celeris.Epoll, celeris.IOUring, celeris.Adaptive} {
		t.Run(e.String(), func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			s := celeris.New(celeris.Config{Engine: e, Addr: "127.0.0.1:0", ShutdownTimeout: 500 * time.Millisecond})
			started := make(chan struct{})
			var finished atomic.Bool
			s.GET("/hang", func(c *celeris.Context) error {
				close(started)
				time.Sleep(3 * time.Second)
				finished.Store(true)
				return c.NoContent(204)
			})
			// What a fix must also get right: the time the hooks have left when the
			// drain used the whole deadline, and the listener after the return.
			var hookLeft time.Duration
			var hookErr error
			s.OnShutdown(func(ctx context.Context) {
				if deadline, ok := ctx.Deadline(); ok {
					hookLeft = time.Until(deadline)
				}
				hookErr = ctx.Err()
			})
			done := make(chan error, 1)
			go func() { done <- s.StartWithContext(ctx) }()
			var addr string // the server's own port; a failed start ends the test
			for i := 0; addr == ""; i++ {
				select {
				case err := <-done:
					t.Fatalf("the server did not start: %v", err)
				default:
				}
				if a := s.Addr(); a != nil {
					addr = a.String()
				} else if i == 500 {
					t.Fatal("no listener after 5s")
				}
				time.Sleep(10 * time.Millisecond)
			}
			go func() {
				if res, err := http.Get("http://" + addr + "/hang"); err == nil {
					res.Body.Close()
				}
			}()
			<-started
			cancel()
			begin := time.Now()
			<-done
			took := time.Since(begin)
			handlerDone := finished.Load()
			t.Logf("returned after %v, handler finished = %v; the hook ran with %v left, context error %v", took.Round(10*time.Millisecond), handlerDone, hookLeft.Round(10*time.Millisecond), hookErr)
			if took < 2500*time.Millisecond {
				t.Errorf("StartWithContext returned after %v, was 3s at the pinned commit", took)
			}
			// The address is free again, with a handler still running or not.
			ln, err := net.Listen("tcp", addr)
			if err != nil {
				t.Errorf("the address is not free after the return: %v", err)
			} else {
				_ = ln.Close()
			}
		})
	}
}
