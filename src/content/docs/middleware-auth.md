---
title: Authentication middleware
description: Protect routes with Basic credentials, API keys or JSON Web Tokens, and keep sessions on the server.
group: Middleware
order: 3
---

`basicauth`, `keyauth` and `jwt` check who is calling, by a password, an API key or a signed token. A request that fails the check is answered with 401 and does not reach your handler.

## Basic authentication

[`middleware/basicauth`](https://pkg.go.dev/github.com/goceleris/celeris/middleware/basicauth) reads the `Authorization: Basic` header. `HashedUsers` keeps a hash and not the password, and `HashPasswordPBKDF2` makes one. A handler reads the name of the caller with `UsernameFromContext`:

```go file=auth/auth.go region=basic
```

A failure answers 401 with `WWW-Authenticate: Basic realm="admin"`. The realm is `Restricted` unless you set it. The answer also carries `Cache-Control` and `Vary`, so a cache does not keep it.

<!-- table: basicauth -->

| Field | Type | What it does |
|---|---|---|
| `Users` | `map[string]string` | Plain passwords by username. Checked in constant time. |
| `HashedUsers` | `map[string]string` | Hashes by username. A hash from `HashPasswordPBKDF2` needs no function. |
| `HashedUsersFunc` | function | Checks a password against a stored hash. Needed for hashes of another kind. |
| `Validator` | function | Checks a username and a password. Required when `Users` is nil. |
| `ValidatorWithContext` | function | Like `Validator`, with the request. It takes precedence. |
| `Realm` | `string` | The realm in `WWW-Authenticate`. `Restricted` by default. |
| `ErrorHandler` | function | Turns a failure into the error to send. 401 with the challenge by default. |
| `SuccessHandler` | function | Runs after a successful check, before the rest of the chain. |
<!-- end table -->

`Users` holds plain passwords and checks them in constant time. `HashedUsers` accepts a hash from `HashPasswordPBKDF2` without more setup. For a hash of another kind, such as bcrypt or argon2id, set `HashedUsersFunc` as well, and make it take the same time for every input. `New` panics when `HashedUsers` has no function that can check its values, or when no source of credentials is set.

## API keys

[`middleware/keyauth`](https://pkg.go.dev/github.com/goceleris/celeris/middleware/keyauth) takes the key from the place that `KeyLookup` names, `header:X-API-Key` by default, and passes it to your `Validator`. `StaticKeys` is a validator that compares in constant time against a list of keys:

```go file=auth/auth.go region=key
```

`KeyLookup` is `source:name`, or `source:name:prefix` to strip a prefix such as `Bearer `. The sources are `header`, `query`, `cookie`, `form` and `param`. A comma separates sources that are tried in order.

A missing key returns `ErrMissingKey`, and a key that does not validate returns `ErrUnauthorized`. Both answer 401 with a `WWW-Authenticate` header whose scheme is `ApiKey` unless you set `AuthScheme`.

<!-- table: keyauth -->

| Field | Type | What it does |
|---|---|---|
| `KeyLookup` | `string` | Where the key is read from. `header:X-API-Key` by default. |
| `Validator` | function | Checks the key. Required. |
| `Realm` | `string` | The realm in `WWW-Authenticate`. `Restricted` by default. |
| `AuthScheme` | `string` | The scheme in `WWW-Authenticate`. `ApiKey` when it is empty. |
| `ChallengeParams` | `map[string]string` | Further parameters for `WWW-Authenticate`, as RFC 6750 names them. |
| `ErrorHandler` | function | Turns a failure into the error to send. The error as it is by default. |
| `SuccessHandler` | function | Runs after a valid key, before the rest of the chain. |
| `ContinueOnIgnoredError` | `bool` | Goes on to the next handler when `ErrorHandler` returns nil. |
<!-- end table -->

## JSON Web Tokens

[`middleware/jwt`](https://pkg.go.dev/github.com/goceleris/celeris/middleware/jwt) reads a token from `Authorization: Bearer` by default, checks its signature and its times, and stores the claims for the handler. `SigningKey` is the secret of an HMAC token, or the public key of an RSA or ECDSA token:

```go file=auth/auth.go region=jwt
```

`ClaimsFromContext` returns the claims as the type you give it, here `MapClaims`. A token that is missing, malformed, expired or signed with another key is answered with 401. A signing method other than the one you configured is refused, so a token cannot choose its own algorithm. `TokenFromContext` returns the parsed token.

`SignToken` makes a token, for tests or for a service that issues its own:

```go file=auth/auth.go region=issue
```

Keys that rotate come from a JWKS endpoint. Set `JWKSURL` and the middleware fetches the keys, picks one by the `kid` of the token and fetches again every `JWKSRefresh`, an hour by default.

`JWKSURLs` lists several providers, tried in order. The URL must use HTTPS, except on localhost. `SigningKeys` maps each `kid` to a key you hold yourself.

<!-- table: jwt -->

| Field | Type | What it does |
|---|---|---|
| `SigningKey` | `any` | The key that verifies tokens. A secret for HMAC, the public key for RSA or ECDSA. |
| `SigningKeys` | `map[string]any` | Verification keys by `kid`, for key rotation. |
| `SigningMethod` | `jwtparse.SigningMethod` | The algorithm you expect. HS256 by default. |
| `ValidMethods` | `[]string` | The algorithms that are accepted. The one of `SigningMethod` by default. |
| `TokenLookup` | `string` | Where the token is read from. `header:Authorization:Bearer ` by default. |
| `Claims` | `jwtparse.Claims` | The type of the claims. `MapClaims` by default. |
| `ClaimsFactory` | function | Makes a new claims value for each request. It takes precedence over `Claims`. |
| `KeyFunc` | `jwtparse.Keyfunc` | Chooses the key itself. It overrides `SigningKey` and `SigningKeys`. |
| `JWKSURL` | `string` | The URL of a JWKS endpoint. |
| `JWKSURLs` | `[]string` | Several JWKS endpoints, tried in order. |
| `JWKSRefresh` | `time.Duration` | How often the keys are fetched again. One hour by default. |
| `JWKSPreload` | `*bool` | Fetches the keys when the middleware is made. On by default. |
| `JWKSCache` | `store.KV` | A store that shares the fetched keys between instances. |
| `TokenProcessorFunc` | function | Changes the raw token before it is parsed, to decrypt it for example. |
| `ParseOptions` | `[]jwtparse.ParserOption` | Further parser options, such as a leeway, an issuer or an audience. |
| `ErrorHandler` | function | Turns a failure into the error to send. The error as it is by default. |
| `SuccessHandler` | function | Runs after a valid token, before the rest of the chain. |
| `ContinueOnIgnoredError` | `bool` | Goes on to the next handler when `ErrorHandler` returns nil. |
<!-- end table -->

## One of several schemes

`ContinueOnIgnoredError` on `jwt` and `keyauth` lets a request go on when the `ErrorHandler` returns nil for the failure. That is how a route accepts a token or a key. The `jwt` middleware has to let a bad token through, and the `keyauth` after it has to step aside when a token was accepted:

```go file=auth/auth.go region=stack
```

A valid token passes both. A valid key passes, because the token is absent and `keyauth` runs. A wrong key, a bad token with no key and a request with neither are answered with 401.

## What the three share

A failure reaches `ErrorHandler`, which returns the error to send and answers 401 when you leave it unset. `SuccessHandler` runs after a successful check and before the rest of the chain.

`Skip` and `SkipPaths` leave requests out, and `SkipPaths` is matched exactly. The sentinel `ErrUnauthorized` is the same error in each package, so one `errors.Is` matches a failure from any of them.

## Sessions

[`middleware/session`](https://pkg.go.dev/github.com/goceleris/celeris/middleware/session) keeps data on the server, and the client holds only a cookie with the session ID. Change the session before you write the response, because the cookie goes out with the headers. Call `Regenerate` at login, so that an ID given out before the login does not become a signed-in one:

```go file=auth/auth.go region=session
```

The store holds the session before the response that carries its cookie leaves, so the next request finds it however slow the store is. `WriteBehind` moves the write after the response: faster, and an update is lost if the process dies in between. Close the middleware at shutdown, with the closer `NewWithCloser` returns, so that queued writes finish.

The store keeps values as JSON, so a later request reads a number back as `float64`. `GetInt`, `GetFloat64`, `GetString` and `GetBool` return the same value in the request that set it and in a later one. Store an integer above 2^53, such as a 64-bit ID, as a string.

The store is in memory unless you set `Store`. [Data stores](/docs/data-stores) shows the Redis, PostgreSQL and memcached stores.

<!-- table: session -->

| Field | Type | What it does |
|---|---|---|
| `Store` | `store.KV` | Where sessions are kept. In memory by default. |
| `Extractor` | `Extractor` | Where the session ID is read from. The cookie by default. |
| `CookieName` | `string` | The name of the cookie. `celeris_session` by default. |
| `CookiePath` | `string` | The `Path` of the cookie. `/` by default. |
| `CookieDomain` | `string` | The `Domain` of the cookie. |
| `CookieMaxAge` | `*int` | The `Max-Age` of the cookie, in seconds. |
| `CookieSecure` | `bool` | Sends the cookie over HTTPS only. |
| `CookieHTTPOnly` | `*bool` | Keeps the cookie from scripts. |
| `CookieSameSite` | `celeris.SameSite` | The `SameSite` of the cookie. `Lax` by default. |
| `IdleTimeout` | `time.Duration` | How long a session may go unused. 30 minutes by default. |
| `AbsoluteTimeout` | `time.Duration` | How long a session lives in all. 24 hours by default. |
| `KeyGenerator` | function | Makes a new session ID. |
| `ErrorHandler` | function | Answers a failed store operation. |
| `WriteBehind` | `bool` | Writes to the store after the response, from a queue. |
| `SaveUnmodified` | `bool` | Saves a new session, and sends its cookie, even when the handler does not change it. |
<!-- end table -->
