---
title: Routing helpers
description: Redirects, rewrites, method override, client address behind a proxy, and health probes.
group: Middleware
order: 6
---

These middleware change the request before the router sees it, or answer it without a route. `Server.Pre` runs a middleware before the route is looked up, and this one rewrites a path and removes a trailing slash:

```go file=routinghelpers/helpers.go region=pre
```

A rewrite in `Use` runs after the route is found, so it cannot change which route answers. The packages are under `github.com/goceleris/celeris/middleware/`, and each section links its API reference.

## Client address and proxies

Behind a proxy, the peer is the proxy. [`middleware/proxy`](https://pkg.go.dev/github.com/goceleris/celeris/middleware/proxy) sets the client address, the scheme and the host from the forwarded headers, and only when the peer is one of your trusted proxies:

```go file=routinghelpers/helpers.go region=proxy
```

`Config.TrustedProxies` on the server sets the client address alone. The middleware also sets `Scheme` and `Host`. Without either, `ClientIP` returns the address of the peer. [Deployment](/docs/deployment#the-proxy) shows how the address is read from `X-Forwarded-For`.

<!-- table: proxy -->

| Field | Type | What it does |
|---|---|---|
| `TrustedProxies` | `[]string` | The CIDRs or addresses of the proxies whose forwarded headers are trusted. Empty, the middleware does nothing. |
| `TrustedHeaders` | `[]string` | The headers that carry the client address. `x-forwarded-for` and `x-real-ip` by default. |
| `DisableForwardedProto` | `bool` | Ignores `X-Forwarded-Proto`. |
| `DisableForwardedHost` | `bool` | Ignores `X-Forwarded-Host`. |
| `Skip` | function | Leaves out the requests it returns true for. |
| `SkipPaths` | `[]string` | Leaves out these paths, matched exactly. |
<!-- end table -->

## Redirects

[`middleware/redirect`](https://pkg.go.dev/github.com/goceleris/celeris/middleware/redirect) has one constructor for each common rule. The redirect keeps the path and the query. The status is 301 unless you set `Code`, and 308 keeps the method of the request:

```go file=routinghelpers/helpers.go region=redirect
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

<!-- table: redirect -->

| Field | Type | What it does |
|---|---|---|
| `Code` | `int` | The redirect status code, 301 by default. |
| `Skip` | function | Leaves out the requests it returns true for. |
| `SkipPaths` | `[]string` | Leaves out these paths, matched exactly. |
<!-- end table -->

## Rewrites

[`middleware/rewrite`](https://pkg.go.dev/github.com/goceleris/celeris/middleware/rewrite) matches the path against regular expressions. The first rule that matches changes the path before routing, or redirects when a redirect status is set:

<!-- table: rewrite -->

| Field | Type | What it does |
|---|---|---|
| `Rules` | `[]Rule` | The rules, tried in order. The first match wins. |
| `RedirectCode` | `int` | 0 rewrites the path in place. A redirect status, 301, 302, 303, 307 or 308, redirects instead. |
| `Skip` | function | Leaves out the requests it returns true for. |
| `SkipPaths` | `[]string` | Leaves out these paths, matched exactly. |
<!-- end table -->

Each rule has these fields:

<!-- table: rule -->

| Field | Type | What it does |
|---|---|---|
| `Pattern` | `string` | A regular expression matched against the path. |
| `Replacement` | `string` | The new path. `$1`, `$2` and so on insert the captured groups. |
| `Methods` | `[]string` | The methods the rule applies to. All by default. |
| `Host` | `string` | The host the rule applies to. All by default. |
| `RedirectCode` | `int` | Overrides the `RedirectCode` of the middleware for this rule. |
<!-- end table -->

## Method override

An HTML form can only send `GET` and `POST`. [`middleware/methodoverride`](https://pkg.go.dev/github.com/goceleris/celeris/middleware/methodoverride) routes a `POST` that names another method as that method:

```go file=routinghelpers/helpers.go region=override
```

A `POST` with `_method=DELETE` in its form, or an `X-HTTP-Method-Override: DELETE` header, is routed as a `DELETE`. A method outside the targets is ignored.

<!-- table: methodoverride -->

| Field | Type | What it does |
|---|---|---|
| `AllowedMethods` | `[]string` | The methods that may be overridden. `POST` by default. |
| `TargetMethods` | `[]string` | The methods a request may be overridden to. `PUT`, `DELETE` and `PATCH` by default. |
| `Getter` | function | Reads the override from the request. The `_method` form field, then the `X-HTTP-Method-Override` header, by default. |
| `Skip` | function | Leaves out the requests it returns true for. |
| `SkipPaths` | `[]string` | Leaves out these paths, matched exactly. |
<!-- end table -->

## Health checks

[`middleware/healthcheck`](https://pkg.go.dev/github.com/goceleris/celeris/middleware/healthcheck) answers `/livez`, `/readyz` and `/startupz`. A probe answers 200 with `{"status":"ok"}`, or 503 with `{"status":"unavailable"}` when its checker says no. A `HEAD` request gets the status and no body:

```go file=routinghelpers/helpers.go region=probes
```

A path left empty keeps its default, so a configuration that sets only a checker answers on all three paths.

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
| `Skip` | function | Leaves out the requests it returns true for. |
| `SkipPaths` | `[]string` | Leaves out these paths, matched exactly. |
<!-- end table -->
