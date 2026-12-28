package middlewareorder_test

import (
	"slices"
	"testing"

	"github.com/goceleris/celeris/middleware/keyauth"
	"github.com/goceleris/celeris/middleware/rewrite"

	"github.com/goceleris/celeris"
	"github.com/goceleris/docs/examples/harness"
	ex "github.com/goceleris/docs/examples/middlewareorder"
)

// "Pre runs first and is finished before routing. Then the middleware of the server, of
// the group and of the route runs, and each continues when the next returns."
func TestOrder(t *testing.T) {
	harness.EachEngine(t, func(t *testing.T, e celeris.EngineType) {
		var trail []string
		addr := harness.Start(t, celeris.Config{Engine: e}, func(s *celeris.Server) { ex.Register(s, &trail) })
		harness.Do(t, addr, "GET", "/api/ping")
		want := []string{"pre in", "pre out", "server in", "group in", "route in", "handler", "route out", "group out", "server out"}
		if !slices.Equal(trail, want) {
			t.Errorf("%q", trail)
		}
	})
}

// "A middleware that returns without calling Next stops the chain."
func TestStopsTheChain(t *testing.T) {
	ran := false
	addr := harness.Start(t, celeris.Config{Engine: celeris.Std}, func(s *celeris.Server) {
		s.Use(func(c *celeris.Context) error { return c.String(403, "no") })
		s.GET("/", func(c *celeris.Context) error { ran = true; return c.String(200, "yes") })
	})
	if got := harness.Do(t, addr, "GET", "/"); got.Status != 403 || ran {
		t.Errorf("%d, the handler ran = %v", got.Status, ran)
	}
}

// "A middleware that returns an error without calling Next stops the chain, and the
// error goes to the error handler."
func TestErrorStopsTheChain(t *testing.T) {
	harness.EachEngine(t, func(t *testing.T, e celeris.EngineType) {
		ran := false
		addr := harness.Start(t, celeris.Config{Engine: e}, func(s *celeris.Server) {
			s.Use(ex.RequireKey)
			s.GET("/", func(c *celeris.Context) error { ran = true; return c.String(200, "yes") })
		})
		if got := harness.Do(t, addr, "GET", "/"); got.Status != 401 || ran {
			t.Errorf("%d, the handler ran = %v", got.Status, ran)
		}
		if got := harness.Do(t, addr, "GET", "/", "x-key: 1"); got.Status != 200 || !ran {
			t.Errorf("%d, the handler ran = %v", got.Status, ran)
		}
	})
}

// "`Use` on the server panics when a route has been registered before it."
func TestUseAfterRoutesPanics(t *testing.T) {
	s := celeris.New(celeris.Config{})
	s.GET("/", func(c *celeris.Context) error { return nil })
	defer func() {
		if recover() == nil {
			t.Error("no panic")
		}
	}()
	s.Use(func(c *celeris.Context) error { return c.Next() })
}

// "A package checks its Config in New, and panics on one it cannot use."
func TestBadConfigPanicsInNew(t *testing.T) {
	for name, fn := range map[string]func(){
		"rewrite": func() { rewrite.New(rewrite.Config{}) },
		"keyauth": func() { keyauth.New(keyauth.Config{}) },
	} {
		func() {
			defer func() {
				if recover() == nil {
					t.Errorf("%s: no panic", name)
				}
			}()
			fn()
		}()
	}
}

// "A middleware can hand a value to the handlers after it with `SetString`, and
// `GetString` returns the value and whether it was set."
func TestPassingData(t *testing.T) {
	harness.EachEngine(t, func(t *testing.T, e celeris.EngineType) {
		addr := harness.Start(t, celeris.Config{Engine: e}, func(s *celeris.Server) {
			s.Use(ex.Tenant)
			s.GET("/items", ex.Items)
		})
		if got := harness.Do(t, addr, "GET", "/items", "x-tenant: acme"); got.Status != 200 || got.Body != "acme" {
			t.Errorf("%d %q", got.Status, got.Body)
		}
		if got := harness.Do(t, addr, "GET", "/items"); got.Status != 400 {
			t.Errorf("%d", got.Status)
		}
	})
}

// "A package's New takes no argument for its defaults, or one Config."
func TestInstall(t *testing.T) {
	harness.EachEngine(t, func(t *testing.T, e celeris.EngineType) {
		addr := harness.Start(t, celeris.Config{Engine: e}, func(s *celeris.Server) {
			ex.Install(s)
			s.GET("/", func(c *celeris.Context) error { return c.String(200, "ok") })
		})
		got := harness.Do(t, addr, "GET", "/", "origin: https://app.example")
		if got.Status != 200 || got.Header.Get("access-control-allow-origin") != "https://app.example" || got.Header.Get("x-request-id") == "" {
			t.Errorf("%d %v", got.Status, got.Header)
		}
	})
}
