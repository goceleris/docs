---
title: Memcached behaviour
description: What the memcached client returns for missing keys, refused stores, large values and old CAS tokens.
group: Data & Integration
order: 7
---

Import `github.com/goceleris/celeris/driver/memcached`, whose [API reference](https://pkg.go.dev/github.com/goceleris/celeris/driver/memcached) lists every method. The client speaks the text protocol unless you pass `memcached.WithProtocol(memcached.ProtocolBinary)`, and both behave as below except where [known limits](#known-limits) say otherwise.

## Missing keys

A counter has to exist before `Incr` can add to it, so handle `ErrCacheMiss`:

```go file=memcachedbehaviour/behaviour.go region=count
```

[Memcached](/docs/memcached) shows how to connect. These are the results for a key that is not there:

<!-- table: missing -->

| Call | On a missing key |
|---|---|
| `Get`, `GetBytes`, `Gets`, `Touch`, `Delete`, `CAS`, `Incr`, `Decr` | `ErrCacheMiss` |
| `Append`, `Prepend` | `ErrNotStored` |
| `GetMulti` | leaves the key out of the map, with no error |
<!-- end table -->

## Refused stores

`Add` of a key that exists returns `ErrNotStored`, and so does `Replace` of a missing key. When the server refuses a command, such as `Set` of a value over its item limit, the error is a `*memcached.MemcachedError`. The client stays usable.

## Values

`Set` takes strings, byte slices, numbers and booleans, and the server stores them as bytes:

<!-- table: values -->

| Value | Result |
|---|---|
| Any bytes up to the item limit, empty included | read back unchanged, protocol text such as `END` included |
| A number | stored as its decimal text |
| `true` and `false` | stored as `1` and `0` |
| A value over the item limit, 1 MiB by default | a `*MemcachedError` |
<!-- end table -->

## Keys

The client checks a key before it sends anything:

<!-- table: keys -->

| Key | Result |
|---|---|
| 1 to 250 bytes, UTF-8 included | accepted |
| Empty, or over 250 bytes | `ErrMalformedKey` |
| With a space, a line break or a control character | `ErrMalformedKey` |
<!-- end table -->

## Counters

`Incr` and `Decr` work on an unsigned 64-bit number stored as text:

<!-- table: counters -->

| Case | Result |
|---|---|
| `Incr` past the largest `uint64` | wraps to 0 |
| `Decr` below zero | stops at 0 |
| `Incr` on a value that is not a number | a `*MemcachedError` |
<!-- end table -->

## Expiry

A time to live is a `time.Duration`. A value of 0 or less means no expiry, a fraction of a second counts as one second, and more than 30 days works as written. The server can still evict any item when it needs the space.

## Items, flags and CAS

`Gets` returns an `Item` with the value, its `Flags` and its `CAS` token:

<!-- table: items -->

| Case | Result |
|---|---|
| `Gets` of an empty value | an item, not a miss |
| Every store | gives the item a new CAS token |
| `CAS` with an old token | `ErrCASConflict` |
| `Flags` of an item this client stored | 0, since the client cannot set flags |
| `Flags` of an item another client stored | the number that client set |
| `GetMulti` with a key listed twice | one entry |
<!-- end table -->

[Compare-and-swap](/docs/memcached#compare-and-swap) shows the read, change and write loop.

## Known limits

On the binary protocol, `Add` of a key that exists returns `ErrCASConflict` instead of `ErrNotStored`. `Replace` of a missing key returns `ErrCacheMiss` instead of `ErrNotStored`. Tracked in [celeris#1451](https://github.com/goceleris/celeris/issues/1451).
