package responses_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/goceleris/celeris"
	"github.com/goceleris/docs/examples/harness"
	ex "github.com/goceleris/docs/examples/responses"
)

// "JSON writes the status, the content type and the encoded value."
func TestJSON(t *testing.T) {
	harness.EachEngine(t, func(t *testing.T, e celeris.EngineType) {
		addr := harness.Start(t, celeris.Config{Engine: e}, ex.Show)
		got := harness.Do(t, addr, "GET", "/users/7")
		if got.Status != 200 || got.Body != `{"id":7,"name":"Ada"}` || !strings.HasPrefix(got.Header.Get("content-type"), "application/json") {
			t.Errorf("%d %q %q", got.Status, got.Body, got.Header.Get("content-type"))
		}
	})
}

// "A second response method returns ErrResponseWritten, and the first answer stands."
func TestOneResponse(t *testing.T) {
	var second error
	addr := harness.Start(t, celeris.Config{Engine: celeris.Std}, func(s *celeris.Server) {
		s.GET("/", func(c *celeris.Context) error {
			_ = c.String(200, "first")
			second = c.String(500, "second")
			return nil
		})
	})
	if got := harness.Do(t, addr, "GET", "/"); got.Status != 200 || got.Body != "first" || !errors.Is(second, celeris.ErrResponseWritten) {
		t.Errorf("%d %q %v", got.Status, got.Body, second)
	}
}

// "SetHeader leaves one value, AddHeader adds a line, Attachment sets Content-Disposition."
func TestHeaders(t *testing.T) {
	harness.EachEngine(t, func(t *testing.T, e celeris.EngineType) {
		addr := harness.Start(t, celeris.Config{Engine: e}, ex.Download)
		got := harness.Do(t, addr, "GET", "/report")
		if v := got.Header.Values("cache-control"); len(v) != 1 || v[0] != "no-store" {
			t.Errorf("cache-control %q", v)
		}
		if v := got.Header.Values("link"); len(v) != 2 {
			t.Errorf("link %q", v)
		}
		if v := got.Header.Get("content-disposition"); !strings.Contains(v, "attachment") || !strings.Contains(v, "report.csv") {
			t.Errorf("content-disposition %q", v)
		}
		if got.Header.Get("content-type") != "text/csv" {
			t.Errorf("content-type %q", got.Header.Get("content-type"))
		}
	})
}

// "SetHeader after AddHeader leaves exactly one value."
func TestSetHeaderLeavesOneValue(t *testing.T) {
	harness.EachEngine(t, func(t *testing.T, e celeris.EngineType) {
		addr := harness.Start(t, celeris.Config{Engine: e}, func(s *celeris.Server) {
			s.GET("/", func(c *celeris.Context) error {
				c.AddHeader("x-a", "1")
				c.AddHeader("x-a", "2")
				c.SetHeader("X-A", "3")
				c.SetHeader("x-b", "one\r\nx-evil: yes")
				return c.NoContent(204)
			})
		})
		got := harness.Do(t, addr, "GET", "/")
		if v := got.Header.Values("x-a"); strings.Join(v, ",") != "3" {
			t.Errorf("x-a = %v", v)
		}
		if got.Header.Get("x-evil") != "" {
			t.Errorf("a header was injected: %v", got.Header)
		}
	})
}

// "SetCookie sends the attributes; DeleteCookie sends Max-Age=0 for the same path."
func TestCookies(t *testing.T) {
	harness.EachEngine(t, func(t *testing.T, e celeris.EngineType) {
		addr := harness.Start(t, celeris.Config{Engine: e}, ex.Theme)
		set := harness.Do(t, addr, "POST", "/theme").Header.Get("set-cookie")
		for _, want := range []string{"theme=dark", "Path=/", "Max-Age=2592000", "Secure", "HttpOnly", "SameSite=Lax"} {
			if !strings.Contains(set, want) {
				t.Errorf("set-cookie %q has no %q", set, want)
			}
		}
		del := harness.Do(t, addr, "DELETE", "/theme").Header.Get("set-cookie")
		if !strings.Contains(del, "theme=") || !strings.Contains(del, "Max-Age=0") || !strings.Contains(del, "Path=/") {
			t.Errorf("delete %q", del)
		}
	})
}

// "Respond picks JSON, XML or text from Accept and names Accept in Vary; Negotiate
// returns the best offer or an empty string."
func TestNegotiation(t *testing.T) {
	harness.EachEngine(t, func(t *testing.T, e celeris.EngineType) {
		addr := harness.Start(t, celeris.Config{Engine: e}, ex.Either)
		for accept, want := range map[string]string{
			"application/xml":  "application/xml",
			"application/json": "application/json",
			"text/plain":       "text/plain",
			"image/png":        "application/json",
		} {
			got := harness.Do(t, addr, "GET", "/me", "accept: "+accept)
			if !strings.HasPrefix(got.Header.Get("content-type"), want) || !strings.Contains(strings.ToLower(got.Header.Get("vary")), "accept") {
				t.Errorf("%s: %q, vary %q", accept, got.Header.Get("content-type"), got.Header.Get("vary"))
			}
		}
		if got := harness.Do(t, addr, "GET", "/page", "accept: text/html"); got.Body != "<p>Ada</p>" {
			t.Errorf("html: %q", got.Body)
		}
		if got := harness.Do(t, addr, "GET", "/page", "accept: image/png"); got.Status != 406 {
			t.Errorf("no match: %d", got.Status)
		}
	})
}

