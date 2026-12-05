package mcbehaviour_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/goceleris/celeris/driver/memcached"
	"github.com/goceleris/docs/examples/harness"
	ex "github.com/goceleris/docs/examples/memcachedbehaviour"
)

var ctx = context.Background()

func client(t *testing.T, opts ...memcached.Option) *memcached.Client {
	t.Helper()
	c, err := memcached.NewClient(harness.Service(t, "DOCS_MEMCACHED"), opts...)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.Close() })
	return c
}

func TestCount(t *testing.T) {
	c := client(t)
	_ = c.Delete(ctx, "docs:count")
	for want := uint64(1); want <= 3; want++ {
		if n, err := ex.Count(ctx, c, "docs:count"); n != want || err != nil {
			t.Fatal(n, err)
		}
	}
}

// "On the binary protocol, Add of an existing key is ErrCASConflict and Replace
// of a missing key is ErrCacheMiss."
func TestBinaryStoreErrors(t *testing.T) {
	for name, tc := range map[string]struct {
		opts         []memcached.Option
		add, replace error
	}{
		"text":   {nil, memcached.ErrNotStored, memcached.ErrNotStored},
		"binary": {[]memcached.Option{memcached.WithProtocol(memcached.ProtocolBinary)}, memcached.ErrCASConflict, memcached.ErrCacheMiss},
	} {
		c := client(t, tc.opts...)
		key := "docs:store:" + name
		_ = c.Delete(ctx, key)
		if err := c.Replace(ctx, key, "v", time.Minute); !errors.Is(err, tc.replace) {
			t.Errorf("%s Replace of a missing key: %v", name, err)
		}
		if err := c.Add(ctx, key, "v", time.Minute); err != nil {
			t.Fatal(err)
		}
		if err := c.Add(ctx, key, "v", time.Minute); !errors.Is(err, tc.add) {
			t.Errorf("%s Add of an existing key: %v", name, err)
		}
	}
}
