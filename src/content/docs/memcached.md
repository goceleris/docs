---
title: Memcached
description: Store and read values in memcached, update them safely and spread keys over several servers.
group: Data & Integration
order: 4
---

`driver/memcached` is Celeris's memcached client. It is in beta: its API is stable, and fixes to how it behaves may arrive in minor releases.

## Connecting

```go file=memcached/memcached.go region=connect
```

Import `github.com/goceleris/celeris/driver/memcached`. A missing key is the error `memcached.ErrCacheMiss`.

The options of `NewClient`:

<!-- table: options -->

| Function | What it does |
|---|---|
| `WithProtocol(p Protocol) Option` | Chooses the text protocol, the default, or the binary one. |
| `WithMaxOpen(n int) Option` | Limits the open connections. |
| `WithMaxIdlePerWorker(n int) Option` | Limits the idle connections each worker keeps. |
| `WithTimeout(d time.Duration) Option` | Limits each operation. |
| `WithDialTimeout(d time.Duration) Option` | Limits the connect. |
| `WithMaxLifetime(d time.Duration) Option` | Replaces a connection after this long. |
| `WithMaxIdleTime(d time.Duration) Option` | Closes a connection idle for this long. |
| `WithHealthCheckInterval(d time.Duration) Option` | Sets how often idle connections are checked. |
| `WithEngine(sp ServerProvider) Option` | Shares the event loops of a Celeris server. |
<!-- end table -->

There is no TLS and no authentication, so use it on a network you trust.

## Storing only once

`Add` stores a value only if the key is free:

```go file=memcached/memcached.go region=add
```

With `ProtocolBinary`, `Add` on a key that exists returns `memcached.ErrCASConflict` instead of `ErrNotStored`.

## Updating safely

`Gets` returns a value with its version, and `CAS` stores only if the version still matches:

```go file=memcached/memcached.go region=cas
```

> An error from a write does not prove that the write was not applied. Do not retry `Incr`, `Decr` or another command that must run once because its connection failed.

## Several servers

```go file=memcached/memcached.go region=cluster
```

The client places each key on one of the servers. The list is fixed: to change it, make a new client.

[Memcached behavior](/docs/memcached-behavior) covers expiry times, key rules and value sizes.
