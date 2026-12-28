package routinghelpers_test

import (
	"strings"
	"testing"

	"github.com/goceleris/celeris"
	"github.com/goceleris/celeris/middleware/proxy"
	"github.com/goceleris/docs/examples/harness"
	ex "github.com/goceleris/docs/examples/routinghelpers"
)

// "Pre runs before the route is found, so a rewrite changes which route answers.
// Use runs after, so it cannot."
func TestPreRewritesBeforeRouting(t *testing.T) {
	harness.EachEngine(t, func(t *testing.T, e celeris.EngineType) {
		addr := harness.Start(t, celeris.Config{Engine: e}, func(s *celeris.Server) {
			ex.Normalise(s)
			s.GET("/api/v2/users", func(c *celeris.Context) error { return c.String(200, "v2 %s", c.Path()) })
		})
		if got := harness.Do(t, addr, "GET", "/api/v1/users"); got.Status != 200 || got.Body != "v2 /api/v2/users" {
			t.Errorf("rewrite: %d %q", got.Status, got.Body)
		}
		if got := harness.Do(t, addr, "GET", "/api/v2/users/"); got.Status != 200 {
			t.Errorf("trailing slash: %d", got.Status)
		}
	})
	addr := harness.Start(t, celeris.Config{Engine: celeris.Std}, func(s *celeris.Server) {
		s.Use(func(c *celeris.Context) error { c.SetPath("/api/v2/users"); return c.Next() })
		s.GET("/api/v2/users", func(c *celeris.Context) error { return c.String(200, "v2") })
	})
	if got := harness.Do(t, addr, "GET", "/api/v1/users"); got.Status != 404 {
		t.Errorf("a rewrite in Use found the route: %d", got.Status)
	}
}

// "The redirect keeps the path and the query, and 308 keeps the method."
func TestRedirects(t *testing.T) {
	harness.EachEngine(t, func(t *testing.T, e celeris.EngineType) {
		addr := harness.Start(t, celeris.Config{Engine: e}, func(s *celeris.Server) {
			ex.Secure(s)
			s.GET("/x", func(c *celeris.Context) error { return c.String(200, "x") })
		})
		got := harness.Do(t, addr, "GET", "/x?a=1")
		if got.Status != 308 || got.Header.Get("Location") != "https://example.test/x?a=1" {
			t.Errorf("%d %q", got.Status, got.Header.Get("Location"))
		}
	})
}

// "A POST with _method=DELETE, or an X-HTTP-Method-Override header, is routed as a
// DELETE. A method outside the targets is ignored."
func TestMethodOverride(t *testing.T) {
	harness.EachEngine(t, func(t *testing.T, e celeris.EngineType) {
		addr := harness.Start(t, celeris.Config{Engine: e}, func(s *celeris.Server) {
			ex.Forms(s)
			s.POST("/posts/:id", func(c *celeris.Context) error { return c.String(200, "posted %s", c.Param("id")) })
		})
		for name, tc := range map[string]struct {
			target  string
			headers []string
			want    string
		}{
			"header": {"/posts/1", []string{"X-HTTP-Method-Override: DELETE"}, "deleted 1"},
			"query":  {"/posts/2?_method=DELETE", nil, "posted 2"}, // the default getter reads a form field, not the query
			"get":    {"/posts/3", []string{"X-HTTP-Method-Override: GET"}, "posted 3"},
		} {
			if got := harness.Do(t, addr, "POST", tc.target, tc.headers...); got.Body != tc.want {
				t.Errorf("%s: %q, want %q", name, got.Body, tc.want)
			}
		}
	})
}

// "The proxy middleware sets the client address, the scheme and the host from a
// trusted peer, and Config.TrustedProxies alone sets only the client address."
func TestProxyMiddleware(t *testing.T) {
	headers := []string{"X-Forwarded-For: 203.0.113.9", "X-Forwarded-Proto: https", "X-Forwarded-Host: app.example"}
	read := func(c *celeris.Context) error {
		return c.String(200, "%s %s %s", c.ClientIP(), c.Scheme(), c.Host())
	}
	harness.EachEngine(t, func(t *testing.T, e celeris.EngineType) {
		trusted := harness.Start(t, celeris.Config{Engine: e}, func(s *celeris.Server) {
			s.Pre(proxy.New(proxy.Config{TrustedProxies: []string{"127.0.0.0/8"}}))
			s.GET("/", read)
		})
		if got := harness.Do(t, trusted, "GET", "/", headers...); got.Body != "203.0.113.9 https app.example" {
			t.Errorf("trusted peer: %q", got.Body)
		}
		untrusted := harness.Start(t, celeris.Config{Engine: e}, func(s *celeris.Server) {
			s.Pre(proxy.New(proxy.Config{TrustedProxies: []string{"10.0.0.0/8"}}))
			s.GET("/", read)
		})
		if got := harness.Do(t, untrusted, "GET", "/", headers...); !strings.HasPrefix(got.Body, "127.0.0.1 http ") || strings.Contains(got.Body, "app.example") {
			t.Errorf("untrusted peer: %q", got.Body)
		}
		only := harness.Start(t, celeris.Config{Engine: e, TrustedProxies: []string{"127.0.0.0/8"}}, func(s *celeris.Server) { s.GET("/", read) })
		if got := harness.Do(t, only, "GET", "/", headers...); !strings.HasPrefix(got.Body, "203.0.113.9 http ") || strings.Contains(got.Body, "app.example") {
			t.Errorf("Config.TrustedProxies only: %q", got.Body)
		}
	})
}

