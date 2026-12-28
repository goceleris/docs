package errorhandling_test

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"strings"
	"testing"

	"github.com/goceleris/celeris"
	"github.com/goceleris/celeris/middleware/recovery"
	errorhandling "github.com/goceleris/docs/examples/error-handling"
	"github.com/goceleris/docs/examples/harness"
)

var secret = errors.New("dsn=postgres://user:pw@db")

func get(s *celeris.Server, path string, h celeris.HandlerFunc) { s.GET(path, h) }

func expect(t *testing.T, r harness.Response, status int, body string) {
	t.Helper()
	if r.Status != status || r.Body != body {
		t.Errorf("got %d %q, want %d %q", r.Status, r.Body, status, body)
	}
}

// An HTTPError, wrapped or not, becomes its status and message. Any other
// error becomes a 500 that does not carry its text.
func TestReturnedErrors(t *testing.T) {
	harness.EachEngine(t, func(t *testing.T, e celeris.EngineType) {
		addr := harness.Start(t, celeris.Config{Engine: e}, func(s *celeris.Server) {
			get(s, "/he", func(*celeris.Context) error { return celeris.NewHTTPError(409, "taken") })
			get(s, "/wrapped", func(*celeris.Context) error { return fmt.Errorf("save: %w", celeris.NewHTTPError(409, "taken")) })
			get(s, "/plain", func(*celeris.Context) error { return secret })
			get(s, "/header", func(c *celeris.Context) error {
				c.SetHeader("x-trace", "t1")
				return celeris.NewHTTPError(409, "taken")
			})
		})
		expect(t, harness.Do(t, addr, "GET", "/he"), 409, "taken")
		expect(t, harness.Do(t, addr, "GET", "/wrapped"), 409, "taken")
		expect(t, harness.Do(t, addr, "GET", "/plain"), 500, "Internal Server Error")
		r := harness.Do(t, addr, "GET", "/header")
		if r.Header.Get("x-trace") != "t1" || r.Header.Get("cache-control") != "no-store" || r.Header.Get("content-type") != "text/plain" {
			t.Errorf("headers %v", r.Header)
		}
	})
}

// "WithError sets the cause on the value it is called on."
func TestWithError(t *testing.T) {
	cause := errors.New("cause")
	err := errorhandling.Wrap(cause)
	var he *celeris.HTTPError
	if !errors.Is(err, cause) || !errors.As(err, &he) || he.Code != 503 {
		t.Errorf("%v", err)
	}
	shared := celeris.NewHTTPError(404, "x")
	if got := shared.WithError(cause); got != shared || !errors.Is(shared, cause) {
		t.Error("WithError did not change the value it was called on")
	}
}

// "An error returned after the response is written is not sent."
func TestErrorAfterWrite(t *testing.T) {
	harness.EachEngine(t, func(t *testing.T, e celeris.EngineType) {
		seen := make(chan error, 1)
		addr := harness.Start(t, celeris.Config{Engine: e}, func(s *celeris.Server) {
			s.OnError(func(_ *celeris.Context, err error) { seen <- err })
			get(s, "/", func(c *celeris.Context) error {
				if err := c.String(200, "sent"); err != nil {
					return err
				}
				return celeris.NewHTTPError(500, "too late")
			})
		})
		expect(t, harness.Do(t, addr, "GET", "/"), 200, "sent")
		select {
		case err := <-seen:
			t.Errorf("OnError was called with %v", err)
		default:
		}
	})
}

func TestCentral(t *testing.T) {
	harness.EachEngine(t, func(t *testing.T, e celeris.EngineType) {
		addr := harness.Start(t, celeris.Config{Engine: e}, func(s *celeris.Server) {
			errorhandling.Central(s)
			get(s, "/he", func(*celeris.Context) error { return celeris.NewHTTPError(409, "taken") })
			get(s, "/plain", func(*celeris.Context) error { return secret })
		})
		expect(t, harness.Do(t, addr, "GET", "/he"), 409, `{"error":"taken"}`)
		expect(t, harness.Do(t, addr, "GET", "/plain"), 500, `{"error":"internal error"}`)
	})
}

// "If OnError writes nothing, the default answer is sent."
func TestCentralFallsBack(t *testing.T) {
	harness.EachEngine(t, func(t *testing.T, e celeris.EngineType) {
		addr := harness.Start(t, celeris.Config{Engine: e}, func(s *celeris.Server) {
			s.OnError(func(*celeris.Context, error) {})
			get(s, "/he", func(*celeris.Context) error { return celeris.NewHTTPError(409, "taken") })
		})
		expect(t, harness.Do(t, addr, "GET", "/he"), 409, "taken")
	})
}