// "Redirect sends Location with a 3xx; another code is ErrInvalidRedirectCode."
func TestRedirect(t *testing.T) {
	harness.EachEngine(t, func(t *testing.T, e celeris.EngineType) {
		var bad error
		addr := harness.Start(t, celeris.Config{Engine: e}, func(s *celeris.Server) {
			ex.Moved(s)
			s.GET("/bad", func(c *celeris.Context) error {
				bad = c.Redirect(200, "/x")
				return c.NoContent(204)
			})
		})
		if got := harness.Do(t, addr, "GET", "/old"); got.Status != 308 || got.Header.Get("location") != "/new" {
			t.Errorf("%d %q", got.Status, got.Header.Get("location"))
		}
		harness.Do(t, addr, "GET", "/bad")
		if !errors.Is(bad, celeris.ErrInvalidRedirectCode) {
			t.Errorf("%v", bad)
		}
	})
}

// "Status sets the status the Status methods use."
func TestStatusChain(t *testing.T) {
	addr := harness.Start(t, celeris.Config{Engine: celeris.Std}, func(s *celeris.Server) {
		s.POST("/", func(c *celeris.Context) error { return c.Status(201).StatusString("made") })
	})
	if got := harness.Do(t, addr, "POST", "/"); got.Status != 201 || got.Body != "made" {
		t.Errorf("%d %q", got.Status, got.Body)
	}
}

// "String formats, HTML is not escaped, XML encodes, Blob sends the bytes, and
// Status(201).StatusJSON answers 201."
func TestWriters(t *testing.T) {
	harness.EachEngine(t, func(t *testing.T, e celeris.EngineType) {
		addr := harness.Start(t, celeris.Config{Engine: e}, func(s *celeris.Server) { ex.Writers(s, []byte("\x89PNG")) })
		if got := harness.Do(t, addr, "GET", "/hello?name=Ada"); got.Body != "hello, Ada" || !strings.HasPrefix(got.Header.Get("content-type"), "text/plain") {
			t.Errorf("string: %q %q", got.Body, got.Header.Get("content-type"))
		}
		if got := harness.Do(t, addr, "GET", "/page"); got.Body != "<h1>Hello</h1>" || !strings.HasPrefix(got.Header.Get("content-type"), "text/html") {
			t.Errorf("html: %q %q", got.Body, got.Header.Get("content-type"))
		}
		if got := harness.Do(t, addr, "GET", "/user.xml"); !strings.Contains(got.Body, "<name>Ada</name>") || !strings.HasPrefix(got.Header.Get("content-type"), "application/xml") {
			t.Errorf("xml: %q %q", got.Body, got.Header.Get("content-type"))
		}
		if got := harness.Do(t, addr, "GET", "/logo.png"); got.Body != "\x89PNG" || got.Header.Get("content-type") != "image/png" {
			t.Errorf("blob: %q %q", got.Body, got.Header.Get("content-type"))
		}
		if got := harness.Do(t, addr, "POST", "/users"); got.Status != 201 || got.Body != `{"id":8,"name":"Bo"}` {
			t.Errorf("status: %d %q", got.Status, got.Body)
		}
	})
}

// "A header set after the body method is not sent."
func TestLateHeader(t *testing.T) {
	harness.EachEngine(t, func(t *testing.T, e celeris.EngineType) {
		addr := harness.Start(t, celeris.Config{Engine: e}, func(s *celeris.Server) {
			s.GET("/", func(c *celeris.Context) error {
				err := c.String(200, "ok")
				c.SetHeader("x-late", "1")
				return err
			})
		})
		if got := harness.Do(t, addr, "GET", "/"); got.Header.Get("x-late") != "" {
			t.Errorf("x-late was sent")
		}
	})
}

// "A negative MaxAge sends Max-Age=0, with the Domain you give."
func TestDeleteWithDomain(t *testing.T) {
	addr := harness.Start(t, celeris.Config{Engine: celeris.Std}, func(s *celeris.Server) {
		s.GET("/", func(c *celeris.Context) error {
			c.SetCookie(&celeris.Cookie{Name: "theme", Path: "/", Domain: "example.test", MaxAge: -1})
			return c.NoContent(204)
		})
	})
	got := harness.Do(t, addr, "GET", "/").Header.Get("set-cookie")
	if !strings.Contains(got, "Max-Age=0") || !strings.Contains(got, "Domain=example.test") {
		t.Errorf("%q", got)
	}
}
