---
title: Routing helpers
description: Redirects, rewrites, method override, client address behind a proxy, and health probes.
group: Middleware
order: 6
---

These middleware change the request before the router sees it, or answer it without a route. `Server.Pre` runs a middleware before the route is looked up, and this one rewrites a path and removes a trailing slash:

```go file=routinghelpers/helpers.go region=pre
```

A rewrite in `Use` runs after the route is found, so it cannot change which route answers. Each of these packages takes `Skip` and `SkipPaths`, as [Middleware](/docs/middleware) describes. This page imports them as:

```go file=routinghelpers/helpers.go region=imports
```

## Client address and proxies

Behind a proxy, the peer is the proxy. [`middleware/proxy`](https://pkg.go.dev/github.com/goceleris/celeris/middleware/proxy) sets the client address, the scheme and the host from the forwarded headers, and only when the peer is one of your trusted proxies:

```go file=routinghelpers/helpers.go region=proxy
```

The server's own `Config.TrustedProxies` trusts the headers for the client address alone. This middleware also sets `Scheme` and `Host`, so use it when you need more than the address. Without either, `ClientIP` returns the address of the peer. [Deployment](/docs/deployment#the-proxy) shows how the address is read from `X-Forwarded-For`.

<!-- table: proxy -->

| Field | Type | What it does |
|---|---|---|
| `TrustedProxies` | `[]string` | The CIDRs or addresses of the proxies whose forwarded headers are trusted. Empty, the middleware does nothing. |
| `TrustedHeaders` | `[]string` | The headers that carry the client address. `x-forwarded-for` and `x-real-ip` by default. |
| `DisableForwardedProto` | `bool` | Ignores `X-Forwarded-Proto`. |
| `DisableForwardedHost` | `bool` | Ignores `X-Forwarded-Host`. |
<!-- end table -->

## Redirects

[`middleware/redirect`](https://pkg.go.dev/github.com/goceleris/celeris/middleware/redirect) has one constructor for each common rule. The redirect keeps the path and the query. A 308 keeps the method of the request:

```go file=routinghelpers/helpers.go region=redirect
```

Behind a proxy that ends TLS, the server sees plain HTTP, so `HTTPSRedirect` redirects every request. Install `proxy` before it, and the redirect sees the scheme in `X-Forwarded-Proto`:

```go file=routinghelpers/helpers.go region=tls
```

<!-- table: redirects -->

| Function | What it does |
|---|---|
| `HTTPSRedirect` | Redirects HTTP to HTTPS. |
| `WWWRedirect` | Redirects a host without `www` to the one with it. |
| `NonWWWRedirect` | Redirects a `www` host to the one without it. |
| `HTTPSWWWRedirect` | Redirects to HTTPS and `www` in one step. |
| `HTTPSNonWWWRedirect` | Redirects to HTTPS and no `www` in one step. |
| `TrailingSlashRedirect` | Redirects a path to the same path with a trailing slash. |
| `RemoveTrailingSlashRedirect` | Redirects a path to the same path without its trailing slash. |
| `TrailingSlashRewrite` | Adds the trailing slash in place, without a redirect. |
| `RemoveTrailingSlashRewrite` | Removes the trailing slash in place, without a redirect. |
<!-- end table -->

Every constructor takes the same `Config`:

<!-- table: redirect -->

| Field | Type | What it does |
|---|---|---|
| `Code` | `int` | The redirect status code, 301 by default. |
<!-- end table -->

## Rewrites

[`middleware/rewrite`](https://pkg.go.dev/github.com/goceleris/celeris/middleware/rewrite) matches the path against regular expressions. The first rule that matches changes the path before routing, or redirects when a redirect status is set. The query string is kept. This rule redirects `GET /blog/7` to `/posts/7` on the same host, and leaves a `POST` to its own route:

```go file=routinghelpers/helpers.go region=moved
```

<!-- table: rewrite -->

| Field | Type | What it does |
|---|---|---|
| `Rules` | `[]Rule` | The rules, tried in order. The first match wins. |
| `RedirectCode` | `int` | 0 rewrites the path in place. A redirect status, 301, 302, 303, 307 or 308, redirects instead. |
<!-- end table -->

Each rule has these fields:

<!-- table: rule -->

| Field | Type | What it does |
|---|---|---|
| `Pattern` | `string` | A regular expression matched against the path. |
| `Replacement` | `string` | The new path. `$1`, `$2` and so on insert the captured groups. |
| `Methods` | `[]string` | The methods the rule applies to. All by default. |
| `Host` | `string` | The host the rule applies to. All by default. |
| `RedirectCode` | `int` | Overrides the `RedirectCode` of the middleware for this rule. 0 uses the middleware's. |
<!-- end table -->

## Method override

An HTML form can only send `GET` and `POST`. [`middleware/methodoverride`](https://pkg.go.dev/github.com/goceleris/celeris/middleware/methodoverride) routes a `POST` that names another method as that method:

```go file=routinghelpers/helpers.go region=override
```

A `POST` with `_method=DELETE` in its form, or an `X-HTTP-Method-Override: DELETE` header, is routed as a `DELETE`. A request that names a method outside the targets stays a `POST`. `Getter` is a `func(c *celeris.Context) string` that returns the method, or an empty string for none.

<!-- table: methodoverride -->

| Field | Type | What it does |
|---|---|---|
| `AllowedMethods` | `[]string` | The methods that may be overridden. `POST` by default. |
| `TargetMethods` | `[]string` | The methods a request may be overridden to. `PUT`, `DELETE` and `PATCH` by default. |
| `Getter` | function | Reads the override from the request. The `_method` form field, then the `X-HTTP-Method-Override` header, by default. |
<!-- end table -->

## Health checks

[`middleware/healthcheck`](https://pkg.go.dev/github.com/goceleris/celeris/middleware/healthcheck) answers `/livez`, `/readyz` and `/startupz`. A probe answers 200 with `{"status":"ok"}`, or 503 with `{"status":"unavailable"}` when its checker says no. A `HEAD` request gets the status and no body:

```go file=routinghelpers/helpers.go region=probes
```

A path left empty keeps its default, so a configuration that sets only a checker answers on all three paths. A checker is a `func(c *celeris.Context) bool`, and one that is not set says yes. A checker that takes longer than `CheckerTimeout` makes the probe answer 503.

<!-- table: healthcheck -->

| Field | Type | What it does |
|---|---|---|
| `LivePath` | `string` | The path of the liveness probe, `/livez` by default. |
| `ReadyPath` | `string` | The path of the readiness probe, `/readyz` by default. |
| `StartPath` | `string` | The path of the startup probe, `/startupz` by default. |
| `LiveChecker` | `Checker` | Says whether the process is alive. |
| `ReadyChecker` | `Checker` | Says whether the service can take traffic. |
| `StartChecker` | `Checker` | Says whether startup has finished. |
| `DisableLive` | `bool` | Turns the liveness probe off. |
| `DisableReady` | `bool` | Turns the readiness probe off. |
| `DisableStart` | `bool` | Turns the startup probe off. |
| `CheckerTimeout` | `time.Duration` | How long a checker may take, 5 seconds by default. |
<!-- end table -->
