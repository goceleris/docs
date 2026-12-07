package behaviour_test

import (
	"net"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"context"
	"github.com/goceleris/celeris"
	"github.com/goceleris/celeris/middleware/session"
	"github.com/goceleris/celeris/middleware/store"
	"github.com/goceleris/docs/examples/harness"
	"io"
	"net/http"
)

// Helpers and the defects still open in the library.

func ok(name string) celeris.HandlerFunc {
	return func(c *celeris.Context) error { return c.String(200, "%s %s", name, c.Param("id")) }
}

// ---- Looks like a defect: response headers ----

// SetHeader is documented to replace any existing value. After AddHeader has
// given a name two values, it replaces the first and leaves the second.
func TestDefectSetHeaderKeepsLaterValues(t *testing.T) {
	harness.EachEngine(t, func(t *testing.T, e celeris.EngineType) {
		addr := harness.Start(t, celeris.Config{Engine: e}, func(s *celeris.Server) {
			s.GET("/", func(c *celeris.Context) error {
				c.AddHeader("x-a", "1")
				c.AddHeader("x-a", "2")
				c.SetHeader("x-a", "3")
				return c.NoContent(204)
			})
		})
		if got := harness.Do(t, addr, "GET", "/").Header.Values("x-a"); strings.Join(got, ",") != "3,2" {
			t.Errorf("x-a = %v, was [3 2] at the pinned commit", got)
		}
	})
}

// ---- Looks like a defect: binding ----

// BindAll says a later source overwrites an earlier one. A default does too:
// the query has no id, and its default replaces the id the path supplied.
func TestDefectBindDefaultOverwrites(t *testing.T) {
	type request struct {
		ID int `param:"id" query:"id" default:"7"`
	}
	harness.EachEngine(t, func(t *testing.T, e celeris.EngineType) {
		addr := harness.Start(t, celeris.Config{Engine: e}, func(s *celeris.Server) {
			s.GET("/u/:id", func(c *celeris.Context) error {
				var r request
				if err := c.BindAll(&r); err != nil {
					return err
				}
				return c.String(200, "%d", r.ID)
			})
		})
		if got := harness.Do(t, addr, "GET", "/u/42"); got.Body != "7" {
			t.Errorf("id = %q, was 7 at the pinned commit", got.Body)
		}
	})
}

// BindForm ignores a form body that does not parse: no error, and the fields
// keep their defaults.
func TestDefectBindFormIgnoresBadBody(t *testing.T) {
	type request struct {
		Name string `form:"name" default:"anon"`
	}
	harness.EachEngine(t, func(t *testing.T, e celeris.EngineType) {
		addr := harness.Start(t, celeris.Config{Engine: e}, func(s *celeris.Server) {
			s.POST("/", func(c *celeris.Context) error {
				var r request
				err := c.BindForm(&r)
				return c.String(200, "%s %v", r.Name, err)
			})
		})
		for contentType, body := range map[string]string{
			"application/x-www-form-urlencoded": "name=%zz",
			"multipart/form-data; boundary=b":   "garbage",
		} {
			res, err := http.Post("http://"+addr+"/", contentType, strings.NewReader(body))
			if err != nil {
				t.Fatal(err)
			}
			got, _ := io.ReadAll(res.Body)
			_ = res.Body.Close()
			if string(got) != "anon <nil>" {
				t.Errorf("%s: %q, was \"anon <nil>\" at the pinned commit", contentType, got)
			}
		}
	})
}

// ---- Looks like a defect: session ----

// A session is stored as JSON, so an int comes back as a float64 on the next
// request, and GetInt returns 0 for it. A counter written with GetInt never
// passes 1.
func TestDefectSessionGetIntAfterStore(t *testing.T) {
	harness.EachEngine(t, func(t *testing.T, e celeris.EngineType) {
		addr := harness.Start(t, celeris.Config{Engine: e}, func(s *celeris.Server) {
			s.Use(session.New())
			s.GET("/", func(c *celeris.Context) error {
				se := session.FromContext(c)
				n := se.GetInt("n") + 1
				se.Set("n", n)
				return c.String(200, "%d", n)
			})
		})
		first := harness.Do(t, addr, "GET", "/")
		cookie, _, _ := strings.Cut(first.Header.Get("set-cookie"), ";")
		second := harness.Do(t, addr, "GET", "/", "Cookie: "+cookie)
		if first.Body != "1" || second.Body != "1" {
			t.Errorf("visits %q then %q, was 1 then 1 at the pinned commit", first.Body, second.Body)
		}
	})
}

