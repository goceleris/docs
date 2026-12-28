---
title: What changed in v1.6.0
description: The fixes and additions of Celeris 1.6.0, with what v1.5 did and what happens now.
group: Getting Started
order: 5
---

The Linux engines on this page are epoll, io_uring and Adaptive. The [upgrade guide](/docs/upgrading) says what to change in your program.

```sh
go get github.com/goceleris/celeris@v1.6.0
```

## Core

### Responses and streams

- On `Std`, a response whose handler failed after it began is now cut, as on the other engines. Before, the client took it for complete.
- A Linux engine HTTP/2 stream that sent only an interim response now gets a final 200.
- Calling `done` on a detached `StreamWriter` response without `Close` now ends it once the handler returns, or cuts it if the handler failed. Close a `CompressedStream` before `done`.
- After `Close` returns nil, nothing more is sent for that response. Before, a late call could put bytes on the connection.
- A handler that returns without sending anything now sends the headers and cookies it set, on every engine.
- On the Linux engines over HTTP/1.1, the server now closes the connection once a detached request's response is complete. Before, it stayed open until the client closed it.
- A `StreamWriter` on the Linux engines over HTTP/1.1 now returns an error when the client has gone or the engine refuses the response. Before, `Write` and `Close` returned nil.
- A `Content-Type` set with `SetHeader` wins over the default of `String`, `JSON`, `XML`, `HTML` and `Blob`. The length is that of the body. A HEAD response keeps the length the handler declared.
- On the Linux engines over HTTP/1.1, a handler that wrote the `Content-Length` name with capitals through `SetResponseHeaders` could send two different lengths in one response. It now sends one.
- On the Linux engines, a response with a length no longer sends a `Transfer-Encoding` that a handler set. A streamed response no longer sends it twice.
- On the Linux engines over HTTP/1.1, the only header of an empty response could go out under the name `Content-Type`. That happened when its value was a common media type such as `text/plain`. The header now keeps its name.
- `SetHeader` and `SetHeaderTrust` now replace every value of the name. Before, they replaced only the first.
- `Respond`, `Negotiate`, `AcceptsEncodings` and `AcceptsLanguages` now name in `Vary` the header they read.

### Server and routing

- `Server.PauseAccept` and `ResumeAccept` now work on `Adaptive`, the Linux default. Before, they returned `ErrAcceptControlNotSupported`.
- `Shutdown` now returns, and runs the `OnShutdown` hooks, after the drain or at its deadline. Before, the Linux engines could run the hooks while handlers were still running.
- A `Start` that fails, or ends without a `Shutdown`, now releases the listener and the other things it took.
- `celeris.Adapt` and `AdaptFunc` now give a `net/http` handler the peer in `RemoteAddr`, which was empty. A request without a body has `http.NoBody` instead of nil.
- `adapters.ReverseProxy` now sends the backend the peer's address in `X-Forwarded-For`.
- A group prefix and a path that meet at a slash now make one slash. `Group("/h/").GET("/x")` is `/h/x`, where it was `/h//x`.
- File and static range requests now follow RFC 9110. A range that the file cannot satisfy gets 416, and `If-Range` is honoured.

## Engines

### Connections and timeouts

- The Linux engines now end a stream whose client reads nothing, `WriteTimeout` after the socket's send buffer fills. Before, it lived until the handler returned.
- The Linux engines now send TCP keep-alive probes, as `Std` does, so a client that vanished is noticed. A client unreachable for minutes loses its idle connection.
- A client that closes its sending side now receives the whole response, unless a handler is still streaming it. Before, it got part of it or nothing.
- A handler's `Connection: close` now ends an HTTP/1.1 connection on the Linux engines.
- Timeouts on the Linux engines now follow a monotonic clock. A clock step no longer closes a healthy connection or keeps a stalled one open.
- Timeouts that could fire long after their time now fire when due, on io_uring and on epoll without `ReadHeaderTimeout`.
- On `Std`, an SSE or other detached stream is no longer cut at `ReadTimeout` or `WriteTimeout`. `WriteTimeout` now bounds each write.

### Shutdown

- `Shutdown` now sends what is still queued and waits for HTTP/2 streams before it closes connections.
- On the Linux engines, `Shutdown` now serves connections already queued on a listener instead of resetting them.
- On `Std`, `Shutdown` now sends h2c connections GOAWAY when it starts, and `IdleTimeout` applies to them.
- On `Adaptive`, `Shutdown` now tells every response to close, also while an engine switch is under way. Before, a response sent during the switch had no `Connection: close`.

### HTTP/1.1 and HTTP/2

