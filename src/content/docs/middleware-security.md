---
title: Security middleware
description: Security headers, cross-origin requests and cross-site request forgery.
group: Middleware
order: 4
---

These middleware add the headers a browser needs for safety, and refuse requests it should not make. This one sets a content security policy and a stricter frame option:

```go file=security/security.go region=secure
```

The packages are under `github.com/goceleris/celeris/middleware/`, and each section links its API reference.

## Security headers

[`middleware/secure`](https://pkg.go.dev/github.com/goceleris/celeris/middleware/secure) sets these headers on every response. A field you set replaces its default, and `-` leaves that header out:

| Header | Value |
|---|---|
| `X-Content-Type-Options` | `nosniff` |
| `X-Frame-Options` | `SAMEORIGIN` |
| `X-XSS-Protection` | `0` |
| `Referrer-Policy` | `strict-origin-when-cross-origin` |
| `Cross-Origin-Opener-Policy` | `same-origin` |
| `Cross-Origin-Resource-Policy` | `same-origin` |
| `X-DNS-Prefetch-Control` | `off` |
| `X-Permitted-Cross-Domain-Policies` | `none` |
| `Origin-Agent-Cluster` | `?1` |

`Strict-Transport-Security` is sent on HTTPS only, with two years and `includeSubDomains`. `Content-Security-Policy` and `Permissions-Policy` are sent only when you set them.

<!-- table: secure -->

| Field | Type | What it does |
|---|---|---|
| `XContentTypeOptions` | `string` | The value of `X-Content-Type-Options`. |
| `XFrameOptions` | `string` | The value of `X-Frame-Options`. |
| `XSSProtection` | `string` | The value of `X-XSS-Protection`. |
| `ReferrerPolicy` | `string` | The value of `Referrer-Policy`. |
| `CrossOriginOpenerPolicy` | `string` | The value of `Cross-Origin-Opener-Policy`. |
| `CrossOriginResourcePolicy` | `string` | The value of `Cross-Origin-Resource-Policy`. |
| `CrossOriginEmbedderPolicy` | `string` | The value of `Cross-Origin-Embedder-Policy`. Off by default. |
| `XDNSPrefetchControl` | `string` | The value of `X-DNS-Prefetch-Control`. |
| `XPermittedCrossDomain` | `string` | The value of `X-Permitted-Cross-Domain-Policies`. |
| `OriginAgentCluster` | `string` | The value of `Origin-Agent-Cluster`. |
| `XDownloadOptions` | `string` | The value of `X-Download-Options`. Off by default. |
| `ContentSecurityPolicy` | `string` | The value of `Content-Security-Policy`. Not sent when empty. |
| `CSPReportOnly` | `bool` | Sends `Content-Security-Policy-Report-Only` instead. |
| `PermissionsPolicy` | `string` | The value of `Permissions-Policy`. Not sent when empty. |
| `HSTSMaxAge` | `int` | The `max-age` of `Strict-Transport-Security`, in seconds. 63072000, two years, by default. |
| `HSTSExcludeSubdomains` | `bool` | Leaves `includeSubDomains` out of that header. |
| `HSTSPreload` | `bool` | Adds `preload` to that header. |
| `DisableHSTS` | `bool` | Does not send `Strict-Transport-Security`. |
| `Skip` | function | Leaves out the requests it returns true for. |
| `SkipPaths` | `[]string` | Leaves out these paths, matched exactly. |
<!-- end table -->

## Cross-origin requests

[`middleware/cors`](https://pkg.go.dev/github.com/goceleris/celeris/middleware/cors) answers a preflight from an allowed origin with the allow headers, and gives an origin that is not allowed none. Without a configuration every origin is allowed:

```go file=security/security.go region=cors
```

Credentials with a `*` origin panic when the middleware is built.

<!-- table: cors -->

| Field | Type | What it does |
|---|---|---|
| `AllowOrigins` | `[]string` | The allowed origins. `*` by default. A subdomain wildcard such as `https://*.example.com` is allowed. |
| `AllowOriginsFunc` | function | Decides whether an origin is allowed. |
| `AllowOriginRequestFunc` | function | Decides with the whole request in hand. |
| `AllowMethods` | `[]string` | The allowed methods. `GET`, `POST`, `PUT`, `DELETE`, `PATCH`, `HEAD` and `OPTIONS` by default. |
| `AllowHeaders` | `[]string` | The allowed request headers. |
| `MirrorRequestHeaders` | `bool` | Answers a preflight with the headers it asked for. |
| `ExposeHeaders` | `[]string` | The response headers a browser may read. |
| `AllowCredentials` | `bool` | Sends `Access-Control-Allow-Credentials`. |
| `UnsafeAllowCredentialsWithWildcard` | `bool` | Allows credentials with a wildcard origin, which otherwise panics. |
| `AllowPrivateNetwork` | `bool` | Answers the private network preflight. |
| `MaxAge` | `int` | How long a browser may cache a preflight, in seconds. |
| `Skip` | function | Leaves out the requests it returns true for. |
| `SkipPaths` | `[]string` | Leaves out these paths, matched exactly. |
<!-- end table -->

## Cross-site request forgery

[`middleware/csrf`](https://pkg.go.dev/github.com/goceleris/celeris/middleware/csrf) sets a token cookie on a safe request and gives the handler the token. An unsafe request must send the token back, in the header `X-CSRF-Token` by default, and without it the answer is 403:

```go file=security/security.go region=csrf
```

<!-- table: csrf -->

| Field | Type | What it does |
|---|---|---|
| `TokenLookup` | `string` | Where a token is read from on an unsafe method: `header`, `form` or `query`, with a name. `header:X-CSRF-Token` by default. |
| `CookieName` | `string` | The name of the cookie. `_csrf` by default. |
| `CookiePath` | `string` | The path of the cookie. `/` by default. |
| `CookieDomain` | `string` | The domain of the cookie. |
| `CookieMaxAge` | `int` | The age of the cookie, in seconds. 86400 by default. |
| `CookieSecure` | `bool` | Sends the cookie over HTTPS only. Off by default, so set it in production. |
| `CookieHTTPOnly` | `bool` | The `HttpOnly` flag. It is always set. |
| `CookieSameSite` | `celeris.SameSite` | The `SameSite` of the cookie. `Lax` by default. |
| `SafeMethods` | `[]string` | The methods that need no token. `GET`, `HEAD`, `OPTIONS` and `TRACE` by default. |
| `TrustedOrigins` | `[]string` | Other origins whose requests are accepted. |
| `TokenLength` | `int` | The random bytes in a token. 32 by default. |
| `KeyGenerator` | function | Makes the tokens. |
| `Storage` | `store.KV` | Keeps tokens on the server, so that they are signed. |
| `Expiration` | `time.Duration` | How long a stored token lives. One hour by default. |
| `SingleUseToken` | `bool` | Deletes a stored token after it has been used once. |
| `ContextKey` | `string` | The key under which the token is stored on the context. `csrf_token` by default. |
| `ErrorHandler` | function | Writes the response for a failed check. |
| `Skip` | function | Leaves out the requests it returns true for. |
| `SkipPaths` | `[]string` | Leaves out these paths, matched exactly. |
<!-- end table -->
