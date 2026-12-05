// Package mcexamples holds the examples of the memcached page.
package mcexamples

import (
	"context"
	"errors"
	"strconv"
	"time"

	"github.com/goceleris/celeris"
	"github.com/goceleris/celeris/driver/memcached"
)

// Add stores a value only if the key is free.
func Add(ctx context.Context, client *memcached.Client, key string) (bool, error) {
	// docs:start add
	err := client.Add(ctx, key, "first", time.Minute)
	if errors.Is(err, memcached.ErrNotStored) {
		return false, nil // the key is taken
	}
	return err == nil, err
	// docs:end add
}

// docs:start cas

// increment adds one to a number, however many clients do it at once.
func increment(ctx context.Context, client *memcached.Client, key string) error {
	for {
		item, err := client.Gets(ctx, key) // the value and its version
		if err != nil {
			return err
		}
		n, err := strconv.Atoi(string(item.Value))
		if err != nil {
			return err
		}
		_, err = client.CAS(ctx, key, n+1, item.CAS, time.Minute)
		if errors.Is(err, memcached.ErrCASConflict) {
			continue // another client wrote first: read again
		}
		return err
	}
}

// docs:end cas

// Increment is increment, for the tests.
var Increment = increment

// Cluster spreads keys over several servers.
func Cluster(addrs []string) (*memcached.ClusterClient, error) {
	// docs:start cluster
	return memcached.NewClusterClient(memcached.ClusterConfig{
		Addrs:   addrs,
		Timeout: time.Second,
	})
	// docs:end cluster
}

// Server uses a client from a handler.
func Server(s *celeris.Server, addr string) (func() error, error) {
	// docs:start server
	var client *memcached.Client
	var err error
	s.GET("/greeting", func(c *celeris.Context) error {
		value, err := client.Get(c.Context(), "greeting")
		if errors.Is(err, memcached.ErrCacheMiss) {
			return celeris.NewHTTPError(404, "not cached")
		}
		if err != nil {
			return err
		}
		return c.String(200, "%s", value)
	}).UsesDriver() // waits for memcached: keep it off the event loop

	// Open after the routes are registered.
	client, err = memcached.NewClient(addr, memcached.WithEngine(s))
	// docs:end server
	if err != nil {
		return nil, err
	}
	return client.Close, nil
}
