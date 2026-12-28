// Package datastores holds the examples of the data stores page.
package datastores

// docs:start imports

import (
	"context"

	"github.com/goceleris/celeris"
	"github.com/goceleris/celeris/driver/redis"
	"github.com/goceleris/celeris/middleware/ratelimit"
	limitstore "github.com/goceleris/celeris/middleware/ratelimit/redisstore"
	"github.com/goceleris/celeris/middleware/session"
	sessionstore "github.com/goceleris/celeris/middleware/session/redisstore"
	"github.com/goceleris/celeris/middleware/store"
)

// docs:end imports

// docs:start shared

func shared(
	ctx context.Context, s *celeris.Server, client *redis.Client,
) error {
	limits, err := limitstore.New(ctx, client, limitstore.Options{
		RPS:   10,
		Burst: 20,
	})
	if err != nil {
		return err
	}
	s.Use(ratelimit.New(ratelimit.Config{Store: limits}))
	s.Use(session.New(session.Config{Store: sessionstore.New(client)}))
	return nil
}

// docs:end shared

// docs:start prefixed

func oneMemoryStore() (sessions, other store.KV) {
	kv := store.NewMemoryKV()
	return store.Prefixed(kv, "sess:"), store.Prefixed(kv, "other:")
}

// docs:end prefixed

// The functions above, for the tests.
var (
	Shared         = shared
	OneMemoryStore = oneMemoryStore
)
