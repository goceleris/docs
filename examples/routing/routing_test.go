package routing_test

import (
	"bytes"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/goceleris/celeris"
	"github.com/goceleris/docs/examples/harness"
	"github.com/goceleris/docs/examples/pagetable"
	"github.com/goceleris/docs/examples/routing"
)

func serve(t *testing.T, e celeris.EngineType, register ...func(*celeris.Server)) string {
	t.Helper()
	return harness.Start(t, celeris.Config{Engine: e}, func(s *celeris.Server) {
		for _, f := range register {
			f(s)
		}
	})
}

type want struct {
	method, target string
	status         int
	body           string // "" = not checked
}

func expect(t *testing.T, addr string, cases ...want) {
	t.Helper()
	for _, c := range cases {
		got := harness.Do(t, addr, c.method, c.target)
		if got.Status != c.status || (c.body != "" && got.Body != c.body) {
			t.Errorf("%s %s = %d %q, want %d %q", c.method, c.target, got.Status, got.Body, c.status, c.body)
		}
	}
}

func ran(r harness.Response) string { return strings.Join(r.Header.Values("x-ran"), ",") }

func TestRegister(t *testing.T) {
	harness.EachEngine(t, func(t *testing.T, e celeris.EngineType) {
		addr := serve(t, e, routing.Register)
		expect(t, addr,
			want{"GET", "/users", 200, "listUsers"},
			want{"POST", "/users", 200, "createUser"},
			want{"GET", "/users/42", 200, "showUser"},
		)
		// "the handlers before the last run first, as middleware"
		if got := ran(harness.Do(t, addr, "DELETE", "/users/42")); got != "requireAdmin,deleteUser" {
			t.Errorf("DELETE ran %q", got)
		}
	})
}

func TestAnyAndHandle(t *testing.T) {
	harness.EachEngine(t, func(t *testing.T, e celeris.EngineType) {
		var n int
		addr := serve(t, e, func(s *celeris.Server) {
			n = len(s.Any("/any", func(c *celeris.Context) error { return c.String(200, "%s", c.Method()) }))
			s.Handle("PROPFIND", "/dav", func(c *celeris.Context) error { return c.String(200, "propfind") })
		})
		if n != len(routing.StdMethods) {
			t.Errorf("Any registered %d routes", n)
		}
		for _, m := range routing.StdMethods {
			if got := harness.Do(t, addr, m, "/any"); got.Status != 200 {
				t.Errorf("%s /any = %d", m, got.Status)
			}
		}
		expect(t, addr, want{"PROPFIND", "/dav", 200, "propfind"})
	})
}

func TestPrecedence(t *testing.T) {
	harness.EachEngine(t, func(t *testing.T, e celeris.EngineType) {
		for _, order := range []string{"static first", "parameter first"} {
			addr := serve(t, e, func(s *celeris.Server) {
				me := func(c *celeris.Context) error { return c.String(200, "me") }
				id := func(c *celeris.Context) error { return c.String(200, "id") }
				rest := func(c *celeris.Context) error { return c.String(200, "rest") }
				if order == "static first" {
					s.GET("/users/me", me)
					s.GET("/users/:id", id)
					s.GET("/users/*rest", rest)
				} else {
					s.GET("/users/*rest", rest)
					s.GET("/users/:id", id)
					s.GET("/users/me", me)
				}
			})
			expect(t, addr,
				want{"GET", "/users/me", 200, "me"},
				want{"GET", "/users/42", 200, "id"},
				want{"GET", "/users/42/x", 200, "rest"},
			)
		}
	})
}

func TestParameterAndCatchAll(t *testing.T) {
	harness.EachEngine(t, func(t *testing.T, e celeris.EngineType) {
		addr := serve(t, e, routing.Patterns)
		expect(t, addr,
			want{"GET", "/users/42", 200, "showUser"},
			want{"GET", "/users/me", 200, "showMe"},
			want{"GET", "/users/42/posts", 404, ""}, // a parameter matches one segment
			want{"GET", "/users/", 404, ""},         // and not an empty one
			want{"GET", "/files/img/a.png", 200, `showFile path="/img/a.png"`},
			want{"GET", "/files/", 200, `showFile path="/"`},
			want{"GET", "/files", 404, ""},
		)
	})
}

func TestTrailingAndRepeatedSlashes(t *testing.T) {
	harness.EachEngine(t, func(t *testing.T, e celeris.EngineType) {
		addr := serve(t, e, routing.Patterns)
		expect(t, addr,
			want{"GET", "/users/42/", 404, ""},
			want{"GET", "//users//42", 200, "showUser"},
		)
	})
}

