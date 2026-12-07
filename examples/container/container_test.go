// Package container_test holds the tests that need a container started with
// particular settings. bun run check:docs starts one for each mode and sets
// DOCS_CONTAINER to its name. Without it the tests are skipped.
package container_test

import (
	"context"
	"net/http"
	"os"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/goceleris/celeris"
)

func mode(t *testing.T, want string) {
	t.Helper()
	if os.Getenv("DOCS_CONTAINER") != want {
		t.Skipf("runs in the %q container", want)
	}
}

// serve starts a server on the engine and returns what Start said, or the
// status of a request when it started.
func serve(t *testing.T, e celeris.EngineType) (startErr error, status string) {
	t.Helper()
	s := celeris.New(celeris.Config{Engine: e, Addr: "127.0.0.1:0"})
	s.GET("/", func(c *celeris.Context) error { return c.String(200, "ok") })
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- s.StartWithContext(ctx) }()
	defer func() { cancel(); <-done }()
	for range 200 {
		select {
		case err := <-done:
			done <- nil
			return err, ""
		default:
		}
		if a := s.Addr(); a != nil {
			if res, err := http.Get("http://" + a.String() + "/"); err == nil {
				res.Body.Close()
				return nil, res.Status
			}
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatal("the server neither started nor failed")
	return nil, ""
}

func serves(t *testing.T, e celeris.EngineType) {
	t.Helper()
	if err, status := serve(t, e); err != nil || status != "200 OK" {
		t.Errorf("%s: %v %q", e, err, status)
	}
}

// "In a container with the default seccomp profile, IOUring does not start, and
// Epoll and Adaptive serve."
func TestDefaultSeccomp(t *testing.T) {
	mode(t, "default")
	err, _ := serve(t, celeris.IOUring)
	if err == nil || !strings.Contains(err.Error(), "io_uring not available") {
		t.Errorf("IOUring: %v", err)
	}
	serves(t, celeris.Epoll)
	serves(t, celeris.Adaptive)
}

// "With the seccomp profile unconfined, every engine serves."
func TestUnconfinedSeccomp(t *testing.T) {
	mode(t, "unconfined")
	for _, e := range []celeris.EngineType{celeris.IOUring, celeris.Epoll, celeris.Adaptive, celeris.Std} {
		serves(t, e)
	}
}

// "A locked-memory limit that is too small stops IOUring, with an error that names
// RLIMIT_MEMLOCK, and Adaptive serves."
func TestSmallMemlock(t *testing.T) {
	mode(t, "memlock")
	err, _ := serve(t, celeris.IOUring)
	if err == nil || !strings.Contains(err.Error(), "RLIMIT_MEMLOCK") {
		t.Errorf("IOUring: %v", err)
	}
	serves(t, celeris.Adaptive)
}

// "Run with --ulimit memlock=-1:-1 and IOUring serves."
func TestUnlimitedMemlock(t *testing.T) {
	mode(t, "unlimited")
	serves(t, celeris.IOUring)
	serves(t, celeris.Adaptive)
}

// "In a container with a CPU limit, GOMAXPROCS is the limit."
func TestCPULimit(t *testing.T) {
	mode(t, "cpus")
	if got := runtime.GOMAXPROCS(0); got != 2 {
		t.Errorf("GOMAXPROCS = %d with 2 CPUs, on a machine with %d", got, runtime.NumCPU())
	}
}
