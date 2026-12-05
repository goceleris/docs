---
title: Memcached behaviour
description: What the memcached client returns for missing keys, failed stores, large values and CAS conflicts.
group: Data & Integration
order: 7
---

The client speaks the text protocol unless you choose the binary one. Both behave as below, except where [known limits](#known-limits) say otherwise.

## Missing keys

A counter has to exist before `Incr` can add to it, so handle `ErrCacheMiss`:

```go file=memcachedbehaviour/behaviour.go region=count
```

The package is `github.com/goceleris/celeris/driver/memcached`, and its [API reference](https://pkg.go.dev/github.com/goceleris/celeris/driver/memcached) lists every method. [Memcached](/docs/memcached) shows how to connect.

These are the results for a key that is not there, and for counters:

<!-- table: missing -->

| Call | Result |
|---|---|
| `Get`, `GetBytes`, `Gets`, `Touch`, `Delete`, `CAS` on a missing key | `ErrCacheMiss` |
| `Append`, `Prepend` on a missing key | `ErrNotStored` |
| `GetMulti` of missing keys | an empty map and no error |
| `Incr`, `Decr` on a missing key | `ErrCacheMiss` |
| `Incr` past the largest `uint64` | wraps to 0 |
| `Decr` below zero | stops at 0 |
| `Incr` on a value that is not a number | the server's error |
<!-- end table -->

## Keys and values

The client checks keys before it sends them, and the server limits the size of a value:

<!-- table: values -->

| Case | Result |
|---|---|
| Any bytes, from empty up to the server's item limit | read back unchanged, protocol text such as `END` included |
| A value over the item limit, 1 MiB by default | the server's error, and the next call works |
| A number or a boolean given to `Set` | stored as text, `true` as `1` |
| A key of up to 250 bytes, UTF-8 included | accepted |
| A key that is empty, longer, or has spaces, line breaks or control characters | `ErrMalformedKey`, before anything is sent |
<!-- end table -->

## Items, flags and CAS

`Gets` returns an `Item` with the value, its flags and its CAS token:

<!-- table: items -->

| Case | Result |
|---|---|
| `Gets` | the value, `Flags` and `CAS` |
| `Gets` of an empty value | an item, not a miss |
| Every store | gives the item a new CAS token |
| `CAS` with an old token | `ErrCASConflict` |
| `Flags` | what another client stored, since this one cannot set them |
| `GetMulti` with a key listed twice | one entry for it |
<!-- end table -->

[Compare-and-swap](/docs/memcached#compare-and-swap) shows the read, change and write loop.

## Known limits

On the binary protocol, `Add` of a key that exists returns `ErrCASConflict` instead of `ErrNotStored`. `Replace` of a missing key returns `ErrCacheMiss` instead of `ErrNotStored`. Tracked in [celeris#1451](https://github.com/goceleris/celeris/issues/1451).
