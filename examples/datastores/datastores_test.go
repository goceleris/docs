package datastores_test

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/cookiejar"
	"strings"
	"testing"

	"github.com/goceleris/celeris"
	"github.com/goceleris/celeris/driver/redis"
	"github.com/goceleris/celeris/middleware/session"
	"github.com/goceleris/celeris/middleware/store"
	ex "github.com/goceleris/docs/examples/datastores"
	"github.com/goceleris/docs/examples/harness"
)

// "Two servers with one Redis share their sessions and one rate limit."
func TestShared(t *testing.T) {
	harness.EachEngine(t, func(t *testing.T, e celeris.EngineType) {
		client, err := redis.NewClient(harness.Service(t, "DOCS_REDIS"))
		if err != nil {
			t.Fatal(err)
		}
		defer client.Close()
		ctx := context.Background()
		if err := client.FlushDB(ctx); err != nil {
			t.Fatal(err)
		}
		register := func(s *celeris.Server) {
			if err := ex.Shared(ctx, s, client); err != nil {
				t.Fatal(err)
			}
			s.GET("/count", func(c *celeris.Context) error {
				sess := session.FromContext(c)
				n := sess.GetInt("n") + 1
				sess.Set("n", n)
				return c.String(200, "%d", n)
			})
		}
		a := harness.Start(t, celeris.Config{Engine: e}, register)
		b := harness.Start(t, celeris.Config{Engine: e}, register)
		jar, _ := cookiejar.New(nil)
		client2 := &http.Client{Jar: jar}
		var bodies []string
		for _, addr := range []string{a, b, a, b} {
			res, err := client2.Get("http://" + addr + "/count")
			if err != nil {
				t.Fatal(err)
			}
			body, _ := io.ReadAll(res.Body)
			_ = res.Body.Close()
			// cookies do not depend on the port, so both servers get the cookie
			bodies = append(bodies, string(body))
		}
		if want := "1 2 3 4"; strings.Join(bodies, " ") != want {
			t.Errorf("counts %q, want %q", bodies, want)
		}
		limited := 0
		for i := range 30 {
			addr := []string{a, b}[i%2]
			if got := harness.Do(t, addr, "GET", "/count"); got.Status == 429 {
				limited++
			}
		}
		if limited == 0 {
			t.Error("no request was limited across the two servers")
		}
	})
}

// "Prefixed keeps the keys of each user of one store apart."
func TestPrefixed(t *testing.T) {
	ctx := context.Background()
	sessions, other := ex.OneMemoryStore()
	if err := sessions.Set(ctx, "k", []byte("s"), 0); err != nil {
		t.Fatal(err)
	}
	if _, err := other.Get(ctx, "k"); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("other sees the key: %v", err)
	}
	if v, _ := sessions.Get(ctx, "k"); string(v) != "s" {
		t.Errorf("%q", v)
	}
}
