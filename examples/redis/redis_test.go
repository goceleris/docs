package redisexamples_test

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/goceleris/celeris"
	"github.com/goceleris/celeris/driver/redis"
	"github.com/goceleris/docs/examples/harness"
	ex "github.com/goceleris/docs/examples/redis"
)

var ctx = context.Background()

func client(t *testing.T, opts ...redis.Option) *redis.Client {
	t.Helper()
	c, err := redis.NewClient(harness.Service(t, "DOCS_REDIS"), opts...)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.Close() })
	return c
}

// The first program, run against the server, prints what the page shows.
func TestFirstProgram(t *testing.T) {
	out := harness.RunAt(t, "first", "localhost:6379", harness.Service(t, "DOCS_REDIS"))
	want, err := os.ReadFile("first/output.txt")
	if err != nil {
		t.Fatal(err)
	}
	if got := "$ go run .\n" + out; got != string(want) {
		t.Errorf("got %q, the page shows %q", got, want)
	}
}

func TestConnect(t *testing.T) {
	if err := client(t).Set(ctx, "greeting", "hello", time.Minute); err != nil {
		t.Fatal(err)
	}
	got, err := ex.Connect(ctx, harness.Service(t, "DOCS_REDIS"))
	if got != "hello" || err != nil {
		t.Fatal(got, err)
	}
	c := client(t)
	if _, err := c.Get(ctx, "missing-key"); !errors.Is(err, redis.ErrNil) {
		t.Errorf("a missing key: %v", err)
	}
	if got, err := ex.Any(ctx, c); got != "any command" || err != nil {
		t.Error(got, err)
	}
}

// WithDB selects the database.
func TestWithDB(t *testing.T) {
	zero, one := client(t), client(t, redis.WithDB(1))
	if err := one.Set(ctx, "db-key", "x", time.Minute); err != nil {
		t.Fatal(err)
	}
	if _, err := zero.Get(ctx, "db-key"); !errors.Is(err, redis.ErrNil) {
		t.Errorf("database 0 has the key: %v", err)
	}
}

func TestPipeline(t *testing.T) {
	c := client(t)
	_, _ = c.Del(ctx, "hits", "page")
	n, page, err := ex.Pipeline(ctx, c)
	if n != 1 || page != "" || err != nil {
		t.Fatal(n, page, err)
	}
	if err := c.Set(ctx, "page", "home", time.Minute); err != nil {
		t.Fatal(err)
	}
	if n, page, err = ex.Pipeline(ctx, c); n != 2 || page != "home" || err != nil {
		t.Error(n, page, err)
	}
}

func TestWatch(t *testing.T) {
	c := client(t)
	if err := c.Set(ctx, "balance", 100, time.Minute); err != nil {
		t.Fatal(err)
	}
	if err := ex.Transfer(ctx, c, 30, func() {}); err != nil {
		t.Fatal(err)
	}
	if got, _ := c.Get(ctx, "balance"); got != "70" {
		t.Errorf("balance %q", got)
	}
	err := ex.Transfer(ctx, c, 30, func() { _ = c.Set(ctx, "balance", 5, time.Minute) })
	if !errors.Is(err, redis.ErrTxAborted) {
		t.Errorf("a change by another client: %v", err)
	}
	if got, _ := c.Get(ctx, "balance"); got != "5" {
		t.Errorf("balance after the abort %q", got)
	}
}

// TxPipeline applies its commands together at Exec.
func TestTxPipeline(t *testing.T) {
	c := client(t)
	_, _ = c.Del(ctx, "tx-a")
	tx, err := c.TxPipeline(ctx)
	if err != nil {
		t.Fatal(err)
	}
	tx.Set("tx-a", "1", time.Minute)
	if _, err := c.Get(ctx, "tx-a"); !errors.Is(err, redis.ErrNil) {
		t.Errorf("visible before Exec: %v", err)
	}
	if err := tx.Exec(ctx); err != nil {
		t.Fatal(err)
	}
	if got, _ := c.Get(ctx, "tx-a"); got != "1" {
		t.Errorf("%q", got)
	}
}

func TestSubscribe(t *testing.T) {
	c := client(t)
	got := make(chan string, 1)
	stop, err := ex.Listen(ctx, c, func(s string) { got <- s })
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = stop() }()
	for range 50 {
		if _, err := c.Publish(ctx, "news", "update"); err != nil {
			t.Fatal(err)
		}
		select {
		case s := <-got:
			if s != "update" {
				t.Error(s)
			}
			return
		case <-time.After(100 * time.Millisecond):
		}
	}
	t.Error("no message arrived")
}

// A deadline ends a command that blocks on the server.
func TestDeadline(t *testing.T) {
	c := client(t)
	short, cancel := context.WithTimeout(ctx, 300*time.Millisecond)
	defer cancel()
	start := time.Now()
	_, err := c.Do(short, "BLPOP", "empty-list", "5")
	if !errors.Is(err, context.DeadlineExceeded) || time.Since(start) > 2*time.Second {
		t.Errorf("%v after %v", err, time.Since(start))
	}
}

func TestNoTLS(t *testing.T) {
	if _, err := redis.NewClient("rediss://example.test:6379"); err == nil {
		t.Error("rediss:// was accepted")
	}
}

func TestCluster(t *testing.T) {
	c, err := ex.Cluster(strings.Split(harness.Service(t, "DOCS_REDIS_CLUSTER"), ",")[:1])
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = c.Close() }()
	for _, key := range []string{"a", "b", "c", "d", "e", "f", "g", "h"} { // spread over the slots
		if err := c.Set(ctx, key, key, time.Minute); err != nil {
			t.Fatal(key, err)
		}
		if got, err := c.Get(ctx, key); got != key || err != nil {
			t.Fatal(key, got, err)
		}
	}
}

func TestSentinel(t *testing.T) {
	c, err := ex.Sentinel([]string{harness.Service(t, "DOCS_REDIS_SENTINEL")})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = c.Close() }()
	if err := c.Set(ctx, "via-sentinel", "1", time.Minute); err != nil {
		t.Fatal(err)
	}
	if got, err := client(t).Get(ctx, "via-sentinel"); got != "1" || err != nil {
		t.Error(got, err)
	}
}

func TestFromAHandler(t *testing.T) {
	addr := harness.Service(t, "DOCS_REDIS")
	harness.EachEngine(t, func(t *testing.T, e celeris.EngineType) {
		_, _ = client(t).Del(ctx, "page-hits")
		a := harness.Start(t, celeris.Config{Engine: e}, func(s *celeris.Server) {
			stop, err := ex.Server(s, addr)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = stop() })
		})
		for _, want := range []string{"1", "2"} {
			if got := harness.Do(t, a, "GET", "/hits"); got.Body != want {
				t.Errorf("%d %q", got.Status, got.Body)
			}
		}
	})
}
