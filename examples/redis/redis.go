// Package redisexamples holds the examples of the Redis page.
package redisexamples

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/goceleris/celeris"
	"github.com/goceleris/celeris/driver/redis"
)

// Connect opens a client and reads a key.
func Connect(ctx context.Context, addr string) (string, error) {
	// docs:start connect
	client, err := redis.NewClient(addr, redis.WithPoolSize(16))
	if err != nil {
		return "", err
	}
	defer client.Close()

	if err := client.Set(ctx, "greeting", "hello", time.Minute); err != nil {
		return "", err
	}
	value, err := client.Get(ctx, "greeting")
	if errors.Is(err, redis.ErrNil) {
		return "", nil // no such key
	}
	return value, err
	// docs:end connect
}

// Any runs a command that has no typed method.
func Any(ctx context.Context, client *redis.Client) (string, error) {
	// docs:start do
	return client.DoString(ctx, "ECHO", "any command")
	// docs:end do
}

// Pipeline sends several commands at once.
func Pipeline(ctx context.Context, client *redis.Client) (int64, string, error) {
	// docs:start pipeline
	p := client.Pipeline()
	defer p.Release()

	hits := p.Incr("hits")
	page := p.Get("page")
	if err := p.Exec(ctx); err != nil && !errors.Is(err, redis.ErrNil) {
		return 0, "", err
	}
	n, err := hits.Result()
	if err != nil {
		return 0, "", err
	}
	text, err := page.Result() // valid until Release: copy what you keep
	if errors.Is(err, redis.ErrNil) {
		return n, "", nil
	}
	return n, strings.Clone(text), err
	// docs:end pipeline
}

// Transfer moves a balance unless another client changes it first.
func Transfer(ctx context.Context, client *redis.Client, amount int, between func()) error {
	// docs:start watch
	return client.Watch(ctx, func(tx *redis.Tx) error {
		balance, err := client.Get(ctx, "balance")
		if err != nil {
			return err
		}
		n, err := strconv.Atoi(balance)
		if err != nil {
			return err
		}
		between()
		tx.Set("balance", n-amount, 0)
		return tx.Exec(ctx) // ErrTxAborted if balance changed
	}, "balance")
	// docs:end watch
}

// Listen receives published messages.
func Listen(ctx context.Context, client *redis.Client, handle func(string)) (func() error, error) {
	// docs:start subscribe
	sub, err := client.Subscribe(ctx, "news")
	if err != nil {
		return nil, err
	}
	go func() {
		for msg := range sub.Channel() {
			handle(msg.Payload)
		}
	}()
	// docs:end subscribe
	return sub.Close, nil
}

// Cluster connects to a Redis Cluster.
func Cluster(addrs []string) (*redis.ClusterClient, error) {
	// docs:start cluster
	return redis.NewClusterClient(redis.ClusterConfig{
		Addrs: addrs, // a few nodes: the rest are discovered
	})
	// docs:end cluster
}

// Sentinel connects to the primary the sentinels name.
func Sentinel(addrs []string) (*redis.SentinelClient, error) {
	// docs:start sentinel
	return redis.NewSentinelClient(redis.SentinelConfig{
		MasterName:    "primary",
		SentinelAddrs: addrs,
	})
	// docs:end sentinel
}

// Server uses a client from a handler.
func Server(s *celeris.Server, addr string) (func() error, error) {
	// docs:start server
	var client *redis.Client
	var err error
	s.GET("/hits", func(c *celeris.Context) error {
		n, err := client.Incr(c.Context(), "page-hits")
		if err != nil {
			return err
		}
		return c.String(200, "%d", n)
	}).UsesDriver() // waits for Redis: keep it off the event loop

	// Open after the routes are registered.
	client, err = redis.NewClient(addr, redis.WithEngine(s))
	// docs:end server
	return client.Close, err
}
