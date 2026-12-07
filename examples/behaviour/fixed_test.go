package behaviour_test

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/goceleris/celeris"
	"github.com/goceleris/celeris/middleware/jwt"
	"github.com/goceleris/celeris/middleware/session"
	"github.com/goceleris/celeris/middleware/store"
	"github.com/goceleris/docs/examples/harness"
)

// Behaviour that was a defect at an earlier pin and is fixed in the library now.

// ---- Fixed in the library: binding (celeris#1534) ----

// A default applies only when no source supplied the field: the path's id stays
// when the query has none.
func TestBindDefaultOnlyWhenAbsent(t *testing.T) {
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
		if got := harness.Do(t, addr, "GET", "/u/42"); got.Body != "42" {
			t.Errorf("id = %q, want 42", got.Body)
		}
	})
}

// BindForm returns a 400 error for a form body that does not parse.
func TestBindFormRefusesBadBody(t *testing.T) {
	type request struct {
		Name string `form:"name" default:"anon"`
	}
	harness.EachEngine(t, func(t *testing.T, e celeris.EngineType) {
		addr := harness.Start(t, celeris.Config{Engine: e}, func(s *celeris.Server) {
			s.POST("/", func(c *celeris.Context) error {
				var r request
				var he *celeris.HTTPError
				if err := c.BindForm(&r); errors.As(err, &he) {
					return c.String(200, "%d", he.Code)
				}
				return c.String(200, "no error")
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
			if string(got) != "400" {
				t.Errorf("%s: %q, want 400", contentType, got)
			}
		}
	})
}

// ---- Fixed in the library: session (celeris#1537, #1544) ----

// A session is stored as JSON, and GetInt still reads back the int a request
// stored before.
func TestSessionGetIntAfterStore(t *testing.T) {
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
		if first.Body != "1" || second.Body != "2" {
			t.Errorf("visits %q then %q, want 1 then 2", first.Body, second.Body)
		}
	})
}

// slowStore delays Set, as a store across a network does.
type slowStore struct{ store.KV }

func (s slowStore) Set(ctx context.Context, key string, value []byte, ttl time.Duration) error {
	time.Sleep(400 * time.Millisecond)
	return s.KV.Set(ctx, key, value, ttl)
}

// The store holds the session before the response that carries its cookie
// leaves, so the next request finds it, however slow the store.
func TestSessionSavedBeforeResponse(t *testing.T) {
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
		if got := harness.Do(t, addr, "GET", "/", "Cookie: "+cookie); got.Body != ".." {
			t.Errorf("the next request sees %q, want \"..\"", got.Body)
		}
	})
}

// ---- Fixed in the library: jwt checks on a claims struct (celeris#1580) ----

// WithIssuer and WithAudience work for a claims struct that embeds
// jwt.RegisteredClaims, by value or by pointer: the right issuer passes,
// another or none is refused.
func TestJWTIssuerWithClaimsStruct(t *testing.T) {
	type byValue struct {
		jwt.RegisteredClaims
		Role string `json:"role"`
	}
	type byPointer struct {
		*jwt.RegisteredClaims
		Role string `json:"role"`
	}
	secret := []byte("a secret of more than thirty-two bytes")
	for name, factory := range map[string]func() jwt.Claims{
		"value":   func() jwt.Claims { return &byValue{} },
		"pointer": func() jwt.Claims { return &byPointer{} },
	} {
		addr := harness.Start(t, celeris.Config{Engine: celeris.Std}, func(s *celeris.Server) {
			s.Use(jwt.New(jwt.Config{
				SigningKey:    secret,
				ClaimsFactory: factory,
				ParseOptions: []jwt.ParserOption{
					jwt.WithIssuer("https://auth.example"),
					jwt.WithAudience("api"),
				},
			}))
			s.GET("/", func(c *celeris.Context) error { return c.NoContent(204) })
		})
		for _, tc := range []struct {
			claims jwt.MapClaims
			want   int
		}{
			{jwt.MapClaims{"iss": "https://auth.example", "aud": "api"}, 204},
			{jwt.MapClaims{"iss": "https://other.example", "aud": "api"}, 401},
			{jwt.MapClaims{"iss": "https://auth.example", "aud": "other"}, 401},
			{jwt.MapClaims{"sub": "ada"}, 401},
		} {
			tok, err := jwt.SignToken(jwt.SigningMethodHS256, tc.claims, secret)
			if err != nil {
				t.Fatal(err)
			}
			if got := harness.Do(t, addr, "GET", "/", "authorization: Bearer "+tok); got.Status != tc.want {
				t.Errorf("%s %v: %d, want %d", name, tc.claims, got.Status, tc.want)
			}
		}
	}
}
