---
title: Using net/http handlers and middleware
description: Run net/http handlers and middleware in Celeris, serve Celeris handlers from net/http, and proxy to a backend.
group: Data & Integration
order: 9
---

Celeris runs a net/http handler as a route, and a net/http server runs a Celeris handler. The bridge builds an `*http.Request` for each call and buffers the response, so a bridged handler costs more than a native one.

## A net/http handler as a route

`celeris.Adapt` turns an `http.Handler` into a route handler. This one mounts a `ServeMux` under `/legacy`:

```go file=interop/interop.go region=adapt
```

`GET /legacy/hello` answers `hello from 127.0.0.1:` and the port, and a `POST` gets the mux's 405. `AdaptFunc` does the same for an `http.HandlerFunc`.

The request carries the headers, the body and the context of the call. `RemoteAddr` is the address of the TCP peer, as on a net/http server. Behind a proxy that is the proxy, so a handler that needs the client's address runs as a Celeris handler and calls `ClientIP`. `TLS` is nil.

The response is buffered in memory, up to 100 MB, and then sent. A header the handler sets replaces one that a middleware set before it under the same name. `Set-Cookie`, `Vary`, `Link`, `Warning`, `WWW-Authenticate`, `Proxy-Authenticate`, `Via` and `Server-Timing` are added instead, so a cookie or a `Vary` value set earlier stays.

The engine sends the length of the body that goes out, and not the handler's `Content-Length`. Without a `Content-Type` from anyone, the type is detected from the body, as net/http does.

## net/http middleware

[`middleware/adapters`](https://pkg.go.dev/github.com/goceleris/celeris/middleware/adapters) has `WrapMiddleware`, which runs a `func(http.Handler) http.Handler` in the chain. When it calls `next`, the chain goes on. When it answers without calling `next`, its response is sent and the chain stops:

```go file=interop/interop.go region=wrap
```

A request without `x-office` gets 403 and `office only`, and one with it reaches the handler. Headers the middleware sets before it calls `next` stay on the response.

## A Celeris handler in a net/http server

`celeris.ToHandler` turns a Celeris handler into an `http.Handler`, for a net/http router or for tests with `httptest`:

```go file=interop/interop.go region=tohandler
```

The handler's `Context()` ends with the request's context, so a client that goes away cancels it. An error the handler returns is answered as a Celeris server answers it: an `HTTPError` with its code, a binding error with 400 and anything else with 500. No `OnError` runs, because there is no server. The request body is read into memory, up to 100 MB.

## A reverse proxy

`adapters.ReverseProxy` forwards requests to a backend with `httputil.ReverseProxy`, and sets `X-Forwarded-For`, `X-Forwarded-Host` and `X-Forwarded-Proto`:

```go file=interop/interop.go region=proxy
```

`GET /api/users` reaches the backend at the same path. A header the backend sends replaces one a middleware set, as with `Adapt`. To keep the middleware's value, delete the backend's header in `WithModifyResponse`. `WithTransport`, `WithModifyRequest` and `WithErrorHandler` set the rest.
