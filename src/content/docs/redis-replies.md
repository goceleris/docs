---
title: Redis replies
description: What each Redis reply looks like in Go, and which typed helpers accept it.
group: Data & Integration
order: 5
---

`Do` runs any command and returns a `*redis.Value`. Its `Type` field says what the server sent, and one other field holds the data.

## Reply types

The client speaks RESP3 unless you pass `WithForceRESP2`, so one command can reply with two shapes. This function accepts both:

```go file=redisreplies/replies.go region=do
```

The package is `github.com/goceleris/celeris/driver/redis`, and its [API reference](https://pkg.go.dev/github.com/goceleris/celeris/driver/redis) lists every method. [Redis](/docs/redis) shows how to connect.

Each reply type fills these fields:

<!-- table: replies -->

| Reply | `Value.Type` | Data in | On RESP2 |
|---|---|---|---|
| Simple string | `TySimple` | `Str` | the same |
| Integer | `TyInt` | `Int` | the same |
| Bulk string | `TyBulk` | `Str` | the same |
| Null | `TyNull` | none | the same |
| Array | `TyArray` | `Array` | the same |
| Map | `TyMap` | `Map` | `TyArray` in `Array` |
| Set | `TySet` | `Array` | `TyArray` in `Array` |
| Double | `TyDouble` | `Float` | `TyBulk` in `Str` |
| Boolean | `TyBool` | `Bool` | `TyInt` in `Int` |
| Big number | `TyBigInt` | `BigN` | `TyBulk` in `Str` |
| Verbatim string | `TyVerbatim` | `Str` | `TyBulk` in `Str` |
<!-- end table -->

The `Str` of a verbatim string keeps its format prefix, such as `txt:`. `DoString` removes it.

## Typed helpers

`DoString`, `DoInt`, `DoBool` and `DoSlice` run a command and convert the reply:

```go file=redisreplies/replies.go region=helpers
```

Each reply converts with these helpers, and the other helpers return an error:

<!-- table: helpers -->

| Reply | Converts with |
|---|---|
| bulk string, simple string, double, big number, verbatim string | `DoString` |
| integer, `true`, `false` | `DoString`, `DoInt`, `DoBool` |
| set, array of strings, array of integers, map | `DoSlice` |
<!-- end table -->

In a slice, a number is its text and a null element is `""`. A nested reply is an error, such as `ZPOPMIN` with a count on RESP3, so read it with `Do`.

## Missing keys

A typed command such as `Get` returns `ErrNil` for a key that is not there. `MGet` gives `""` for it, the same as for an empty value. Check the reply itself when the difference matters:

```go file=redisreplies/replies.go region=missing
```

## Errors

An error from the server is a `*RedisError`, and `Prefix` holds its first word. The connection stays usable:

```go file=redisreplies/replies.go region=errors
```

## Known limits

On Linux, a command that writes 4 MiB or more, such as `Set` of a large value, can fail with a `write queue full` error. Whether it does depends on how the client was opened. Tracked in [celeris#1357](https://github.com/goceleris/celeris/issues/1357).

| The client | A write of 4 MiB or more |
|---|---|
| opened without `WithEngine` | fails |
| `WithEngine`, on a server with an `Async` or [`UsesDriver`](/docs/redis#from-a-handler) route or `AsyncHandlers` | works |
| `WithEngine`, no such route, opened after an `epoll`, `io_uring` or `adaptive` server started | works |
| `WithEngine`, no such route, in any other case | fails |
