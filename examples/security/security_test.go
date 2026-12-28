package security_test

import (
	"strings"
	"testing"

	"github.com/goceleris/celeris"
	"github.com/goceleris/celeris/middleware/cors"
	"github.com/goceleris/celeris/middleware/secure"
	"github.com/goceleris/docs/examples/harness"
	"github.com/goceleris/docs/examples/pagetable"
	ex "github.com/goceleris/docs/examples/security"
)

// "secure sets the headers on every response, and what you configure replaces the
// default."
func TestSecureHeaders(t *testing.T) {
	harness.EachEngine(t, func(t *testing.T, e celeris.EngineType) {
		addr := harness.Start(t, celeris.Config{Engine: e}, func(s *celeris.Server) {
			ex.Headers(s)
			s.GET("/", func(c *celeris.Context) error { return c.String(200, "ok") })
		})
		got := harness.Do(t, addr, "GET", "/")
		for header, want := range map[string]string{
			"X-Content-Type-Options":     "nosniff",
			"X-Frame-Options":            "DENY",
			"Content-Security-Policy":    "default-src 'self'",
			"Referrer-Policy":            "strict-origin-when-cross-origin",
			"Cross-Origin-Opener-Policy": "same-origin",
		} {
			if got.Header.Get(header) != want {
				t.Errorf("%s = %q, want %q", header, got.Header.Get(header), want)
			}
		}
		if got.Header.Get("Strict-Transport-Security") != "" {
			t.Error("HSTS is set on a plain HTTP response")
		}
	})
}

// "A preflight from an allowed origin gets the allow headers, and one from another
// origin gets none."
func TestCORS(t *testing.T) {
	harness.EachEngine(t, func(t *testing.T, e celeris.EngineType) {
		addr := harness.Start(t, celeris.Config{Engine: e}, func(s *celeris.Server) {
			ex.CrossOrigin(s)
			s.POST("/", func(c *celeris.Context) error { return c.String(200, "ok") })
		})
		allowed := harness.Do(t, addr, "OPTIONS", "/", "Origin: https://app.example.com", "Access-Control-Request-Method: POST")
		if allowed.Header.Get("Access-Control-Allow-Origin") != "https://app.example.com" ||
			!strings.Contains(allowed.Header.Get("Access-Control-Allow-Methods"), "POST") || allowed.Header.Get("Access-Control-Max-Age") != "600" {
			t.Errorf("allowed: %d %v", allowed.Status, allowed.Header)
		}
		other := harness.Do(t, addr, "OPTIONS", "/", "Origin: https://evil.example", "Access-Control-Request-Method: POST")
		if other.Header.Get("Access-Control-Allow-Origin") != "" {
			t.Errorf("another origin: %v", other.Header)
		}
		simple := harness.Do(t, addr, "POST", "/", "Origin: https://app.example.com")
		if simple.Header.Get("Access-Control-Allow-Origin") != "https://app.example.com" {
			t.Errorf("a simple request: %v", simple.Header)
		}
	})
}

// "Credentials with a wildcard origin panic when the middleware is built."
func TestCORSCredentialsWithWildcardPanics(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Error("no panic")
		}
	}()
	cors.New(cors.Config{AllowOrigins: []string{"*"}, AllowCredentials: true})
}

// "A GET sets the cookie and gives the handler the token. A POST needs the token
// in the header or the form, and without it is 403."
func TestCSRF(t *testing.T) {
	harness.EachEngine(t, func(t *testing.T, e celeris.EngineType) {
		addr := harness.Start(t, celeris.Config{Engine: e}, func(s *celeris.Server) { ex.Forms(s) })
		get := harness.Do(t, addr, "GET", "/form")
		token := strings.TrimSpace(get.Body)
		cookie := get.Header.Get("Set-Cookie")
		if token == "" || !strings.Contains(cookie, token) || !strings.Contains(strings.ToLower(cookie), "httponly") {
			t.Fatalf("GET: token %q cookie %q", token, cookie)
		}
		name := strings.SplitN(cookie, ";", 2)[0]
		if got := harness.Do(t, addr, "POST", "/form", "Cookie: "+name); got.Status != 403 {
			t.Errorf("no token: %d", got.Status)
		}
		if got := harness.Do(t, addr, "POST", "/form", "Cookie: "+name, "X-Csrf-Token: "+token); got.Status != 200 {
			t.Errorf("with the token: %d %q", got.Status, got.Body)
		}
		if got := harness.Do(t, addr, "POST", "/form", "Cookie: "+name, "X-Csrf-Token: wrong"); got.Status != 403 {
			t.Errorf("a wrong token: %d", got.Status)
		}
	})
}

// The page's table of defaults, row by row.
func TestDefaultHeadersTable(t *testing.T) {
	rows := pagetable.Read(t, "../../src/content/docs/middleware-security.md", "Header", "Value")
	harness.EachEngine(t, func(t *testing.T, e celeris.EngineType) {
		addr := harness.Start(t, celeris.Config{Engine: e}, func(s *celeris.Server) {
			s.Use(secure.New())
			s.GET("/", func(c *celeris.Context) error { return c.String(200, "ok") })
		})
		got := harness.Do(t, addr, "GET", "/")
		for _, row := range rows {
			header, want := pagetable.Code(t, row[0]), pagetable.Code(t, row[1])
			if got.Header.Get(header) != want {
				t.Errorf("%s = %q, the page says %q", header, got.Header.Get(header), want)
			}
		}
	})
}
