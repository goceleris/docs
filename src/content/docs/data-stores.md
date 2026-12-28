---
title: Data stores
description: Where session, CSRF, rate limit, cache and idempotency middleware keep their state, and how servers share it.
group: Data & Integration
order: 1
---

Middleware that remembers something between requests keeps it in a store, in memory by default. Give several instances of a server one shared store, such as Redis, and they see the same sessions and the same limits.

## One store for several servers

This function gives the rate limit and the sessions a Redis store. The client is a `*redis.Client` from the [Redis driver](/docs/redis), and the examples import:

```go file=datastores/datastores.go region=imports
```

The stores of [`ratelimit/redisstore`](https://pkg.go.dev/github.com/goceleris/celeris/middleware/ratelimit/redisstore) and [`session/redisstore`](https://pkg.go.dev/github.com/goceleris/celeris/middleware/session/redisstore) share one client:

```go file=datastores/datastores.go region=shared
```

Two servers set up this way share one session and one limit. A client that sends four requests, two to each server, reads its count as 1, 2, 3 and 4.

## Which store each middleware takes

| Middleware | Setting | Stores |
|---|---|---|
| `session` | `Store` | In memory by default, or `session/redisstore`, `session/postgresstore` or `session/memcachedstore`. |
| `csrf` | `Storage` | None by default, or `csrf/redisstore`, `csrf/memcachedstore` or any `store.KV`. |
| `ratelimit` | `Store` | The built-in limiter by default, or `ratelimit/redisstore` or `ratelimit/memcachedstore`. |
| `cache` | `Store` | In memory by default, or any `store.KV`. |
| `idempotency` | `Store` | In memory by default, or a `store.KV` that also has `SetNX`. |
| `sse` | `BrokerConfig.ReplayStore` | None by default, or `NewKVReplayStore` over a `store.KV`. |

A Redis or memcached store needs the client of its driver, and a PostgreSQL store a `*postgres.Pool`. The driver pages say how to open them.

## One store for several middleware

[`store.Prefixed`](https://pkg.go.dev/github.com/goceleris/celeris/middleware/store#Prefixed) puts a prefix in front of every key, so that users of one store do not read each other's keys:

```go file=datastores/datastores.go region=prefixed
```

A key set through `sessions` is not found through `other`.

## Writing a store

A store is a `store.KV`, with three methods:

- `Get(ctx, key)` returns the value, or `store.ErrNotFound` for a key that is missing or expired. It never returns nil and nil.
- `Set(ctx, key, value, ttl)` stores a value, with no expiry when `ttl` is 0.
- `Delete(ctx, key)` returns nil when the key is gone, whether or not it was there.

The methods are called from many goroutines at once. A key and a value are lent for the call only, so a store that keeps one, as a map does, keeps a copy.

A store can do more, and the middleware use each extra method when it is there:

| Method | Used by | Without it |
|---|---|---|
| `GetAndDelete` | `csrf`, for single-use tokens | A `Get` and a `Delete`, which are not atomic. |
| `Scan` | `session`, to reset all sessions | Reset does nothing. |
| `DeletePrefix` | `cache`, to drop entries by prefix | Emulated with `Scan` and `Delete`. |
| `SetNX` | `idempotency`, for its lock | The store cannot serve `idempotency`. |
| `Increment` | `sse` replay, for event IDs across servers | Each process counts its own IDs. |
