package responses_test

import (
	"strconv"
	"testing"

	"github.com/goceleris/celeris"
	"github.com/goceleris/docs/examples/harness"
)

// "A response has one `Content-Type` and one `Content-Length`. A `Content-Type`
// you set replaces the one the body method would send. The length is that of
// the body the method sends." The handler sets both before it writes.
func TestOneContentTypeAndLength(t *testing.T) {
	harness.EachEngine(t, func(t *testing.T, e celeris.EngineType) {
		for _, tc := range []struct {
			name  string
			write func(c *celeris.Context) error
			body  string
		}{
			{"String", func(c *celeris.Context) error { return c.String(200, "ok") }, "ok"},
			{"JSON", func(c *celeris.Context) error { return c.JSON(200, map[string]string{"a": "b"}) }, `{"a":"b"}`},
			{"Blob", func(c *celeris.Context) error { return c.Blob(200, "application/octet-stream", []byte("0123456789")) }, "0123456789"},
		} {
			t.Run(tc.name, func(t *testing.T) {
				addr := harness.Start(t, celeris.Config{Engine: e}, func(s *celeris.Server) {
					s.GET("/x", func(c *celeris.Context) error {
						c.SetHeader("Content-Type", "text/x-mine")
						c.SetHeader("Content-Length", "99")
						return tc.write(c)
					})
				})
				for _, over := range []string{"HTTP/1.1", "HTTP/2"} {
					var h map[string][]string
					var body string
					var status int
					if over == "HTTP/1.1" {
						got := harness.Do(t, addr, "GET", "/x")
						h, body, status = got.Header, got.Body, got.Status
					} else {
						res, err := harness.H2C().Get("http://" + addr + "/x")
						if err != nil {
							t.Fatalf("%s: %v", over, err)
						}
						b := make([]byte, 64)
						n, _ := res.Body.Read(b)
						res.Body.Close()
						h, body, status = res.Header, string(b[:n]), res.StatusCode
					}
					if status != 200 || body != tc.body {
						t.Errorf("%s: %d %q", over, status, body)
					}
					if v := h["Content-Type"]; len(v) != 1 || v[0] != "text/x-mine" {
						t.Errorf("%s: Content-Type %q, want the one the handler set", over, v)
					}
					if v := h["Content-Length"]; len(v) > 1 || len(v) == 1 && v[0] != strconv.Itoa(len(tc.body)) {
						t.Errorf("%s: Content-Length %q, want %d", over, v, len(tc.body))
					}
				}
			})
		}
	})
}
