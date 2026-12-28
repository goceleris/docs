package redisexamples_test

import (
	"context"
	"errors"
	"runtime"
	"slices"
	"testing"
	"time"

	"github.com/goceleris/celeris"
	"github.com/goceleris/celeris/driver/redis"
	"github.com/goceleris/docs/examples/harness"
)

// A deadline ends any command with the context's error. A cancel with no deadline ends a
// blocking command in every mode. On the connections of a started server's engine it ends
// no other command, and a client with a loop of its own returns at the cancel for any.
func TestCancelEndsOnlyBlockingCommands(t *testing.T) {
	t.Run("own loop", func(t *testing.T) {
		cancelCases(t, client(t), false)
	})
	t.Run("started server", func(t *testing.T) {
		if runtime.GOOS != "linux" {
			t.Skip("the engines of a started server run on Linux")
		}
		var srv *celeris.Server
		harness.Start(t, celeris.Config{Engine: celeris.Epoll}, func(s *celeris.Server) {
			srv = s
			s.GET("/", func(c *celeris.Context) error { return c.NoContent(204) })
		})
		c, err := redis.NewClient(harness.Service(t, "DOCS_REDIS"), redis.WithEngine(srv))
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = c.Close() })
		cancelCases(t, c, true)
	})
}

// cancelCases runs the three cases on c. direct is true for a connection that is not on
// a loop of its own.
func cancelCases(t *testing.T, c *redis.Client, direct bool) {
	other := client(t)
	list, key := "behaviour:cancel:list", "behaviour:cancel:key"
	_, _ = c.Del(ctx, list, key)
	pause := func(d time.Duration) {
		t.Helper()
		if _, err := other.Do(ctx, "CLIENT", "PAUSE", d.Milliseconds(), "WRITE"); err != nil {
			t.Fatal("CLIENT PAUSE:", err)
		}
	}
	unpause := func() { _, _ = other.Do(context.WithoutCancel(ctx), "CLIENT", "UNPAUSE") }
	t.Cleanup(func() {
		unpause()
		_, _ = c.Del(context.WithoutCancel(ctx), list, key)
	})

	// (a) a blocking command under a cancel-only context ends with context.Canceled.
	cctx, cancel := context.WithCancel(ctx)
	stop := time.AfterFunc(200*time.Millisecond, cancel)
	start := time.Now()
	_, err := c.Do(cctx, "BLPOP", list, 0)
	blpop := time.Since(start)
	stop.Stop()
	cancel()
	t.Logf("PROBE cancel-blpop direct=%v duration=%v err=%v", direct, blpop, err)
	if !errors.Is(err, context.Canceled) || blpop > time.Second {
		t.Errorf("BLPOP under a cancel: %v after %v, want context.Canceled within 1s", err, blpop)
	}

	// (b) an ordinary command waiting for the server, under a cancel-only context. On a
	// direct connection it is not watched: with the server holding writes for 1.5 s, the
	// SET returns after the pause with no error. On a loop of its own it returns at the cancel.
	pause(1500 * time.Millisecond)
	cctx, cancel = context.WithCancel(ctx)
	stop = time.AfterFunc(200*time.Millisecond, cancel)
	start = time.Now()
	err = c.Set(cctx, key, "cancel", 0)
	set := time.Since(start)
	stop.Stop()
	cancel()
	t.Logf("PROBE cancel-set direct=%v duration=%v err=%v", direct, set, err)
	unpause()
	if direct && (err != nil || set < 1300*time.Millisecond) {
		t.Errorf("SET under a cancel during a pause: %v after %v, want nil after the pause (>= 1.3s)", err, set)
	}
	if !direct && (!errors.Is(err, context.Canceled) || set > time.Second) {
		t.Errorf("SET under a cancel during a pause: %v after %v, want context.Canceled within 1s", err, set)
	}

	// (c) the same SET under a context with a deadline ends at the deadline.
	pause(1500 * time.Millisecond)
	dctx, dcancel := context.WithTimeout(ctx, 200*time.Millisecond)
	start = time.Now()
	err = c.Set(dctx, key, "deadline", 0)
	dl := time.Since(start)
	dcancel()
	t.Logf("PROBE deadline-set direct=%v duration=%v err=%v", direct, dl, err)
	unpause()
	if !errors.Is(err, context.DeadlineExceeded) || dl > 800*time.Millisecond {
		t.Errorf("SET under a deadline during a pause: %v after %v, want context.DeadlineExceeded well under 1s", err, dl)
	}
	// The client still works: the conn the deadline ended was discarded.
	if err := c.Set(ctx, key, "after", 0); err != nil {
		t.Errorf("SET after the deadline: %v", err)
	}
}

