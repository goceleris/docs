package redisreplies_test

import (
	"context"
	"errors"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/goceleris/celeris"
	"github.com/goceleris/celeris/driver/redis"
	"github.com/goceleris/docs/examples/harness"
	ex "github.com/goceleris/docs/examples/redisreplies"
)

var ctx = context.Background()

func clients(t *testing.T) map[string]*redis.Client {
	t.Helper()
	out := map[string]*redis.Client{}
	for name, opts := range map[string][]redis.Option{"resp3": nil, "resp2": {redis.WithForceRESP2()}} {
		c, err := redis.NewClient(harness.Service(t, "DOCS_REDIS"), opts...)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = c.Close() })
		out[name] = c
	}
	return out
}

func do(t *testing.T, c *redis.Client, args ...any) {
	t.Helper()
	if _, err := c.Do(ctx, args...); err != nil {
		t.Fatal(args, err)
	}
}

func TestExamples(t *testing.T) {
	for name, c := range clients(t) {
		t.Run(name, func(t *testing.T) {
			do(t, c, "DEL", "docs:hash", "queue", "docs:a", "docs:missing", "docs:empty", "docs:text")
			do(t, c, "HSET", "docs:hash", "a", "1", "b", "2")
			do(t, c, "RPUSH", "queue", "one", "two")
			do(t, c, "SET", "docs:a", "A")
			do(t, c, "SET", "docs:empty", "")
			do(t, c, "SET", "docs:text", "x")
			if n, err := ex.Pairs(ctx, c, "docs:hash"); n != 2 || err != nil {
				t.Error("pairs", n, err)
			}
			if err := ex.Helpers(ctx, c); err != nil {
				t.Error(err)
			}
			got, err := ex.Names(ctx, c, "docs:a", "docs:missing", "docs:empty")
			if err != nil || !slices.Equal(got, []string{"A", ""}) {
				t.Errorf("names %q, %v", got, err)
			}
			// "MGet gives an empty string for a missing key, as for an empty value."
			all, err := c.MGet(ctx, "docs:a", "docs:missing", "docs:empty")
			if err != nil || !slices.Equal(all, []string{"A", "", ""}) {
				t.Errorf("MGet %q, %v", all, err)
			}
			if _, err := c.Get(ctx, "docs:missing"); !errors.Is(err, redis.ErrNil) {
				t.Error("Get of a missing key:", err)
			}
			// "A server error is a *RedisError, and the connection stays usable."
			if err := ex.Push(ctx, c, "docs:text"); err == nil || !strings.Contains(err.Error(), "is not a list") {
				t.Error("push:", err)
			}
			do(t, c, "PING")
		})
	}
}

// "DoSlice returns numbers as their text and a null element as an empty string.
// A nested reply is an error."
func TestDoSlice(t *testing.T) {
	both := clients(t)
	for name, c := range both {
		numbers, err := c.DoSlice(ctx, "EVAL", "return {1, 2}", 0)
		if err != nil || !slices.Equal(numbers, []string{"1", "2"}) {
			t.Error(name, numbers, err)
		}
		holes, err := c.DoSlice(ctx, "EVAL", "return {'a', false, 'b'}", 0)
		if err != nil || !slices.Equal(holes, []string{"a", "", "b"}) {
			t.Error(name, holes, err)
		}
		if got, err := c.DoSlice(ctx, "EVAL", "return {{1}}", 0); err == nil {
			t.Error(name, "a nested array read as", got)
		}
	}
	// ZPOPMIN with a count replies with pairs on RESP3 and a flat list on RESP2.
	for name, c := range both {
		do(t, c, "DEL", "docs:zset")
		do(t, c, "ZADD", "docs:zset", 1, "a", 2, "b")
		got, err := c.DoSlice(ctx, "ZPOPMIN", "docs:zset", 2)
		if name == "resp3" && err == nil {
			t.Error("resp3: pairs read as", got)
		}
		if name == "resp2" && !slices.Equal(got, []string{"a", "1", "b", "2"}) {
			t.Error("resp2:", got, err)
		}
	}
}

// The rows of the table of known limits, on every engine: which clients can
// write 4 MiB or more at once. 3 MiB always works.
func TestLargeWrites(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("the limit is the Linux event loop's")
	}
	addr := harness.Service(t, "DOCS_REDIS")
	open := func(t *testing.T, opts ...redis.Option) *redis.Client {
		t.Helper()
		c, err := redis.NewClient(addr, opts...)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = c.Close() })
		return c
	}
	write := func(t *testing.T, c *redis.Client, size int) bool {
		t.Helper()
		ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
		defer cancel()
		err := c.Set(ctx, "docs:big", strings.Repeat("x", size), time.Minute)
		if err != nil && !strings.Contains(err.Error(), "write queue full") {
			t.Fatal(err)
		}
		return err == nil
	}
	if !write(t, open(t), 3<<20) || write(t, open(t), 4<<20) {
		t.Error("without WithEngine: want 3 MiB to work and 4 MiB to fail")
	}
	harness.EachEngine(t, func(t *testing.T, engine celeris.EngineType) {
		for _, marked := range []string{"none", "Async", "UsesDriver", "AsyncHandlers"} {
			for _, started := range []bool{false, true} {
				cfg := celeris.Config{Engine: engine, AsyncHandlers: marked == "AsyncHandlers"}
				var s *celeris.Server
				var client *redis.Client
				register := func(x *celeris.Server) {
					s = x
					route := x.GET("/", func(c *celeris.Context) error { return nil })
					switch marked {
					case "Async":
						route.Async()
					case "UsesDriver":
						route.UsesDriver()
					}
					if !started {
						client = open(t, redis.WithEngine(x))
					}
				}
				harness.Start(t, cfg, register)
				if started {
					client = open(t, redis.WithEngine(s))
				}
				// The write comes after Start either way: what differs is
				// when the client was opened.
				works := write(t, client, 5<<20)
				want := marked != "none" || started && engine != celeris.Std
				if works != want {
					t.Errorf("route %s, opened after start %v: write worked = %v, the page says %v", marked, started, works, want)
				}
			}
		}
	})
}

// "The Str of a verbatim string keeps its format prefix, and DoString removes it."
func TestVerbatim(t *testing.T) {
	c := clients(t)["resp3"]
	script := "redis.setresp(3); return {verbatim_string={format='txt', string='hello'}}"
	v, err := c.Do(ctx, "EVAL", script, 0)
	if err != nil || v.Type != redis.TyVerbatim || string(v.Str) != "txt:hello" {
		t.Fatalf("%+v, %v", v, err)
	}
	if s, err := c.DoString(ctx, "EVAL", script, 0); s != "hello" || err != nil {
		t.Error(s, err)
	}
}