// "The probes answer 200 with {"status":"ok"}, 503 with {"status":"unavailable"}, and
// HEAD has no body."
func TestProbes(t *testing.T) {
	harness.EachEngine(t, func(t *testing.T, e celeris.EngineType) {
		ready := true
		addr := harness.Start(t, celeris.Config{Engine: e}, func(s *celeris.Server) {
			ex.Probes(s, func() bool { return ready })
			s.GET("/livez-not-here", func(c *celeris.Context) error { return c.NoContent(204) })
		})
		got := harness.Do(t, addr, "GET", "/readyz")
		if got.Status != 200 || strings.TrimSpace(got.Body) != `{"status":"ok"}` {
			t.Errorf("ready: %d %q", got.Status, got.Body)
		}
		ready = false
		got = harness.Do(t, addr, "GET", "/readyz")
		if got.Status != 503 || strings.TrimSpace(got.Body) != `{"status":"unavailable"}` {
			t.Errorf("not ready: %d %q", got.Status, got.Body)
		}
		if head := harness.Do(t, addr, "HEAD", "/readyz"); head.Status != 503 || head.Body != "" {
			t.Errorf("HEAD: %d %q", head.Status, head.Body)
		}
		if got := harness.Do(t, addr, "GET", "/livez"); got.Status != 200 {
			t.Errorf("live while not ready: %d", got.Status)
		}
	})
}

// "Behind a proxy that ends TLS, install proxy first, and HTTPSRedirect sees the scheme
// the proxy sent."
func TestRedirectBehindProxy(t *testing.T) {
	harness.EachEngine(t, func(t *testing.T, e celeris.EngineType) {
		addr := harness.Start(t, celeris.Config{Engine: e}, func(s *celeris.Server) {
			ex.Terminated(s, []string{"127.0.0.0/8"})
			s.GET("/x", func(c *celeris.Context) error { return c.String(200, "x") })
		})
		if got := harness.Do(t, addr, "GET", "/x", "X-Forwarded-Proto: https"); got.Status != 200 {
			t.Errorf("with the header: %d", got.Status)
		}
		if got := harness.Do(t, addr, "GET", "/x"); got.Status != 301 {
			t.Errorf("without it: %d", got.Status)
		}
		bare := harness.Start(t, celeris.Config{Engine: e}, func(s *celeris.Server) {
			ex.Terminated(s, nil)
			s.GET("/x", func(c *celeris.Context) error { return c.String(200, "x") })
		})
		if got := harness.Do(t, bare, "GET", "/x", "X-Forwarded-Proto: https"); got.Status != 301 {
			t.Errorf("an untrusted peer: %d", got.Status)
		}
	})
}

// "A rewrite keeps the query string."
func TestRewriteKeepsQuery(t *testing.T) {
	harness.EachEngine(t, func(t *testing.T, e celeris.EngineType) {
		addr := harness.Start(t, celeris.Config{Engine: e}, func(s *celeris.Server) {
			ex.Normalise(s)
			s.GET("/api/v2/x", func(c *celeris.Context) error { return c.String(200, "%s %s", c.Path(), c.Query("a")) })
		})
		if got := harness.Do(t, addr, "GET", "/api/v1/x?a=1"); got.Body != "/api/v2/x 1" {
			t.Errorf("%q", got.Body)
		}
	})
}

// "A rule with a RedirectCode redirects, and Methods limits it to those methods."
func TestRewriteRule(t *testing.T) {
	harness.EachEngine(t, func(t *testing.T, e celeris.EngineType) {
		addr := harness.Start(t, celeris.Config{Engine: e}, func(s *celeris.Server) {
			ex.Moved(s)
			s.POST("/blog/:id", func(c *celeris.Context) error { return c.String(200, "old %s", c.Param("id")) })
		})
		if got := harness.Do(t, addr, "GET", "/blog/7"); got.Status != 301 || got.Header.Get("Location") != "http://example.test/posts/7" {
			t.Errorf("GET: %d %q", got.Status, got.Header.Get("Location"))
		}
		if got := harness.Do(t, addr, "POST", "/blog/7"); got.Status != 200 || got.Body != "old 7" {
			t.Errorf("POST: %d %q", got.Status, got.Body)
		}
	})
}
