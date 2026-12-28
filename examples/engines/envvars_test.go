package engines_test

import (
	"context"
	"fmt"
	"log/slog"
	"net"
	"os"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/goceleris/celeris"
	"github.com/goceleris/docs/examples/harness"
)

// What these tests see of the engine. Server.EngineInfo names Adaptive for an
// Adaptive server (TestRunning relies on that), so it cannot say which engine
// Adaptive started on. The start engine is read from the Info record the
// adaptive engine writes to Config.Logger, "adaptive engine listening", whose
// "active" attribute is "epoll" or "io_uring"; a Warn record "io_uring start
// engine unavailable, falling back to epoll start" says that a start on io_uring
// was tried and refused.
type evRecord struct {
	level slog.Level
	msg   string
	attrs map[string]string
}

type evLog struct {
	mu   sync.Mutex
	recs []evRecord
}

func (l *evLog) Enabled(context.Context, slog.Level) bool { return true }
func (l *evLog) WithAttrs([]slog.Attr) slog.Handler       { return l }
func (l *evLog) WithGroup(string) slog.Handler            { return l }
func (l *evLog) Handle(_ context.Context, r slog.Record) error {
	rec := evRecord{level: r.Level, msg: r.Message, attrs: map[string]string{}}
	r.Attrs(func(a slog.Attr) bool {
		rec.attrs[a.Key] = a.Value.String()
		return true
	})
	l.mu.Lock()
	l.recs = append(l.recs, rec)
	l.mu.Unlock()
	return nil
}

// active is the engine Adaptive started on, "" if it logged none.
func (l *evLog) active() string {
	// The record follows the publication of the address by a moment: wait for it.
	for range 100 {
		l.mu.Lock()
		for _, r := range l.recs {
			if r.msg == "adaptive engine listening" {
				l.mu.Unlock()
				return r.attrs["active"]
			}
		}
		l.mu.Unlock()
		time.Sleep(10 * time.Millisecond)
	}
	return ""
}

// fallback is the error of the "io_uring start engine unavailable" warning, ok
// false if it was not logged.
func (l *evLog) fallback() (reason string, ok bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	for _, r := range l.recs {
		if r.msg == "io_uring start engine unavailable, falling back to epoll start" {
			return r.attrs["error"], true
		}
	}
	return "", false
}

// evStart starts a server and returns when it answers, or with the error Start
// returned. Unlike harness.Start it does not fail the test on that error. The
// server stops when stop is called or at the end of the test, whichever is first.
func evStart(t *testing.T, cfg celeris.Config) (s *celeris.Server, addr string, log *evLog, stop func(), err error) {
	t.Helper()
	cfg.Addr = "127.0.0.1:0"
	log = &evLog{}
	cfg.Logger = slog.New(log)
	s = celeris.New(cfg)
	s.GET("/", func(c *celeris.Context) error { return c.String(200, "ok") })
	failed := make(chan error, 1)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		if err := s.StartWithContext(ctx); err != nil {
			failed <- err
		}
	}()
	var once sync.Once
	stop = func() {
		once.Do(func() {
			cancel()
			select {
			case <-done:
			case <-time.After(10 * time.Second):
				t.Error("server did not stop")
			}
		})
	}
	t.Cleanup(stop)
	for range 500 {
		select {
		case err := <-failed:
			return s, "", log, stop, err
		default:
		}
		if a := s.Addr(); a != nil {
			if c, derr := net.DialTimeout("tcp", a.String(), time.Second); derr == nil {
				_ = c.Close()
				return s, a.String(), log, stop, nil
			}
		}
		time.Sleep(10 * time.Millisecond)
	}
	return s, "", log, stop, fmt.Errorf("no listener after 5s")
}

// evSetenv sets the variable for the test, or removes it when value is
// evUnset; the test's environment is restored afterwards either way.
const evUnset = "\x00unset"

func evSetenv(t *testing.T, name, value string) {
	t.Helper()
	t.Setenv(name, "") // registers the restore of the original value
	if value == evUnset {
		_ = os.Unsetenv(name)
		return
	}
	t.Setenv(name, value)
}

func evHost(t *testing.T) {
	t.Helper()
	kernel, _ := os.ReadFile("/proc/sys/kernel/osrelease")
	limits, _ := os.ReadFile("/proc/self/limits")
	memlock := ""
	for _, l := range strings.Split(string(limits), "\n") {
		if strings.HasPrefix(l, "Max locked memory") {
			memlock = strings.Join(strings.Fields(l), " ")
		}
	}
	t.Logf("PROBE host kernel=%q cpus=%d gomaxprocs=%d memlock=%q",
		strings.TrimSpace(string(kernel)), runtime.NumCPU(), runtime.GOMAXPROCS(0), memlock)
}

