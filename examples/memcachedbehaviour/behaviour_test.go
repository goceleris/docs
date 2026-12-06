package mcbehaviour_test

import (
	"context"
	"errors"
	"net"
	"strings"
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

func protocols() map[string][]memcached.Option {
	return map[string][]memcached.Option{
		"text":   nil,
		"binary": {memcached.WithProtocol(memcached.ProtocolBinary)},
	}
}

func TestLookup(t *testing.T) {
	c := client(t)
	_ = c.Delete(ctx, "docs:lookup")
	if v, found, err := ex.Lookup(ctx, c, "docs:lookup"); v != "" || found || err != nil {
		t.Error(v, found, err)
	}
	if err := c.Set(ctx, "docs:lookup", true, time.Minute); err != nil {
		t.Fatal(err)
	}
	// "Get returns a string and GetBytes a []byte, so true reads back as "1"."
	if v, found, err := ex.Lookup(ctx, c, "docs:lookup"); v != "1" || !found || err != nil {
		t.Error(v, found, err)
	}
	if v, err := c.GetBytes(ctx, "docs:lookup"); string(v) != "1" || err != nil {
		t.Error(v, err)
	}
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

// "The server's refusals are a *MemcachedError: a value over the item limit,
// and Incr on a value that is not a number."
func TestServerErrors(t *testing.T) {
	for name, opts := range protocols() {
		c := client(t, opts...)
		var refused *memcached.MemcachedError
		err := c.Set(ctx, "docs:big", strings.Repeat("x", 2<<20), time.Minute)
		if !errors.As(err, &refused) {
			t.Errorf("%s, 2 MiB: %v", name, err)
		} else if refused.Msg == "" || name == "text" && refused.Kind == "" || name == "binary" && refused.Status == 0 {
			t.Errorf("%s: %+v", name, *refused)
		}
		if err := c.Set(ctx, "docs:word", "word", time.Minute); err != nil {
			t.Fatal(name, "the call after a refusal:", err)
		}
		if _, err := c.Incr(ctx, "docs:word", 1); !errors.As(err, &refused) {
			t.Errorf("%s, Incr on a word: %v", name, err)
		}
	}
}

// "Set takes strings, byte slices, numbers and booleans", "false as 0",
// "an item this client stores has Flags 0".
func TestStoredForms(t *testing.T) {
	for name, opts := range protocols() {
		c := client(t, opts...)
		for want, v := range map[string]any{"s": "s", "b": []byte("b"), "7": 7, "8": uint64(8), "1.5": 1.5, "1": true, "0": false} {
			if err := c.Set(ctx, "docs:form", v, time.Minute); err != nil {
				t.Fatal(name, v, err)
			}
			item, err := c.Gets(ctx, "docs:form")
			if err != nil || string(item.Value) != want || item.Flags != 0 {
				t.Errorf("%s %v: %q flags %d, %v", name, v, item.Value, item.Flags, err)
			}
		}
		if err := c.Set(ctx, "docs:form", struct{}{}, time.Minute); err == nil {
			t.Error(name, "a struct was accepted")
		}
	}
}

// "A time to live of 0 or less means no expiry, a fraction of a second counts as
// one second, and more than 30 days works as written."
func TestExpiry(t *testing.T) {
	c := client(t)
	for key, ttl := range map[string]time.Duration{
		"docs:never": 0, "docs:negative": -time.Second, "docs:brief": time.Millisecond, "docs:long": 60 * 24 * time.Hour,
	} {
		if err := c.Set(ctx, key, "v", ttl); err != nil {
			t.Fatal(key, err)
		}
	}
	time.Sleep(2100 * time.Millisecond)
	got, err := c.GetMulti(ctx, "docs:never", "docs:negative", "docs:brief", "docs:long")
	if err != nil || len(got) != 3 || got["docs:brief"] != "" {
		t.Errorf("%v, %v", got, err)
	}
}

// silent is a server that accepts connections and never answers.
func silent(t *testing.T) string {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = l.Close() })
	go func() {
		for {
			conn, err := l.Accept()
			if err != nil {
				return
			}
			t.Cleanup(func() { _ = conn.Close() })
		}
	}()
	return l.Addr().String()
}

// "A call that outlives WithTimeout or its context's deadline returns an error
// that matches context.DeadlineExceeded, and a canceled one context.Canceled."
func TestTimeouts(t *testing.T) {
	addr := silent(t)
	c, err := memcached.NewClient(addr, memcached.WithTimeout(200*time.Millisecond))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.Close() })
	if _, err := c.Get(ctx, "k"); !errors.Is(err, context.DeadlineExceeded) {
		t.Error("WithTimeout:", err)
	}
	for name, opts := range protocols() {
		c, err := memcached.NewClient(addr, opts...)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = c.Close() })
		if v, err := ex.Quick(ctx, c, "k"); v != "" || err != nil {
			t.Error(name, "deadline:", v, err)
		}
		canceled, cancel := context.WithCancel(ctx)
		time.AfterFunc(50*time.Millisecond, cancel)
		if _, err := c.Get(canceled, "k"); !errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			t.Error(name, "cancel:", err)
		}
	}
}
