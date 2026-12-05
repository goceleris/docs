// Package mcexamples holds the examples of the memcached page.
package mcexamples

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/goceleris/celeris"
	"github.com/goceleris/celeris/driver/memcached"
)

// docs:start add

// claim reports whether this process created the key.
func claim(
	ctx context.Context, client *memcached.Client, key string,
) (bool, error) {
	err := client.Add(ctx, key, "taken", time.Minute)
	if errors.Is(err, memcached.ErrNotStored) {
		return false, nil // the key already exists
	}
	return err == nil, err
}

// docs:end add

// docs:start cas

// addTag adds a tag to a comma-separated list, once, however many clients
// add tags at the same time.
func addTag(
	ctx context.Context, client *memcached.Client, key, tag string,
) error {
	for {
		item, err := client.Gets(ctx, key) // the value and its CAS token
		if err != nil {
			return err
		}
		tags := strings.Split(string(item.Value), ",")
		if slices.Contains(tags, tag) {
			return nil // nothing to change
		}
		list := strings.Join(append(tags, tag), ",")
		_, err = client.CAS(ctx, key, list, item.CAS, time.Hour)
		if errors.Is(err, memcached.ErrCASConflict) {
			continue // another client wrote first: read again
		}
		return err
	}
}

// docs:end cas

// Claim and AddTag are the functions above, for the tests.
var (
	Claim  = claim
	AddTag = addTag
)

// docs:start cluster

func connectCluster() (*memcached.ClusterClient, error) {
	return memcached.NewClusterClient(memcached.ClusterConfig{
		Addrs:   []string{"cache-1:11211", "cache-2:11211"},
		Timeout: time.Second,
	})
}

// docs:end cluster

// Cluster is connectCluster with the addresses the tests have.
func Cluster(addrs []string) (*memcached.ClusterClient, error) {
	_ = connectCluster
	return memcached.NewClusterClient(memcached.ClusterConfig{
		Addrs:   addrs,
		Timeout: time.Second,
	})
}

// docs:start server

func register(s *celeris.Server, addr string) (*memcached.Client, error) {
	var client *memcached.Client
	s.GET("/greeting", func(c *celeris.Context) error {
		value, err := client.Get(c.Context(), "greeting")
		if errors.Is(err, memcached.ErrCacheMiss) {
			return celeris.NewHTTPError(404, "not cached")
		}
		if err != nil {
			return err
		}
		return c.String(200, "%s", value)
	}).UsesDriver() // a call waits for the network: keep it off the event loop

	// Open the client after registering the routes.
	client, err := memcached.NewClient(addr, memcached.WithEngine(s))
	if err != nil {
		return nil, err
	}
	return client, nil
}

// docs:end server

// Server is register, for the tests.
func Server(s *celeris.Server, addr string) (func() error, error) {
	client, err := register(s, addr)
	if err != nil {
		return nil, err
	}
	return client.Close, nil
}
