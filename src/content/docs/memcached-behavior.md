---
title: Memcached behaviour
description: What the memcached client returns for missing keys, refused stores, large values and old CAS tokens.
group: Data & Integration
order: 7
---

The client speaks the text protocol unless you pass `memcached.WithProtocol(memcached.ProtocolBinary)`, and both behave as below except where [known limits](#known-limits) say otherwise. The package is [`github.com/goceleris/celeris/driver/memcached`](https://pkg.go.dev/github.com/goceleris/celeris/driver/memcached), and [Memcached](/docs/memcached) shows how to connect.

## Missing keys

`Get` returns `ErrCacheMiss` for a key that is not there, so test for it before you treat the error as a failure:

```go file=memcachedbehaviour/behaviour.go region=get
```

Each call reports a missing key this way:

<!-- table: missing -->

| Call | On a missing key |
|---|---|
| `Get`, `GetBytes`, `Gets`, `Touch`, `Delete`, `CAS`, `Incr`, `Decr` | `ErrCacheMiss` |
| `Replace`, `Append`, `Prepend` | `ErrNotStored` |
| `GetMulti` | leaves the key out of the map, with no error |
<!-- end table -->

`Add` of a key that exists returns `ErrNotStored`.

## Timeouts and cancellation

A call that outlives `WithTimeout` or its context's deadline returns an error that matches `context.DeadlineExceeded`. A canceled call returns one that matches `context.Canceled`:

```go file=memcachedbehaviour/behaviour.go region=deadline
```

## Server errors

When the server refuses a command, the error is a `*memcached.MemcachedError`, and the client stays usable. `Msg` holds the server's text. The text protocol also sets `Kind`, and the binary protocol `Status`.

## Values

`Set` takes strings, byte slices, numbers and booleans, and returns an error for a type it cannot store, such as a struct. `Get` returns a `string` and `GetBytes` a `[]byte`:

<!-- table: values -->

| Value | Result |
|---|---|
| Any bytes up to the item limit, empty included | read back unchanged, protocol text such as `END` included |
| A number | stored as its decimal text |
| `true` and `false` | stored as `1` and `0` |
| A value over the item limit, 1 MiB by default | a `*memcached.MemcachedError` |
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

`Incr` and `Decr` work on an unsigned 64-bit number stored as text. The counter has to exist first, so create it on a miss:

```go file=memcachedbehaviour/behaviour.go region=count
```

At the edges they behave like this:

<!-- table: counters -->

| Case | Result |
|---|---|
| `Incr` past the largest `uint64` | wraps to 0 |
| `Decr` below zero | stops at 0 |
| `Incr` on a value that is not a number | a `*memcached.MemcachedError` |
<!-- end table -->

## Expiry

A time to live is a `time.Duration`. A value of 0 or less means no expiry, and a fraction of a second counts as one second. A value over 30 days works too, although memcached itself reads so large a number as a date. The server can still evict any item when it needs the space.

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
<!-- end table -->

[Compare-and-swap](/docs/memcached#compare-and-swap) shows the read, change and write loop.

## Known limits

On the binary protocol, `Add` of a key that exists returns `ErrCASConflict` instead of `ErrNotStored`. `Replace` of a missing key returns `ErrCacheMiss` instead of `ErrNotStored`. Tracked in [celeris#1451](https://github.com/goceleris/celeris/issues/1451).
