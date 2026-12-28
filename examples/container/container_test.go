// Package container_test holds the tests that need a container started with
// particular settings. bun run check:docs starts one for each mode and sets
// DOCS_CONTAINER to its name. Without it the tests are skipped.
package container_test

import (
	"bytes"
	"context"
	"log/slog"
	"net/http"
	"os"
	"runtime"
	"strconv"
	"strings"
	"sync"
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
	return serveLogged(t, e, nil)
}

// serveLogged is serve with the server's log going to logger.
func serveLogged(t *testing.T, e celeris.EngineType, logger *slog.Logger) (startErr error, status string) {
	t.Helper()
	s := celeris.New(celeris.Config{Engine: e, Addr: "127.0.0.1:0", Logger: logger})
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

// "IOUring needs 12 MiB of locked memory for each loop. With a lower limit it
// starts fewer loops and logs a warning, so the usual 8 MiB of a container gives
// one loop. The kernel can also refuse the start, with an error that names
// RLIMIT_MEMLOCK. With its default settings, Adaptive serves in either case."
// Both outcomes pass. A start with fewer loops and no warning does not.
func TestSmallMemlock(t *testing.T) {
	mode(t, "memlock")
	log := &locked{}
	err, status := serveLogged(t, celeris.IOUring, slog.New(slog.NewTextHandler(log, nil)))
	switch {
	case err != nil:
		if !strings.Contains(err.Error(), "RLIMIT_MEMLOCK") {
			t.Errorf("IOUring refused to start without naming the limit: %v", err)
		}
	case status != "200 OK":
		t.Errorf("IOUring started and answered %q", status)
	default:
		var requested, capped int
		for _, f := range strings.Fields(log.String()) {
			if v, ok := strings.CutPrefix(f, "requested="); ok {
				requested, _ = strconv.Atoi(v)
			}
			if v, ok := strings.CutPrefix(f, "capped_to="); ok {
				capped, _ = strconv.Atoi(v)
			}
		}
		if !strings.Contains(log.String(), "io_uring workers capped by RLIMIT_MEMLOCK") || capped < 1 || capped >= requested {
			t.Errorf("IOUring started under a 64 KiB limit with no warning that it started fewer loops:\n%s", log.String())
		}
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

// locked is a log buffer that the server writes from its own goroutines.
type locked struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (l *locked) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.Write(p)
}

func (l *locked) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.String()
}

// startsOn serves one request on an Adaptive server with the high-concurrency
// hint and returns the engine its start log line names.
func startsOn(t *testing.T) string {
	t.Helper()
	log := &locked{}
	s := celeris.New(celeris.Config{
		Engine:       celeris.Adaptive,
		Addr:         "127.0.0.1:0",
		WorkloadHint: celeris.WorkloadHighConcurrency,
		Logger:       slog.New(slog.NewTextHandler(log, nil)),
	})
	s.GET("/", func(c *celeris.Context) error { return c.String(200, "ok") })
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- s.StartWithContext(ctx) }()
	defer func() { cancel(); <-done }()
	for range 200 {
		if s.Addr() != nil && strings.Contains(log.String(), "adaptive engine listening") {
			for _, f := range strings.Fields(log.String()) {
				if v, ok := strings.CutPrefix(f, "active="); ok {
					return v
				}
			}
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatalf("no start line in %q", log.String())
	return ""
}

// "Adaptive uses io_uring ... only when RLIMIT_MEMLOCK covers its workers.
// Otherwise it runs on epoll."
func TestAdaptiveNeedsMemlock(t *testing.T) {
	mode(t, "memlock")
	if got := startsOn(t); got != "epoll" {
		t.Errorf("a small locked-memory limit: Adaptive started on %s", got)
	}
}

// "Adaptive uses io_uring on Linux 6.10 or later, or on 6.1 or later when the
// kernel offers DEFER_TASKRUN, ..., and only when RLIMIT_MEMLOCK covers its
// workers." With no limit the start engine is io_uring on a kernel that offers
// them.
func TestAdaptiveUsesIOUring(t *testing.T) {
	mode(t, "unlimited")
	// The kernel is the environment, not the claim. The source asks for 6.10, or
	// for 6.1 with a fast tier that the server probes and does not log, so only
	// the version is read here.
	major, minor := kernel(t)
	t.Logf("kernel %d.%d", major, minor)
	if major < 6 || (major == 6 && minor < 10) {
		t.Skipf("kernel %d.%d is older than 6.10, and the server does not log the features of 6.1 or later", major, minor)
	}
	if got := startsOn(t); got != "io_uring" {
		t.Errorf("no locked-memory limit: Adaptive started on %s", got)
	}
}

// kernel returns the major and minor version of the running kernel.
func kernel(t *testing.T) (major, minor int) {
	t.Helper()
	b, err := os.ReadFile("/proc/sys/kernel/osrelease")
	if err != nil {
		t.Fatal(err)
	}
	f := strings.FieldsFunc(string(b), func(r rune) bool { return r < '0' || r > '9' })
	if len(f) < 2 {
		t.Fatalf("kernel release %q", b)
	}
	major, _ = strconv.Atoi(f[0])
	minor, _ = strconv.Atoi(f[1])
	return major, minor
}
