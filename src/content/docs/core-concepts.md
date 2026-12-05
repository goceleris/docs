---
title: Core concepts
description: How a server handles a request, from the handler chain to the values you may keep.
group: Getting Started
order: 3
---

A Celeris program registers middleware and routes on a server and starts it. Each request then runs a chain of handlers that share one `*celeris.Context`, which holds the request and writes the response.

## The server

Build the server, register on it, then start it:

```go file=core-concepts/concepts.go region=lifecycle
```

Call `Use` before the first route, because it panics afterwards. Register your routes before you start the server.

`Start`, `StartWithContext`, `StartWithListener` and `StartWithListenerAndContext` block until the server stops. Starting a server twice returns `ErrAlreadyStarted`. `OnShutdown` hooks run before the start call returns. See [graceful shutdown](/docs/graceful-shutdown).

The server speaks HTTP/1.1 and HTTP/2 without TLS on one port, and `Config.Protocol` can restrict it to one. For HTTPS see [deployment](/docs/deployment). On Linux it uses its own [engines](/docs/engines), and elsewhere `Std`, which is built on `net/http`.

## The handler chain

A handler and a middleware have the same type. These two middlewares log slow requests and check a token:

```go file=core-concepts/concepts.go region=middleware
```

They run in the order you add them:

```go file=core-concepts/concepts.go region=chain
```

With the token, the route answers:

```text file=core-concepts/curl.txt
```

Without the header the answer is 401 with an empty body.

`c.Next()` runs the rest of the chain, so code after it runs once the response is decided. A handler that writes nothing and returns `nil` without calling it is followed by the next one anyway. The chain ends when:

- A handler writes a response.
- A handler calls `c.Abort()` or `c.AbortWithStatus(code)`.
- A handler returns an error, which becomes the response unless a middleware handles it. See [error handling](/docs/error-handling).

## Values for later handlers

`c.Set` stores a value for the rest of the request, and `c.Get` reads it:

```go file=core-concepts/concepts.go region=values
```

## The context's lifetime

The server reuses a context for later requests, so do not keep one after the handler returns.

> Parameters, headers, the path, the query and the body are valid only until the handler returns. On the Linux engines they point into the connection's read buffer, so a value you kept can later read as part of another request.

Copy what you keep, with `strings.Clone` for a string and `BodyCopy` for the body:

```go file=core-concepts/concepts.go region=background
```

`c.Context()` returns the request's `context.Context`. Over HTTP/2 it is cancelled when the client gives up. Over HTTP/1.1 it is not, so bound slow work with `context.WithTimeout`.

## Blocking handlers

On the Linux engines a route runs by default on an event loop that serves other connections too. While it waits for a database or another service, they wait. Mark such a route `Async`:

```go file=core-concepts/concepts.go region=blocking
```

`Std` gives every request its own goroutine, so the mark changes nothing there. [Routing](/docs/routing#dispatch-mode-async-sync-usesdriver) covers groups and the server-wide setting.