func evServes(t *testing.T, addr string, protocol celeris.Protocol) {
	t.Helper()
	if protocol == celeris.H2C { // the native engines refuse HTTP/1.1 on H2C
		res, err := harness.H2C().Get("http://" + addr + "/")
		if err != nil || res.StatusCode != 200 {
			t.Errorf("HTTP/2 GET /: %v %v", res, err)
		}
		if err == nil {
			_ = res.Body.Close()
		}
		return
	}
	if got := harness.Do(t, addr, "GET", "/"); got.Status != 200 || got.Body != "ok" {
		t.Errorf("GET / = %d %q", got.Status, got.Body)
	}
}

// evStartedOn starts an Adaptive server under the variable and returns the
// engine it started on. A server that does not start fails the test.
func evStartedOn(t *testing.T, name, value string, cfg celeris.Config) (active string, log *evLog) {
	t.Helper()
	evSetenv(t, name, value)
	cfg.Engine = celeris.Adaptive
	s, addr, log, stop, err := evStart(t, cfg)
	defer stop()
	if err != nil {
		t.Fatalf("%s=%q: start: %v", name, value, err)
	}
	evServes(t, addr, cfg.Protocol)
	reason, fell := log.fallback()
	info := s.EngineInfo()
	t.Logf("PROBE adaptive_start %s=%q hint=%d protocol=%d engine_info=%v workers=%d active=%q fell_back=%v reason=%q",
		name, value, cfg.WorkloadHint, cfg.Protocol, info.Type, info.Metrics.Workers, log.active(), fell, reason)
	return log.active(), log
}

// "CELERIS_ADAPTIVE_START takes epoll, iouring or auto (the default). An
// unknown value means auto." (internal/adaptive/engine.go, chooseStartEngine;
// internal/engine/iouring/doc.go.) "epoll" is asserted to start on epoll, over
// a hint that asks for io_uring. "auto", "bogus" and no variable at all are
// asserted to start on the same engine, under a high-concurrency hint (which,
// where io_uring can run, starts on it: that is what makes the comparison say
// something) and under the default hint (epoll). "iouring" is a request: it is
// asserted to start on io_uring or epoll and to serve, and to be on epoll when
// the engine logged that io_uring was refused; what it did is logged.
func TestAdaptiveStartVariable(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("Adaptive runs on Linux only")
	}
	const name = "CELERIS_ADAPTIVE_START"
	evSetenv(t, "CELERIS_MAX_IOURING_TIER", evUnset) // a tier set by the container would change every answer
	evHost(t)
	epoll, uring := celeris.Epoll.String(), celeris.IOUring.String()
	high := celeris.Config{WorkloadHint: celeris.WorkloadHighConcurrency}

	t.Run("epoll beats a high-concurrency hint", func(t *testing.T) {
		if got, _ := evStartedOn(t, name, "epoll", high); got != epoll {
			t.Errorf("%s=epoll started on %q, want %q", name, got, epoll)
		}
	})

	t.Run("auto, an unknown value and no variable agree", func(t *testing.T) {
		for _, hint := range []struct {
			name string
			cfg  celeris.Config
		}{{"high-concurrency hint", high}, {"default hint", celeris.Config{}}} {
			var got [4]string
			var logs [4]*evLog
			for i, value := range []string{evUnset, "", "auto", "bogus"} {
				got[i], logs[i] = evStartedOn(t, name, value, hint.cfg)
			}
			t.Logf("PROBE adaptive_start_agree hint=%q unset=%q empty=%q auto=%q bogus=%q", hint.name, got[0], got[1], got[2], got[3])
			if got[0] == "" {
				t.Errorf("%s: the engine logged no start engine", hint.name)
			}
			memory := false
			for _, l := range logs {
				if r, ok := l.fallback(); ok && strings.Contains(r, "cannot allocate memory") {
					memory = true
				}
			}
			for i, g := range got[1:] {
				if g != got[0] {
					if memory {
						t.Skipf("%s: a start on io_uring ran out of memory; the answers differ for that reason: %v", hint.name, got)
					}
					t.Errorf("%s: value #%d started on %q, no variable on %q", hint.name, i+1, g, got[0])
				}
			}
			if hint.name == "default hint" && got[0] != epoll {
				t.Errorf("default hint without the variable started on %q, want %q", got[0], epoll)
			}
		}
	})

	t.Run("auto with H2C stays on epoll under a high-concurrency hint", func(t *testing.T) {
		cfg := high
		cfg.Protocol = celeris.H2C
		if got, _ := evStartedOn(t, name, "auto", cfg); got != epoll {
			t.Errorf("H2C with a high-concurrency hint started on %q, want %q", got, epoll)
		}
	})

	t.Run("iouring is a request", func(t *testing.T) {
		got, log := evStartedOn(t, name, "iouring", celeris.Config{})
		reason, fell := log.fallback()
		t.Logf("PROBE adaptive_start_iouring started_on=%q refused=%v reason=%q", got, fell, reason)
		if got != uring && got != epoll {
			t.Errorf("%s=iouring started on %q", name, got)
		}
		if fell && got != epoll {
			t.Errorf("io_uring was refused (%s) and the engine started on %q", reason, got)
		}
		if !fell && got != uring {
			t.Errorf("io_uring was not refused and the engine started on %q", got)
		}
	})
}

