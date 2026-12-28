---
title: Authentication middleware
description: Protect routes with Basic credentials, API keys or JSON Web Tokens, and keep sessions on the server.
group: Middleware
order: 3
---

`basicauth`, `keyauth` and `jwt` answer 401 to a caller without a valid password, API key or signed token, before your handler runs. `session` keeps what you know about a caller between requests.

## Basic authentication

[`middleware/basicauth`](https://pkg.go.dev/github.com/goceleris/celeris/middleware/basicauth) reads the `Authorization: Basic` header. The examples on this page import:

```go file=auth/auth.go region=imports
```

`HashedUsers` keeps a hash for each user. `basicauth.HashPasswordPBKDF2(password)` returns the string to store with your configuration. A handler reads the name of the caller with `UsernameFromContext`:

```go file=auth/auth.go region=basic
```

A failure answers 401 with `WWW-Authenticate: Basic realm="admin"`. The answer also carries `Cache-Control` and `Vary`, so a cache does not keep it.

<!-- table: basicauth -->

| Field | Type | What it does |
|---|---|---|
| `Users` | `map[string]string` | Plain passwords by username. Checked in constant time. |
| `HashedUsers` | `map[string]string` | Hashes by username. A hash from `HashPasswordPBKDF2` needs no function. |
| `HashedUsersFunc` | function | Checks a password against a stored hash. Needed for hashes of another kind. |
| `Validator` | function | Checks a username and a password. |
| `ValidatorWithContext` | function | Like `Validator`, with the request. It takes precedence. |
| `Realm` | `string` | The realm in `WWW-Authenticate`. `Restricted` by default. |
| `ErrorHandler` | function | Turns a failure into the answer. 401 when unset. |
| `SuccessHandler` | function | Runs after a successful check, before the rest of the chain. |
<!-- end table -->

Give one source of credentials: `Users`, `HashedUsers`, `Validator` or `ValidatorWithContext`, and `New` panics without one. When several are set, `ValidatorWithContext` wins, then `Validator`, then `Users`, then `HashedUsers`.

`Validator` is a `func(user, pass string) bool`, and `ValidatorWithContext` adds the `*celeris.Context` in front. For a hash of another kind, such as bcrypt or argon2id, set `HashedUsersFunc`, a `func(hash, password string) bool`, and make it take the same time for every input.

## API keys

[`middleware/keyauth`](https://pkg.go.dev/github.com/goceleris/celeris/middleware/keyauth) takes the key from the place that `KeyLookup` names, `header:X-API-Key` by default, and passes it to your `Validator`. `StaticKeys` is a validator that compares in constant time against a list of keys:

```go file=auth/auth.go region=key
```

A validator of your own is a `func(c *celeris.Context, key string) (bool, error)`. Return false for a key that is not valid, and an error only when the check itself failed, such as a database that did not answer. The error is the answer, with status 500 unless it is an `HTTPError`.

`KeyLookup` is `source:name`, or `source:name:prefix` to strip a prefix such as `Bearer `. The sources are `header`, `query`, `cookie`, `form` and `param`. A comma separates sources that are tried in order.

A missing key returns `ErrMissingKey`, and a key that does not validate returns `ErrUnauthorized`. Both answer 401 with a `WWW-Authenticate` header whose scheme is `ApiKey` unless you set `AuthScheme`.

<!-- table: keyauth -->

| Field | Type | What it does |
|---|---|---|
| `KeyLookup` | `string` | Where the key is read from. `header:X-API-Key` by default. |
| `Validator` | function | Checks the key. Required. |
| `Realm` | `string` | The realm in `WWW-Authenticate`. `Restricted` by default. |
| `AuthScheme` | `string` | The scheme in `WWW-Authenticate`. `ApiKey` when it is empty. |
| `ErrorHandler` | function | Turns a failure into the answer. 401 when unset. |
| `SuccessHandler` | function | Runs after a valid key, before the rest of the chain. |
| `ContinueOnIgnoredError` | `bool` | Goes on to the next handler when `ErrorHandler` returns nil. |
<!-- end table -->

## JSON Web Tokens

[`middleware/jwt`](https://pkg.go.dev/github.com/goceleris/celeris/middleware/jwt) reads a token from `Authorization: Bearer` by default, checks its signature and its times, and stores the claims for the handler. `SigningKey` is the secret of an HMAC token, or the public key of an RSA or ECDSA token:

```go file=auth/auth.go region=jwt
```

`ClaimsFromContext` returns the claims as the type you give it, here `MapClaims`. A token that is missing, malformed, expired or signed with another key is answered with 401. A signing method other than the one you configured is refused, so a token cannot choose its own algorithm. `TokenFromContext` returns the parsed token.

A token without `exp` does not expire and is accepted, so set `exp` when you issue one.

`SignToken` makes a token, for tests or for a service that issues its own:

```go file=auth/auth.go region=issue
```

For claims of your own type, give `ClaimsFactory` a function that returns a new value of a struct that embeds `jwt.RegisteredClaims` by value. `ParseOptions` adds checks, such as `jwt.WithIssuer` and `jwt.WithAudience`. This route takes RS256 tokens, signed with a private key and checked with its public key:

```go file=auth/auth.go region=typed
```

A token from `https://auth.example` for `api` reaches the handler, which reads `Subject` and `Role`. A token from another issuer or signed with another key is refused. With one of these options, a claims type that does not embed `jwt.RegisteredClaims` makes `jwt.New` panic at start-up.

Keys that rotate come from a JWKS endpoint. Set `JWKSURL` and the middleware fetches the keys, picks one by the `kid` of the token and fetches them again every `JWKSRefresh`.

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
| `ParseOptions` | `[]jwtparse.ParserOption` | Further parser options, such as a leeway, an issuer or an audience. |
| `ErrorHandler` | function | Turns a failure into the answer. 401 when unset. |
| `SuccessHandler` | function | Runs after a valid token, before the rest of the chain. |
| `ContinueOnIgnoredError` | `bool` | Goes on to the next handler when `ErrorHandler` returns nil. |
<!-- end table -->

## One of several schemes

A route can accept a token or a key. The `jwt` middleware lets a bad token through when its `ErrorHandler` returns nil and `ContinueOnIgnoredError` is set. With the flag, it calls `Next` itself, so errors from later handlers come back through it.

Without the flag, the request also goes on, but errors from later handlers do not pass back through `jwt`. The `keyauth` after it uses `Skip`, a `func(c *celeris.Context) bool` that every package takes, to step aside when a token was accepted:

```go file=auth/auth.go region=stack
```

A valid token passes `jwt`, and `keyauth` skips the request. A request with a valid key passes, with or without a bad token. A wrong key, a bad token with no key and a request with neither are answered with 401.

## What the three share

A failure reaches `ErrorHandler`, a `func(c *celeris.Context, err error) error`, and what it returns is answered. Unset, the failure is answered with 401. `SuccessHandler`, a `func(c *celeris.Context)`, runs after a successful check and before the rest of the chain.

`Skip` and `SkipPaths` leave requests out, and `SkipPaths` is matched exactly. The sentinel `ErrUnauthorized` is the same error in each package, so one `errors.Is` matches a failure from any of them.

## Sessions

[`middleware/session`](https://pkg.go.dev/github.com/goceleris/celeris/middleware/session) keeps data on the server, and the client holds only a cookie with the session ID. Change the session before you write the response, because the cookie goes out with the headers. Call `Regenerate` at login, so that an ID given out before the login does not become a signed-in one:

```go file=auth/auth.go region=session
```

`/login` checks the password with your function before it signs the client in. `/me` answers 401 until then, and again after `/logout`, where `Destroy` removes the session and clears the cookie. `CookieSecure` is off by default, so set it when the site is served over HTTPS.

The change a request makes is in the store before its response reaches the client, so the next request finds it, however slow the store is. `WriteBehind` moves the write after the response: faster, and an update is lost if the process dies in between. The example closes the middleware at shutdown with the closer that `NewWithCloser` returns, so that queued writes finish.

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
| `CookieMaxAge` | `*int` | The `Max-Age` of the cookie, in seconds. 86400, one day, by default. |
| `CookieSecure` | `bool` | Sends the cookie over HTTPS only. Off by default. |
| `CookieHTTPOnly` | `*bool` | Keeps the cookie from scripts. On by default. |
| `CookieSameSite` | `celeris.SameSite` | The `SameSite` of the cookie. `Lax` by default. |
| `IdleTimeout` | `time.Duration` | How long a session may go unused. 30 minutes by default. |
| `AbsoluteTimeout` | `time.Duration` | How long a session lives in all. 24 hours by default. |
| `KeyGenerator` | function | Makes a new session ID. |
| `ErrorHandler` | function | Answers a failed store operation. Unset, the error goes up the chain. |
| `WriteBehind` | `bool` | Writes to the store after the response, from a queue. |
| `SaveUnmodified` | `bool` | Saves a new session, and sends its cookie, even when the handler does not change it. |
<!-- end table -->
