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

Call `Use` before the first route, and register everything before you start. `Start`, `StartWithContext` and the two listener forms block until the server stops.

A second start on the same server returns `ErrAlreadyStarted`. `OnShutdown` hooks run before the `Start` call returns. For stopping, see [graceful shutdown](/docs/graceful-shutdown).

## Protocols and engines

`Config.Protocol` chooses what the server speaks:

| `Config.Protocol` | HTTP/1.1 | HTTP/2 without TLS |
|---|---|---|
| `celeris.Auto`, the default | Yes | Yes |
| `celeris.HTTP1` | Yes | No |
| `celeris.H2C` | Only on `Std` | Yes |

`Config.Engine` chooses how it does I/O. Linux has its own engines, `IOUring`, `Epoll` and `Adaptive`, which is the default there. Other systems run `Std`, built on `net/http`, which also serves HTTP/1.1 under `H2C`. See [engines](/docs/engines).

## The handler chain

A handler and a middleware have the same type, `celeris.HandlerFunc`:

```go file=core-concepts/concepts.go region=middleware
```

```go file=core-concepts/concepts.go region=chain
```

A middleware calls `c.Next()` when it wants to act after the rest of the chain, as `logSlow` does. One that only checks something can return `nil`: the chain goes on by itself. Three things end it:

- A handler writes a response. The handlers after it do not run.
- A handler calls `c.Abort()` or `c.AbortWithStatus(code)`.
- A handler returns an error.

`Next` returns the first error from further down the chain, so a middleware can handle it or pass it on. See [error handling](/docs/error-handling).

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

## Blocking handlers

By default a route runs on the event loop that read the request, on the Linux engines. While it waits for a database or another service, other connections on that loop wait too. Mark such a route `Async`:

```go file=core-concepts/concepts.go region=blocking
```

For groups and the server-wide setting, see [dispatch mode](/docs/routing#dispatch-mode-async-sync-usesdriver).
