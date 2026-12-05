package behaviour_test

import (
	"errors"
	"runtime"
	"testing"
	"time"

	"github.com/goceleris/celeris"
	"github.com/goceleris/celeris/middleware/healthcheck"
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

// PauseAccept is not available on every engine. A change for Adaptive is open.
func TestPendingPauseAccept(t *testing.T) {
	harness.EachEngine(t, func(t *testing.T, e celeris.EngineType) {
		var s *celeris.Server
		harness.Start(t, celeris.Config{Engine: e}, func(srv *celeris.Server) { s = srv })
		err := s.PauseAccept()
		unsupported := e == celeris.Std || e == celeris.Adaptive
		if errors.Is(err, celeris.ErrAcceptControlNotSupported) != unsupported {
			t.Errorf("PauseAccept on %v: %v", e, err)
		}
		if err == nil {
			if err := s.ResumeAccept(); err != nil {
				t.Error(err)
			}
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
	// "late" calls Async on the first route after its sibling exists.
	for _, c := range []struct {
		name    string
		blocked bool
	}{{"alone", false}, {"sibling after Async", true}, {"Async after sibling", true}} {
		t.Run(c.name, func(t *testing.T) {
			addr := harness.Start(t, celeris.Config{Engine: celeris.Epoll, Workers: 2}, func(s *celeris.Server) {
				route := s.GET("/u/:id/profile", block)
				if c.name != "Async after sibling" {
					route.Async()
				}
				if c.name != "alone" {
					s.GET("/u/:id/projects", quick)
				}
				if c.name == "Async after sibling" {
					route.Async()
				}
				s.GET("/quick", quick)
			})
			worst := harness.Stalled(t, addr, "/u/1/profile", "/quick")
			t.Logf("slowest other request %v", worst.Round(time.Millisecond))
			if blocked := worst > 200*time.Millisecond; blocked != c.blocked {
				t.Errorf("event loop blocked = %t, was %t at the pinned commit", blocked, c.blocked)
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

// A trailing slash is refused, unless the path also has a repeated slash.
func TestPendingTrailingSlash(t *testing.T) {
	addr := harness.Start(t, celeris.Config{Engine: celeris.Std}, func(s *celeris.Server) {
		s.GET("/users/:id", ok("user"))
	})
	for p, status := range map[string]int{"/users/42/": 404, "/users/42//": 200} {
		if got := harness.Do(t, addr, "GET", p); got.Status != status {
			t.Errorf("%s = %d, was %d at the pinned commit", p, got.Status, status)
		}
	}
}

// ---- Looks like a defect: configuration ----

// A timeout below -1 should be refused by Start. Defaults are applied first and
// turn it into "no timeout", so the check never sees it.
func TestDefectNegativeTimeoutAccepted(t *testing.T) {
	// harness.Start fails the test if Start returns an error.
	harness.Start(t, celeris.Config{
		Engine:       celeris.Std,
		ReadTimeout:  -5 * time.Second,
		WriteTimeout: -5 * time.Second,
		IdleTimeout:  -5 * time.Second,
	}, func(*celeris.Server) {})
}
