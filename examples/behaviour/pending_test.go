package behaviour_test

import (
	"fmt"
	"runtime"
	"testing"
	"time"

	"github.com/goceleris/celeris"
	"github.com/goceleris/celeris/middleware/healthcheck"
	"github.com/goceleris/celeris/middleware/ratelimit"
	"github.com/goceleris/docs/examples/harness"
)

// ---- Waiting for library changes ----

// A Config literal that sets one field of healthcheck turns the probe paths
// off. The owner has decided that empty fields keep their defaults.
func TestPendingHealthcheckLiteralDropsPaths(t *testing.T) {
	for name, tc := range map[string]struct {
		mw     celeris.HandlerFunc
		status int
	}{
		"New()":                     {healthcheck.New(), 200},
		"New(Config{ReadyChecker})": {healthcheck.New(healthcheck.Config{ReadyChecker: func(*celeris.Context) bool { return true }}), 404},
	} {
		addr := harness.Start(t, celeris.Config{Engine: celeris.Std}, func(s *celeris.Server) { s.Use(tc.mw) })
		for _, p := range []string{"/livez", "/readyz", "/startupz"} {
			if got := harness.Do(t, addr, "GET", p); got.Status != tc.status {
				t.Errorf("%s %s = %d, was %d at the pinned commit", name, p, got.Status, tc.status)
			}
		}
	}
}

// The default rate limiter keys on ClientIP, which takes X-Forwarded-For from
// any client. The client-address default is being fixed.
func TestPendingRateLimitTrustsForwardedFor(t *testing.T) {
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
	if accepted != 20 {
		t.Errorf("burst-1 limiter accepted %d of 20 forged addresses, was 20 at the pinned commit", accepted)
	}
}

// Config.MaxConns is not enforced. Open.
func TestPendingMaxConnsNotEnforced(t *testing.T) {
	harness.EachEngine(t, func(t *testing.T, e celeris.EngineType) {
		addr := harness.Start(t, celeris.Config{Engine: e, Workers: 2, MaxConns: 1}, func(s *celeris.Server) {
			s.GET("/", func(c *celeris.Context) error { return c.NoContent(204) })
		})
		if served := harness.HeldOpen(t, addr, "/", 20); served != 20 {
			t.Errorf("MaxConns=1: %d of 20 connections served, was 20 at the pinned commit", served)
		}
	})
}

// ---- Looks like a defect: router ----

func ok(name string) celeris.HandlerFunc {
	return func(c *celeris.Context) error { return c.String(200, "%s %s", name, c.Param("id")) }
}

// A: a path equal to the shared prefix of two static siblings does not fall
// back to the parameter route. "settings" and "search" share "se".
func TestDefectStaticPrefixHidesParameter(t *testing.T) {
	addr := harness.Start(t, celeris.Config{Engine: celeris.Std}, func(s *celeris.Server) {
		s.GET("/users/settings", ok("settings"))
		s.GET("/users/search", ok("search"))
		s.GET("/users/:id", ok("user"))
	})
	for path, status := range map[string]int{"/users/sam": 200, "/users/s": 200, "/users/se": 404} {
		if got := harness.Do(t, addr, "GET", path); got.Status != status {
			t.Errorf("%s = %d %q, was %d at the pinned commit", path, got.Status, got.Body, status)
		}
	}
}

// B: registering a sibling route drops .Async() from an earlier one, and its
// handler runs on the event loop.
func TestDefectSiblingDropsAsync(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("native engines are Linux only")
	}
	block := func(c *celeris.Context) error { time.Sleep(400 * time.Millisecond); return c.NoContent(204) }
	quick := func(c *celeris.Context) error { return c.NoContent(204) }
	for _, sibling := range []bool{false, true} {
		t.Run(fmt.Sprintf("sibling=%t", sibling), func(t *testing.T) {
			addr := harness.Start(t, celeris.Config{Engine: celeris.Epoll, Workers: 2}, func(s *celeris.Server) {
				s.GET("/u/:id/profile", block).Async()
				if sibling {
					s.GET("/u/:id/projects", quick)
				}
				s.GET("/quick", quick)
			})
			worst := harness.Stalled(t, addr, "/u/1/profile", "/quick")
			t.Logf("slowest other request %v", worst.Round(time.Millisecond))
			if blocked := worst > 200*time.Millisecond; blocked != sibling {
				t.Errorf("event loop blocked = %t, was %t at the pinned commit", blocked, sibling)
			}
			time.Sleep(4 * time.Second)
		})
	}
}

// C: the same split leaves the earlier *Route handle pointing nowhere: Use
// panics and Async does nothing.
func TestDefectSiblingStalesRouteHandle(t *testing.T) {
	s := celeris.New(celeris.Config{})
	r := s.GET("/profile", ok("profile"))
	s.GET("/projects", ok("projects"))
	defer func() {
		if got := recover(); got != "celeris: Use called on route with no handlers" {
			t.Errorf("Use on the earlier route: %v", got)
		}
	}()
	r.Use(func(c *celeris.Context) error { return c.Next() })
}

// D: a second catch-all under another name replaces the handler and keeps the
// first name.
func TestDefectSecondCatchAllName(t *testing.T) {
	addr := harness.Start(t, celeris.Config{Engine: celeris.Std}, func(s *celeris.Server) {
		s.GET("/f/*a", func(c *celeris.Context) error { return c.String(200, "first") })
		s.GET("/f/*b", func(c *celeris.Context) error { return c.String(200, "a=%q b=%q", c.Param("a"), c.Param("b")) })
	})
	if got := harness.Do(t, addr, "GET", "/f/x"); got.Body != `a="/x" b=""` {
		t.Errorf("%q", got.Body)
	}
}

// I: a group prefix that ends in "/" registers a path with "//", which only a
// request spelled the same way reaches.
func TestDefectGroupPrefixTrailingSlash(t *testing.T) {
	var routes []celeris.RouteInfo
	addr := harness.Start(t, celeris.Config{Engine: celeris.Std}, func(s *celeris.Server) {
		s.Group("/h/").GET("/x", ok("x"))
		routes = s.Routes()
	})
	if routes[0].Path != "/h//x" {
		t.Errorf("registered %q", routes[0].Path)
	}
	for p, status := range map[string]int{"/h/x": 404, "/h//x": 200} {
		if got := harness.Do(t, addr, "GET", p); got.Status != status {
			t.Errorf("%s = %d, was %d at the pinned commit", p, got.Status, status)
		}
	}
}
