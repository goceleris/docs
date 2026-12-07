package behaviour_test

import (
	"context"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/goceleris/celeris"
	"github.com/goceleris/docs/examples/harness"
)

// What the router and the configuration do, now that the library's fixes are in.

// A request that a static prefix cannot finish falls back to the parameter.
// "settings" and "search" share "se".
func TestStaticPrefixFallsBackToParameter(t *testing.T) {
	addr := harness.Start(t, celeris.Config{Engine: celeris.Std}, func(s *celeris.Server) {
		s.GET("/users/settings", ok("settings"))
		s.GET("/users/search", ok("search"))
		s.GET("/users/:id", ok("user"))
	})
	for _, path := range []string{"/users/sam", "/users/s", "/users/se"} {
		if got := harness.Do(t, addr, "GET", path); got.Status != 200 || !strings.HasPrefix(got.Body, "user ") {
			t.Errorf("%s = %d %q", path, got.Status, got.Body)
		}
	}
}

// A route handle stays valid when a sibling route is registered.
func TestRouteHandleSurvivesSibling(t *testing.T) {
	s := celeris.New(celeris.Config{})
	r := s.GET("/profile", ok("profile"))
	s.GET("/projects", ok("projects"))
	r.Use(func(c *celeris.Context) error { return c.Next() }) // panics when the handle is stale
}

// A second catch-all at one position replaces the handler and takes the new name.
func TestSecondCatchAllTakesTheNewName(t *testing.T) {
	addr := harness.Start(t, celeris.Config{Engine: celeris.Std}, func(s *celeris.Server) {
		s.GET("/f/*a", func(c *celeris.Context) error { return c.String(200, "first") })
		s.GET("/f/*b", func(c *celeris.Context) error { return c.String(200, "a=%q b=%q", c.Param("a"), c.Param("b")) })
	})
	if got := harness.Do(t, addr, "GET", "/f/x"); got.Body != `a="" b="/x"` {
		t.Errorf("%q", got.Body)
	}
}

// A group prefix with a trailing slash does not double it.
func TestGroupPrefixTrailingSlash(t *testing.T) {
	var routes []celeris.RouteInfo
	addr := harness.Start(t, celeris.Config{Engine: celeris.Std}, func(s *celeris.Server) {
		s.Group("/h/").GET("/x", ok("x"))
		routes = s.Routes()
	})
	if routes[0].Path != "/h/x" {
		t.Errorf("registered %q", routes[0].Path)
	}
	if got := harness.Do(t, addr, "GET", "/h/x"); got.Status != 200 {
		t.Errorf("/h/x = %d", got.Status)
	}
}

// A trailing slash is never removed.
func TestTrailingSlashIsKept(t *testing.T) {
	addr := harness.Start(t, celeris.Config{Engine: celeris.Std}, func(s *celeris.Server) {
		s.GET("/users/:id", ok("user"))
	})
	for _, path := range []string{"/users/42/", "/users/42//"} {
		if got := harness.Do(t, addr, "GET", path); got.Status != 404 {
			t.Errorf("%s = %d", path, got.Status)
		}
	}
}

// A route keeps .Async() when a sibling is registered before or after it.
func TestSiblingKeepsAsync(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("native engines are Linux only")
	}
	block := func(c *celeris.Context) error { time.Sleep(400 * time.Millisecond); return c.NoContent(204) }
	quick := func(c *celeris.Context) error { return c.NoContent(204) }
	for _, name := range []string{"alone", "sibling after Async", "Async after sibling"} {
		t.Run(name, func(t *testing.T) {
			addr := harness.Start(t, celeris.Config{Engine: celeris.Epoll, Workers: 2}, func(s *celeris.Server) {
				route := s.GET("/u/:id/profile", block)
				if name != "Async after sibling" {
					route.Async()
				}
				if name != "alone" {
					s.GET("/u/:id/projects", quick)
				}
				if name == "Async after sibling" {
					route.Async()
				}
				s.GET("/quick", quick)
			})
			if worst := harness.Stalled(t, addr, "/u/1/profile", "/quick"); worst > 200*time.Millisecond {
				t.Errorf("the event loop was blocked for %v", worst)
			}
			time.Sleep(4 * time.Second)
		})
	}
}

// Start refuses a timeout or a size below -1, and a negative MaxConns.
func TestNegativeValuesAreRefused(t *testing.T) {
	// "Start returns a configuration error such as config validation: readTimeout
	// must be >= -1, got -5s."
	cfg := celeris.Config{Engine: celeris.Std, Addr: "127.0.0.1:0", ReadTimeout: -5 * time.Second}
	if err := celeris.New(cfg).StartWithContext(context.Background()); err == nil || !strings.Contains(err.Error(), "config validation: readTimeout must be >= -1, got -5s") {
		t.Errorf("ReadTimeout -5s: %v", err)
	}
	for name, cfg := range map[string]celeris.Config{
		"ReadTimeout":        {ReadTimeout: -5 * time.Second},
		"WriteTimeout":       {WriteTimeout: -5 * time.Second},
		"IdleTimeout":        {IdleTimeout: -5 * time.Second},
		"ReadHeaderTimeout":  {ReadHeaderTimeout: -5 * time.Second},
		"MaxRequestBodySize": {MaxRequestBodySize: -5},
		"MaxConns":           {MaxConns: -1},
		"Workers":            {Workers: 1},
		"BufferSize":         {BufferSize: -1},
		"SocketRecvBuf":      {SocketRecvBuf: -1},
		"SocketSendBuf":      {SocketSendBuf: -1},
	} {
		cfg.Engine, cfg.Addr = celeris.Std, "127.0.0.1:0"
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		err := celeris.New(cfg).StartWithContext(ctx)
		cancel()
		if err == nil || !strings.Contains(err.Error(), "config validation") {
			t.Errorf("%s: Start returned %v", name, err)
		}
	}
}

// MaxConns limits the open connections, on every engine: with a limit of 1 only
// the first of twenty connections held open is served.
func TestMaxConnsIsEnforced(t *testing.T) {
	harness.EachEngine(t, func(t *testing.T, e celeris.EngineType) {
		addr := harness.Start(t, celeris.Config{Engine: e, Workers: 2, MaxConns: 1}, func(s *celeris.Server) {
			s.GET("/", func(c *celeris.Context) error { return c.NoContent(204) })
		})
		if served := harness.HeldOpen(t, addr, "/", 20); served != 1 {
			t.Errorf("MaxConns=1: %d of 20 connections served", served)
		}
	})
}
