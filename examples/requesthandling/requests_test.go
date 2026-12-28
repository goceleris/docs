package requesthandling_test

import (
	"bytes"
	"mime/multipart"
	"net/http"
	"strings"
	"testing"

	"github.com/goceleris/celeris"
	"github.com/goceleris/docs/examples/harness"
	ex "github.com/goceleris/docs/examples/requesthandling"
)

func serve(t *testing.T, e celeris.EngineType) string {
	return harness.Start(t, celeris.Config{Engine: e}, func(s *celeris.Server) {
		s.GET("/search", ex.Search)
		s.GET("/whoami", ex.Whoami)
		s.POST("/store", ex.Store)
		s.POST("/upload", ex.Upload)
		s.GET("/probe", func(c *celeris.Context) error {
			return c.String(200, "%q|%q|%v|%v|%v|%d|%t|%d",
				c.Query("missing"), c.QueryDefault("empty", "fallback"), c.QueryBool("a", false), c.QueryBool("b", true),
				c.QueryValues("none") == nil, c.QueryInt("bad", 7), c.QueryBool("c", false), c.QueryInt64("n", 0))
		})
		s.POST("/form", func(c *celeris.Context) error {
			v, ok := c.FormValueOK("empty")
			_, missing := c.FormValueOK("absent")
			return c.String(200, "%q|%q|%v|%v|%q", c.FormValue("a"), v, ok, missing, c.FormValues("m"))
		})
	})
}

// "Query returns the first value, QueryInt and QueryDefault fall back to your default,
// and QueryValues returns every value."
func TestQuery(t *testing.T) {
	harness.EachEngine(t, func(t *testing.T, e celeris.EngineType) {
		addr := serve(t, e)
		if got := harness.Do(t, addr, "GET", "/search?q=go&page=3&tag=a&tag=b"); got.Body != `"go" page 3 tags ["a" "b"]` {
			t.Errorf("%q", got.Body)
		}
		if got := harness.Do(t, addr, "GET", "/search?page=x"); got.Body != `"" page 1 tags []` {
			t.Errorf("%q", got.Body)
		}
		// absent, an empty value, a bad number, yes and no, a missing list, an int64
		got := harness.Do(t, addr, "GET", "/probe?empty=&a=yes&b=no&bad=zz&c=1&n=9000000000")
		if got.Body != `""|"fallback"|true|false|true|7|true|9000000000` {
			t.Errorf("%q", got.Body)
		}
	})
}

// "Header finds a header whatever the case of its name, and Cookie returns an error
// when the cookie is not there."
func TestHeadersAndCookies(t *testing.T) {
	harness.EachEngine(t, func(t *testing.T, e celeris.EngineType) {
		addr := serve(t, e)
		if got := harness.Do(t, addr, "GET", "/whoami", "User-Agent: probe", "Cookie: session=abc; other=1"); got.Body != "probe abc" {
			t.Errorf("%q", got.Body)
		}
		if got := harness.Do(t, addr, "GET", "/whoami", "uSeR-aGeNt: probe"); got.Body != "probe none" {
			t.Errorf("%q", got.Body)
		}
	})
}

func post(t *testing.T, url, contentType string, body []byte) *http.Response {
	t.Helper()
	res, err := http.Post(url, contentType, bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { res.Body.Close() })
	return res
}

// "BodyCopy is safe to keep", and the upload example reads a file and a field.
func TestBodyAndUpload(t *testing.T) {
	harness.EachEngine(t, func(t *testing.T, e celeris.EngineType) {
		addr := serve(t, e)
		if res := post(t, "http://"+addr+"/store", "text/plain", []byte("hello")); res.StatusCode != 202 {
			t.Errorf("store: %d", res.StatusCode)
		}
		var buf bytes.Buffer
		w := multipart.NewWriter(&buf)
		part, _ := w.CreateFormFile("file", "a.txt")
		_, _ = part.Write([]byte("12345"))
		_ = w.WriteField("note", "hi")
		_ = w.Close()
		res := post(t, "http://"+addr+"/upload", w.FormDataContentType(), buf.Bytes())
		body := new(bytes.Buffer)
		_, _ = body.ReadFrom(res.Body)
		if res.StatusCode != 200 || body.String() != "a.txt 5 hi" {
			t.Errorf("upload: %d %q", res.StatusCode, body.String())
		}
		if res := post(t, "http://"+addr+"/upload", "application/x-www-form-urlencoded", []byte("note=x")); res.StatusCode != 400 {
			t.Errorf("no file: %d", res.StatusCode)
		}
	})
}

// "FormValueOK tells an empty field from a missing one, and FormValues returns every
// value."
func TestForm(t *testing.T) {
	harness.EachEngine(t, func(t *testing.T, e celeris.EngineType) {
		addr := serve(t, e)
		res := post(t, "http://"+addr+"/form", "application/x-www-form-urlencoded", []byte("a=1&empty=&m=x&m=y"))
		body := new(bytes.Buffer)
		_, _ = body.ReadFrom(res.Body)
		if got := strings.TrimSpace(body.String()); got != `"1"|""|true|false|["x" "y"]` {
			t.Errorf("%q", got)
		}
	})
}