// slowStore delays Set, as a store across a network does.
type slowStore struct{ store.KV }

func (s slowStore) Set(ctx context.Context, key string, value []byte, ttl time.Duration) error {
	time.Sleep(400 * time.Millisecond)
	return s.KV.Set(ctx, key, value, ttl)
}

// The session is saved after the handler returns. On Std the response has gone
// to the client by then, so its next request can miss the session. Config's
// WriteBehind comment says the write completes before the response is sent.
func TestDefectSessionSavedAfterResponse(t *testing.T) {
	harness.EachEngine(t, func(t *testing.T, e celeris.EngineType) {
		mw := session.New(session.Config{Store: slowStore{session.NewMemoryStore()}})
		addr := harness.Start(t, celeris.Config{Engine: e}, func(s *celeris.Server) {
			s.Use(mw)
			s.GET("/", func(c *celeris.Context) error {
				se := session.FromContext(c)
				seen := se.GetString("seen") + "."
				se.Set("seen", seen)
				return c.String(200, "%s", seen)
			})
		})
		first := harness.Do(t, addr, "GET", "/")
		cookie, _, _ := strings.Cut(first.Header.Get("set-cookie"), ";")
		want := ".."
		if e == celeris.Std {
			want = "."
		}
		if got := harness.Do(t, addr, "GET", "/", "Cookie: "+cookie); got.Body != want {
			t.Errorf("the next request sees %q, saw %q at the pinned commit", got.Body, want)
		}
	})
}

// ShutdownTimeout does not bound a request in flight on the native engines: after
// the context is cancelled, StartWithContext returns only when the handler does,
// where Std returns at the deadline.
func TestDefectShutdownTimeoutNative(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("native engines are Linux only")
	}
	for _, e := range []celeris.EngineType{celeris.Epoll, celeris.IOUring, celeris.Adaptive} {
		t.Run(e.String(), func(t *testing.T) {
			l, err := net.Listen("tcp", "127.0.0.1:0")
			if err != nil {
				t.Fatal(err)
			}
			addr := l.Addr().String()
			_ = l.Close()
			ctx, cancel := context.WithCancel(context.Background())
			s := celeris.New(celeris.Config{Engine: e, Addr: addr, ShutdownTimeout: 500 * time.Millisecond})
			started := make(chan struct{})
			var finished atomic.Bool
			s.GET("/hang", func(c *celeris.Context) error {
				close(started)
				time.Sleep(3 * time.Second)
				finished.Store(true)
				return c.NoContent(204)
			})
			// What a fix must also get right: the time the hooks have left when the
			// drain used the whole deadline, and the listener after the return.
			var hookLeft time.Duration
			var hookErr error
			s.OnShutdown(func(ctx context.Context) {
				if deadline, ok := ctx.Deadline(); ok {
					hookLeft = time.Until(deadline)
				}
				hookErr = ctx.Err()
			})
			done := make(chan error, 1)
			go func() { done <- s.StartWithContext(ctx) }()
			for range 500 {
				if c, err := net.DialTimeout("tcp", addr, time.Second); err == nil {
					_ = c.Close()
					break
				}
				time.Sleep(10 * time.Millisecond)
			}
			go func() {
				if res, err := http.Get("http://" + addr + "/hang"); err == nil {
					res.Body.Close()
				}
			}()
			<-started
			cancel()
			begin := time.Now()
			<-done
			took := time.Since(begin)
			handlerDone := finished.Load()
			t.Logf("returned after %v, handler finished = %v; the hook ran with %v left, context error %v", took.Round(10*time.Millisecond), handlerDone, hookLeft.Round(10*time.Millisecond), hookErr)
			if took < 2500*time.Millisecond {
				t.Errorf("StartWithContext returned after %v, was 3s at the pinned commit", took)
			}
			// The address is free again, with a handler still running or not.
			ln, err := net.Listen("tcp", addr)
			if err != nil {
				t.Errorf("the address is not free after the return: %v", err)
			} else {
				_ = ln.Close()
			}
		})
	}
}