// "CELERIS_MAX_IOURING_TIER caps the io_uring tier at optional, high, base or
// none; any other non-empty value counts as none; an empty value is the same as
// unset. At none the engine reports io_uring unavailable, an Adaptive server's
// automatic choice does not start on io_uring, an explicit IOUring engine
// refuses to start, and CELERIS_ADAPTIVE_START=iouring logs a warning and
// starts on epoll." (internal/probe/probe.go; internal/engine/iouring/doc.go.)
// Asserted for none and for two values no tier is named: "bogus" and
// "Optional" (the names are case sensitive). Logged for the other tiers and for
// the control without the variable, whose result depends on the kernel.
func TestMaxIOUringTierVariable(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("io_uring runs on Linux only")
	}
	const name = "CELERIS_MAX_IOURING_TIER"
	evSetenv(t, "CELERIS_ADAPTIVE_START", evUnset) // a start engine set by the container would change every answer
	evHost(t)
	epoll := celeris.Epoll.String()
	high := celeris.Config{WorkloadHint: celeris.WorkloadHighConcurrency}

	// explicit starts an IOUring server under the variable.
	explicit := func(t *testing.T, value string) error {
		t.Helper()
		evSetenv(t, name, value)
		cfg := celeris.Config{Engine: celeris.IOUring}
		_, addr, log, stop, err := evStart(t, cfg)
		defer stop()
		t.Logf("PROBE max_iouring_tier_explicit %s=%q err=%v listening=%v active=%q", name, value, err, addr != "", log.active())
		if err == nil {
			evServes(t, addr, cfg.Protocol)
		}
		return err
	}

	var controlActive string
	var controlErr error
	t.Run("control, no variable", func(t *testing.T) {
		controlActive, _ = evStartedOn(t, name, evUnset, high)
		t.Logf("PROBE max_iouring_tier_control adaptive_with_hint_started_on=%q", controlActive)
		controlErr = explicit(t, evUnset)
	})

	// optional and high leave io_uring as it is; base keeps Adaptive on epoll, where an
	// IOUring engine still runs. They are asserted where the control ran on io_uring.
	for _, value := range []string{"optional", "high", "base"} {
		t.Run("tier "+value, func(t *testing.T) {
			active, _ := evStartedOn(t, name, value, high)
			t.Logf("PROBE max_iouring_tier_adaptive %s=%q started_on=%q", name, value, active)
			err := explicit(t, value)
			if controlErr != nil {
				t.Skipf("an IOUring engine does not start here: %v", controlErr)
			}
			if err != nil {
				t.Errorf("%s=%q: an explicit IOUring engine refused: %v", name, value, err)
			}
			want := controlActive
			if value == "base" {
				want = epoll
			}
			if active != want {
				t.Errorf("%s=%q: Adaptive with a high-concurrency hint started on %q, want %q", name, value, active, want)
			}
		})
	}

	for _, value := range []string{"none", "bogus", "Optional"} {
		t.Run("counts as none: "+value, func(t *testing.T) {
			if active, _ := evStartedOn(t, name, value, high); active != epoll {
				t.Errorf("%s=%q: Adaptive with a high-concurrency hint started on %q, want %q", name, value, active, epoll)
			}
			err := explicit(t, value)
			if err == nil {
				t.Errorf("%s=%q: an explicit IOUring engine started", name, value)
			} else if !strings.Contains(err.Error(), "io_uring not available") {
				t.Errorf("%s=%q: the IOUring engine refused with %q, want a message that says io_uring is not available", name, value, err)
			}

			// CELERIS_ADAPTIVE_START=iouring still tries io_uring first: Adaptive
			// logs a warning and starts on epoll.
			evSetenv(t, "CELERIS_ADAPTIVE_START", "iouring")
			active, log := evStartedOn(t, name, value, celeris.Config{})
			reason, fell := log.fallback()
			t.Logf("PROBE max_iouring_tier_adaptive_start_iouring %s=%q started_on=%q warned=%v reason=%q", name, value, active, fell, reason)
			if active != epoll || !fell {
				t.Errorf("%s=%q with CELERIS_ADAPTIVE_START=iouring: started on %q, warned %v, want epoll and a warning", name, value, active, fell)
			}
		})
	}
}
