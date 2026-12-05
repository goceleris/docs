package mcexamples_test

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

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

func TestConnect(t *testing.T) {
	got, err := ex.Connect(ctx, harness.Service(t, "DOCS_MEMCACHED"))
	if got != "hello" || err != nil {
		t.Fatal(got, err)
	}
	c := client(t, "DOCS_MEMCACHED")
	if _, err := c.Get(ctx, "missing-key"); !errors.Is(err, memcached.ErrCacheMiss) {
		t.Errorf("%v", err)
	}
}

// "On the binary protocol Add reports an existing key as ErrCASConflict."
func TestBinaryAdd(t *testing.T) {
	c := client(t, "DOCS_MEMCACHED", memcached.WithProtocol(memcached.ProtocolBinary))
	_ = c.Delete(ctx, "bin-lock")
	if err := c.Add(ctx, "bin-lock", "v", time.Minute); err != nil {
		t.Fatal(err)
	}
	if err := c.Add(ctx, "bin-lock", "v", time.Minute); !errors.Is(err, memcached.ErrCASConflict) {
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
	first, err1 := ex.Add(ctx, c, "lock")
	second, err2 := ex.Add(ctx, c, "lock")
	if !first || second || err1 != nil || err2 != nil {
		t.Error(first, second, err1, err2)
	}
}

func TestCAS(t *testing.T) {
	c := client(t, "DOCS_MEMCACHED")
	if err := c.Set(ctx, "n", "1", time.Minute); err != nil {
		t.Fatal(err)
	}
	ok, err := ex.Bump(ctx, c, "n", func() {})
	if !ok || err != nil {
		t.Fatal(ok, err)
	}
	ok, err = ex.Bump(ctx, c, "n", func() { _ = c.Set(ctx, "n", "50", time.Minute) })
	if ok || err != nil {
		t.Errorf("after a change by another client: %t %v", ok, err)
	}
	if got, _ := c.Get(ctx, "n"); got != "50" {
		t.Errorf("%q", got)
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
