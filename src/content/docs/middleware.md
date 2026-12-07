---
title: Middleware
description: How middleware runs in Celeris, where to install it, and a catalog of every package.
group: Middleware
order: 1
---

A middleware is a `HandlerFunc` that calls `c.Next()` to run the rest of the chain and then finishes its own work. The packages under `middleware/` are constructors that return one.

## The order of a request

A request runs the middleware of `Pre`, the middleware of the server, the middleware of the group and the middleware of the route, and then the handler. This example puts a `tag` at each of the four places, and `tag` records when it is entered and when it is left:

```go file=middlewareorder/order.go region=order
```

A request to `/api/ping` is entered in the order `pre`, `server`, `group`, `route`, and then the handler runs. The middleware are left in the reverse order. `Pre` is already left when the server middleware starts, because routing comes after `Pre`.

| Call | Runs for |
|---|---|
| `Server.Pre` | Every request, before the route is looked up. |
| `Server.Use` | Every matched route, outermost first. |
| `Group.Use` | The routes of the group. |
| The handlers before the last one of a route | That route alone. |

[Routing helpers](/docs/middleware-routing-helpers) says when a middleware needs `Pre`. A `Pre` middleware that answers the request must return without calling `Next`, and routing is then skipped.

## Stopping the chain

A middleware ends the chain when it returns without calling `Next`. It can answer the request first, or return an error, which goes to the error handler:

```go file=middlewareorder/order.go region=guard
```

Without the `x-key` header, this one answers 401 and the handler does not run. A handler that answers the request and returns also ends the chain. The handlers after it do not run, and `Next` returns nil to the middleware above it.

`Server.Use` panics when a route is already registered, because a chain is composed when its route is registered. Put every `Use` before the first route.

## Passing data to a handler

A middleware can keep a value for the handlers after it. `SetString` stores a string, and `GetString` returns the string and whether it was ever set:

```go file=middlewareorder/order.go region=data
```

A request without `x-tenant` makes `tenant` store an empty string, and `items` answers 400 for it. `Set` and `Get` do the same for a value of any type, and `Get` returns an `any` that you convert yourself.

## What a package looks like

Each package has a `New` that returns a `celeris.HandlerFunc`, and most take one `Config`. `New` checks the `Config` and panics on one it cannot use, so a mistake shows at startup. Many packages take a `Skip` function and a `SkipPaths` list to leave requests out, and `SkipPaths` is matched exactly.

Four packages are modules of their own, because they bring large dependencies. They are `compress`, `metrics`, `otel` and `protobuf`, and each needs its own `go get github.com/goceleris/celeris/middleware/<name>`. The other packages are in the module of celeris.

## All the middleware

Every package is under `github.com/goceleris/celeris/middleware/`, and the last column is the page that explains it.

| Package | What it does | Page |
|---|---|---|
| `adapters` | Runs `net/http` middleware and handlers in a celeris chain. | [Net/http interop](/docs/net-http-interop) |
| `basicauth` | HTTP Basic authentication. | [Authentication](/docs/middleware-auth) |
| `bodylimit` | Limits the size of a request body. | [Traffic control](/docs/middleware-traffic) |
| `cache` | Caches responses, in a store you can replace. | [Content middleware](/docs/middleware-content) |
| `circuitbreaker` | A circuit breaker. | [Traffic control](/docs/middleware-traffic) |
| `compress` | Compresses responses. | [Content middleware](/docs/middleware-content) |
| `cors` | Cross-origin resource sharing. | [Security middleware](/docs/middleware-security) |
| `csrf` | Protection against cross-site request forgery. | [Security middleware](/docs/middleware-security) |
| `debug` | Endpoints that describe the running server. | [Observability](/docs/observability#profiling-and-debug-endpoints) |
| `etag` | Makes ETags and answers conditional requests. | [Content middleware](/docs/middleware-content) |
| `healthcheck` | Health probes in the style of Kubernetes. | [Routing helpers](/docs/middleware-routing-helpers#health-checks) |
| `idempotency` | The `Idempotency-Key` request pattern. | [Traffic control](/docs/middleware-traffic) |
| `jwt` | JSON Web Token authentication. | [Authentication](/docs/middleware-auth) |
| `keyauth` | API key authentication. | [Authentication](/docs/middleware-auth) |
| `logger` | Logs each request. | [Observability](/docs/observability) |
| `methodoverride` | Overrides the method of a request. | [Routing helpers](/docs/middleware-routing-helpers) |
| `metrics` | Prometheus metrics. | [Observability](/docs/observability) |
| `otel` | OpenTelemetry tracing and metrics. | [Observability](/docs/observability) |
| `overload` | Degrades in stages as the CPU load rises. | [Traffic control](/docs/middleware-traffic) |
| `pprof` | The Go profiles. | [Observability](/docs/observability#profiling-and-debug-endpoints) |
| `protobuf` | Protocol Buffers for request and response bodies. | [Content middleware](/docs/middleware-content) |
| `proxy` | Reads the client address, scheme and host from trusted proxies. | [Routing helpers](/docs/middleware-routing-helpers#client-address-and-proxies) |
| `ratelimit` | Token-bucket and sliding-window rate limiting. | [Traffic control](/docs/middleware-traffic) |
| `recovery` | Recovers from panics. | [Error handling](/docs/error-handling) |
| `redirect` | Redirects for the common URL changes. | [Routing helpers](/docs/middleware-routing-helpers) |
| `requestid` | Gives each request an ID. | [Observability](/docs/observability) |
| `rewrite` | Rewrites the URL before routing. | [Routing helpers](/docs/middleware-routing-helpers) |
| `secure` | OWASP security headers. | [Security middleware](/docs/middleware-security) |
| `session` | Server-side sessions. | [Authentication](/docs/middleware-auth) |
| `singleflight` | Coalesces identical requests that are in flight. | [Traffic control](/docs/middleware-traffic) |
| `sse` | Server-Sent Events. | [Server-Sent Events](/docs/sse) |
| `static` | Serves static files. | [Static files](/docs/static-files) |
| `swagger` | Shows an OpenAPI specification. | [Content middleware](/docs/middleware-content) |
| `timeout` | Limits how long a request may run. | [Traffic control](/docs/middleware-traffic) |
| `websocket` | WebSocket connections. | [WebSocket](/docs/websocket) |

`proxy`, `redirect`, `rewrite` and `methodoverride` run before routing, so install them with `Pre`. The rest go in `Use`, on a group or on a route.