func TestFullPathAndParams(t *testing.T) {
	harness.EachEngine(t, func(t *testing.T, e celeris.EngineType) {
		addr := serve(t, e, routing.Params, func(s *celeris.Server) {
			s.GET("/p/:id", func(c *celeris.Context) error {
				_, intErr := c.ParamInt("id")
				return c.String(200, "%s|%s|%s|%s|%t", c.FullPath(), c.Param("id"), c.Param("nope"), c.ParamDefault("nope", "dflt"), intErr == nil)
			})
		})
		expect(t, addr,
			want{"GET", "/p/7", 200, "/p/:id|7||dflt|true"},
			want{"GET", "/p/x", 200, "/p/:id|x||dflt|false"},
			want{"GET", "/orders/9000000000", 200, `{"id":9000000000}`},
			want{"GET", "/orders/abc", 400, "id must be a number"},
		)
	})
}

// "A parameter is valid until the handler returns … copy it with strings.Clone."
func TestKeptParameter(t *testing.T) {
	harness.EachEngine(t, func(t *testing.T, e celeris.EngineType) {
		seen := make(chan string, 2)
		addr := serve(t, e, func(s *celeris.Server) { routing.Keep(s, seen) })
		expect(t, addr, want{"GET", "/visit/alice", 204, ""}, want{"GET", "/visit/mally", 204, ""})
		if first := <-seen; first != "alice" {
			t.Errorf("the copy kept from the first request reads %q", first)
		}
	})
}

func TestGroups(t *testing.T) {
	harness.EachEngine(t, func(t *testing.T, e celeris.EngineType) {
		addr := serve(t, e, routing.Groups)
		expect(t, addr, want{"GET", "/api/status", 200, "showStatus"}, want{"GET", "/api/v1/users", 200, "listUsers"})
		if got := ran(harness.Do(t, addr, "GET", "/api/status")); got != "showStatus" {
			t.Errorf("parent route ran %q", got)
		}
		if got := ran(harness.Do(t, addr, "GET", "/api/v1/users")); got != "requireToken,listUsers" {
			t.Errorf("sub-group route ran %q", got)
		}
	})
}

// "Server middleware runs first, then the group's, then the route's own."
// "A group's Use applies to the routes registered after it."
// "Route.Use adds middleware just before the handler."
func TestMiddlewareOrder(t *testing.T) {
	mark := func(name string) celeris.HandlerFunc {
		return func(c *celeris.Context) error { c.AddHeader("x-ran", name); return c.Next() }
	}
	end := func(c *celeris.Context) error { c.AddHeader("x-ran", "handler"); return c.NoContent(204) }
	harness.EachEngine(t, func(t *testing.T, e celeris.EngineType) {
		addr := serve(t, e, func(s *celeris.Server) {
			s.Use(mark("server"))
			g := s.Group("/g", mark("group"))
			g.GET("/early", end)
			g.Use(mark("late"))
			g.GET("/x", mark("route"), end).Use(mark("added"))
			g.Group("/sub").GET("/y", end)
		})
		if got := ran(harness.Do(t, addr, "GET", "/g/x")); got != "server,group,late,route,added,handler" {
			t.Errorf("order %q", got)
		}
		if got := ran(harness.Do(t, addr, "GET", "/g/early")); got != "server,group,handler" {
			t.Errorf("route registered before Use ran %q", got)
		}
		if got := ran(harness.Do(t, addr, "GET", "/g/sub/y")); got != "server,group,late,handler" {
			t.Errorf("sub-group route ran %q", got)
		}
	})
}

// "Server.Use panics once a route is registered."
func TestServerUseAfterRoute(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Error("no panic")
		}
	}()
	s := celeris.New(celeris.Config{})
	s.GET("/", func(c *celeris.Context) error { return nil })
	s.Use(func(c *celeris.Context) error { return c.Next() })
}

