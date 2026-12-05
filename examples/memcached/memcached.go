// Package mcexamples holds the examples of the memcached page.
package mcexamples

import (
	"context"
	"errors"
	"strconv"
	"time"

	"github.com/goceleris/celeris/driver/memcached"
)

// Connect opens a client, stores a value and reads it.
func Connect(ctx context.Context, addr string) (string, error) {
	// docs:start connect
	client, err := memcached.NewClient(addr, memcached.WithMaxOpen(16))
	if err != nil {
		return "", err
	}
	defer client.Close()

	if err := client.Set(ctx, "greeting", "hello", time.Minute); err != nil {
		return "", err
	}
	value, err := client.Get(ctx, "greeting")
	if errors.Is(err, memcached.ErrCacheMiss) {
		return "", nil // no such key
	}
	return value, err
	// docs:end connect
}

// Add stores a value only if the key is free.
func Add(ctx context.Context, client *memcached.Client, key string) (bool, error) {
	// docs:start add
	err := client.Add(ctx, key, "first", time.Minute)
	if errors.Is(err, memcached.ErrNotStored) {
		return false, nil // another client got there
	}
	return err == nil, err
	// docs:end add
}

// Bump changes a value only if nobody else did since it was read.
func Bump(ctx context.Context, client *memcached.Client, key string, between func()) (bool, error) {
	// docs:start cas
	item, err := client.Gets(ctx, key)
	if err != nil {
		return false, err
	}
	n, err := strconv.Atoi(string(item.Value))
	if err != nil {
		return false, err
	}
	between()
	ok, err := client.CAS(ctx, key, n+1, item.CAS, time.Minute)
	if errors.Is(err, memcached.ErrCASConflict) {
		return false, nil // someone else changed it: read again
	}
	return ok, err
	// docs:end cas
}

// Cluster spreads keys over several servers.
func Cluster(addrs []string) (*memcached.ClusterClient, error) {
	// docs:start cluster
	return memcached.NewClusterClient(memcached.ClusterConfig{Addrs: addrs})
	// docs:end cluster
}
