package routing_test

import (
	"io"
	"net/url"
	"testing"

	"github.com/goceleris/celeris"
	"github.com/goceleris/docs/examples/harness"
)

// "A parameter arrives as the client sent it, percent-encoded. Decode it with
// `url.PathUnescape`, which returns an error for a broken escape." A named
// parameter and a catch-all, on every engine, over HTTP/1.1 and HTTP/2.
func TestParameterArrivesPercentEncoded(t *testing.T) {
	harness.EachEngine(t, func(t *testing.T, e celeris.EngineType) {
		addr := harness.Start(t, celeris.Config{Engine: e}, func(s *celeris.Server) {
			s.GET("/users/:name", func(c *celeris.Context) error { return c.String(200, "%s", c.Param("name")) })
			s.GET("/files/*path", func(c *celeris.Context) error { return c.String(200, "%s", c.Param("path")) })
		})
		for _, tc := range []struct{ path, want string }{
			{"/users/a%20b", "a%20b"},
			{"/files/x%2Fy/a%20b", "/x%2Fy/a%20b"},
		} {
			if got := harness.Do(t, addr, "GET", tc.path); got.Status != 200 || got.Body != tc.want {
				t.Errorf("HTTP/1.1 %s: %d %q, want %q", tc.path, got.Status, got.Body, tc.want)
			}
			res, err := harness.H2C().Get("http://" + addr + tc.path)
			if err != nil {
				t.Errorf("HTTP/2 %s: %v", tc.path, err)
				continue
			}
			b, _ := io.ReadAll(res.Body)
			res.Body.Close()
			if res.StatusCode != 200 || string(b) != tc.want {
				t.Errorf("HTTP/2 %s: %d %q, want %q", tc.path, res.StatusCode, b, tc.want)
			}
		}
		// A broken escape reaches the handler as sent, and PathUnescape refuses it.
		got := harness.Do(t, addr, "GET", "/users/%zz")
		if got.Status == 200 {
			if got.Body != "%zz" {
				t.Errorf("a broken escape arrived as %q", got.Body)
			}
			if _, err := url.PathUnescape(got.Body); err == nil {
				t.Error("PathUnescape accepted a broken escape")
			}
		} else {
			t.Logf("%s: a request with a broken escape is answered %d before the handler", e, got.Status)
		}
		if v, err := url.PathUnescape("a%20b"); err != nil || v != "a b" {
			t.Errorf("PathUnescape of a%%20b: %q, %v", v, err)
		}
		if _, err := url.PathUnescape("%zz"); err == nil {
			t.Error("PathUnescape accepted %zz")
		}
	})
}
