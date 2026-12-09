---
title: Testing
description: Test handlers and middleware without a server, and a whole server over a real connection.
group: Operations
order: 5
---

`celeristest.NewContext` builds a `celeris.Context` and a recorder, so a handler can be called as a function. This handler needs no server:

```go file=testing/testing.go region=handlers
```

Its test builds a context, calls the handler and reads the recorder:

```go file=testing/testing_test.go region=greet
```

The package is `github.com/goceleris/celeris/celeristest`, and its [API reference](https://pkg.go.dev/github.com/goceleris/celeris/celeristest) lists everything in it. `NewContextT` releases the context when the test ends. With `NewContext`, call `ReleaseContext` yourself.

## Build the request

The first two arguments are the method and the path. These options add the rest:

<!-- table: options -->

| Option | What it sets |
|---|---|
| `WithBody` | The request body. |
| `WithHeader` | A request header. |
| `WithContentType` | The `Content-Type` header. |
| `WithQuery` | A query parameter. Each one is added to the query string. |
| `WithParam` | A path parameter, which `Context.Param` returns. |
| `WithCookie` | A cookie. |
| `WithBasicAuth` | The `Authorization` header for basic authentication. |
| `WithRemoteAddr` | The address of the peer. |
| `WithTrustedProxies` | The networks `ClientIP` trusts to forward the client address. |
| `WithFullPath` | The route pattern, which `Context.FullPath` returns. |
| `WithScheme` | The scheme, as the `proxy` middleware would set it. |
| `WithProtocol` | The protocol version, `1.1` or `2`. |
| `WithHandlers` | The handler chain, for testing middleware. |
<!-- end table -->

## Read the response

The recorder holds `StatusCode`, `Headers` and `Body`. `Header` returns the first header with a name, and `BodyString` returns the body as a string. A handler that wrote nothing leaves `StatusCode` at 0.

## Test middleware

List the chain in the order it runs, with the terminal handler last. Then call the first handler yourself, and it runs the rest through `c.Next()`:

```go file=testing/testing_test.go region=middleware
```

A middleware that rejects the request returns its error before it calls `Next`, so the terminal handler never runs and the recorder stays at 0.

## Test the whole server

To test routing, the engine and the middleware order together, start a server on port 0 and ask it for its address. `Addr` returns nil until the listener is bound:

```go file=testing/testing_test.go region=server
```

Give the server its address in `Config.Addr`, not a listener of your own. On the Linux engines a listener's port is bound again at the start, and another test can take it in between.