func TestNames(t *testing.T) {
	s := celeris.New(celeris.Config{})
	a, b, err := routing.Names(s)
	if err != nil || a != "/users/42/posts/7" || b != a {
		t.Fatalf("%q %q %v", a, b, err)
	}
	h := func(c *celeris.Context) error { return nil }
	// "Name panics if the name is taken; TryName returns ErrDuplicateRouteName."
	if err := s.GET("/other", h).TryName("post"); !routing.IsDuplicateName(err) {
		t.Errorf("TryName = %v", err)
	}
	func() {
		defer func() {
			if recover() == nil {
				t.Error("Name did not panic on a taken name")
			}
		}()
		s.GET("/third", h).Name("post")
	}()
	// "ErrRouteNotFound for an unknown name, an error for a wrong number of values"
	if _, err := s.URL("nope"); !errors.Is(err, celeris.ErrRouteNotFound) {
		t.Errorf("unknown name: %v", err)
	}
	for _, params := range [][]string{{"42"}, {"1", "2", "3"}} {
		if _, err := s.URL("post", params...); err == nil || errors.Is(err, celeris.ErrRouteNotFound) {
			t.Errorf("%v: %v", params, err)
		}
	}
	if _, err := s.URLMap("post", map[string]string{"id": "1"}); err == nil {
		t.Error("URLMap with a missing value: no error")
	}
	// "Values are inserted as they are: escape them yourself."
	if u, _ := s.URL("post", "a b/c", "?"); u != "/users/a b/c/posts/?" {
		t.Errorf("not inserted verbatim: %q", u)
	}
}

// "Registering a method and pattern again replaces the handler and logs a warning."
func TestDuplicateRoute(t *testing.T) {
	var log bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&log, nil)))
	defer slog.SetDefault(previous)
	addr := serve(t, celeris.Std, func(s *celeris.Server) {
		s.GET("/x", func(c *celeris.Context) error { return c.String(200, "first") })
		s.GET("/x", func(c *celeris.Context) error { return c.String(200, "second") })
	})
	expect(t, addr, want{"GET", "/x", 200, "second"})
	if !strings.Contains(log.String(), "duplicate route registration") {
		t.Errorf("no warning in the log: %q", log.String())
	}
}

func TestHEADAndOPTIONS(t *testing.T) {
	harness.EachEngine(t, func(t *testing.T, e celeris.EngineType) {
		addr := serve(t, e, func(s *celeris.Server) {
			s.GET("/u", func(c *celeris.Context) error { c.AddHeader("x-method", c.Method()); return c.String(200, "hello") })
			s.PUT("/u", func(c *celeris.Context) error { return c.NoContent(204) })
			s.GET("/own", func(c *celeris.Context) error { return c.String(200, "get") })
			s.HEAD("/own", func(c *celeris.Context) error { c.AddHeader("x-own", "head"); return c.NoContent(204) })
			s.OPTIONS("/own", func(c *celeris.Context) error { c.AddHeader("x-own", "options"); return c.NoContent(204) })
		})
		head := harness.Do(t, addr, "HEAD", "/u")
		if head.Status != 200 || head.Body != "" || head.Header.Get("x-method") != "HEAD" || head.Header.Get("content-length") != "5" {
			t.Errorf("HEAD = %d %q %v", head.Status, head.Body, head.Header)
		}
		opt := harness.Do(t, addr, "OPTIONS", "/u")
		if opt.Status != 200 || opt.Header.Get("allow") != "GET, PUT, HEAD, OPTIONS" {
			t.Errorf("OPTIONS = %d allow %q", opt.Status, opt.Header.Get("allow"))
		}
		del := harness.Do(t, addr, "DELETE", "/u")
		if del.Status != 405 || del.Header.Get("allow") != "GET, PUT, HEAD, OPTIONS" {
			t.Errorf("DELETE = %d allow %q", del.Status, del.Header.Get("allow"))
		}
		if own := harness.Do(t, addr, "HEAD", "/own"); own.Header.Get("x-own") != "head" {
			t.Errorf("own HEAD route not used: %d %v", own.Status, own.Header)
		}
		if own := harness.Do(t, addr, "OPTIONS", "/own"); own.Header.Get("x-own") != "options" {
			t.Errorf("own OPTIONS route not used: %d %v", own.Status, own.Header)
		}
	})
}

func TestDisableAutoHEADAndOPTIONS(t *testing.T) {
	harness.EachEngine(t, func(t *testing.T, e celeris.EngineType) {
		addr := harness.Start(t, celeris.Config{Engine: e, DisableAutoHEAD: true, DisableAutoOPTIONS: true}, func(s *celeris.Server) {
			s.GET("/u", func(c *celeris.Context) error { return c.String(200, "hello") })
		})
		for _, m := range []string{"HEAD", "OPTIONS"} {
			if got := harness.Do(t, addr, m, "/u"); got.Status != 405 || got.Header.Get("allow") != "GET" {
				t.Errorf("%s = %d allow %q", m, got.Status, got.Header.Get("allow"))
			}
		}
	})
}

