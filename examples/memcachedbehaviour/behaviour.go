// Package mcbehaviour holds the example of the memcached behaviour page.
package mcbehaviour

import (
	"context"
	"errors"
	"time"

	"github.com/goceleris/celeris/driver/memcached"
)

// docs:start get

// lookup tells a miss apart from a failure.
func lookup(
	ctx context.Context, client *memcached.Client, key string,
) (value string, found bool, err error) {
	value, err = client.Get(ctx, key)
	if errors.Is(err, memcached.ErrCacheMiss) {
		return "", false, nil
	}
	return value, err == nil, err
}

// docs:end get

// docs:start deadline

// quick gives the cache 50 ms, and does without it after that.
func quick(
	ctx context.Context, client *memcached.Client, key string,
) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 50*time.Millisecond)
	defer cancel()
	value, err := client.Get(ctx, key)
	if errors.Is(err, context.DeadlineExceeded) {
		return "", nil
	}
	return value, err
}

// docs:end deadline

// docs:start count

// count adds one to a counter, creating it if it is not there.
func count(
	ctx context.Context, client *memcached.Client, key string,
) (uint64, error) {
	n, err := client.Incr(ctx, key, 1)
	if !errors.Is(err, memcached.ErrCacheMiss) {
		return n, err // counted, or a real error
	}
	err = client.Add(ctx, key, 1, time.Hour)
	if errors.Is(err, memcached.ErrNotStored) {
		return client.Incr(ctx, key, 1) // another client created it first
	}
	return 1, err
}

// docs:end count

// The functions above, for the tests.
var (
	Lookup = lookup
	Count  = count
	Quick  = quick
)