- On the Linux engines, the `Date` header of HTTP/1.1 responses ended in UTC. It now ends in GMT, as HTTP requires, so strict clients can read it.
- A handler's own `Date` header now replaces the server's over HTTP/1.1, instead of being sent beside it.
- On the Linux engines, HTTP/2 responses now carry a `Date` header, as HTTP/1.1 ones do. Before, they had none.
- HTTP/2 responses no longer carry `Connection`, `Transfer-Encoding` and the other connection fields. A client could reset the stream and receive nothing.
- A response of 4 MiB or more from a handler on the Linux engines now arrives whole. Before, it could be lost or cut.
- Pipelined responses now stay in order and carry their own bodies. Before, a body could be another request's.
- A chunked request body that arrives in several reads is now served. Before, the Linux engines answered 400.
- A `StreamWriter` response whose handler returns without `Close` now ends. A broken one is cut instead of looking complete.
- A 64 MiB HTTP/2 response now completes on the Linux engines, where it failed or hung.
- Over HTTP/2, a handler now waits once its connection holds 4 MiB that the client has not made room for. Do not hold a lock across a response write.
- Deriving a context from `c.Context()` can no longer crash the server over HTTP/2.
- An HTTP/2 frame can no longer act on a stream that had already ended and was in use again. Before, that could cancel another request or crash the server.

### Routing, limits and platforms

- `Adaptive` now goes back to epoll when the load falls. Before, a server stayed on io_uring unless io_uring failed.
- With `MaxConns` close to the number of open connections, new connections on io_uring are about 5 % slower.
- The request that upgraded a connection to HTTP/2 now has its peer address. Before, `ClientIP`, logs, rate limits and access checks saw none for it.
- A route keeps its `.Async()` mark when a later route shares its prefix. Before, it could lose it and block the engine.
- An `.Async()` route requested with a query string now runs apart from the engine, as without one.
- On the Linux engines over HTTP/1.1, the server never moves a WebSocket or SSE upgrade off the engine by itself. Mark the route `.Async()` if code before the upgrade blocks.
- A zoned IPv6 address such as `[fe80::1%eth0]:8080` now binds on the Linux engines.
- The module now builds for Windows, where `Std` serves for development and testing.
- The module now builds for linux/386 and linux/arm. Those targets are built in CI and not tested.

## Middleware

- `session` now saves before the response that carries its cookie leaves. Before, a quick second request could start a new session.
- `session.GetInt` and `GetFloat64` now return a number after a save and load. Before, `GetInt` returned 0 for it.
- A WebSocket with `WriteBufferPool` on `Std` no longer races or panics when a ping arrives during a write.
- `singleflight`, `idempotency` and `cache` now give a waiting or repeated request the whole response or run the handler. Before, it could get an empty one.
- A cache hit and an idempotency replay now keep the handler's `Content-Type`. Before, they sent `application/octet-stream`.
- `cache` and `idempotency` no longer wedge a key when a handler panics.
- `cache`, `compress`, `etag` and `singleflight` now pass a 206 response through, instead of treating it as a whole one.
- An answer written by `OnError` behind `cache`, `singleflight`, `idempotency` or `etag` now reaches the client. Before, a default 500 replaced it.
- `overload` and `ratelimit` now give back what a panicking request took.
- The `ratelimit` sliding window now admits the configured limit, where it admitted one fewer. A refund goes to the window that counted the request.
- The `ratelimit` stores now decide a limit for concurrent requests instead of returning an error. An older clock no longer moves a bucket backward.
- The `ratelimit` memcached store answers 429 with `Retry-After`, not 500, when many concurrent requests race for one key.
- `static` now honours `q` values when it picks a pre-compressed file.
- `logger`, `metrics` and `otel` now record the status of a returned error, where they recorded 200.
- Server-sent events behind `timeout` ended at once on the Linux engines. They now run until the timeout, so skip streaming routes.
- Logs, spans, metric labels and SSE clients no longer see request strings change after the request ends.
- A recovered panic value that cannot be printed no longer ends the process.

## Drivers

The PostgreSQL, Redis and memcached drivers are in beta. These were also in v1.5.11: the failed `Commit`, the cut-off result, the statement run behind a pooler, and the wrong memcached values.

### Data and results

- A failed `Commit` left a PostgreSQL transaction usable, so later statements committed on their own. `Commit` and `Rollback` now end it.
- Behind a pooler that shares server connections, a client could run another client's prepared statement. Statement names are now random.
- A memcached or Redis request could return another request's value after a failure. A failed request is no longer reused.
- A query with two statements that return rows gave wrong columns. It is now an error.
- Redis `DoSlice` returned empty strings for numbers. It now returns their text.
- A PostgreSQL result cut off by a lost connection ended as complete. `Rows.Err` now returns an error.
- memcached reported success on a dropped binary connection. It now returns the error.
- PostgreSQL timestamps far from the present read back wrong. They now read correctly.
- A memcached `Gets` of an empty value returned a cache miss on the binary protocol. It now returns the item.
- `ServerParam` returned an empty string for every parameter. It now returns what the server reported.

