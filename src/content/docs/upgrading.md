---
title: Upgrading to 1.6
description: Move a program from Celeris 1.5 to 1.6.0, from the code that stops compiling to the behaviour that changed.
group: Getting Started
order: 4
---

v1.6.0 removes some names and changes some behaviour of v1.5. Update the module, fix what no longer compiles, then read what compiles and acts differently.

```sh
go get github.com/goceleris/celeris@v1.6.0
```

It needs Go 1.27.4 or newer.

## What most programs meet

Several choices changed. This configuration asks for what v1.5 did, and you can keep the lines you need:

```go file=upgrading/upgrading.go region=settings
```

- `ClientIP` returns the address of the peer. It reads `X-Forwarded-For` and `X-Real-Ip` only from a [trusted proxy](/docs/deployment#the-proxy).
- Rate limiting and logs follow `ClientIP`. Behind a load balancer all clients share one limit until you name it in `TrustedProxies`.
- `ratelimit` counts each client address. In v1.5.11, without a proxy header, it counted each connection by itself. To count each connection again, set `KeyFunc` to return `c.RemoteAddr()`.
- A request body over 4 MiB is refused with 413, or with a stream reset over HTTP/2 on the Linux engines. v1.5 allowed 100 MiB. To remove the limit, set `MaxRequestBodySize` to -1. `ToHandler` keeps its own limit of 100 MiB.
- A `HEAD` request to a `GET` route is now answered, where v1.5 answered 405.
- An `OPTIONS` request to a path with routes now gets 200 with an `Allow` header listing its methods, `HEAD` included, where v1.5.11 answered 405. Set `Config.DisableAutoOPTIONS` to turn this off.
- Busy polling of sockets is off.

Four more changes need a look at your code:

- In v1.6.0, middleware added with `Server.Use` runs for every request that reaches the router, including one that matches no route. That is a 404, a 405 and the automatic `OPTIONS` answer. An auth, rate-limit, logging or metrics middleware sees them too. A `pprof`, `debug` or `metrics` endpoint mounted that way answers without a route, so check who may reach it.
- Once a handler has written the response and returned, the handlers after it do not run. Call `c.Next()` before you write if a later one must.
- `MaxConns` now limits the open connections of the server. v1.5 accepted it and ignored it, so check any value you set.
- `Start` fails with `ErrAddrInUse` when something else listens on the address. To share a port on purpose, set [`ReusePort`](/docs/configuration#reuseport).

A binding error is now answered 400, not 500, and arrives wrapped. Match it with `errors.As`:

```go file=upgrading/upgrading.go region=binderror
```

## Code that no longer compiles

Each name on the left is gone or has changed.

| In v1.5 | Write |
|---|---|
| `Async(true)` on a route or group | `Async()` |
| `Async(false)` | `Sync()` |
| `Context.Stream` | `Context.StreamReader`, with the same arguments |
| `FormValueOk` | `FormValueOK` |
| `EngineMetrics.Throughput`, which always read 0 | two readings of `RequestCount`, divided by the time between them |
| `csrf.Storage`, `session.Store` | `store.KV` |
| `csrf.MemoryStorageConfig`, `session.MemoryStoreConfig` | `store.MemoryKVConfig` |
| `ratelimit.Config.LimitReached` | `ErrorHandler` |
| `recovery.Config.ErrorHandlerErr`, or an `ErrorHandler` that takes `any` | `ErrorHandler`, which takes an `error` |
| `recovery.Config.LogLevel` read as a `slog.Level` | `LogLevel.Level()` |
| `basicauth.HashPassword` | `HashPasswordPBKDF2` to store a password, `VerifyPassword` to check one |
| `cache.Config.Singleflight` | `DisableSingleflight`, with the opposite meaning |
| `cache.Config.RespectCacheControl` | nothing: delete it, since `false` had no effect |
| `swagger.OAuth2Config.UsePKCE` | `DisablePKCE`, since PKCE is now on |
| `AcquireTestContext` and the other test hooks of the root package | `celeristest.NewContext` and its `With` functions |
| `TestStream` and `SetTestStartTime` of the root package | nothing: they have no replacement |
| `postgres.ErrNoLastInsertId` | `postgres.ErrNoLastInsertID` |
| `ReplayStore` of `sse.Config` | `ReplayStore` of `sse.BrokerConfig`, on the `Broker` the client subscribes to |
| `sse.KVReplayStoreConfig.AsyncAppend`, `AsyncAppendConcurrency` and `sse.DefaultAsyncAppendConcurrency` | nothing: the store writes each event before `Append` returns |
| the reply types of the `redis/protocol` and `postgres/protocol` packages | `redis.Value`, `redis.KV`, `redis.Type`, `postgres.PGError` |

The engine, adaptive, probe, resource and protocol packages moved under `internal` and cannot be imported. Choose an engine with `Config.Engine`. Detecting kernel features and building an engine directly have no replacement.

## The server

### Start, stop and engines

- `Start` refuses a timeout or size limit below -1, and a negative `Workers`, `MaxConns` or buffer size. Write `ReadTimeout: -1` for none.
- On the Linux engines, `StartWithListener` refuses a listener that is not a `*net.TCPListener`. Use `Std` for a wrapped one.
- `Shutdown` waits for the requests in flight on every engine until its context ends, and then runs the `OnShutdown` hooks. It does not wait for a detached one over HTTP/1.1 on the Linux engines.
- `StartWithContext` and `Shutdown` return when the deadline passes on every engine, with a handler still running or not. The handler is not stopped.
- `PauseAccept` works on `Adaptive`. Only `Std` returns `ErrAcceptControlNotSupported`.
- `Adaptive` goes back to epoll when the load falls. In v1.5.11 a server that had switched to io_uring stayed there unless io_uring failed.
- `io_uring` needs Linux 5.19 by version number, also on a vendor kernel that carries the newer features.
- On a host whose CPUs differ in speed, the default `Workers` can be lower than in v1.5.11, which started `GOMAXPROCS` loops. `EngineInfo().Metrics.Workers` and the driver pools sized from it are then smaller. Set `Workers` to keep the old count.
- A `Workers` above the number of big cores puts more than one loop on a fast core. [CPU pinning](/docs/cpu-pinning#hosts-with-big-and-little-cores) has the rate against v1.5.11.
- `AsyncHandlers` answers true on a server that has `Async` routes and no `Engine` set.
- With `Config.AsyncHandlers` set or an `Async` route, a chain that blocks on unmatched requests no longer holds an engine worker for each of them. [Middleware](/docs/middleware) says when the router moves it. [The measurement lists each case.](https://github.com/goceleris/probatorium/blob/4e8e76057370b7114f8aaa32f9840565a40c8d10/docs/results/unmatched-adaptive-cost-v1.6.0.md)
- The Linux engines send TCP keep-alive probes, as `Std` does. v1.5.11 kept the connection of a client that vanished from an idle stream until the server stopped.

### Requests and responses

- `SetHeader` leaves one value for its name. Use `AddHeader` for several.
- A `Content-Type` or `Content-Length` set with `SetHeader` no longer adds a second line to the one of the body method.
- `Hijack` after `Detach` returns `ErrHijackAfterDetach`. Hijack first.
- With `MaxConns` set, `Hijack` returns a wrapper, so an assertion to `*net.TCPConn` fails. Assert to `interface{ NetConn() net.Conn }` and take the connection from that.
- Several `Cookie` lines arrive as one header, joined with `"; "`. Read cookies with `c.Cookie`.
- `Scheme` returns `http` or `https` and nothing else a client sends. Behind a proxy that ends TLS, set it with the [proxy middleware](/docs/middleware-routing-helpers).
- A handler run through `Adapt` sees the peer in `RemoteAddr`, which was empty, and a `Body` that is never nil.
- A header that a handler run through `Adapt` or `adapters.ReverseProxy` sets replaces the one a middleware had set. `Set-Cookie`, `Vary` and `Link` are among those that are added instead.
- `ToHandler` waits for a handler that called `Detach`: `ServeHTTP` returns once the function `Detach` gave you is called, and the `Context` is released only then. A function that is never called keeps `ServeHTTP` from returning.

### Streaming and detached handlers

- A write to a `StreamWriter` after the handler returned without `Detach` returns `ErrStreamEnded` and sends nothing, on every engine. On epoll, io_uring and Adaptive over HTTP/1.1, v1.5.11 returned nil.
- In a race or validation build, a `Context` is never reused, and a method called on one after its handler returned panics. v1.5.11 reused it in every build. `Context.Copy` keeps a read-only copy of the request for a goroutine that outlives the handler.
- On epoll, io_uring and Adaptive over HTTP/1.1, `Write` and `Close` return an error once the client has gone, where v1.5.11 returned nil. Before `Detach`, `Flush` returns only an error that an earlier write returned. A client that left since that write is reported by the next `Write` or `Close`.
- A handler that calls `Detach` and returns an error must still call the function it got. v1.5.11 sent the error when the handler returned. On the Linux engines over HTTP/1.1, the answer now waits for that call.
- `WriteHeader` on a `StreamWriter` also sends, with a final status, the response headers set on the context. v1.5.11 dropped them.
- On the Linux engines over HTTP/1.1, the server closes the connection after the response of a detached request. v1.5.11 left it open.
- On `Std`, a handler that fails after its stream began cuts the response. v1.5.11 ended it as if it were whole.

## HTTP/2

- On the Linux engines `ReadTimeout` applies to each request. A request that is not complete in time gets 408, so raise it for slow uploads.
- A response whose client takes less than 64 KiB of what waits in one `WriteTimeout` is reset.
- `EnableH2Upgrade` set to false now turns the upgrade off when `Protocol` is `Auto`.
- On `Std` with `Protocol: H2C`, an `Upgrade: h2c` request is upgraded only when `EnableH2Upgrade` is set to true.
- An `h2c` upgrade needs exactly one `HTTP2-Settings` header that decodes. Any other request is served as HTTP/1.1.
- An HTTP/2 response no longer carries `Connection`, `Keep-Alive`, `Proxy-Connection`, `Transfer-Encoding`, `Upgrade`, or `TE` with a value other than `trailers`. It carries no field that a `Connection` value names, in any letter case. A handler that set one used to produce a response that clients treat as malformed.
- On `Std`, a handler's own `Connection: close` no longer starts a GOAWAY on HTTP/2.
- `Std` applies `InitialWindowSize`, and raises a value below 65,535 to that.

## Routing

- A path that stops inside a static prefix matches the parameter route. With `/search` and `/:name`, `GET /se` reaches `/:name` instead of getting 404.
- `GET /` reaches a root catch-all when no `/` route exists.
- A trailing slash is never removed. `/users/42//` is `/users/42/`, which is a 404 unless you register it.
- A catch-all at its own prefix has the value `"/"`, not `""`.
- Two routes of one method that name a parameter differently at one position, such as `/u/:id/:x` and `/u/:name/edit`, panic.
- A pattern with `//`, or with `*` inside a segment, panics when you register it.
- A directory under `Static` is a 404, not a 400. The [static middleware](/docs/static-files) serves an index file.
- A catch-all registered twice takes the second name.

## Binding

- `BindAll` applies a `default` only when no source supplied the field. In v1.5 it could replace a value from the path.
- `BindQuery` after `BindParams` can still replace that value, so use `BindAll` to combine sources.
- `BindQuery` and `BindForm` return a 400 for input that does not decode. v1.5 returned nil.
- An empty query or form value counts as absent, except for a string or a bool. An empty path parameter or header is always absent.
- `ErrEmptyBody` is answered 400. Match it with `errors.Is`.
- The fields of embedded structs now bind. A `-` tag on the embedded struct leaves its fields out of the source it names, and the other sources still bind them.
- A tag such as `query:"id,omitempty"` binds the name `id`.
- A `default` that does not fit its field fails the request with 500. With `BindAll` that is every request that binds the struct.
- Through `ToHandler`, a returned `HTTPError`, a binding failure among them, is answered with its own status, not 500.

## Middleware

- `healthcheck`: an empty path keeps its usual value, and `New` panics when two probes end up with one path. Turn a probe off with `DisableLive`, `DisableReady` or `DisableStart`.
- `recovery`: a `StackSize` of 0 means 4096. `DisableLogStack` drops the whole `panic recovered` log entry, not only the stack.
- `csrf`: a `CookieMaxAge` of 0 means one day. Use -1 for a session cookie, which 0 used to mean.
- `compress`: a `MinLength` of 0 means 256, and the preferred order is `gzip`, `zstd`, `br`. Your own `Encodings` order decides between encodings of equal weight.
- A wildcard in `Negotiate`, `AcceptsEncodings` and `AcceptsLanguages` matches only what the header does not list. Only the first 64 entries are read.
- `ratelimit` with `SlidingWindow` admits the configured limit per window under steady demand. v1.5 admitted one fewer.
- `cache` now shares one handler run among concurrent misses unless you set `DisableSingleflight`.
- Do not replace `RespectCacheControl: false` with `IgnoreCacheControl: true`. That stores responses marked `private` or `no-store`, and serves them to others.
- `cache` no longer stores a response marked `no-cache` or `max-age=0`, or one whose `Cache-Control` it cannot read. `IgnoreCacheControl` turns that off.
- `cache` gives its store 1 second to save a response. Raise `SetTimeout` for a slow remote store.
- `singleflight` puts `Accept-Encoding` in its key and does not share conditional writes. Compare the error a waiter gets with `errors.Is`.
- `circuitbreaker` ignores requests that match no route. Set `CountUnmatched` if a `NotFound` handler calls the service it protects.
- `timeout`: `Deadline` reports an earlier deadline of the parent. A handler that returns after it gets 503, unless it has already written its response.
- `basicauth`: `VerifyPassword` does not accept SHA-256 digests, so hash the passwords again. Never compare two hashes, because each one has a new salt.
- `session` saves before the response leaves. If the save fails, your `ErrorHandler` answers and no new session cookie is sent. With `WriteBehind` it saves later.
- `jwt` now applies `WithIssuer`, `WithAudience` and `WithSubject` to claims structs of your own, so check that your tokens carry those values.
- `jwt.New` panics if you set one of those and your claims struct does not embed `jwt.RegisteredClaims`.
- `static` and `Static` treat dot files as missing, except `.well-known`. In the middleware, `DotfilesAllow` serves them.
- Both now panic when their root resolves to `/`, as `.` does when the working directory is `/`.
- With `Compress`, `static` sends the `ETag`, 304 and range of the variant it serves. The `ETag` of an uncompressed file read from `FS` is a hash of its content.
- `swagger` serves its page from the binary. For Scalar or ReDoc, set `CDN` or `AssetsPath`.
- The default `swagger` page loads its files from `{BasePath}/assets/`, so those requests must reach the middleware.
- With `CDN` set, `swagger` loads from `cdn.jsdelivr.net`, which your content security policy must allow.
- `otel` leaves `server.address` off metrics unless you set `MetricServerAddress`.
- `protobuf` drops unknown fields unless you set `KeepUnknownFields`.
- `logger`, `metrics` and `otel` record the status of the error a handler returned. v1.5.11 recorded 200.
- An `idempotency` retry whose first response cannot be given again gets 409. v1.5.11 gave it a broken or empty response.

## Server-sent events and WebSocket

- An SSE route reached over HTTP/2 on a Linux engine needs `Async`, or the request gets 500.
- On the Linux engines over HTTP/1.1, `Send` without a queue waits for a client that is more than 4 MiB behind.
- A `Broker` subscriber that reads slowly now fills its queue, so its slow subscriber policy runs.
- `Publish` does not wait for a slow client, but it can wait for your `OnSlowSubscriber` function.
- On the Linux engines over HTTP/1.1, a `Send`, `SendComment`, `WritePreparedEvent` or heartbeat to a `Broker` subscriber can wait behind a client that is more than 4 MiB behind.
- The unsubscribe function of `Broker.Subscribe` can wait until the client has read what is queued. Return when `Client.Context` is done, and keep `WriteTimeout` finite.
- What you send from `OnConnect` is held and written after the response headers.
- A client's own `Send` is no longer recorded or replayed. The `Broker` records what it publishes.
- `Client.Send` writes the ID you give. A stream that no `Broker` replays has no resume, so read `LastEventID` and send what was missed.
- A `Broker` with a `ReplayStore` and no `OnSlowSubscriber` now closes a slow subscriber, and the client is caught up from the store when it reconnects. To keep dropping events, set `OnSlowSubscriber` to a function that returns `BrokerPolicyDrop`.
- A `websocket` connection allows one open `NextWriter` at a time. Close it before you ask for the next.
- After the server drops a WebSocket client that is too far behind, the next write returns an error. It matches `websocket.ErrWriteClosed` with `errors.Is`.

## PostgreSQL

`database/sql` now opens direct connections, where each caller reads its own result. `WithStreaming` on the `Connector`, or `streaming=true` in the connection string, keeps the event loop of v1.5.

A `Connector` bound with `WithEngine` to a Linux engine server that has started is direct all the same.

On a direct connection:

- The whole result is read before the first row, and a result over 64 MiB fails with `ErrResultTooBig`. `WithMaxResultBytes` raises the limit.
- `LISTEN` and `UNLISTEN` return `ErrDirectModeUnsupported`.
- A statement ended by its context returns the error of the context, such as `context.DeadlineExceeded`, not SQLSTATE 57014.
- After the server restarts, the first statement on each idle connection fails with SQLSTATE 57P01. A running statement can too, so check a write before you repeat it.
- `WithEngine` and `WithSocketBusyPoll` on the `Connector` do nothing without `WithStreaming`.

On every connection:

- After `Commit` or `Rollback`, a `Tx` returns `ErrTxDone`. `Commit` of a transaction the server rolled back returns `ErrTxCommitRollback`.
- `Exec("BEGIN")` on a `Pool` returns `ErrTxLeftOpen`. On a `*sql.DB` it drops the connection without an error. Use `BeginTx`.
- A query in which two statements return rows is an error, and so is `COPY` through `Query` or `Exec`. Use `CopyFrom` and `CopyTo`.
- `Rows.Close` returns the error the result ended with, so check it.
- A statement that fails with SQLSTATE 0A000 on its first call, because the schema changed before its bind, is dropped from the cache. That call returns the server's error, and the next call prepares the statement again.
- A statement started while streamed rows are open returns `ErrRowsOpen`.
- A `Pool` without `WithEngine`, or on a server with `Async` routes or a running Linux engine, stops a result at 64 MiB too. `Rows.Err` returns `ErrResultTooBig`.
- Each running statement holds its own result, so many large reads at once hold many times 64 MiB.
- `connect_timeout` bounds the dial and the startup together. Without it a connect ends after 10 seconds, where v1.5.11 set no limit.
- A pool no longer opens more than `MaxOpen` connections. A call waits for a free one instead.
- A call still waiting when the pool is closed returns `ErrPoolClosed`.

Column types changed as well:

- `time`, `timetz`, `interval`, `inet`, `cidr`, `macaddr`, `macaddr8` and `oid` are decoded. A `Scanner` of your own now gets a string, or an int64 for `oid`.
- Through `database/sql`, `macaddr` no longer scans into a `net.HardwareAddr`. Scan a string and parse it.
- Other built-in types the driver cannot decode, such as `money` and `point`, now arrive as the server's text.
- On a `Pool`, scanning NULL into `*float64`, `*time.Time`, `*any` or `**T` now clears it, and a destination the driver does not support is an error.
- A `*string` now gets the text of a value, not its binary bytes. A `bytea` read without arguments returns its bytes, not the hex text.
- On a query with arguments, an array of more than one dimension is an error, where v1.5.11 flattened it. Cast it with `::text`.
- With `auto_cache_statements=false`, a query with arguments still gets them in binary, and scanning one into a string is an error. Cast it with `::text`.

[PostgreSQL types](/docs/postgres-types) shows each type.

## Redis and memcached

- Reading a pipeline result before `Exec` is an error. After a successful `Exec`, call `Discard` before you queue the next batch.
- After a failed `Exec`, every command of the batch returns that error.
- `DoString`, `DoInt` and `DoBool` read a double or a boolean as RESP2 sends it. `DoSlice` returns an error for a nested reply instead of an empty string.
- A call on a closed Redis client returns an error that matches `redis.ErrClosed`.
- A `ClusterClient` no longer runs a command again on a lost primary's successor once the command may have been sent. It returns the error, and the next command goes to the new primary. The client still runs a command again when nothing was sent: a refusal before the write, or a failed dial of a new connection.
- An error of a closed memcached connection matches `memcached.ErrClosed`.
- `ClusterClient.SSubscribe` with channels in more than one slot returns a nil `PubSub` and `ErrCrossSlot`.
- A command queued on a `Tx` after `Exec` or `Discard` is not sent, and its `Result` returns an error.
- A failed dial on a Redis client returns a wrapper around the cause. Use `errors.Is` or `errors.As` on it, not a type assertion to the cause.
- `NewSentinelClient` bounds each sentinel by `DialTimeout`, so a sentinel that answers more slowly is skipped.
- `DialTimeout` bounds the handshake as well as the connect, so a server that accepts and stays silent fails the dial. The memcached driver has a handshake only with the binary protocol.
- memcached `Timeout`, 3 seconds by default, now applies to every operation. A negative value turns it off.
- With the binary protocol, `Add` on a stored key and `Replace` on a missing one return `ErrNotStored`.

The [known limits](/docs/known-limits) list what v1.6.0 does not do yet.