// "Server middleware runs for unmatched requests too; group and route
// middleware do not."
func TestUnmatched(t *testing.T) {
	harness.EachEngine(t, func(t *testing.T, e celeris.EngineType) {
		addr := serve(t, e, func(s *celeris.Server) {
			s.Use(func(c *celeris.Context) error { c.AddHeader("x-ran", "server"); return c.Next() })
			g := s.Group("/g", func(c *celeris.Context) error { c.AddHeader("x-ran", "group"); return c.Next() })
			g.GET("/x", func(c *celeris.Context) error { return c.NoContent(204) })
		}, routing.Unmatched)
		for _, c := range []want{
			{"GET", "/g/missing", 404, `{"error":"no such resource"}`},
			{"POST", "/g/x", 405, `{"error":"method not allowed"}`},
		} {
			got := harness.Do(t, addr, c.method, c.target)
			if got.Status != c.status || got.Body != c.body || ran(got) != "server" {
				t.Errorf("%s %s = %d %q ran %q", c.method, c.target, got.Status, got.Body, ran(got))
			}
		}
		if got := harness.Do(t, addr, "POST", "/g/x"); got.Header.Get("allow") == "" {
			t.Error("405 from a custom handler carries no Allow header")
		}
	})
}

func TestDefaultUnmatchedAnswers(t *testing.T) {
	harness.EachEngine(t, func(t *testing.T, e celeris.EngineType) {
		addr := serve(t, e, routing.Register)
		expect(t, addr, want{"GET", "/nope", 404, ""}, want{"PATCH", "/users", 405, ""})
		if allow := harness.Do(t, addr, "PATCH", "/users").Header.Get("allow"); !strings.HasPrefix(allow, "GET, POST") {
			t.Errorf("405 Allow = %q", allow)
		}
	})
}

// "A handler runs on the event loop that read the request … mark a handler
// that blocks Async." The Std engine has no event loop.
func TestDispatch(t *testing.T) {
	block := func(c *celeris.Context) error { time.Sleep(400 * time.Millisecond); return c.NoContent(204) }
	quick := func(c *celeris.Context) error { return c.NoContent(204) }
	engines := []celeris.EngineType{celeris.Std}
	if runtime.GOOS == "linux" {
		engines = append(engines, celeris.Epoll, celeris.IOUring, celeris.Adaptive)
	}
	for _, e := range engines {
		t.Run(e.String(), func(t *testing.T) {
			addr := harness.Start(t, celeris.Config{Engine: e, Workers: 2}, func(s *celeris.Server) {
				s.GET("/sync", block)
				s.GET("/async", block).Async()
				s.Group("/g").Async().GET("/x", block)
				s.Group("/h").Async().GET("/x", block).Sync()
				s.GET("/driver", block).UsesDriver()
				k := s.Group("/k")
				k.GET("/before", block)
				k.Async()
				k.GET("/after", block)
				s.GET("/quick", quick)
			})
			for path, loopBlocked := range map[string]bool{"/sync": true, "/async": false, "/driver": false, "/g/x": false, "/h/x": true, "/k/before": true, "/k/after": false} {
				if e == celeris.Std {
					loopBlocked = false // no event loop: neither mark changes anything
				}
				// A busy machine can delay a request on a free loop, so that
				// answer is measured again. A blocked loop stays blocked.
				for attempt := 1; ; attempt++ {
					worst := harness.Stalled(t, addr, path, "/quick")
					t.Logf("%s: slowest other request %v", path, worst.Round(time.Millisecond))
					time.Sleep(4 * time.Second) // let the sleeping handlers drain
					if loopBlocked == (worst > 200*time.Millisecond) {
						break
					}
					if loopBlocked || attempt == 3 {
						t.Errorf("%s: slowest other request %v, expected loop blocked = %t", path, worst, loopBlocked)
						break
					}
				}
			}
		})
	}
}

func TestDispatchSnippet(t *testing.T) {
	harness.EachEngine(t, func(t *testing.T, e celeris.EngineType) {
		addr := serve(t, e, routing.Dispatch)
		expect(t, addr, want{"GET", "/report", 200, "buildReport"}, want{"GET", "/reports/1", 200, "showReport"})
	})
}

