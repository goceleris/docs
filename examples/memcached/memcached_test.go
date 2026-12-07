package mcexamples_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/goceleris/celeris"
	"github.com/goceleris/celeris/driver/memcached"
	"github.com/goceleris/docs/examples/harness"
	ex "github.com/goceleris/docs/examples/memcached"
)

var ctx = context.Background()

func client(t *testing.T, name string, opts ...memcached.Option) *memcached.Client {
	t.Helper()
	c, err := memcached.NewClient(harness.Service(t, name), opts...)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.Close() })
	return c
}

// The first program, run against the server, prints what the page shows.
func TestFirstProgram(t *testing.T) {
	out := harness.RunAt(t, "first", "localhost:11211", harness.Service(t, "DOCS_MEMCACHED"))
	want, err := os.ReadFile("first/output.txt")
	if err != nil {
		t.Fatal(err)
	}
	if got := "$ go run .\n" + out; got != string(want) {
		t.Errorf("got %q, the page shows %q", got, want)
	}
}

// "On the binary protocol too, Add reports an existing key as ErrNotStored."
func TestBinaryAdd(t *testing.T) {
	c := client(t, "DOCS_MEMCACHED", memcached.WithProtocol(memcached.ProtocolBinary))
	_ = c.Delete(ctx, "bin-lock")
	if err := c.Add(ctx, "bin-lock", "v", time.Minute); err != nil {
		t.Fatal(err)
	}
	if err := c.Add(ctx, "bin-lock", "v", time.Minute); !errors.Is(err, memcached.ErrNotStored) {
		t.Errorf("%v", err)
	}
}

// The binary protocol serves the same calls.
func TestBinaryProtocol(t *testing.T) {
	c := client(t, "DOCS_MEMCACHED", memcached.WithProtocol(memcached.ProtocolBinary))
	if err := c.Set(ctx, "bin", "v", time.Minute); err != nil {
		t.Fatal(err)
	}
	if got, err := c.Get(ctx, "bin"); got != "v" || err != nil {
		t.Error(got, err)
	}
}

func TestAdd(t *testing.T) {
	c := client(t, "DOCS_MEMCACHED")
	_ = c.Delete(ctx, "lock")
	first, err1 := ex.Claim(ctx, c, "lock")
	second, err2 := ex.Claim(ctx, c, "lock")
	if !first || second || err1 != nil || err2 != nil {
		t.Error(first, second, err1, err2)
	}
}

