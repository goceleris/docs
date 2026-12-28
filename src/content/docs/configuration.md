---
title: Configuration reference
description: Every Config field with its default, grouped by what it controls.
group: Reference
order: 1
---

`celeris.New` takes one struct, `celeris.Config`, and an empty one listens on `:8080` with the engine of the platform. This sets three fields and leaves the rest at their defaults:

```go file=configuration/config.go region=config
```

The struct is in the [API reference](https://pkg.go.dev/github.com/goceleris/celeris#Config).

## Zero, -1 and refused values

A field left at zero keeps its default. For a timeout or a size, `-1` means no limit. A value below `-1` is refused: `Start` returns a configuration error such as `config validation: readTimeout must be >= -1, got -5s`.

`Workers` below 2 and a negative `MaxConns`, `BufferSize` or socket buffer are refused too.

## Network and protocol

<!-- table: network -->

### `Addr`

Type `string`. Default `:8080`.

The TCP address to listen on. Port 0 asks for a free port, which `Server.Addr` reports once the server runs.

### `Protocol`

Type `Protocol`. Default `Auto`.

`HTTP1`, `H2C` or `Auto`. `Auto` detects HTTP/1.1 or cleartext HTTP/2 on each connection.

### `Engine`

Type `EngineType`. Default: Adaptive on Linux, Std elsewhere.

`Adaptive`, `IOUring`, `Epoll` or `Std`. [Engines](/docs/engines) says what each one does.

### `Workers`

Type `int`. Default: `GOMAXPROCS`, lower on a host whose CPUs differ in speed, and on `io_uring` under the locked memory limit ([CPU pinning](/docs/cpu-pinning#how-many-loops)).

The number of event loops on the native engines. A value you set must be at least 2. On a host with big and little cores the default is at most one loop for each core that is not little.

### `WorkloadHint`

Type `WorkloadHint`.

Chooses the engine `Adaptive` starts on. `WorkloadHighConcurrency` starts it on io_uring when the kernel allows and `Protocol` is not `H2C`. Every other value starts it on epoll. [Engines](/docs/engines#choosing-the-start-engine) says when io_uring is used.

### `EnableH2Upgrade`

Type `*bool`.

A `*bool` that decides whether `Upgrade: h2c` on an HTTP/1.1 request is honoured. Unset, it is on for `Auto` and off for `HTTP1` and `H2C`.

### `DisableDeferAccept`

Type `bool`.

Turns off `TCP_DEFER_ACCEPT` on the listen sockets of the epoll and io_uring engines. A pause of accepting then closes them at once, where it otherwise lingers for about 1.5 seconds.

### `TrustedProxies`

Type `[]string`.

The CIDR ranges of the proxies whose `X-Forwarded-For` and `X-Real-Ip` the server trusts. When it is empty, `ClientIP` returns the address of the peer. [Client address and proxies](/docs/middleware-routing-helpers#client-address-and-proxies) has the rules.

### `ReusePort`

Type `bool`.

Shares `Addr` with other servers on purpose, on Linux only. Without it a server refuses to start on an address that already has a listener, with an error that matches `ErrAddrInUse`. Connections a stopped server left in TIME_WAIT do not count.

On the Linux engines only the process that joins needs it, and on `Std` every process on the address. On macOS, Windows and FreeBSD a server with it set fails to start. [Restart without refusing connections](/docs/graceful-shutdown#restart-without-refusing-connections) uses it.
<!-- end table -->

## Timeouts

<!-- table: timeouts -->

### `ReadTimeout`

Type `time.Duration`. Default `60s`.

Bounds reading the whole request. `-1` means no timeout.

### `ReadHeaderTimeout`

Type `time.Duration`. Default `10s`.

Bounds reading the request line and the headers, so a client that sends them a byte at a time is cut off. `-1` turns it off.

On the Linux engines, a connection that sends nothing is closed a second later than this. They see a connection only when its first byte arrives or a second has passed. [`DisableDeferAccept`](#disabledeferaccept) removes the wait.

### `WriteTimeout`

Type `time.Duration`. Default `60s`.

On `Std`, the most time the server may take to write a response, from the request's headers. A client that reads slowly can receive the end of it later. On the Linux engines, it is how long a client may take no byte of a response before the connection closes. A long download to a client that reads as data arrives is not cut by it.

[Write timeouts](#write-timeouts) has the details. A detached stream, such as server-sent events, is not cut by it as a whole.

### `IdleTimeout`

Type `time.Duration`. Default `600s`.

How long a keep-alive connection may be idle.

### `ShutdownTimeout`

Type `time.Duration`. Default `30s`.

The one deadline for draining the requests in flight and then running the `OnShutdown` hooks, after the context given to `StartWithContext` is cancelled. [Graceful shutdown](/docs/graceful-shutdown) has the sequence.
<!-- end table -->

The Linux engines count these timeouts on a clock that does not step, so a change of the system time cuts no connection.

### Write timeouts

On epoll a client must also take at least 64 KiB of a response in each `WriteTimeout`, about 1 KiB a second at the default 60 seconds. A client that takes less is closed at the end of that window, and one that keeps the pace is never cut, however long the response takes.

io_uring has no such rate. It counts `WriteTimeout` from the last read, the start of a send or a completed send. A client that pauses for a whole `WriteTimeout` loses its connection on both. Use 2 seconds or more for clients that pause, and 5 seconds on io_uring for slow links.

A connection that closes with bytes still unsent, after `Connection: close` or a bad request, is cut once its client has taken nothing for a while. That is `WriteTimeout` on epoll, and the longer of 5 seconds and `WriteTimeout` on io_uring. With `WriteTimeout` at `-1` it is 5 seconds on both.

Each byte the client's kernel acknowledges restarts the clock.

Taking a byte means that the client's kernel acknowledged it, not that the application read it. A client that stops reading first fills its kernel's receive buffer, and the clock runs once the server holds bytes that kernel will not take.

The server sends TCP keep-alive probes on the connections of its own listener. A client that vanished from an idle connection is noticed after about 150 seconds.

### Timeouts on HTTP/2

On the Linux engines, these timeouts act on an HTTP/2 connection as follows:

| Setting | What it bounds | What the client gets |
|---|---|---|
| `ReadTimeout` | A request, from its `HEADERS` frame until it is whole. `DATA` frames and pings do not extend it. | A 408, then `RST_STREAM` on that stream. |
| `ReadHeaderTimeout` | A header block that is not complete. | `GOAWAY` with `ENHANCE_YOUR_CALM`. |
| `IdleTimeout` | A connection with no open stream. Pings and `SETTINGS` frames are not activity. | `GOAWAY`, then the connection closes. |

## Limits

<!-- table: limits -->

### `MaxRequestBodySize`

Type `int64`. Default `4 MiB`.

The largest request body in bytes, for every protocol. A larger body is refused before your handler runs, with 413 on HTTP/1.1. `-1` removes the limit. The engine holds a body in memory, so the limit times the requests in flight is what clients can make the server hold.

### `MaxFormSize`

Type `int64`. Default `32 MiB`.

The memory limit for parsing a multipart form. It is also bounded by `MaxRequestBodySize`.

### `MaxHeaderBytes`

Type `int`. Default `16 MiB`.

The largest header block, applied by the `Std` engine only. The native engines cap an HTTP/1 request head at 64 KiB.

### `MaxConns`

Type `int`.

The most connections the server keeps open at once, across all its loops and, on the adaptive engine, both of its engines. At the limit a new connection waits in the accept queue of the kernel. Zero means no limit.

An HTTP connection counts once, however many requests it carries, and a WebSocket or SSE connection for its whole life. With the limit close to the open connections and connections opening and closing all the time, new-connection throughput on io_uring is about 5 % lower.

### `MaxConcurrentStreams`

Type `uint32`. Default `100`.

The most simultaneous HTTP/2 streams on one connection.

### `MaxFrameSize`

Type `uint32`. Default `1 MiB`.

The largest HTTP/2 frame payload, from 16384 to 16777215 bytes.

### `InitialWindowSize`

Type `uint32`. Default `1 MiB`.

The initial HTTP/2 flow-control window of a stream, in bytes. The Linux engines advertise it and do not hold clients to it. `Std` raises a value below 65535 to 65535 and keeps net/http's window for the connection.
<!-- end table -->

## Connections and sockets

<!-- table: sockets -->

### `DisableKeepAlive`

Type `bool`.

Gives every request its own connection.

### `BufferSize`

Type `int`.

The size of the I/O buffer of each connection, in bytes. Zero is the engine's default.

### `SocketRecvBuf`

Type `int`.

Sets `SO_RCVBUF` on the connections the server accepts. Zero is the default of the operating system, and the `Std` engine ignores it.

### `SocketSendBuf`

Type `int`.

Sets `SO_SNDBUF` on the connections the server accepts. Zero is the default of the operating system, where the buffer grows on its own.

### `SocketBusyPoll`

Type `time.Duration`.

Turns on `SO_BUSY_POLL` on the connections the native engines accept. It is off by default, and any positive value behaves alike. The value is 0, or from 1 microsecond to 2147483647 microseconds. Any other value is refused when the server starts.
<!-- end table -->

## Memory

<!-- table: memory -->

### `MemoryLimitBytes`

Type `int64`.

A soft heap limit, set with `debug.SetMemoryLimit` when the server starts. Zero leaves the process alone, and the limit is not put back when the server stops.

### `GCPercent`

Type `int`.

A garbage-collector target, set with `debug.SetGCPercent` when the server starts, and it wins over `GOGC`. Zero leaves the process alone, and a negative value is refused.
<!-- end table -->

## Behaviour

<!-- table: behaviour -->

### `AsyncHandlers`

Type `bool`. Default `false`.

On the Linux engines, a route with no mark runs on the event loop that read the request. A route marked `Async` always runs on a goroutine of its own.

With this `true`, an unmarked route also starts on the loop. It moves to a goroutine once a run of it has blocked, and goes back after a few seconds. [Routing](/docs/routing#dispatch-mode-async-sync-usesdriver) marks single routes instead.

### `DisableMetrics`

Type `bool`.

Turns off the built-in metrics collector, and `Server.Collector` returns nil.

### `DisableAutoHEAD`

Type `bool`. Default `false`.

Stops the router answering `HEAD` with the `GET` route. Such a request gets 405 instead.

### `DisableAutoOPTIONS`

Type `bool`. Default `false`.

Stops the router answering `OPTIONS` for a path that has routes. Such a request gets 405 instead.

### `Logger`

Type `*slog.Logger`.

The `*slog.Logger` the server writes to.
<!-- end table -->

## Callbacks

<!-- table: callbacks -->

### `OnExpectContinue`

Type function.

Called for an HTTP/1 request that carries `Expect: 100-continue`. Return `false` and the server answers 417 without reading the body. Without it the server always sends `100 Continue`.

### `OnConnect`

Type function.

Called with the address of the peer when a connection is accepted. It must be fast, because on the native engines it runs on the event loop.

### `OnDisconnect`

Type function.

Called with the address of the peer when a connection closes. It has the same contract as `OnConnect`. `OnDisconnect` can run after `Start` has returned, for a connection abandoned at the `ShutdownTimeout`, as the driver `onClose` callbacks already do.
<!-- end table -->

## Watching connections

`OnConnect` and `OnDisconnect` take the address of the peer:

```go file=configuration/config.go region=callbacks
```
