---
title: Error handling
description: Return errors from handlers, shape what the client sees, and recover from panics.
group: Routing & Handlers
order: 5
---

A handler returns an `error`. The server turns an error that no middleware handled into a response.

## Returning errors

Return an `HTTPError` for what the client should see, and any other error for what it should not:

```go file=error-handling/errors.go region=return
```

An `*HTTPError` is sent with its status, and its message is the body, as plain text. Wrapping it with `fmt.Errorf` and `%w` keeps that. Any other error becomes a 500 with the body `Internal Server Error`, so its text stays on the server.

Headers set before the error are sent too, with `Cache-Control: no-store`.

An error returned after the response is written is not sent, and the response stays as it was.

## HTTPError

`celeris.NewHTTPError(code, message)` makes one. Its fields:

<!-- table: http-error -->

| `HTTPError` field | Type | What it holds |
|---|---|---|
| `Code` | `int` | Becomes the response status. |
| `Message` | `string` | Becomes the response body, as plain text. |
| `Err` | `error` | Kept for `errors.Is` and logs. It is not sent. |
<!-- end table -->

`WithError` records the cause, so `errors.Is` and `errors.As` find it:

```go file=error-handling/errors.go region=wrap
```

> `WithError` changes the value you call it on and returns it. Call it on a new error, not on a shared one such as `celeris.ErrUnauthorized`.

The package has two errors ready: `ErrUnauthorized` with 401 and `ErrServiceUnavailable` with 503.

## One place for every error

`OnError` replaces the default answer:

```go file=error-handling/errors.go region=central
```

It receives the errors that reach the end of the chain. A middleware can handle one earlier, from the value `c.Next()` returns. If `OnError` writes nothing, the default answer is sent. The server's own 404 and 405 do not reach it: see [unmatched requests](/docs/routing#unmatched-requests).

## Panics

A panic in a handler is answered with a 500, and the server keeps serving. To choose the response and the log, install the [recovery middleware](https://pkg.go.dev/github.com/goceleris/celeris/middleware/recovery) first:

```go file=error-handling/errors.go region=recover
```

It answers with a JSON 500. `ErrorHandler` answers instead, and gets the panic as an error:

```go file=error-handling/errors.go region=recover-handler
```

A panic value that is an error arrives as it is. Any other value arrives wrapped in `recovery.ErrPanic`.

<!-- table: recovery -->

| `recovery.Config` field | Default | What it does |
|---|---|---|
| `Skip` | none | Skips the middleware for the requests it returns `true` for. |
| `SkipPaths` | none | Skips the middleware for these exact paths. |
| `ErrorHandler` | a JSON 500 | Answers the request after a panic. |
| `BrokenPipeHandler` | none | Handles a panic caused by a closed connection. |
| `StackSize` | `4096` | Limits the stack trace, in bytes. |
| `DisableLogStack` | `false` | Drops the log entry that carries the stack trace. |
| `StackAll` | `false` | Records the stacks of all goroutines. |
| `DisableBrokenPipeLog` | `false` | Drops the warning for a closed connection. |
| `Logger` | `slog.Default()` | Receives the log entries. |
| `LogLevel` | `slog.LevelError` | Sets the level of the entries for a panic. |
<!-- end table -->

`runtime.Goexit` is not a panic, and nothing recovers it. A handler that runs on an event loop must not call it, directly or through `t.FailNow`.