// "Routes returns every route, grouped by method."
func TestRoutes(t *testing.T) {
	s := celeris.New(celeris.Config{})
	s.Use(func(c *celeris.Context) error { return c.Next() })
	h := func(c *celeris.Context) error { return nil }
	s.POST("/b", h)
	s.GET("/b", h)
	s.GET("/a", h)
	got := routing.List(s)
	if len(got) != 3 || !strings.HasPrefix(got[0], "GET ") || !strings.HasPrefix(got[1], "GET ") || got[2] != "POST /b" {
		t.Errorf("routes %v", got)
	}
	for _, r := range s.Routes() {
		if r.HandlerCount != 2 {
			t.Errorf("%s %s: HandlerCount %d, want middleware and handler", r.Method, r.Path, r.HandlerCount)
		}
	}
}

// "Static serves the files under a directory."
func TestStatic(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "a.txt"), []byte("file a"), 0o600); err != nil {
		t.Fatal(err)
	}
	harness.EachEngine(t, func(t *testing.T, e celeris.EngineType) {
		addr := serve(t, e, func(s *celeris.Server) { s.Static("/assets", dir) })
		expect(t, addr, want{"GET", "/assets/a.txt", 200, "file a"})
		if got := harness.Do(t, addr, "GET", "/assets/../go.mod"); got.Status == 200 {
			t.Errorf("a path with .. was served: %q", got.Body)
		}
	})
}

// "c.FullPath() returns <unmatched> for a 404 and <method-not-allowed> for a 405."
func TestFullPathOfUnmatched(t *testing.T) {
	harness.EachEngine(t, func(t *testing.T, e celeris.EngineType) {
		addr := serve(t, e, func(s *celeris.Server) {
			s.Use(func(c *celeris.Context) error { c.AddHeader("x-ran", c.FullPath()); return c.Next() })
			s.GET("/u", func(c *celeris.Context) error { return c.NoContent(204) })
		})
		for _, tc := range [][3]string{{"GET", "/nope", "<unmatched>"}, {"PATCH", "/u", "<method-not-allowed>"}} {
			if got := ran(harness.Do(t, addr, tc[0], tc[1])); got != tc[2] {
				t.Errorf("%s %s: FullPath %q, want %q", tc[0], tc[1], got, tc[2])
			}
		}
	})
}

const page = "../../src/content/docs/routing.md"

// The page's table of request paths, row by row, against the page's routes.
func TestPageRequestPathTable(t *testing.T) {
	rows := pagetable.Read(t, page, "Request path", "Result")
	harness.EachEngine(t, func(t *testing.T, e celeris.EngineType) {
		addr := serve(t, e, routing.Patterns)
		for _, row := range rows {
			path := pagetable.Code(t, row[0])
			status, body := 200, ""
			switch result := row[1]; {
			case result == "404":
				status = 404
			case result == "`showFile`, with `path` set to `/`":
				body = `showFile path="/"`
			case strings.HasPrefix(result, "`show"):
				body = strings.Split(result, "`")[1]
			default:
				t.Fatalf("%s: the test does not know the result %q", path, result)
			}
			expect(t, addr, want{"GET", path, status, body})
		}
	})
}

// The page's table of patterns that panic, row by row.
func TestPagePanicTable(t *testing.T) {
	h := func(c *celeris.Context) error { return nil }
	for _, row := range pagetable.Read(t, page, "Pattern", "Panic message") {
		pattern, message := pagetable.Code(t, row[0]), pagetable.Code(t, row[1])
		func() {
			defer func() {
				if got := recover(); got != message {
					t.Errorf("%q panicked with %v, the page says %q", pattern, got, message)
				}
			}()
			celeris.New(celeris.Config{}).GET(pattern, h)
		}()
	}
}

// "These panic too: a repeated slash, a catch-all inside a segment, and two routes
// that name one parameter position differently."
func TestMorePanics(t *testing.T) {
	h := func(c *celeris.Context) error { return nil }
	for name, register := range map[string]func(*celeris.Server){
		"repeated slash":         func(s *celeris.Server) { s.GET("/a//b", h) },
		"catch-all in a segment": func(s *celeris.Server) { s.GET("/files/x*", h) },
		"two names": func(s *celeris.Server) {
			s.GET("/users/:id", h)
			s.GET("/users/:name/posts", h)
		},
	} {
		func() {
			defer func() {
				if recover() == nil {
					t.Errorf("%s did not panic", name)
				}
			}()
			register(celeris.New(celeris.Config{}))
		}()
	}
}