### Hangs and crashes

- A statement could run after its context had ended. It is no longer sent.
- A canceled context did not stop a running statement on a `Pool` without `WithEngine`. It now does.
- Closing a PostgreSQL connection during a large result could crash the process.
- A deadline over a large result, or a second statement on an open one, could hang for good. Both now return.
- A connection with more than 256 distinct statements could hang or break. It now keeps working.
- `CopyFrom` with a short deadline could stall the pool for good. It now returns.
- A `Connector` on a started server could stop the server answering. It now connects directly.
- A pool kept a dead connection after a write error. It now discards it.
- A `COPY` sent through `Query` or `Exec` could break other callers' queries. It is now an error.
- Redis pipeline misuse panicked or blocked. It now returns an error.
- A server that accepted a connection and never answered hung the dial. The dial now times out.
- A cancel for one PostgreSQL statement could fail the next one on the connection. It no longer does.

### Redis clusters and other clients

- A Redis cluster PubSub now follows its channel to another node. Messages published while it moves are lost.
- A Sentinel client now moves on from a lost sentinel to the next address, where it stayed on the lost one.
- Closing a cluster or sentinel client during a failover or refresh no longer leaks a connection or panics.
- A driver opened right after `Start` no longer panics or races.
- A data race in the Redis cluster client is fixed.
- `database/sql` now accepts `sql.Null*`, `driver.Valuer`, `json.RawMessage` and unsigned or small integers as arguments.

## Added API

Everything in this list is new in v1.6.0. The [API reference](https://pkg.go.dev/github.com/goceleris/celeris) has the signatures.

### Root package

- `Config.DisableAutoHEAD` and `Config.DisableAutoOPTIONS` switch off the automatic answers. `Config.ReusePort` shares an address on purpose.
- `Config.SocketBusyPoll` turns busy polling on, and `Server.SocketBusyPoll` reads it.
- `Config.DisableDeferAccept` turns deferred accept off. `Config.GCPercent` sets the garbage collector target, only when you set it.
- `ErrAddrInUse`, `ErrHijackAfterDetach`, `ErrStreamRefused` and `ErrStreamEnded` report the new refusals.
- `Context.Copy` returns a `RequestCopy`, a read-only copy for a goroutine that outlives the handler. It does not hold the body.
- `StreamWriter.Unsent` and `WaitDrain` let a producer keep pace with a slow client. `ErrWaitBeforeDetach` and `ErrWaitOnLoop` say where you cannot wait.
- `EngineMetrics` has many more counters, among them `ConnLimitRejected`.

### Middleware packages

- `cache.Config` gains `DisableSingleflight`, `IgnoreCacheControl` and `SetTimeout`.
- `healthcheck.Config` gains `DisableLive`, `DisableReady` and `DisableStart`.
- `static.Config` gains `Dotfiles` and `AllowFilesystemRoot`.
- `swagger` gains `Config.CDN`, `OAuth2Config.DisablePKCE`, `UIConfig.ValidatorURL` and constants for the pinned versions.
- `basicauth` gains `HashPasswordPBKDF2`, `VerifyPassword` and `PBKDF2Iterations`.
- `memcachedstore.Store.ExhaustedTotal` counts the requests refused because they lost every race for their key.
- `circuitbreaker.Config.CountUnmatched` makes the breaker count requests that match no route.
- `otel.Config.MetricServerAddress` puts `server.address` back on metrics.
- The `Broker` counts replay errors, dropped events, and closed and removed subscribers, with `ReplayErrors`, `DroppedEvents`, `ClosedSubscribers` and `RemovedSubscribers`.
- `protobuf.Config.KeepUnknownFields` keeps fields the message does not know.

### Drivers

- All three drivers gain `PoolWorkerStats`, `ServerProvider`, `ErrQueueFull` and `ErrUnknownFD`. `postgres` and `redis` gain `PoolStats`.
- `postgres` gains `Connector.WithStreaming`, `WithMaxResultBytes` and `WithSocketBusyPoll`, and the package option `WithMaxResultBytes`.
- `postgres` gains codec registration with `RegisterType`, `LookupOID` and `TypeCodec`, and the values `PGInfinity` and `PGNegInfinity`.
- `postgres` gains the errors `ErrInvalidLength`, `ErrRowsOpen`, `ErrTxCommitRollback`, `ErrTxDone` and `ErrTxLeftOpen`.
- `redis` gains `WithSocketBusyPoll`, a `SocketBusyPoll` config field, and `ErrPubSubConnDown`, `ErrProtocolOversizedArray` and `ErrProtocolOversizedBulk`.

## Performance

Streamed responses of only a few bytes are about 5 % slower on x86-64. Each one pays a fixed cost at its start and end, so long streams and server-sent events barely notice it.
