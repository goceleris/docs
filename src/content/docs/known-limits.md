---
title: Known limits
description: What Celeris does not do yet, what happens when you meet each limit, and what to do instead.
group: Reference
order: 4
---

These are the limits a working program can meet. Each one says what happens, what to do instead, and which issue tracks it.

## A context ends with its handler

Outside a race or validation build the server reuses a `Context` for a later request. A goroutine that keeps one after its handler returned can read that other request and write to it. A race or validation build never reuses a `Context`, and panics when one kept past its handler is used.

Call `Copy` before the handler returns to keep reading the request. Or copy what you need before it returns:

```go file=core-concepts/concepts.go region=background
```

Neither build catches a string or byte slice read from the context earlier and kept. It points into a buffer the next request reuses, so copy it before returning, or use `Copy`.

To keep writing the response, call [`Detach`](/docs/core-concepts#the-contexts-lifetime) first.

## No TLS on the Linux engines

The server has no TLS settings. For HTTPS, put a [proxy](/docs/deployment#the-proxy) in front of it, or give a TLS listener to a `Std` server:

```go file=knownlimits/limits.go region=https
```

The Linux engines take only the `*net.TCPListener` that `net.Listen` returns for TCP. They refuse a TLS listener, or any wrapper of one, before the server starts, with an error that names its type, and they close it. Tracked in [celeris#446](https://github.com/goceleris/celeris/issues/446).

## Engines and platforms

- `io_uring` needs Linux 5.19 or later, and `Adaptive` runs on `epoll` below that. `epoll` needs Linux 5.10 or later. On other systems only `Std` starts.
- On the Linux engines over HTTP/1.1, `Shutdown` cuts the response of a request taken over with `Detach` that is still being written. What is already queued is sent. Tracked in [celeris#1801](https://github.com/goceleris/celeris/issues/1801).
- `Workers: 1` is refused at start. Leave `Workers` unset, which gives at least 2, or write `max(2, runtime.GOMAXPROCS(0))`. Tracked in [celeris#1379](https://github.com/goceleris/celeris/issues/1379).
- On `io_uring`, `Hijack` returns an error on every route once one route is `Async` or `AsyncHandlers` is set. This includes `Adaptive` while it runs on `io_uring`.
- Busy polling of accepted sockets is off by default. [`SocketBusyPoll`](/docs/configuration#socketbusypoll) turns it on for the Linux engines.

## A listener on the Linux engines

On `epoll`, `io_uring` and `adaptive`, a listener given to `StartWithListener` is closed and the engine binds the address itself. If another socket takes the port in that moment, the start fails with `ErrAddrInUse`.

A server started on `Config.Addr` has no such moment. A listener shared with another process needs the `Std` engine. Tracked in [celeris#1657](https://github.com/goceleris/celeris/issues/1657).

## Streams on HTTP/1.1

These apply to the Linux engines:

- Over HTTP/1.1, a streamed response is cut once 64 MiB of it wait unsent. `Client.Send` without a queue and a `Broker` subscriber wait for a slow client, as [Slow clients](/docs/sse#slow-clients) shows.
- `SendComment`, `WritePreparedEvent` and WebSocket writes do not wait. With a `StreamWriter`, [pace the writes yourself](/docs/streaming#a-client-slower-than-the-stream).
- When `epoll` cuts a detached stream, the bytes still queued are lost. Tracked in [celeris#1539](https://github.com/goceleris/celeris/issues/1539).
- Over HTTP/1.1, a client that reads nothing is noticed only once the kernel's send buffer for it is full, which can take 4 MiB. The connection closes about `WriteTimeout` later. [`SocketSendBuf`](/docs/configuration#socketsendbuf) makes the buffer smaller. Tracked in [celeris#1512](https://github.com/goceleris/celeris/issues/1512).
- `WriteTimeout` watches what the client's kernel acknowledges, not what the client reads. A client with a full receive buffer acknowledges nothing until enough of it is free. So a client that reads in small pieces can be cut like one that has stopped.
- A client that keeps the bound satisfied can hold a detached stream, and up to 64 MiB queued for it, for as long as it does. With `WriteTimeout` at `-1` there is no bound at all. Tracked in [celeris#1744](https://github.com/goceleris/celeris/issues/1744).

On `Std` with `WriteTimeout` at `-1`, closing an SSE client that reads nothing does not end its stream until the client leaves. A call to `Client.Close` waits that long too. Tracked in [celeris#1760](https://github.com/goceleris/celeris/issues/1760).

## HTTP/2

These apply to the Linux engines:

- An SSE route must be `Async`, or the request gets a 500. A stream loop of your own holds the event loop until it returns, unless its route is `Async`. Tracked in [celeris#1505](https://github.com/goceleris/celeris/issues/1505).
- A `StreamWriter` on a route that is not `Async` holds the whole response in memory, with no limit. Tracked in [celeris#1540](https://github.com/goceleris/celeris/issues/1540).
- Data that the client's windows allow is queued on the connection, up to 64 MiB. A client that grants large windows and stops reading reaches that limit, and a write past it is refused.
- Over HTTP/2, a write from an `Async` route waits for the client's flow-control window instead of queueing.
- A response that the client never reads can stay for up to 8 times `WriteTimeout`, or 17 times while other streams keep the connection busy. A stream that waits for the client's flow-control window is judged on the window the client grants, not on what its kernel acknowledges.
- With `WriteTimeout` at `-1`, a write that waits for the client's window waits until the client grants it or the connection ends. Cancelling a context derived from the request does not end that wait. Closing an SSE client does. Tracked in [celeris#1760](https://github.com/goceleris/celeris/issues/1760).

## Timeouts and headers

- On `io_uring`, a few deadlines are met about a second late, or two on a paused worker. Among them are a WebSocket's idle deadline and those of a connection inside an `Async` handler. Tracked in [celeris#1489](https://github.com/goceleris/celeris/issues/1489).
- When a client accepts no encoding that `compress` offers, a handler that sets `Vary` drops `Accept-Encoding` from it. Tracked in [celeris#1420](https://github.com/goceleris/celeris/issues/1420).

## Middleware

- With many concurrent requests on one key, the memcached rate-limit store refuses some below the limit. For a key like that, use the in-memory or the Redis store. Tracked in [celeris#1869](https://github.com/goceleris/celeris/issues/1869).

## Database clients

The [PostgreSQL](/docs/postgres), [Redis](/docs/redis) and [memcached](/docs/memcached) clients are in beta, and so is [WebSocket](/docs/websocket).

- None of them supports TLS. PostgreSQL refuses `sslmode=require` and stricter, Redis refuses a `rediss://` address, and memcached has no authentication either. Tracked in [celeris#1550](https://github.com/goceleris/celeris/issues/1550).
- PostgreSQL accepts `sslmode=prefer` and `allow`, but connects in cleartext and prints a warning.
- An error from a write does not prove that the write did not happen. Do not repeat an `INSERT`, a `Commit` or an `Incr` blindly. Tracked in [celeris#1470](https://github.com/goceleris/celeris/issues/1470) and [celeris#1460](https://github.com/goceleris/celeris/issues/1460).
- On Linux, a Redis write of 4 MiB or more can fail. [Replies](/docs/redis-replies#known-limits) shows when. Tracked in [celeris#1357](https://github.com/goceleris/celeris/issues/1357).
- A memcached client without `WithEngine`, or on a server with `Async` routes, can hand out an idle connection that the server has closed. That call fails and is not retried.

## PostgreSQL

- `Pool` scans a NULL into a plain `*int64`, `*string` or `*bool` as the zero value, with no error. [Scan into a type that can hold NULL](/docs/postgres-types#reading-columns). Tracked in [celeris#1558](https://github.com/goceleris/celeris/issues/1558).
- On a query with arguments, an extension or user-defined type such as `hstore` arrives in binary, and no option asks for text. Cast it in the query with `::text`. Tracked in [celeris#1560](https://github.com/goceleris/celeris/issues/1560).
- Notifications cannot be received. A direct connection refuses `LISTEN`, and a connection on the event loop accepts it and drops what arrives. Tracked in [celeris#1480](https://github.com/goceleris/celeris/issues/1480).
- On a direct connection, a call whose deadline passes does not return at once. The driver takes up to 1 second to cancel the statement and up to 30 to read the rest of its reply. Tracked in [celeris#1466](https://github.com/goceleris/celeris/issues/1466).
- On the event loop, calls made right after the server closed a connection can fail with `file descriptor not registered`. Tracked in [celeris#1465](https://github.com/goceleris/celeris/issues/1465).
- A connection keeps its `SET` state when it goes back to the pool, and `database/sql` does not clear it after a `Commit` or a `Rollback`. Tracked in [celeris#1409](https://github.com/goceleris/celeris/issues/1409).
- `WithMaxIdleTime` has no effect while `WithHealthCheck` is shorter, because the check counts as a use. Tracked in [celeris#1458](https://github.com/goceleris/celeris/issues/1458).
- A cached query with arguments fails with SQLSTATE `26000` after `DEALLOCATE ALL` or `DISCARD ALL`, and keeps failing. `ExecContext` is not affected. Tracked in [celeris#1454](https://github.com/goceleris/celeris/issues/1454).
- With `WithStreaming`, or a `Pool` opened with `WithEngine` before the server starts, the connections share a worker. A consumer that stops reading rows stalls the others on its worker. Tracked in [celeris#1436](https://github.com/goceleris/celeris/issues/1436).
- Behind a pooler that does not track prepared statements, named statements pile up on the server. Add `auto_cache_statements=false` to the connection string. Tracked in [celeris#1462](https://github.com/goceleris/celeris/issues/1462).
