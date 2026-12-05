package staticfiles_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/goceleris/celeris"
	"github.com/goceleris/celeris/middleware/static"
	"github.com/goceleris/docs/examples/harness"
	staticfiles "github.com/goceleris/docs/examples/static-files"
)

// tree writes files under a new directory and returns it.
func tree(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for name, content := range files {
		p := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func status(t *testing.T, addr, target string, want int) harness.Response {
	t.Helper()
	r := harness.Do(t, addr, "GET", target)
	if r.Status != want {
		t.Errorf("GET %s = %d %q, want %d", target, r.Status, r.Body, want)
	}
	return r
}

func TestStaticRoute(t *testing.T) {
	dir := tree(t, map[string]string{"css/site.css": "body{}", ".env": "SECRET=1", ".well-known/a": "ok"})
	harness.EachEngine(t, func(t *testing.T, e celeris.EngineType) {
		addr := harness.Start(t, celeris.Config{Engine: e}, func(s *celeris.Server) { staticfiles.Directory(s, dir) })
		r := status(t, addr, "/assets/css/site.css", 200)
		if r.Body != "body{}" || !strings.HasPrefix(r.Header.Get("content-type"), "text/css") {
			t.Errorf("%q %q", r.Body, r.Header.Get("content-type"))
		}
		status(t, addr, "/assets/missing.css", 404)
		status(t, addr, "/assets/.env", 404)
		status(t, addr, "/assets/.well-known/a", 200)
		for _, escape := range []string{"/assets/../files.go", "/assets/css/..%2f..%2f..%2fetc/passwd"} {
			if got := harness.Do(t, addr, "GET", escape); got.Status == 200 {
				t.Errorf("%s was served: %q", escape, got.Body)
			}
		}
	})
}

func TestMiddleware(t *testing.T) {
	dir := tree(t, map[string]string{"index.html": "home", "app.js": "plain", "app.js.gz": "gzipped", "app.js.br": "brotli"})
	harness.EachEngine(t, func(t *testing.T, e celeris.EngineType) {
		addr := harness.Start(t, celeris.Config{Engine: e}, func(s *celeris.Server) {
			staticfiles.App(s, dir)
			s.GET("/api/ping", func(c *celeris.Context) error { return c.String(200, "pong") })
		})
		// A path with a file is answered by the middleware, SPA or not.
		r := status(t, addr, "/app/app.js", 200)
		if r.Body != "plain" || r.Header.Get("cache-control") != "public, max-age=3600" && !strings.Contains(r.Header.Get("cache-control"), "max-age=3600") {
			t.Errorf("%q %v", r.Body, r.Header)
		}
		if got := status(t, addr, "/app/some/client/route", 200); got.Body != "home" {
			t.Errorf("SPA: %q", got.Body)
		}
		for encoding, body := range map[string]string{"gzip": "gzipped", "br": "brotli", "gzip, br": "brotli"} {
			got := harness.Do(t, addr, "GET", "/app/app.js", "Accept-Encoding: "+encoding)
			if got.Body != body {
				t.Errorf("%s: %q", encoding, got.Body)
			}
		}
		etag := r.Header.Get("etag")
		if etag == "" {
			t.Fatal("no ETag")
		}
		if got := harness.Do(t, addr, "GET", "/app/app.js", "If-None-Match: "+etag); got.Status != 304 {
			t.Errorf("If-None-Match: %d", got.Status)
		}
		if got := harness.Do(t, addr, "GET", "/app/app.js", "If-Modified-Since: "+r.Header.Get("last-modified")); got.Status != 304 {
			t.Errorf("If-Modified-Since: %d", got.Status)
		}
	})
}

// With SPA, every path under Prefix that is not a file gets the index file,
// a route's path included. Routes outside the prefix are reached.
func TestSPAAndRoutes(t *testing.T) {
	dir := tree(t, map[string]string{"index.html": "home"})
	harness.EachEngine(t, func(t *testing.T, e celeris.EngineType) {
		pong := func(c *celeris.Context) error { return c.String(200, "pong") }
		addr := harness.Start(t, celeris.Config{Engine: e}, func(s *celeris.Server) {
			staticfiles.App(s, dir)
			s.GET("/api/ping", pong)
			s.GET("/app/ping", pong)
		})
		for path, body := range map[string]string{"/api/ping": "pong", "/app/ping": "home"} {
			if got := harness.Do(t, addr, "GET", path); got.Body != body {
				t.Errorf("%s = %q, want %q", path, got.Body, body)
			}
		}
	})
}

// "Without SPA, a path with no file goes on to the next handler."
func TestFallThroughAndOptions(t *testing.T) {
	dir := tree(t, map[string]string{"docs/index.html": "docs", "dir/a.txt": "a", ".env": "x"})
	harness.EachEngine(t, func(t *testing.T, e celeris.EngineType) {
		addr := harness.Start(t, celeris.Config{Engine: e}, func(s *celeris.Server) {
			s.Use(static.New(static.Config{Root: dir}))
			s.GET("/api/ping", func(c *celeris.Context) error { return c.String(200, "pong") })
		})
		if got := status(t, addr, "/api/ping", 200); got.Body != "pong" {
			t.Errorf("%q", got.Body)
		}
		status(t, addr, "/.env", 404)
		status(t, addr, "/dir", 404) // no index, Browse off
		if got := status(t, addr, "/docs", 200); got.Body != "docs" {
			t.Errorf("index: %q", got.Body)
		}
		addr = harness.Start(t, celeris.Config{Engine: e}, func(s *celeris.Server) {
			s.Use(static.New(static.Config{Root: dir, Browse: true, Dotfiles: static.DotfilesDeny, Index: "none.html", Prefix: "/p",
				SkipPaths: []string{"/p/dir/a.txt"}}))
		})
		if got := status(t, addr, "/p/dir", 200); !strings.Contains(got.Body, "a.txt") {
			t.Errorf("Browse: %q", got.Body)
		}
		status(t, addr, "/p/.env", 403)
		status(t, addr, "/p/dir/a.txt", 404) // skipped
		status(t, addr, "/dir", 404)         // outside Prefix
	})
}

// "The middleware answers GET and HEAD only."
func TestOtherMethodsPass(t *testing.T) {
	dir := tree(t, map[string]string{"a.txt": "a"})
	harness.EachEngine(t, func(t *testing.T, e celeris.EngineType) {
		addr := harness.Start(t, celeris.Config{Engine: e}, func(s *celeris.Server) {
			s.Use(static.New(static.Config{Root: dir}))
			s.POST("/a.txt", func(c *celeris.Context) error { return c.String(200, "posted") })
		})
		if got := harness.Do(t, addr, "POST", "/a.txt"); got.Body != "posted" {
			t.Errorf("%d %q", got.Status, got.Body)
		}
		if got := harness.Do(t, addr, "HEAD", "/a.txt"); got.Status != 200 || got.Body != "" {
			t.Errorf("HEAD %d %q", got.Status, got.Body)
		}
	})
}

// "New panics without Root or FS, or on a Root that is the whole filesystem."
func TestMiddlewarePanics(t *testing.T) {
	for _, cfg := range []static.Config{{}, {Root: "/"}} {
		func() {
			defer func() {
				if recover() == nil {
					t.Errorf("New(%+v) did not panic", cfg)
				}
			}()
			static.New(cfg)
		}()
	}
	static.New(static.Config{Root: "/", AllowFilesystemRoot: true})
}

func TestEmbedded(t *testing.T) {
	harness.EachEngine(t, func(t *testing.T, e celeris.EngineType) {
		addr := harness.Start(t, celeris.Config{Engine: e}, func(s *celeris.Server) {
			if err := staticfiles.Embedded(s); err != nil {
				t.Fatal(err)
			}
		})
		if got := status(t, addr, "/static/css/site.css", 200); got.Body != "body{}\n" {
			t.Errorf("%q", got.Body)
		}
	})
}

func TestSingleFiles(t *testing.T) {
	dir := tree(t, map[string]string{"latest.pdf": "0123456789", "q3/total.pdf": "q3"})
	harness.EachEngine(t, func(t *testing.T, e celeris.EngineType) {
		addr := harness.Start(t, celeris.Config{Engine: e}, func(s *celeris.Server) { staticfiles.One(s, dir) })
		r := status(t, addr, "/report", 200)
		if r.Body != "0123456789" || r.Header.Get("content-type") != "application/pdf" {
			t.Errorf("%q %q", r.Body, r.Header.Get("content-type"))
		}
		got := status(t, addr, "/reports/q3/total.pdf", 200)
		if got.Body != "q3" || got.Header.Get("content-disposition") != `attachment; filename="report.pdf"` {
			t.Errorf("%q %v", got.Body, got.Header)
		}
		status(t, addr, "/reports/../files.go", 400)
		status(t, addr, "/theme.css", 200)

		part := harness.Do(t, addr, "GET", "/report", "Range: bytes=2-4")
		if part.Status != 206 || part.Body != "234" || part.Header.Get("content-range") != "bytes 2-4/10" {
			t.Errorf("range: %d %q %v", part.Status, part.Body, part.Header)
		}
		if past := harness.Do(t, addr, "GET", "/report", "Range: bytes=99-"); past.Status != 416 {
			t.Errorf("unsatisfiable: %d", past.Status)
		}
		if two := harness.Do(t, addr, "GET", "/report", "Range: bytes=0-1,3-4"); two.Status != 200 || two.Body != "0123456789" {
			t.Errorf("two ranges: %d %q", two.Status, two.Body)
		}
	})
}

// "A symlink that leads out of the directory is refused."
func TestSymlinkOut(t *testing.T) {
	outside := tree(t, map[string]string{"secret": "s"})
	dir := tree(t, map[string]string{"ok.txt": "ok"})
	if err := os.Symlink(filepath.Join(outside, "secret"), filepath.Join(dir, "link")); err != nil {
		t.Skip(err)
	}
	harness.EachEngine(t, func(t *testing.T, e celeris.EngineType) {
		addr := harness.Start(t, celeris.Config{Engine: e}, func(s *celeris.Server) {
			s.Static("/s", dir)
			s.GET("/d/*n", func(c *celeris.Context) error { return c.FileFromDir(dir, c.Param("n")) })
		})
		for _, p := range []string{"/s/link", "/d/link"} {
			if got := harness.Do(t, addr, "GET", p); got.Status == 200 {
				t.Errorf("%s served %q", p, got.Body)
			}
		}
	})
}

// "File and FileFromDir serve hidden files."
func TestHandlerServesHidden(t *testing.T) {
	dir := tree(t, map[string]string{".env": "x"})
	harness.EachEngine(t, func(t *testing.T, e celeris.EngineType) {
		addr := harness.Start(t, celeris.Config{Engine: e}, func(s *celeris.Server) {
			s.GET("/d/*n", func(c *celeris.Context) error { return c.FileFromDir(dir, c.Param("n")) })
		})
		status(t, addr, "/d/.env", 200)
	})
}

// "A file over 100 MiB is a 413."
func TestSizeCap(t *testing.T) {
	big := filepath.Join(t.TempDir(), "big")
	f, err := os.Create(big)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.Truncate(100<<20 + 1); err != nil {
		t.Fatal(err)
	}
	_ = f.Close()
	harness.EachEngine(t, func(t *testing.T, e celeris.EngineType) {
		addr := harness.Start(t, celeris.Config{Engine: e}, func(s *celeris.Server) {
			s.Use(static.New(static.Config{Root: filepath.Dir(big), Prefix: "/mounted"}))
			s.Static("/static", filepath.Dir(big))
			s.GET("/big", func(c *celeris.Context) error { return c.File(big) })
			s.GET("/fs", func(c *celeris.Context) error {
				return c.FileFromFS("m", fstest.MapFS{"m": {Data: []byte("mapped")}})
			})
		})
		status(t, addr, "/big", 413)
		status(t, addr, "/static/big", 413)
		status(t, addr, "/mounted/big", 413)
		status(t, addr, "/fs", 200)
	})
}