// The 404 and 405 a request without a route gets do not go through OnError.
func TestUnmatchedSkipsOnError(t *testing.T) {
	harness.EachEngine(t, func(t *testing.T, e celeris.EngineType) {
		addr := harness.Start(t, celeris.Config{Engine: e}, func(s *celeris.Server) {
			errorhandling.Central(s)
			get(s, "/", func(c *celeris.Context) error { return c.NoContent(204) })
		})
		if r := harness.Do(t, addr, "GET", "/nope"); r.Status != 404 || strings.HasPrefix(r.Body, "{") {
			t.Errorf("%d %q", r.Status, r.Body)
		}
	})
}

func TestReturnExample(t *testing.T) {
	harness.EachEngine(t, func(t *testing.T, e celeris.EngineType) {
		addr := harness.Start(t, celeris.Config{Engine: e}, func(s *celeris.Server) {
			errorhandling.ReturnForTest(s)
		})
		expect(t, harness.Do(t, addr, "GET", "/users/ada"), 200, `{"name":"ada"}`)
		expect(t, harness.Do(t, addr, "GET", "/users/none"), 404, "no such user")
		expect(t, harness.Do(t, addr, "GET", "/users/down"), 500, "Internal Server Error")
	})
}

// "recovery.New answers a panic with a JSON 500."
func TestRecovery(t *testing.T) {
	harness.EachEngine(t, func(t *testing.T, e celeris.EngineType) {
		addr := harness.Start(t, celeris.Config{Engine: e}, func(s *celeris.Server) {
			errorhandling.Recover(s)
			get(s, "/", func(*celeris.Context) error { panic("boom") })
		})
		expect(t, harness.Do(t, addr, "GET", "/"), 500, `{"error":"Internal Server Error"}`)
	})
}

// "ErrorHandler receives the panic as an error: an error value as it is, any
// other value wrapped in ErrPanic."
func TestRecoveryHandler(t *testing.T) {
	cause := io.ErrUnexpectedEOF
	harness.EachEngine(t, func(t *testing.T, e celeris.EngineType) {
		seen := make(chan error, 2)
		addr := harness.Start(t, celeris.Config{Engine: e}, func(s *celeris.Server) {
			errorhandling.RecoverWith(s, func(err error) { seen <- err })
			get(s, "/string", func(*celeris.Context) error { panic("boom") })
			get(s, "/error", func(*celeris.Context) error { panic(cause) })
		})
		expect(t, harness.Do(t, addr, "GET", "/string"), 500, "something broke")
		if err := <-seen; !errors.Is(err, recovery.ErrPanic) || !strings.Contains(err.Error(), "boom") {
			t.Errorf("%v", err)
		}
		harness.Do(t, addr, "GET", "/error")
		if err := <-seen; !errors.Is(err, cause) || errors.Is(err, recovery.ErrPanic) {
			t.Errorf("%v", err)
		}
	})
}

// "ErrUnauthorized and ErrServiceUnavailable carry 401 and 503."
func TestSentinels(t *testing.T) {
	if celeris.ErrUnauthorized.Code != 401 || celeris.ErrServiceUnavailable.Code != 503 {
		t.Error("codes changed")
	}
}

// The rows of the recovery table: Skip, SkipPaths, Logger, LogLevel and
// DisableLogStack. A skipped request that panics gets the server's own 500.
func TestRecoveryOptions(t *testing.T) {
	var log bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&log, &slog.HandlerOptions{Level: slog.LevelDebug}))
	boom := func(*celeris.Context) error { panic("boom") }
	run := func(cfg recovery.Config, path string, header ...string) harness.Response {
		log.Reset()
		cfg.Logger = logger
		addr := harness.Start(t, celeris.Config{Engine: celeris.Std, Logger: slog.New(slog.DiscardHandler)}, func(s *celeris.Server) {
			s.Use(recovery.New(cfg))
			get(s, path, boom)
		})
		return harness.Do(t, addr, "GET", path, header...)
	}
	skip := recovery.Config{Skip: func(c *celeris.Context) bool { return c.Header("x-skip") != "" }}
	if r := run(skip, "/a", "x-skip: 1"); r.Body != "Internal Server Error" {
		t.Errorf("Skip: %q", r.Body)
	}
	paths := recovery.Config{SkipPaths: []string{"/a"}}
	if r := run(paths, "/a"); r.Body != "Internal Server Error" {
		t.Errorf("SkipPaths: %q", r.Body)
	}
	if r := run(paths, "/a/b"); r.Body == "Internal Server Error" {
		t.Errorf("SkipPaths matched a longer path")
	}
	run(recovery.Config{}, "/a")
	if !strings.Contains(log.String(), "level=ERROR") || !strings.Contains(log.String(), "panic recovered") {
		t.Errorf("default log: %q", log.String())
	}
	run(recovery.Config{LogLevel: slog.LevelWarn}, "/a")
	if !strings.Contains(log.String(), "level=WARN") {
		t.Errorf("LogLevel: %q", log.String())
	}
	run(recovery.Config{DisableLogStack: true}, "/a")
	if strings.Contains(log.String(), "panic recovered") {
		t.Errorf("DisableLogStack: %q", log.String())
	}
}
