---
title: Redis
description: Connect to Redis, run commands, pipelines and transactions, and use Cluster or Sentinel.
group: Data & Integration
order: 2
---

`driver/redis` is Celeris's Redis client. It is in beta: its API is stable, and fixes to how it behaves may arrive in minor releases.

## Connecting

```go file=redis/redis.go region=connect
```

Import `github.com/goceleris/celeris/driver/redis`. A missing key is the error `redis.ErrNil`. A context deadline ends a command that waits for the server. Share one client between goroutines.

The options of `NewClient`:

<!-- table: options -->

| Function | What it does |
|---|---|
| `WithPassword(s string) Option` | Sets the password. |
| `WithUsername(s string) Option` | Sets the user name of a Redis ACL. |
| `WithDB(db int) Option` | Selects the database. |
| `WithPoolSize(n int) Option` | Limits the number of connections. |
| `WithMaxIdlePerWorker(n int) Option` | Limits the idle connections each worker keeps. |
| `WithMaxLifetime(d time.Duration) Option` | Replaces a connection after this long. |
| `WithMaxIdleTime(d time.Duration) Option` | Closes a connection idle for this long. |
| `WithHealthCheckInterval(d time.Duration) Option` | Sets how often idle connections are checked. 30s unless set, and 0 turns it off. |
| `WithDialTimeout(d time.Duration) Option` | Limits the connect and the handshake. |
| `WithReadTimeout(d time.Duration) Option` | Advisory read timeout. |
| `WithWriteTimeout(d time.Duration) Option` | Advisory write timeout. |
| `WithEngine(sp ServerProvider) Option` | Shares the event loops of a Celeris server. |
| `WithSocketBusyPoll(d time.Duration) Option` | Sets `SO_BUSY_POLL` on the connections, on Linux. |
| `WithForceRESP2() Option` | Uses the RESP2 protocol. |
| `WithProto(p int) Option` | Sets the preferred protocol, 2 or 3. |
| `WithOnPush(fn func(channel string, data []Value)) Option` | Receives the messages the server pushes. |
<!-- end table -->

TLS is not supported: a `rediss://` address is refused.

## Commands

There are typed methods for strings, hashes, lists, sets, sorted sets, keys and scripts. [Redis replies](/docs/redis-replies) says what each returns. `Do` and its typed forms run any other command:

```go file=redis/redis.go region=do
```

> An error from a write does not prove that the write was not applied. Do not retry `Incr` or another command that must run once because its connection failed.

## Pipelines

A pipeline sends its commands in one round trip:

```go file=redis/redis.go region=pipeline
```

`Exec` returns an error if a command failed, so check the one you care about. Values read from a pipeline are valid until `Release`.

## Transactions

`TxPipeline` queues commands that Redis applies together at `Exec`. `Watch` adds a condition: `Exec` fails with `redis.ErrTxAborted` if a watched key changed.

```go file=redis/redis.go region=watch
```

## Publish and subscribe

```go file=redis/redis.go region=subscribe
```

`Publish` sends a message to a channel. `PSubscribe` takes patterns.

## Cluster

```go file=redis/redis.go region=cluster
```

The client sends each command to the node that holds its key.

## Sentinel

The client asks the sentinels which node is the primary and connects to it:

```go file=redis/redis.go region=sentinel
```

## From a handler

A command waits for the network, so mark its route `UsesDriver`. `WithEngine` lets the client share the server's event loops. Open such a client after you register the routes:

```go file=redis/redis.go region=server
```

To keep sessions, rate limits or cached responses in Redis, see [stores](/docs/data-stores).
