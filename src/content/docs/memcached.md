---
title: Memcached
description: Store and read values in memcached, update them safely and spread keys over several servers.
group: Data & Integration
order: 4
---

This is Celeris's memcached client.

`driver/memcached` {{beta}}

## A first program

Start a server on your machine:

```sh
docker run --rm -p 11211:11211 memcached:1.6
```

Create a module and add Celeris to it:

```sh
mkdir hello && cd hello
go mod init hello
go get github.com/goceleris/celeris@latest
```

Save this as `main.go`. It stores a value, reads it back and reads a key that is not there:

```go file=memcached/first/main.go region=program
```

`go run .` prints the value, then the error for a miss:

```text file=memcached/first/output.txt
```

The address is `host:port`. A miss is the error `memcached.ErrCacheMiss`. 

> There is no TLS and no SASL authentication. Anyone who can reach the server can read and write it, so keep it on a network you trust.

## Methods

These are the methods of `memcached.Client`. Their signatures are in the [API reference](https://pkg.go.dev/github.com/goceleris/celeris/driver/memcached).

<!-- table: client -->

| Method | What it does |
|---|---|
| `Get` | Returns a value as a string, or `ErrCacheMiss`. |
| `GetMulti` | Fetches several keys in one round trip. A key with no value is absent from the map. |
| `Gets` | Returns a value with its CAS token. |
| `Set` | Stores a value whether or not the key exists. |
| `Add` | Stores only if the key does not exist, and returns `ErrNotStored` if it does. |
| `Replace` | Stores only if the key exists, and returns `ErrNotStored` if it does not. |
| `CAS` | Returns `true` when it stored. Otherwise `false`, with `ErrCASConflict` if the value changed or `ErrCacheMiss` if it is gone. |
| `GetBytes`, `GetMultiBytes`, `SetBytes`, `AddBytes`, `ReplaceBytes`, `CASBytes` | The same calls, taking and returning `[]byte`. |
| `Append`, `Prepend` | Add text after or before a value that exists, without reading it. |
| `Incr`, `Decr` | Add to or subtract from an unsigned counter on the server and return it. `Decr` stops at zero. |
| `Delete` | Removes a key, and returns `ErrCacheMiss` if there was none. |
| `Touch` | Sets a new time to live without reading the value. |
| `Flush`, `FlushAfter` | Invalidate every key on the server, now or after a delay. |
| `Ping` | A round trip to the server, for health checks. |
| `Version`, `Stats` | The server's version, or its `stats` counters as a map. |
<!-- end table -->

`Set` accepts a string, a byte slice, a number or a boolean, and `Get` returns it as text: a stored `42` comes back as `"42"`. A time to live of `0` means the value does not expire, although memcached may still evict it for space.

A write that returns a connection error may have been applied. Before you repeat `Incr`, `Decr`, `Append` or `Prepend`, read the value to see whether it changed.

## Options

`NewClient` takes these options:

<!-- table: options -->

| Option | Default | What it does |
|---|---|---|
| `WithProtocol` | the text protocol | `ProtocolBinary` switches to the binary protocol. |
| `WithMaxOpen` | 4 × `GOMAXPROCS` | Caps the connections to the server, which the pool never goes past: at the cap a call waits for one. |
| `WithMaxIdlePerWorker` | the cap ÷ workers, rounded up, and at least 2 | Caps the idle connections each I/O worker keeps ready. There is a worker per `GOMAXPROCS`. A negative value sets no cap per worker, and the total cap still holds. |
| `WithTimeout` | `3s` | Bounds one operation on an open connection, waiting for the reply included. |
| `WithDialTimeout` | `5s` | Bounds a new connection: the TCP connect, and the handshake of the binary protocol. |
| `WithMaxLifetime` | `30m` | Retires a connection that has reached this age. |
| `WithMaxIdleTime` | `5m` | Closes a connection unused for this long. |
| `WithHealthCheckInterval` | `30s` | How often idle connections are checked in the background. |
| `WithEngine` | none | Runs the client on a Celeris server's event loops. |
<!-- end table -->

## Locking with Add

`Add` succeeds for one client only, so it can pick which one does a piece of work:

```go file=memcached/memcached.go region=add
```

The function returns `true` in the one client that took the key, until the key expires.

## Compare-and-swap

Two clients that read a list, add to it and write it back can lose an addition. `Gets` returns a CAS token with the value, and `CAS` stores only while the token is current:

```go file=memcached/memcached.go region=cas
```

## Cluster

A cluster client spreads keys over the servers you list:

```go file=memcached/memcached.go region=cluster
```

It has every method in the table above. Keys are placed by ketama consistent hashing. A server that keeps failing is ejected and its keys go to the next one, until a probe reaches it again. To add or remove a server, make a new client.

<!-- table: cluster -->

| `ClusterConfig` field | Default | What it sets |
|---|---|---|
| `Addrs` | required | The servers, as `host:port`. |
| `Weights` | equal shares | Each server's share of the keys. |
| `Protocol` | the text protocol | Text or binary, for every server. |
| `MaxOpen` | 4 × `GOMAXPROCS` | The connection cap for each server. |
| `Timeout` | `3s` | Bounds one operation. |
| `DialTimeout` | `5s` | Bounds a connect. |
| `Engine` | none | The Celeris server whose event loops to use. |
| `FailureThreshold` | `2` | Consecutive failures after which a server is ejected. |
| `HealthProbeInterval` | `5s` | How often an ejected server is probed. |
| `MaxFailoverHops` | `len(Addrs)` | How many servers are tried for a key. |
<!-- end table -->

## From a handler

A call waits for the network. `UsesDriver` marks the route so that its handler runs off the [event loop](/docs/routing#dispatch-mode-async-sync-usesdriver), where it may wait. `WithEngine` lets the client share those loops for its own network I/O. Open it after you register the routes: it reads their settings once, as it opens.

```go file=memcached/memcached.go region=server
```

`GET /greeting` answers the cached value, or 404 until something stores one.

[Memcached behaviour](/docs/memcached-behavior) lists what each call returns for missing keys, bad keys and large values.