// Twenty clients add a tag at once and none is lost.
func TestCAS(t *testing.T) {
	c := client(t, "DOCS_MEMCACHED")
	if err := c.Set(ctx, "tags", "new", time.Minute); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for i := range 20 {
		wg.Go(func() {
			if err := ex.AddTag(ctx, c, "tags", fmt.Sprint("t", i)); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	got, _ := c.Get(ctx, "tags")
	if n := len(strings.Split(got, ",")); n != 21 {
		t.Errorf("%d tags: %q", n, got)
	}
}

// "A cluster client has every method of the table."
var _ interface {
	Get(context.Context, string) (string, error)
	GetMulti(context.Context, ...string) (map[string]string, error)
	Gets(context.Context, string) (memcached.CASItem, error)
	Set(context.Context, string, any, time.Duration) error
	Add(context.Context, string, any, time.Duration) error
	Replace(context.Context, string, any, time.Duration) error
	CAS(context.Context, string, any, uint64, time.Duration) (bool, error)
	Append(context.Context, string, string) error
	Incr(context.Context, string, uint64) (uint64, error)
	Delete(context.Context, string) error
	Touch(context.Context, string, time.Duration) error
	Flush(context.Context) error
	Ping(context.Context) error
} = (*memcached.ClusterClient)(nil)

func TestFromAHandler(t *testing.T) {
	addr := harness.Service(t, "DOCS_MEMCACHED")
	harness.EachEngine(t, func(t *testing.T, e celeris.EngineType) {
		c := client(t, "DOCS_MEMCACHED")
		_ = c.Delete(ctx, "greeting")
		a := harness.Start(t, celeris.Config{Engine: e}, func(s *celeris.Server) {
			stop, err := ex.Server(s, addr)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = stop() })
		})
		if got := harness.Do(t, a, "GET", "/greeting"); got.Status != 404 {
			t.Errorf("before it is cached: %d %q", got.Status, got.Body)
		}
		if err := c.Set(ctx, "greeting", "hi", time.Minute); err != nil {
			t.Fatal(err)
		}
		if got := harness.Do(t, a, "GET", "/greeting"); got.Body != "hi" {
			t.Errorf("%d %q", got.Status, got.Body)
		}
	})
}

// "Incr on a key that does not exist is a miss", and values of several types
// are stored as text.
func TestValuesAndIncr(t *testing.T) {
	c := client(t, "DOCS_MEMCACHED")
	_ = c.Delete(ctx, "absent")
	if _, err := c.Incr(ctx, "absent", 1); !errors.Is(err, memcached.ErrCacheMiss) {
		t.Errorf("Incr on a missing key: %v", err)
	}
	for _, value := range []any{"text", []byte("bytes"), 42, 1.5, true} {
		if err := c.Set(ctx, "typed", value, time.Minute); err != nil {
			t.Errorf("%T: %v", value, err)
		}
	}
	if err := c.Set(ctx, "typed", 42, time.Minute); err != nil {
		t.Fatal(err)
	}
	if got, _ := c.Get(ctx, "typed"); got != "42" {
		t.Errorf("a number comes back as %q", got)
	}
	if err := c.Set(ctx, "typed", true, time.Minute); err != nil {
		t.Fatal(err)
	}
	if got, _ := c.Get(ctx, "typed"); got != "1" {
		t.Errorf("a bool is stored as %q", got)
	}
}

// "A time to live of 0 means the value does not expire."
func TestZeroTTL(t *testing.T) {
	c := client(t, "DOCS_MEMCACHED")
	if err := c.Set(ctx, "forever", "v", 0); err != nil {
		t.Fatal(err)
	}
	if err := c.Set(ctx, "brief", "v", time.Second); err != nil {
		t.Fatal(err)
	}
	time.Sleep(2100 * time.Millisecond)
	if got, err := c.Get(ctx, "forever"); got != "v" || err != nil {
		t.Errorf("%q %v", got, err)
	}
	if _, err := c.Get(ctx, "brief"); !errors.Is(err, memcached.ErrCacheMiss) {
		t.Errorf("after its time to live: %v", err)
	}
}

// What the method table says of each call.
func TestMethods(t *testing.T) {
	c := client(t, "DOCS_MEMCACHED")
	set := func(key, value string) {
		if err := c.Set(ctx, key, value, time.Minute); err != nil {
			t.Fatal(err)
		}
	}
	_ = c.Delete(ctx, "m-gone")
	set("m-a", "1")
	got, err := c.GetMulti(ctx, "m-a", "m-gone")
	if err != nil || len(got) != 1 || got["m-a"] != "1" {
		t.Errorf("GetMulti: %v %v", got, err)
	}
	if err := c.Replace(ctx, "m-gone", "x", time.Minute); !errors.Is(err, memcached.ErrNotStored) {
		t.Errorf("Replace of a missing key: %v", err)
	}
	item, err := c.Gets(ctx, "m-a")
	if err != nil {
		t.Fatal(err)
	}
	set("m-a", "2")
	if ok, err := c.CAS(ctx, "m-a", "3", item.CAS, time.Minute); ok || !errors.Is(err, memcached.ErrCASConflict) {
		t.Errorf("CAS with an old token: %t %v", ok, err)
	}
	if ok, err := c.CAS(ctx, "m-gone", "3", item.CAS, time.Minute); ok || !errors.Is(err, memcached.ErrCacheMiss) {
		t.Errorf("CAS of a missing key: %t %v", ok, err)
	}
	if item, err = c.Gets(ctx, "m-a"); err != nil {
		t.Fatal(err)
	}
	if ok, err := c.CAS(ctx, "m-a", "3", item.CAS, time.Minute); !ok || err != nil {
		t.Errorf("CAS: %t %v", ok, err)
	}
	if err := c.Append(ctx, "m-a", "9"); err != nil {
		t.Fatal(err)
	}
	if err := c.Prepend(ctx, "m-a", "8"); err != nil {
		t.Fatal(err)
	}
	if v, _ := c.Get(ctx, "m-a"); v != "839" {
		t.Errorf("Append and Prepend: %q", v)
	}
	set("m-n", "1")
	if n, err := c.Decr(ctx, "m-n", 5); n != 0 || err != nil {
		t.Errorf("Decr below zero: %d %v", n, err)
	}
	if err := c.Delete(ctx, "m-gone"); !errors.Is(err, memcached.ErrCacheMiss) {
		t.Errorf("Delete of a missing key: %v", err)
	}
	if v, err := c.Version(ctx); v == "" || err != nil {
		t.Errorf("Version: %q %v", v, err)
	}
}

// Keys are spread over the servers of a cluster client.
func TestCluster(t *testing.T) {
	a, b := harness.Service(t, "DOCS_MEMCACHED"), harness.Service(t, "DOCS_MEMCACHED2")
	cluster, err := ex.Cluster([]string{a, b})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = cluster.Close() }()
	one, two := client(t, "DOCS_MEMCACHED"), client(t, "DOCS_MEMCACHED2")
	on := [2]int{}
	for i := range 40 {
		key := fmt.Sprintf("spread-%d", i)
		if err := cluster.Set(ctx, key, "v", time.Minute); err != nil {
			t.Fatal(err)
		}
		if _, err := one.Get(ctx, key); err == nil {
			on[0]++
		}
		if _, err := two.Get(ctx, key); err == nil {
			on[1]++
		}
	}
	if on[0] == 0 || on[1] == 0 || on[0]+on[1] != 40 {
		t.Errorf("keys per server: %v", on)
	}
}
