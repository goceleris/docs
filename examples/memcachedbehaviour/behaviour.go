// Package mcbehaviour holds the example of the memcached behaviour page.
package mcbehaviour

import (
	"context"
	"errors"
	"time"

	"github.com/goceleris/celeris/driver/memcached"
)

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

// Count is count, for the tests.
var Count = count
