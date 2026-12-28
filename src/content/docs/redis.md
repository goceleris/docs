---
title: Redis
description: Connect to Redis, run commands, pipelines and transactions, and use Cluster or Sentinel.
group: Data & Integration
order: 2
---

This is Celeris's Redis client.

`driver/redis` {{beta}}

## A first program

Start a server on your machine:

```sh
docker run --rm -p 6379:6379 redis:7
```

Create a module and add Celeris to it:

```sh
mkdir hello && cd hello
go mod init hello
go get github.com/goceleris/celeris@latest
```

Save this as `main.go`. It stores a value, reads it back and reads a key that is not there:

```go file=redis/first/main.go region=program
```

`go run .` prints the value, then the error for a missing key:

```text file=redis/first/output.txt
```

## Encryption

> There is no TLS: a `rediss://` address is refused. Commands, values and the password cross the network in the clear, so use a private network or a proxy that adds TLS.

## Connecting

A missing key is the error `redis.ErrNil`:

```go file=redis/redis.go region=connect
```

A context deadline ends a command that waits for the server, and one client serves any number of goroutines. Its signatures are in the [API reference](https://pkg.go.dev/github.com/goceleris/celeris/driver/redis).

A cancel ends any command on a client with a loop of its own, the default. On a client opened with `WithEngine`, it can end only the blocking ones, such as `BLPOP`, `XREAD` with `BLOCK` or `WAIT`. A deadline ends any command on both.

`NewClient` takes these options:

<!-- table: options -->

| Function | What it does |
|---|---|
| `WithPassword` | Authenticates with `AUTH`. |
| `WithUsername` | The ACL user for `AUTH`, on Redis 6 and later. |
| `WithDB` | The database number `SELECT` would pick. |
| `WithPoolSize` | Caps the command connections, which the pool never goes past: at the cap a call waits for one. |
| `WithMaxIdlePerWorker` | Caps the idle connections each I/O worker keeps ready. There is a worker per `GOMAXPROCS`. A negative value sets no cap per worker, and the total cap still holds. |
| `WithMaxLifetime` | Retires a connection that has reached this age. |
| `WithMaxIdleTime` | Closes a connection unused for this long. |
| `WithHealthCheckInterval` | How often idle connections are checked. 30s unless set, and 0 turns it off. |
| `WithDialTimeout` | Bounds the connect and the handshake, each. |
| `WithForceRESP2` | Skips `HELLO` and speaks RESP2. |
| `WithProto` | Asks for RESP2 or RESP3. RESP3 with fallback unless set. |
| `WithOnPush` | Receives RESP3 push frames, such as client-side caching invalidations. |
| `WithEngine` | Runs the client on a Celeris server's event loops. |
<!-- end table -->

## Commands

There are typed methods for strings, hashes, lists, sets, sorted sets, keys and scripts. [Redis replies](/docs/redis-replies) says what each returns. `Do` and its typed forms run any other command:

```go file=redis/redis.go region=do
```

A write that returns a connection error may have been applied. Before you repeat `Incr` or another command that must run once, read the value to see whether it changed.

## Pipelines

A pipeline sends its commands in one round trip:

```go file=redis/redis.go region=pipeline
```

`Exec` returns an error if a command failed, so check the one you care about. Values read from a pipeline are valid until `Release`.

## Transactions

`TxPipeline` queues commands that Redis applies together at `Exec`. `Watch` adds a condition: `Exec` fails with `redis.ErrTxAborted` if a watched key changed. A transaction holds its connection until `Exec` or `Discard`, so write `defer tx.Discard()`, which does nothing after `Exec`.

```go file=redis/redis.go region=watch
```

## Publish and subscribe

`Subscribe` returns a channel of the messages published to the names you give:

```go file=redis/redis.go region=subscribe
```

`Publish` sends a message to a channel. `PSubscribe` takes patterns.

## Cluster

Give a cluster client a few of the nodes, and it finds the rest:

```go file=redis/redis.go region=cluster
```

The client sends each command to the node that holds its key.

## Sentinel

The client asks the sentinels which node is the primary and connects to it:

```go file=redis/redis.go region=sentinel
```

## From a handler

A command waits for the network. `UsesDriver` marks the route so that its handler runs off the [event loop](/docs/routing#dispatch-mode-async-sync-usesdriver), where it may wait. `WithEngine` lets the client share those loops. Open it after you register the routes: it reads their settings once, as it opens.

```go file=redis/redis.go region=server
```

To keep sessions, rate limits or cached responses in Redis, see [stores](/docs/data-stores).
