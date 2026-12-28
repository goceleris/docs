package interop_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/goceleris/celeris"
	"github.com/goceleris/docs/examples/harness"
	ex "github.com/goceleris/docs/examples/interop"
)

// "Adapt runs a net/http handler as a route, and RemoteAddr is the peer's address."
func TestAdapt(t *testing.T) {
	harness.EachEngine(t, func(t *testing.T, e celeris.EngineType) {
		addr := harness.Start(t, celeris.Config{Engine: e}, ex.Legacy)
		got := harness.Do(t, addr, "GET", "/legacy/hello")
		if got.Status != 200 || !strings.HasPrefix(got.Body, "hello from 127.0.0.1:") {
			t.Errorf("%d %q", got.Status, got.Body)
		}
		if got := harness.Do(t, addr, "POST", "/legacy/hello"); got.Status != 405 {
			t.Errorf("POST: %d", got.Status)
		}
	})
}

// "Adapt: the handler's header replaces one a middleware set; Set-Cookie and Vary are added."
func TestAdaptHeaderRule(t *testing.T) {
	harness.EachEngine(t, func(t *testing.T, e celeris.EngineType) {
		addr := harness.Start(t, celeris.Config{Engine: e}, func(s *celeris.Server) {
			s.Use(func(c *celeris.Context) error {
				c.SetHeader("x-team", "middleware")
				c.AddHeader("vary", "Origin")
				return c.Next()
			})
			s.GET("/h", celeris.Adapt(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("X-Team", "handler")
				w.Header().Add("Vary", "Accept-Encoding")
				_, _ = io.WriteString(w, "<p>hi</p>")
			})))
		})
		got := harness.Do(t, addr, "GET", "/h")
		if v := got.Header.Values("x-team"); len(v) != 1 || v[0] != "handler" {
			t.Errorf("x-team %q", v)
		}
		if v := strings.Join(got.Header.Values("vary"), ","); !strings.Contains(v, "Origin") || !strings.Contains(v, "Accept-Encoding") {
			t.Errorf("vary %q", v)
		}
		if ct := got.Header.Get("content-type"); !strings.HasPrefix(ct, "text/html") {
			t.Errorf("content-type %q", ct)
		}
	})
}

// "ToHandler serves a celeris handler from a net/http server; errors are answered as celeris does."
func TestToHandler(t *testing.T) {
	srv := httptest.NewServer(ex.Mounted())
	defer srv.Close()
	res, err := http.Get(srv.URL + "/api/ping")
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(res.Body)
	_ = res.Body.Close()
	if res.StatusCode != 200 || string(b) != "pong" {
		t.Errorf("%d %q", res.StatusCode, b)
	}
	h := celeris.ToHandler(func(c *celeris.Context) error { return celeris.NewHTTPError(418, "teapot") })
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", "/", nil))
	if rec.Code != 418 {
		t.Errorf("error: %d", rec.Code)
	}
}

// "WrapMiddleware: the stdlib middleware's early answer stops the chain; next continues it."
func TestWrapMiddleware(t *testing.T) {
	harness.EachEngine(t, func(t *testing.T, e celeris.EngineType) {
		addr := harness.Start(t, celeris.Config{Engine: e}, ex.Wrapped)
		if got := harness.Do(t, addr, "GET", "/report"); got.Status != 403 || !strings.Contains(got.Body, "office only") {
			t.Errorf("%d %q", got.Status, got.Body)
		}
		if got := harness.Do(t, addr, "GET", "/report", "x-office: 1"); got.Status != 200 || got.Body != "report" {
			t.Errorf("%d %q", got.Status, got.Body)
		}
	})
}

// "ReverseProxy forwards and sets X-Forwarded-For, -Host and -Proto."
func TestReverseProxy(t *testing.T) {
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, r.URL.Path+" "+r.Header.Get("X-Forwarded-For")+" "+r.Header.Get("X-Forwarded-Proto"))
	}))
	defer backend.Close()
	harness.EachEngine(t, func(t *testing.T, e celeris.EngineType) {
		addr := harness.Start(t, celeris.Config{Engine: e}, func(s *celeris.Server) {
			if err := ex.Forward(s, backend.URL); err != nil {
				t.Fatal(err)
			}
		})
		if got := harness.Do(t, addr, "GET", "/api/users"); got.Status != 200 || got.Body != "/api/users 127.0.0.1 http" {
			t.Errorf("%d %q", got.Status, got.Body)
		}
	})
}
