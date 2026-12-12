package upgrading_test

import (
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/goceleris/celeris"
	"github.com/goceleris/docs/examples/harness"
	"github.com/goceleris/docs/examples/upgrading"
)

func routes(s *celeris.Server) {
	s.GET("/ip", func(c *celeris.Context) error { return c.String(200, "%s", c.ClientIP()) })
	s.POST("/", func(c *celeris.Context) error { return c.String(200, "%d", len(c.Body())) })
}

// With nothing set, v1.6.0 answers HEAD and OPTIONS, ignores X-Forwarded-For and
// refuses a body over 4 MiB. With the settings of the page it does not.
func TestSettingsOfV15(t *testing.T) {
	harness.EachEngine(t, func(t *testing.T, e celeris.EngineType) {
		now := harness.Start(t, celeris.Config{Engine: e}, routes)
		old := upgrading.LikeV15([]string{"127.0.0.0/8"})
		old.Engine = e
		before := harness.Start(t, old, routes)
		const forwarded = "X-Forwarded-For: 203.0.113.7"

		for _, c := range []struct {
			addr, method, path string
			status             int
		}{
			{now, "HEAD", "/ip", 200},
			{now, "OPTIONS", "/ip", 200},
			{before, "HEAD", "/ip", 405},
			{before, "OPTIONS", "/ip", 405},
		} {
			if got := harness.Do(t, c.addr, c.method, c.path).Status; got != c.status {
				t.Errorf("%s %s: %d, want %d", c.method, c.path, got, c.status)
			}
		}
		if got := harness.Do(t, now, "GET", "/ip", forwarded).Body; got != "127.0.0.1" {
			t.Errorf("untrusted: ClientIP %q", got)
		}
		if got := harness.Do(t, before, "GET", "/ip", forwarded).Body; got != "203.0.113.7" {
			t.Errorf("trusted: ClientIP %q", got)
		}
		const size = 5 << 20
		if got := harness.Upload(t, now, size); got != 413 {
			t.Errorf("5 MiB: %d", got)
		}
		if got := harness.Upload(t, before, size); got != 200 {
			t.Errorf("5 MiB with the old limit: %d", got)
		}
	})
}

func TestBindErrorIsWrapped(t *testing.T) {
	harness.EachEngine(t, func(t *testing.T, e celeris.EngineType) {
		addr := harness.Start(t, celeris.Config{Engine: e}, upgrading.Search)
		if res := harness.Do(t, addr, "GET", "/search?page=2"); res.Body != "page 2" {
			t.Errorf("good value: %d %q", res.Status, res.Body)
		}
		res := harness.Do(t, addr, "GET", "/search?page=two")
		if res.Status != 400 || !strings.Contains(res.Body, "bad value for page") {
			t.Errorf("bad value: %d %q", res.Status, res.Body)
		}
	})
}

// A "-" tag on an embedded struct leaves its fields out of the source it names,
// as it would in encoding/json, and the other sources still bind them.
func TestEmbeddedStructTagLeavesFieldsOut(t *testing.T) {
	type Admin struct {
		IsAdmin bool `query:"admin" header:"X-Admin"`
	}
	harness.EachEngine(t, func(t *testing.T, e celeris.EngineType) {
		addr := harness.Start(t, celeris.Config{Engine: e}, func(s *celeris.Server) {
			s.GET("/", func(c *celeris.Context) error {
				var in struct {
					Admin `query:"-"`
				}
				if err := c.BindQuery(&in); err != nil {
					return err
				}
				fromQuery := in.IsAdmin
				if err := c.BindHeader(&in); err != nil {
					return err
				}
				return c.String(200, "query=%t header=%t", fromQuery, in.IsAdmin)
			})
		})
		if body := harness.Do(t, addr, "GET", "/?admin=true", "X-Admin: true").Body; body != "query=false header=true" {
			t.Errorf("body %q", body)
		}
	})
}

// A Use middleware sees the request that matches no route, the one with the
// wrong method and the automatic OPTIONS answer.
func TestUseSeesEveryRequest(t *testing.T) {
	harness.EachEngine(t, func(t *testing.T, e celeris.EngineType) {
		var mu sync.Mutex
		var seen []string
		addr := harness.Start(t, celeris.Config{Engine: e}, func(s *celeris.Server) {
			s.Use(func(c *celeris.Context) error {
				mu.Lock()
				seen = append(seen, c.Method()+" "+c.Path())
				mu.Unlock()
				return c.Next()
			})
			s.GET("/ping", func(c *celeris.Context) error { return c.String(200, "pong") })
		})
		for _, c := range []struct {
			method, path string
			status       int
		}{{"GET", "/nope", 404}, {"POST", "/ping", 405}, {"OPTIONS", "/ping", 200}} {
			if got := harness.Do(t, addr, c.method, c.path).Status; got != c.status {
				t.Errorf("%s %s: %d, want %d", c.method, c.path, got, c.status)
			}
		}
		mu.Lock()
		defer mu.Unlock()
		if got := strings.Join(seen, ", "); got != "GET /nope, POST /ping, OPTIONS /ping" {
			t.Errorf("the middleware saw %q", got)
		}
	})
}

// OPTIONS on a path with routes gets 200 and an Allow header that lists HEAD,
// and DisableAutoOPTIONS turns the answer off.
func TestAutoOptionsAllow(t *testing.T) {
	harness.EachEngine(t, func(t *testing.T, e celeris.EngineType) {
		on := harness.Start(t, celeris.Config{Engine: e}, routes)
		off := harness.Start(t, celeris.Config{Engine: e, DisableAutoOPTIONS: true}, routes)
		res := harness.Do(t, on, "OPTIONS", "/ip")
		var methods []string
		for _, m := range strings.Split(res.Header.Get("Allow"), ",") {
			methods = append(methods, strings.TrimSpace(m))
		}
		slices.Sort(methods)
		if res.Status != 200 || strings.Join(methods, " ") != "GET HEAD OPTIONS" {
			t.Errorf("OPTIONS: %d, Allow %q", res.Status, res.Header.Get("Allow"))
		}
		if got := harness.Do(t, off, "OPTIONS", "/ip").Status; got != 405 {
			t.Errorf("with DisableAutoOPTIONS: %d, want 405", got)
		}
	})
}
