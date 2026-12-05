---
title: Memcached
description: Store and read values in memcached, update them safely and spread keys over several servers.
group: Data & Integration
order: 4
---

`driver/memcached` is Celeris's memcached client, in beta. Its API is stable, and a minor release may fix how a call behaves.

## A first program

Start a server on your machine:

```sh
docker run --rm -p 11211:11211 memcached:1.6
```

Save this as `main.go` in a module that requires Celeris:

```go file=memcached/first/main.go region=program
```

Run it:

```text file=memcached/first/output.txt
```

The address is `host:port`. A missing key is the error `memcached.ErrCacheMiss`.

## Limits

- There is no TLS and no authentication. Use memcached only on a network you trust.
- A value is stored as bytes. Strings, byte slices, numbers and booleans are accepted.

## Methods

<!-- table: client -->

| Method of `memcached.Client` | What it does |
|---|---|
| `Get(ctx context.Context, key string) (string, error)` | Returns a value as a string. |
| `GetBytes(ctx context.Context, key string) ([]byte, error)` | Returns a value as bytes. |
| `GetMulti(ctx context.Context, keys ...string) (map[string]string, error)` | Returns the values of several keys that exist. |
| `GetMultiBytes(ctx context.Context, keys ...string) (map[string][]byte, error)` | The same, as bytes. |
| `Gets(ctx context.Context, key string) (CASItem, error)` | Returns a value with its version, for `CAS`. |
| `Set(ctx context.Context, key string, value any, ttl time.Duration) error` | Stores a value. |
| `SetBytes(ctx context.Context, key string, value []byte, ttl time.Duration) error` | Stores bytes. |
| `Add(ctx context.Context, key string, value any, ttl time.Duration) error` | Stores a value if the key is free. |
| `AddBytes(ctx context.Context, key string, value []byte, ttl time.Duration) error` | The same, for bytes. |
| `Replace(ctx context.Context, key string, value any, ttl time.Duration) error` | Stores a value if the key exists. |
| `ReplaceBytes(ctx context.Context, key string, value []byte, ttl time.Duration) error` | The same, for bytes. |
| `CAS(ctx context.Context, key string, value any, casID uint64, ttl time.Duration) (bool, error)` | Stores a value if its version is unchanged. |
| `CASBytes(ctx context.Context, key string, value []byte, casID uint64, ttl time.Duration) (bool, error)` | The same, for bytes. |
| `Append(ctx context.Context, key, value string) error` | Adds text after a value. |
| `Prepend(ctx context.Context, key, value string) error` | Adds text before a value. |
| `Incr(ctx context.Context, key string, delta uint64) (uint64, error)` | Adds to a number and returns the result. |
| `Decr(ctx context.Context, key string, delta uint64) (uint64, error)` | Subtracts from a number and returns the result. |
| `Delete(ctx context.Context, key string) error` | Removes a key. |
| `Touch(ctx context.Context, key string, ttl time.Duration) error` | Sets a new time to live. |
| `Flush(ctx context.Context) error` | Removes every key on the server. |
| `FlushAfter(ctx context.Context, delay time.Duration) error` | Removes every key after a delay. |
| `Ping(ctx context.Context) error` | Checks that the server answers. |
| `Version(ctx context.Context) (string, error)` | Returns the server version. |
| `Stats(ctx context.Context) (map[string]string, error)` | Returns the server statistics. |
| `PoolStats() PoolStats` | Returns the state of the connection pool. |
| `Protocol() Protocol` | Returns the protocol in use. |
| `IdleConnWorkers() []int` | Returns the worker of each idle connection. |
| `Close() error` | Closes the client. |
<!-- end table -->

A time to live of `0` means the value does not expire. `Incr` and `Decr` need a key that exists, and report `ErrCacheMiss` otherwise.

> An error from a write does not prove that the write was not applied. If `Incr`, `Decr` or `Append` returns a connection error, do not repeat it blindly.

## Options

`NewClient` takes any of these:

<!-- table: options -->

| Option | Default | What it does |
|---|---|---|
| `WithProtocol(p Protocol) Option` | the text protocol | Chooses the text or the binary protocol. |
| `WithMaxOpen(n int) Option` | 4 per CPU | Limits the open connections. |
| `WithMaxIdlePerWorker(n int) Option` | a share of the open limit | Limits the idle connections kept for each CPU. |
| `WithTimeout(d time.Duration) Option` | `3s` | Limits each operation. |
| `WithDialTimeout(d time.Duration) Option` | `5s` | Limits the time to connect. |
| `WithMaxLifetime(d time.Duration) Option` | `30m` | Replaces a connection after this long. |
| `WithMaxIdleTime(d time.Duration) Option` | `5m` | Closes a connection idle for this long. |
| `WithHealthCheckInterval(d time.Duration) Option` | `30s` | Sets how often idle connections are checked. |
| `WithEngine(sp ServerProvider) Option` | none | Shares the event loops of a Celeris server. |
<!-- end table -->

## Storing only once

`Add` stores a value only if the key is free:

```go file=memcached/memcached.go region=add
```

With `ProtocolBinary`, `Add` on a key that exists returns `memcached.ErrCASConflict` instead of `ErrNotStored`.

## Updating safely

Two clients that read a number, add one and write it back can lose an update. `Gets` returns the value with its version. `CAS` stores only while that version is current, and returns `true` when it stored:

```go file=memcached/memcached.go region=cas
```

## Several servers

A cluster client takes the addresses of the servers:

```go file=memcached/memcached.go region=cluster
```

A cluster client has the same methods. It places each key on one server, and the list of servers is fixed. Its configuration:

<!-- table: cluster -->

| `memcached.ClusterConfig` field | Type | What it sets |
|---|---|---|
| `Addrs` | `[]string` | The servers. |
| `Weights` | `[]uint32` | The share of keys for each server. |
| `Protocol` | `Protocol` | The text or the binary protocol. |
| `MaxOpen` | `int` | The connection limit for each server. |
| `Timeout` | `time.Duration` | The limit of each operation. |
| `DialTimeout` | `time.Duration` | The time to connect. |
| `Engine` | `ServerProvider` | The Celeris server whose event loops to share. |
| `FailureThreshold` | `uint32` | The failures after which a server is left out. |
| `HealthProbeInterval` | `time.Duration` | How often a left-out server is tried again. |
| `MaxFailoverHops` | `int` | How many other servers are tried for a key. |
<!-- end table -->

## From a handler

A call waits for the network, so mark its route `UsesDriver`. `WithEngine` lets the client share the server's event loops. Open it after you register the routes, because the client looks at them when it opens:

```go file=memcached/memcached.go region=server
```

[Memcached behavior](/docs/memcached-behavior) covers expiry times, key rules and value sizes.
