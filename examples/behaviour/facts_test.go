package behaviour_test

import (
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"testing"
	"time"

	"github.com/goceleris/celeris"
	"github.com/goceleris/celeris/middleware/healthcheck"
	"github.com/goceleris/celeris/middleware/jwt"
	"github.com/goceleris/celeris/middleware/keyauth"
	"github.com/goceleris/celeris/middleware/ratelimit"
	"github.com/goceleris/docs/examples/harness"
)

// On the native engines a Param is a view of the receive buffer: kept without
// a copy, it changes when the connection reads its next request. The audit
// found a page that called the plain assignment safe.
func TestKeptParamWithoutCopyChanges(t *testing.T) {
	harness.EachEngine(t, func(t *testing.T, e celeris.EngineType) {
		if e == celeris.Std {
			t.Skip("net/http copies the request")
		}
		var kept []string
		done := make(chan struct{}, 2)
		addr := harness.Start(t, celeris.Config{Engine: e}, func(s *celeris.Server) {
			s.GET("/u/:id", func(c *celeris.Context) error {
				kept = append(kept, c.Param("id"))
				done <- struct{}{}
				return c.NoContent(204)
			})
		})
		harness.KeepAlive(t, addr, "/u/alice", "/u/mally")
		<-done
		<-done
		if kept[0] != "mally" {
			t.Errorf("the value kept from the first request reads %q", kept[0])
		}
	})
}

// jwt and keyauth in one chain do not give "either credential": a valid token
// alone is refused by keyauth. The audit found a page that said it passes.
func TestJWTThenKeyAuthNeedsBoth(t *testing.T) {
	secret := []byte("a-32-byte-or-longer-hmac-secret-value")
	jwtAuth := jwt.New(jwt.Config{
		SigningKey:             secret,
		ContinueOnIgnoredError: true,
		ErrorHandler:           func(c *celeris.Context, err error) error { return nil },
	})
	keyAuth := keyauth.New(keyauth.Config{
		Validator: func(c *celeris.Context, key string) (bool, error) { return key == "k", nil },
	})
	addr := harness.Start(t, celeris.Config{Engine: celeris.Std}, func(s *celeris.Server) {
		api := s.Group("/api", jwtAuth, keyAuth)
		api.GET("/x", func(c *celeris.Context) error { return c.String(200, "ok") })
	})
	token, err := jwt.SignToken(jwt.SigningMethodHS256, jwt.MapClaims{"exp": time.Now().Add(time.Hour).Unix()}, secret)
	if err != nil {
		t.Fatal(err)
	}
	for name, tc := range map[string]struct {
		header []string
		status int
	}{
		"token only": {[]string{"Authorization: Bearer " + token}, http.StatusUnauthorized},
		"key only":   {[]string{"X-API-Key: k"}, http.StatusOK},
	} {
		if got := harness.Do(t, addr, "GET", "/api/x", tc.header...); got.Status != tc.status {
			t.Errorf("%s: %s, want %d", name, strconv.Itoa(got.Status), tc.status)
		}
	}
}

// Without trusted proxies configured, the default rate limiter does not take the
// client's address from X-Forwarded-For. The audit found that it did.
func TestRateLimitIgnoresForwardedFor(t *testing.T) {
	addr := harness.Start(t, celeris.Config{Engine: celeris.Std}, func(s *celeris.Server) {
		s.Use(ratelimit.New(ratelimit.Config{RPS: 0.001, Burst: 1}))
		s.GET("/", func(c *celeris.Context) error { return c.NoContent(204) })
	})
	accepted := 0
	for i := range 20 {
		if harness.Do(t, addr, "GET", "/", fmt.Sprintf("X-Forwarded-For: 203.0.113.%d", i)).Status == 204 {
			accepted++
		}
	}
	if accepted != 1 {
		t.Errorf("burst-1 limiter accepted %d of 20 requests with forged addresses", accepted)
	}
}

// A healthcheck.Config that sets one field keeps the default probe paths. The
// audit found that it turned all three probes off.
func TestHealthcheckKeepsDefaultPaths(t *testing.T) {
	mw := healthcheck.New(healthcheck.Config{ReadyChecker: func(*celeris.Context) bool { return true }})
	addr := harness.Start(t, celeris.Config{Engine: celeris.Std}, func(s *celeris.Server) { s.Use(mw) })
	for _, p := range []string{"/livez", "/readyz", "/startupz"} {
		if got := harness.Do(t, addr, "GET", p); got.Status != 200 {
			t.Errorf("%s = %d", p, got.Status)
		}
	}
}

// PauseAccept works on every engine but Std.
func TestPauseAccept(t *testing.T) {
	harness.EachEngine(t, func(t *testing.T, e celeris.EngineType) {
		var s *celeris.Server
		harness.Start(t, celeris.Config{Engine: e}, func(srv *celeris.Server) { s = srv })
		err := s.PauseAccept()
		if errors.Is(err, celeris.ErrAcceptControlNotSupported) != (e == celeris.Std) {
			t.Errorf("PauseAccept on %v: %v", e, err)
		}
		if err == nil {
			if err := s.ResumeAccept(); err != nil {
				t.Error(err)
			}
		}
	})
}