// A transaction holds its connection until Exec or Discard.
func TestTxNeedsExecOrDiscard(t *testing.T) {
	c := client(t, redis.WithPoolSize(1))
	key := "behaviour:tx:key"
	_, _ = c.Del(ctx, key)
	t.Cleanup(func() { _, _ = c.Del(context.WithoutCancel(ctx), key) })

	// (a) Exec releases the connection; Discard after Exec is a no-op with no error.
	tx, err := c.TxPipeline(ctx)
	if err != nil {
		t.Fatal(err)
	}
	set := tx.Set(key, "v", 0)
	if err := tx.Exec(ctx); err != nil {
		t.Fatal("Exec:", err)
	}
	status, serr := set.Result()
	derr := tx.Discard()
	t.Logf("PROBE tx-exec set=%q set_err=%v discard_after_exec=%v", status, serr, derr)
	if serr != nil || derr != nil {
		t.Errorf("Set result err %v, Discard after Exec err %v, want nil, nil", serr, derr)
	}
	gctx, cancel := context.WithTimeout(ctx, 500*time.Millisecond)
	start := time.Now()
	got, err := c.Get(gctx, key)
	d := time.Since(start)
	cancel()
	t.Logf("PROBE tx-after-exec get=%q err=%v duration=%v", got, err, d)
	if got != "v" || err != nil {
		t.Errorf("GET after Exec on a one-connection client: %q, %v, want \"v\", nil", got, err)
	}

	// (b) a transaction neither executed nor discarded holds the only connection.
	tx, err = c.TxPipeline(ctx)
	if err != nil {
		t.Fatal(err)
	}
	tx.Set(key, "w", 0)
	gctx, cancel = context.WithTimeout(ctx, 500*time.Millisecond)
	start = time.Now()
	got, err = c.Get(gctx, key)
	d = time.Since(start)
	cancel()
	t.Logf("PROBE tx-abandoned get=%q err=%v is_deadline=%v duration=%v", got, err, errors.Is(err, context.DeadlineExceeded), d)
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("GET while a transaction holds the connection: %q, %v, want context.DeadlineExceeded", got, err)
	}
	derr = tx.Discard()
	gctx, cancel = context.WithTimeout(ctx, 2*time.Second)
	got, err = c.Get(gctx, key)
	cancel()
	t.Logf("PROBE tx-discarded discard=%v get=%q err=%v", derr, got, err)
	if derr != nil || got != "v" || err != nil {
		t.Errorf("after Discard: Discard err %v, GET %q, %v, want nil, \"v\", nil (the queued SET was never sent)", derr, got, err)
	}
}

// HMGet reads a field that does not exist as an empty string.
func TestHMGetMissingFieldIsEmptyString(t *testing.T) {
	c := client(t)
	key := "behaviour:hmget:hash"
	_, _ = c.Del(ctx, key)
	t.Cleanup(func() { _, _ = c.Del(context.WithoutCancel(ctx), key) })
	if _, err := c.HSet(ctx, key, "name", "ada"); err != nil {
		t.Fatal(err)
	}
	got, err := c.HMGet(ctx, key, "name", "nope")
	t.Logf("PROBE hmget values=%q len=%d err=%v", got, len(got), err)
	if err != nil || !slices.Equal(got, []string{"ada", ""}) {
		t.Errorf("HMGet: %q, %v, want [\"ada\" \"\"], nil", got, err)
	}
	// A missing key gives empty strings as well, not ErrNil.
	got, err = c.HMGet(ctx, key+":absent", "a", "b")
	t.Logf("PROBE hmget-missing-key values=%q err=%v", got, err)
	if err != nil || !slices.Equal(got, []string{"", ""}) {
		t.Errorf("HMGet on a missing key: %q, %v, want two empty strings, nil", got, err)
	}
}
