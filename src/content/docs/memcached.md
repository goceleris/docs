---
title: Memcached
description: Store and read values in memcached, update them safely and spread keys over several servers.
group: Data & Integration
order: 4
---

`driver/memcached` is in beta: it is tested and usable, and its API or behaviour may still change in a minor release.

## A first program

Start a server on your machine:

```sh
docker run --rm -p 11211:11211 memcached:1.6
```

Add Celeris to your module with `go get github.com/goceleris/celeris@latest`. This program stores a value, reads it back and reads a key that is not there:

```go file=memcached/first/main.go region=program
```

Running it prints the value, then the error for a miss:

```text file=memcached/first/output.txt
```

The address is `host:port`. A miss is the error `memcached.ErrCacheMiss`. There is no TLS or SASL authentication, so run memcached on a network you trust.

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
| `CAS` | Returns `true` when it stored. Returns `ErrCASConflict` if the value changed, `ErrCacheMiss` if it is gone. |
| `GetBytes`, `GetMultiBytes`, `SetBytes`, `AddBytes`, `ReplaceBytes`, `CASBytes` | The same calls with values as `[]byte`. |
| `Append`, `Prepend` | Add text after or before a value that exists, without reading it. |
| `Incr`, `Decr` | Change a decimal number on the server and return the result. `Decr` stops at zero. |
| `Delete` | Removes a key, and returns `ErrCacheMiss` if there was none. |
| `Touch` | Sets a new time to live without reading the value. |
| `Flush`, `FlushAfter` | Invalidate every key on the server, now or after a delay. |
| `Ping` | A round trip to the server, for health checks. |
| `Version`, `Stats` | The server's version, or its `stats` counters as a map. |
<!-- end table -->

A value may be a string, a byte slice, a number or a boolean. A time to live of `0` means the value does not expire, although memcached may still evict it for space.

> A write that returns a connection error may have been applied. Do not retry `Incr`, `Decr`, `Append` or `Prepend` blindly.

## Options

`NewClient` takes these options:

<!-- table: options -->

| Option | Default | What it does |
|---|---|---|
| `WithProtocol` | the text protocol | `ProtocolBinary` switches to the binary protocol. |
| `WithMaxOpen` | 4 per CPU | Caps the connections to the server. |
| `WithMaxIdlePerWorker` | a share of the cap | Caps the idle connections kept ready for each CPU. |
| `WithTimeout` | `3s` | Bounds one operation, waiting for the reply included. |
| `WithDialTimeout` | `5s` | Bounds the TCP connect of a new connection. |
| `WithMaxLifetime` | `30m` | Retires a connection that has reached this age. |
| `WithMaxIdleTime` | `5m` | Closes a connection unused for this long. |
| `WithHealthCheckInterval` | `30s` | How often idle connections are checked in the background. |
| `WithEngine` | none | Runs the client on a Celeris server's event loops. |
<!-- end table -->

## Claiming a key

`Add` succeeds for one client only, so it can pick which one does a piece of work:

```go file=memcached/memcached.go region=add
```

## Compare-and-swap

Two clients that read a number, add one and write it back can lose an update. `Gets` returns a CAS token with the value, and `CAS` stores only while the token is current:

```go file=memcached/memcached.go region=cas
```

## Several servers

A cluster client spreads keys over the servers you list:

```go file=memcached/memcached.go region=cluster
```

It has the same methods. Keys are placed by ketama consistent hashing. A server that keeps failing is ejected and its keys go to the next one, until a probe reaches it again. The list of servers is fixed.

<!-- table: cluster -->

| `ClusterConfig` field | Default | What it sets |
|---|---|---|
| `Addrs` | required | The servers, as `host:port`. |
| `Weights` | equal shares | Each server's share of the keys. |
| `Protocol` | the text protocol | Text or binary, for every server. |
| `MaxOpen` | 4 per CPU | The connection cap for each server. |
| `Timeout` | `3s` | Bounds one operation. |
| `DialTimeout` | `5s` | Bounds a connect. |
| `Engine` | none | The Celeris server whose event loops to use. |
| `FailureThreshold` | `2` | Consecutive failures after which a server is ejected. |
| `HealthProbeInterval` | `5s` | How often an ejected server is probed. |
| `MaxFailoverHops` | `len(Addrs)` | How many other servers are tried for a key. |
<!-- end table -->

## From a handler

A call waits for the network, so its route is marked `UsesDriver`. `WithEngine` runs the client on the server's event loops. Open the client after you register the routes, because it checks them when it opens:

```go file=memcached/memcached.go region=server
```

[Memcached behavior](/docs/memcached-behavior) covers expiry times, key rules and value sizes.
