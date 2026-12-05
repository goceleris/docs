---
title: Core concepts
description: The server, the handler chain, the context and the values you may keep.
group: Getting Started
order: 3
---

A Celeris program builds a server, registers middleware and routes on it, and starts it. Every request then runs a chain of handlers around one context.

## The server

```go file=core-concepts/concepts.go region=lifecycle
```

Register everything before you start the server. Each `Start` method blocks until the server stops:

<!-- table: start -->

| Method of `Server` | What it does |
|---|---|
| `Start() error` | Listens on `Config.Addr`. |
| `StartWithContext(ctx context.Context) error` | Listens on `Config.Addr` and shuts down when the context is cancelled. |
| `StartWithListener(ln net.Listener) error` | Serves on a listener you opened. |
| `StartWithListenerAndContext(ctx context.Context, ln net.Listener) error` | Serves on your listener and shuts down when the context is cancelled. |
<!-- end table -->

A second start on the same server returns `ErrAlreadyStarted`. `OnShutdown` hooks run before the `Start` call returns. [Graceful shutdown](/docs/graceful-shutdown) covers stopping.

## The handler chain

A handler and a middleware have the same type, `celeris.HandlerFunc`. A middleware calls `c.Next()` to run the rest of the chain:

```go file=core-concepts/concepts.go region=middleware
```

`Next` returns the first error from further down the chain, so a middleware can handle it or pass it on. [Error handling](/docs/error-handling) covers what an error becomes.

A handler that returns without writing a response and without calling `Next` lets the chain go on. Three things end it:

- A handler writes a response. The handlers after it do not run.
- A handler calls `c.Abort()` or `c.AbortWithStatus(code)`.
- A handler returns an error.

## Values for later handlers

`c.Set` stores a value for the rest of the request, and `c.Get` reads it:

```go file=core-concepts/concepts.go region=values
```

## The context ends with the request

The server reuses a `*celeris.Context` for later requests, so do not keep one after the handler returns.

> The strings a context returns, such as parameters, headers and the path, are valid only until the handler returns. On the Linux engines they point into the connection's read buffer.

Copy what you keep with `strings.Clone`, and take the body with `BodyCopy`:

```go file=core-concepts/concepts.go region=background
```

`c.Context()` gives the request's `context.Context`. On HTTP/2 it is cancelled when the client resets the stream or goes away. On HTTP/1.1 it is not cancelled when the client goes away.

## Protocols and engines

The protocol is what the server speaks:

| `Config.Protocol` | HTTP/1.1 | HTTP/2 without TLS |
|---|---|---|
| `celeris.Auto`, the default | Yes | Yes |
| `celeris.HTTP1` | Yes | No |
| `celeris.H2C` | Only on `Std` | Yes |

The engine is how it moves bytes: `IOUring`, `Epoll` or `Adaptive` on Linux, and `Std` anywhere. [Engines](/docs/engines) says how to choose.

## Blocking handlers

On the Linux engines a handler runs on an event loop that also serves other connections. Mark a route that blocks as `Async`: see [dispatch mode](/docs/routing#dispatch-mode-async-sync-usesdriver).
