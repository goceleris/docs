package behaviour_test

import (
	"runtime"
	"strings"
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

// ---- Waiting for library changes ----

// Config.MaxConns is not enforced. Open.
func TestPendingMaxConnsNotEnforced(t *testing.T) {
	harness.EachEngine(t, func(t *testing.T, e celeris.EngineType) {
		addr := harness.Start(t, celeris.Config{Engine: e, Workers: 2, MaxConns: 1}, func(s *celeris.Server) {
			s.GET("/", func(c *celeris.Context) error { return c.NoContent(204) })
		})
		if served := harness.HeldOpen(t, addr, "/", 20); served != 20 {
			t.Errorf("MaxConns=1: %d of 20 connections served, was 20 at the pinned commit", served)
		}
	})
}

// ---- Looks like a defect: router ----

func ok(name string) celeris.HandlerFunc {
	return func(c *celeris.Context) error { return c.String(200, "%s %s", name, c.Param("id")) }
}

// A: a path equal to the shared prefix of two static siblings does not fall
// back to the parameter route. "settings" and "search" share "se".
func TestDefectStaticPrefixHidesParameter(t *testing.T) {
	addr := harness.Start(t, celeris.Config{Engine: celeris.Std}, func(s *celeris.Server) {
		s.GET("/users/settings", ok("settings"))
		s.GET("/users/search", ok("search"))
		s.GET("/users/:id", ok("user"))
	})
	for path, status := range map[string]int{"/users/sam": 200, "/users/s": 200, "/users/se": 404} {
		if got := harness.Do(t, addr, "GET", path); got.Status != status {
			t.Errorf("%s = %d %q, was %d at the pinned commit", path, got.Status, got.Body, status)
		}
	}
}

// B: registering a sibling route drops .Async() from an earlier one, and its
// handler runs on the event loop.
func TestDefectSiblingDropsAsync(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("native engines are Linux only")
	}
	block := func(c *celeris.Context) error { time.Sleep(400 * time.Millisecond); return c.NoContent(204) }
	quick := func(c *celeris.Context) error { return c.NoContent(204) }
	// "late" calls Async on the first route after its sibling exists.
	for _, c := range []struct {
		name    string
		blocked bool
	}{{"alone", false}, {"sibling after Async", true}, {"Async after sibling", true}} {
		t.Run(c.name, func(t *testing.T) {
			addr := harness.Start(t, celeris.Config{Engine: celeris.Epoll, Workers: 2}, func(s *celeris.Server) {
				route := s.GET("/u/:id/profile", block)
				if c.name != "Async after sibling" {
					route.Async()
				}
				if c.name != "alone" {
					s.GET("/u/:id/projects", quick)
				}
				if c.name == "Async after sibling" {
					route.Async()
				}
				s.GET("/quick", quick)
			})
			worst := harness.Stalled(t, addr, "/u/1/profile", "/quick")
			t.Logf("slowest other request %v", worst.Round(time.Millisecond))
			if blocked := worst > 200*time.Millisecond; blocked != c.blocked {
				t.Errorf("event loop blocked = %t, was %t at the pinned commit", blocked, c.blocked)
			}
			time.Sleep(4 * time.Second)
		})
	}
}

// C: the same split leaves the earlier *Route handle pointing nowhere: Use
// panics and Async does nothing.
func TestDefectSiblingStalesRouteHandle(t *testing.T) {
	s := celeris.New(celeris.Config{})
	r := s.GET("/profile", ok("profile"))
	s.GET("/projects", ok("projects"))
	defer func() {
		if got := recover(); got != "celeris: Use called on route with no handlers" {
			t.Errorf("Use on the earlier route: %v", got)
		}
	}()
	r.Use(func(c *celeris.Context) error { return c.Next() })
}

// D: a second catch-all under another name replaces the handler and keeps the
// first name.
func TestDefectSecondCatchAllName(t *testing.T) {
	addr := harness.Start(t, celeris.Config{Engine: celeris.Std}, func(s *celeris.Server) {
		s.GET("/f/*a", func(c *celeris.Context) error { return c.String(200, "first") })
		s.GET("/f/*b", func(c *celeris.Context) error { return c.String(200, "a=%q b=%q", c.Param("a"), c.Param("b")) })
	})
	if got := harness.Do(t, addr, "GET", "/f/x"); got.Body != `a="/x" b=""` {
		t.Errorf("%q", got.Body)
	}
}

// I: a group prefix that ends in "/" registers a path with "//", which only a
// request spelled the same way reaches.
func TestDefectGroupPrefixTrailingSlash(t *testing.T) {
	var routes []celeris.RouteInfo
	addr := harness.Start(t, celeris.Config{Engine: celeris.Std}, func(s *celeris.Server) {
		s.Group("/h/").GET("/x", ok("x"))
		routes = s.Routes()
	})
	if routes[0].Path != "/h//x" {
		t.Errorf("registered %q", routes[0].Path)
	}
	for p, status := range map[string]int{"/h/x": 404, "/h//x": 200} {
		if got := harness.Do(t, addr, "GET", p); got.Status != status {
			t.Errorf("%s = %d, was %d at the pinned commit", p, got.Status, status)
		}
	}
}

// A trailing slash is refused, unless the path also has a repeated slash.
func TestPendingTrailingSlash(t *testing.T) {
	addr := harness.Start(t, celeris.Config{Engine: celeris.Std}, func(s *celeris.Server) {
		s.GET("/users/:id", ok("user"))
	})
	for p, status := range map[string]int{"/users/42/": 404, "/users/42//": 200} {
		if got := harness.Do(t, addr, "GET", p); got.Status != status {
			t.Errorf("%s = %d, was %d at the pinned commit", p, got.Status, status)
		}
	}
}

// ---- Looks like a defect: configuration ----

// A timeout below -1 should be refused by Start. Defaults are applied first and
// turn it into "no timeout", so the check never sees it.
func TestDefectNegativeTimeoutAccepted(t *testing.T) {
	// harness.Start fails the test if Start returns an error.
	harness.Start(t, celeris.Config{
		Engine:       celeris.Std,
		ReadTimeout:  -5 * time.Second,
		WriteTimeout: -5 * time.Second,
		IdleTimeout:  -5 * time.Second,
	}, func(*celeris.Server) {})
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
