package content_test

import (
	"bytes"
	"compress/gzip"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/goceleris/celeris"
	ex "github.com/goceleris/docs/examples/content"
	"github.com/goceleris/docs/examples/harness"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/wrapperspb"
)

func get(t *testing.T, addr, path string, header map[string]string) (*http.Response, []byte) {
	t.Helper()
	req, _ := http.NewRequest("GET", "http://"+addr+path, nil)
	for k, v := range header {
		req.Header.Set(k, v)
	}
	res, err := (&http.Client{Transport: &http.Transport{DisableCompression: true}, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}).Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	body, _ := io.ReadAll(res.Body)
	return res, body
}

// "A response over MinLength is compressed for a client that accepts gzip. A small one,
// an image and a client that accepts nothing get the bytes as they are."
func TestCompress(t *testing.T) {
	big := strings.Repeat("compress me ", 200)
	harness.EachEngine(t, func(t *testing.T, e celeris.EngineType) {
		addr := harness.Start(t, celeris.Config{Engine: e}, func(s *celeris.Server) {
			ex.Compressed(s)
			s.GET("/big", func(c *celeris.Context) error { return c.String(200, "%s", big) })
			s.GET("/small", func(c *celeris.Context) error { return c.String(200, "tiny") })
			s.GET("/image", func(c *celeris.Context) error { return c.Blob(200, "image/png", []byte(big)) })
		})
		res, body := get(t, addr, "/big", map[string]string{"Accept-Encoding": "gzip"})
		zr, err := gzip.NewReader(bytes.NewReader(body))
		if err != nil || res.Header.Get("Content-Encoding") != "gzip" {
			t.Fatalf("big: %q %v", res.Header.Get("Content-Encoding"), err)
		}
		plain, _ := io.ReadAll(zr)
		if string(plain) != big || len(body) >= len(big) {
			t.Errorf("the compressed body: %d bytes of %d", len(body), len(big))
		}
		for name, tc := range map[string]struct {
			path   string
			header map[string]string
		}{"small": {"/small", map[string]string{"Accept-Encoding": "gzip"}}, "image": {"/image", map[string]string{"Accept-Encoding": "gzip"}}, "no encoding": {"/big", nil}} {
			res, _ := get(t, addr, tc.path, tc.header)
			if res.Header.Get("Content-Encoding") != "" {
				t.Errorf("%s: compressed with %q", name, res.Header.Get("Content-Encoding"))
			}
		}
	})
}

// "etag adds a weak ETag, and a request that sends it back in If-None-Match gets 304
// with no body."
func TestETag(t *testing.T) {
	harness.EachEngine(t, func(t *testing.T, e celeris.EngineType) {
		addr := harness.Start(t, celeris.Config{Engine: e}, func(s *celeris.Server) {
			ex.Validated(s)
			s.GET("/page", func(c *celeris.Context) error { return c.String(200, "stable") })
		})
		res, _ := get(t, addr, "/page", nil)
		tag := res.Header.Get("ETag")
		if !strings.HasPrefix(tag, `W/"`) {
			t.Fatalf("ETag %q", tag)
		}
		res, body := get(t, addr, "/page", map[string]string{"If-None-Match": tag})
		if res.StatusCode != 304 || len(body) != 0 {
			t.Errorf("revalidation: %d %q", res.StatusCode, body)
		}
	})
}

// "The first request runs the handler and is a MISS. The next is a HIT with the same body."
func TestCache(t *testing.T) {
	harness.EachEngine(t, func(t *testing.T, e celeris.EngineType) {
		addr := harness.Start(t, celeris.Config{Engine: e}, func(s *celeris.Server) { ex.Cached(s) })
		first, a := get(t, addr, "/rates", nil)
		second, b := get(t, addr, "/rates", nil)
		if first.Header.Get("X-Cache") != "MISS" || second.Header.Get("X-Cache") != "HIT" || !bytes.Equal(a, b) {
			t.Errorf("%q %q, bodies equal = %v", first.Header.Get("X-Cache"), second.Header.Get("X-Cache"), bytes.Equal(a, b))
		}
	})
}

// "A protobuf body is bound and the answer is protobuf. A JSON body is refused."
func TestProtobuf(t *testing.T) {
	harness.EachEngine(t, func(t *testing.T, e celeris.EngineType) {
		addr := harness.Start(t, celeris.Config{Engine: e}, func(s *celeris.Server) { s.POST("/echo", ex.Echo) })
		in, _ := proto.Marshal(wrapperspb.String("ada"))
		res, err := http.Post("http://"+addr+"/echo", "application/x-protobuf", bytes.NewReader(in))
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		raw, _ := io.ReadAll(res.Body)
		var out wrapperspb.StringValue
		if err := proto.Unmarshal(raw, &out); err != nil || out.Value != "hello ada" || res.Header.Get("Content-Type") != "application/x-protobuf" {
			t.Errorf("%q %v %q", out.Value, err, res.Header.Get("Content-Type"))
		}
		bad, err := http.Post("http://"+addr+"/echo", "application/json", strings.NewReader(`{}`))
		if err != nil {
			t.Fatal(err)
		}
		bad.Body.Close()
		if bad.StatusCode != 400 {
			t.Errorf("JSON: %d", bad.StatusCode)
		}
	})
}

// "The viewer is at the base path, the spec beside it, and the base path without its
// slash redirects."
func TestSwagger(t *testing.T) {
	spec := []byte(`{"openapi":"3.0.0","info":{"title":"t","version":"1"},"paths":{}}`)
	harness.EachEngine(t, func(t *testing.T, e celeris.EngineType) {
		addr := harness.Start(t, celeris.Config{Engine: e}, func(s *celeris.Server) { ex.Documented(s, spec) })
		page, body := get(t, addr, "/docs/", nil)
		if page.StatusCode != 200 || !strings.Contains(page.Header.Get("Content-Type"), "text/html") || !strings.Contains(string(body), "swagger") {
			t.Errorf("viewer: %d %q", page.StatusCode, page.Header.Get("Content-Type"))
		}
		got, raw := get(t, addr, "/docs/spec", nil)
		if got.StatusCode != 200 || string(raw) != string(spec) {
			t.Errorf("spec: %d %q", got.StatusCode, raw)
		}
		redirect, _ := get(t, addr, "/docs", nil)
		if redirect.StatusCode/100 != 3 || redirect.Header.Get("Location") == "" {
			t.Errorf("redirect: %d %q", redirect.StatusCode, redirect.Header.Get("Location"))
		}
	})
}
