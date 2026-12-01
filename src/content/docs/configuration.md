---
title: Configuration reference
description: Every Config field, its default, and what it does — timeouts, limits, protocol, engine, and callbacks.
group: Reference
order: 1
---

Everything about a Celeris server is configured through one struct, `celeris.Config`,
passed to `celeris.New`. Every field has a sensible default, so the zero `Config{}`
is a valid, production-shaped server; set only what you need to change.

```go
s := celeris.New(celeris.Config{
    Addr:               ":8080",
    Protocol:           celeris.Auto,     // HTTP1 | H2C | Auto
    Engine:             celeris.Adaptive, // IOUring | Epoll | Adaptive | Std
    Workers:            8,                // I/O workers (default GOMAXPROCS)
    ReadTimeout:        60 * time.Second,
    WriteTimeout:       60 * time.Second,
    IdleTimeout:        600 * time.Second,
    ShutdownTimeout:    30 * time.Second,
    MaxRequestBodySize: 50 << 20,         // 50 MiB (default 4 MiB; -1 = unlimited)
    Logger:             slog.Default(),
})
```

The `Config` struct is defined in `celeris/config.go` (`Config`). Defaults are filled in
at `Start` by `celeris/internal/resource/config.go` (`WithDefaults`) and validated by
`celeris/internal/resource/config.go` (`Validate`).

## The zero / `-1` convention

Read this first — it governs how every timeout and limit field behaves.

For the timeout fields (`ReadTimeout`, `ReadHeaderTimeout`, `WriteTimeout`,
`IdleTimeout`) and the size-limit fields (`MaxRequestBodySize`, `MaxFormSize`):

| Value you set | What Celeris does                                            |
| ------------- | ----------------------------------------------------------- |
| **`0`** (zero)| Apply the **documented default** (e.g. `ReadTimeout` → 60s) |
| **`-1`**      | **Disable** the timeout / limit (no timeout, unlimited)     |
| any `> 0`     | Use your value verbatim                                     |

The consequence that trips people up: **you cannot get "no timeout" by leaving a
field at its zero value.** Leaving `ReadTimeout` unset gives you a 60-second
timeout, not an unbounded one. To truly disable it you must explicitly write `-1`.
This is by design — a latency-focused engine should never silently run with
unbounded read/write windows, because that is exactly the door a slow-loris client
walks through.

```go
celeris.Config{
    ReadTimeout:  0,             // → 60s default (NOT unlimited)
    WriteTimeout: -1,            // → no write timeout (e.g. for a large download)
    IdleTimeout:  90 * time.Second, // → exactly 90s
}
```

The mapping happens in `WithDefaults` (`celeris/internal/resource/config.go` (`Config.WithDefaults`, `resolveTimeout`)):
`0` falls through to the default branch; a negative value is normalised to `0`,
which internally means "off". Validation rejects anything below `-1`
(`celeris/internal/resource/config.go` (`Config.Validate`)), so `-2`, `-5s`, etc. are config errors.

## Network, protocol, and engine

### `Addr`

```go
celeris.Config{Addr: ":8080"}  // listen on all interfaces, port 8080
celeris.Config{Addr: ":0"}     // let the OS choose a free port
celeris.Config{Addr: "127.0.0.1:9000"} // bind to loopback only
```

| Field  | Type     | Default   | Notes                                              |
| ------ | -------- | --------- | -------------------------------------------------- |
| `Addr` | `string` | `":8080"` | TCP address in `host:port` form. Empty → `:8080`.  |

- An empty `Addr` becomes `:8080` (`celeris/internal/resource/config.go` (`Config.WithDefaults`)).
- `:0` binds an OS-assigned ephemeral port — handy for tests and for letting a
  process manager pick the port. Retrieve the chosen address from the server after
  it starts if you need it.
- Validation parses the `host:port` split and requires the port to be `0–65535`;
  a malformed address or out-of-range port is a config error
  (`celeris/internal/resource/config.go` (`Config.Validate`)).

### `Protocol`

Selects which HTTP versions the server speaks over cleartext (no TLS). Celeris
serves **cleartext** HTTP; for HTTPS you terminate TLS at a proxy or load balancer
in front of it — see [Deployment](/docs/deployment).

| Value             | Behaviour                                                  |
| ----------------- | --------------------------------------------------------- |
| `celeris.Auto`    | **Default.** Serve HTTP/1.1 and h2c simultaneously on the same port, upgrading per connection on demand |
| `celeris.HTTP1`   | HTTP/1.1 only                                             |
| `celeris.H2C`     | HTTP/2 cleartext (h2c) only                               |

Defined in `celeris/config.go` (`Protocol`). The zero value resolves to `Auto`
(`celeris/internal/resource/config.go` (`Config.WithDefaults`)). `Protocol` interacts with `EnableH2Upgrade`
(see [below](#enableh2upgrade)).

### `Engine`

The I/O engine that drives the accept/read/write loop. The native engines are
**Linux-only**; on any other OS they are a hard error at `Start`.

| Value               | Platform      | Notes                                                |
| ------------------- | ------------- | --------------------------------------------------- |
| `celeris.Adaptive`  | Linux only    | **Default on Linux.** Starts on epoll, promotes connections to io_uring under load |
| `celeris.Epoll`     | Linux only    | Edge-triggered epoll                                 |
| `celeris.IOUring`   | Linux 5.19+   | io_uring async I/O                                   |
| `celeris.Std`       | any platform  | **Default off-Linux.** Go `net/http` server         |

Defined in `celeris/config.go` (`EngineType`). The zero value resolves to `Adaptive` on
Linux and `Std` everywhere else (`celeris/internal/resource/config.go` (`defaultEngine`, `Config.WithDefaults`)).

**Off-Linux hard error.** If you explicitly request `Adaptive`, `Epoll`, or
`IOUring` on macOS, Windows, or any non-Linux OS, `Start` fails validation with an
error like `engine epoll requires Linux` (`celeris/internal/resource/config.go` (`Config.Validate`)).
Leave `Engine` zero and you transparently get `Std` off-Linux, so the same code
runs everywhere — only override `Engine` when you know you are on Linux.

```go
// Portable: zero value → Adaptive on Linux, Std elsewhere. Recommended.
s := celeris.New(celeris.Config{Addr: ":8080"})

// Linux-only: forcing a native engine off-Linux is a Start error.
s := celeris.New(celeris.Config{Engine: celeris.IOUring})
```

See [Engines](/docs/engines) for the full trade-off discussion.

### `WorkloadHint`

An **optional** declaration of expected steady-state concurrency. It affects
*only* the `Adaptive` engine's **start** decision — nothing else, and nothing on
the `Std`/`Epoll`/`IOUring` engines.

| Value                              | Effect on Adaptive's start engine                        |
| ---------------------------------- | -------------------------------------------------------- |
| `celeris.WorkloadUnspecified`      | **Default (zero).** Start on epoll, promote under load   |
| `celeris.WorkloadLowConcurrency`   | Thin/latency-sensitive traffic — start and stay on epoll |
| `celeris.WorkloadHighConcurrency`  | Many H1 keep-alive conns/worker — start on io_uring (when kernel + `RLIMIT_MEMLOCK` allow) |

Defined in `celeris/config.go` (`WorkloadHint`) and `celeris/internal/resource/resource.go` (`WorkloadHint`).
Since v1.5.6 established connections **transplant** between epoll and io_uring when
Adaptive switches (both directions), so the *start* engine no longer fixes
keep-alive throughput — but concurrency is unknowable when the server binds (no
connections exist yet), so a good start still avoids an unnecessary early switch.
`WorkloadHighConcurrency` makes `Adaptive` *start* on io_uring; otherwise it ramps
from epoll and switches to io_uring under sustained load, carrying its established
keep-alives across.

```go
celeris.Config{
    Engine:       celeris.Adaptive,
    WorkloadHint: celeris.WorkloadHighConcurrency, // start on io_uring
}
```

### `Workers`

```go
celeris.Config{Workers: 8} // 8 I/O worker goroutines
```

| Field     | Type  | Default      | Constraint            |
| --------- | ----- | ------------ | --------------------- |
| `Workers` | `int` | `GOMAXPROCS` | `>= 2` if set (`MinWorkers`) |

The number of I/O worker goroutines. Zero means `GOMAXPROCS`
(`celeris/internal/resource/preset.go` (`resolveDefaults`), `celeris/internal/resource/resource.go` (`Resources.Resolve`)). If you set it, it must be `>= 2`;
`Workers: 1` is a config error (`workers must be >= 2 if set`,
`celeris/internal/resource/config.go` (`Config.Validate`), `celeris/internal/resource/preset.go` (`MinWorkers`)). To start one loop per P on a
host that may have a single CPU, set `max(2, runtime.GOMAXPROCS(0))`; where `GOMAXPROCS` is 1
that starts 2 loops on one P. Accepting 1 is tracked in
[celeris#1379](https://github.com/goceleris/celeris/issues/1379).

## Timeouts

All timeouts follow the [zero / `-1` convention](#the-zero---1-convention).

| Field               | Type            | Default | `-1` means      | Purpose                                              |
| ------------------- | --------------- | ------- | --------------- | --------------------------------------------------- |
| `ReadTimeout`       | `time.Duration` | `60s`   | no read timeout | Max time to read the **entire** request             |
| `ReadHeaderTimeout` | `time.Duration` | `10s`   | no header timeout | Max time to read **just** the request line + headers |
| `WriteTimeout`      | `time.Duration` | `60s`   | no write timeout | Max time to write the response                       |
| `IdleTimeout`       | `time.Duration` | `600s`  | no idle timeout | Max idle time on a keep-alive connection            |
| `ShutdownTimeout`   | `time.Duration` | `30s`   | —               | Drain deadline on graceful shutdown                 |

### How late a timeout can fire

The native engines (`epoll`, `io_uring` and `adaptive`) enforce a timeout by checking their
connections, so a timeout can fire a little after its time. How late depends on the engine. The
`std` engine uses `net/http`'s own timers and has no such delay. A write row says when a stalled
connection is closed; a client that keeps reading is not cut, however long the response takes.

| Timeout | `epoll` | `io_uring` |
| ------- | ------- | ---------- |
| HTTP/1 read and idle (`ReadTimeout`, `IdleTimeout`) | Within about 30 ms. | When due, typically within 30 ms; up to about 1 s late while an [async handler](#asynchandlers) is running on the connection. |
| HTTP/1 write (`WriteTimeout`) | A client that takes less than 64 KiB per `WriteTimeout` is closed between one and two `WriteTimeout`s after the response stalled, plus about 50 ms. | A client that takes nothing for `WriteTimeout` is closed; no bound is promised on how soon after. |
| HTTP/2 request (`ReadTimeout`) | The connection is closed within about 50 ms of `ReadTimeout`. | The request's stream is reset when due (the tests allow 200 ms). The connection is closed later: its idle clock restarts when the 408 is sent, so it closes about one more `ReadTimeout` (or `IdleTimeout`, if shorter) after the reset. |
| HTTP/2 response (`WriteTimeout`) | A response the client takes nothing of is closed within about 0.2 s after `WriteTimeout`. | The same, up to about 3 s late for handlers on the worker pool (the default); handlers that run inline on the event loop can be sooner, with no promise made. |
| Detached streams, SSE and WebSocket (`WriteTimeout`) | A client that takes none of the bytes the engine has queued for it is closed between 3/4 and 5/4 of `WriteTimeout` after it last took a byte, plus up to 25 ms; the engine queues bytes only once the kernel's send buffer for the connection is full. | The same, plus up to 2 s. |

When a timeout of a few seconds or less must fire at its time in every case, set
`Engine: celeris.Epoll`; see [Engines](/docs/engines). `adaptive`, the default on Linux, follows
the engine it is running on: it starts on epoll and meets the `io_uring` column after it
switches.

#### Details

A *check* (also called a sweep) is one pass over a worker's connections that closes the ones
past a deadline.

- **epoll** has a kernel timer on every worker that ticks every 25 ms. At a tick the worker checks its
  connections when a deadline is due, and at least once a second
  ([celeris#1485](https://github.com/goceleris/celeris/pull/1485)), so a deadline is met at the first
  tick at or after it.
- **io_uring** checks when the next deadline of any connection falls due
  ([celeris#1484](https://github.com/goceleris/celeris/pull/1484)), and also at the periodic
  checks it made before, which are about 0.8 to 1.1 s apart on a worker with nothing else due and
  up to about 2 s apart on a paused or standby worker (one that has no listener). A deadline the
  worker cannot see ahead of time is met only by the periodic checks, so it can be up to one
  period late: a connection inside an async handler, an HTTP/2 deadline set from a pool goroutine,
  a WebSocket idle deadline moved by the middleware, and a detached connection that stalls.

Measured figures, each on one setup:

- io_uring, HTTP/1 `ReadTimeout` and `IdleTimeout`: a silent client was closed within 28 ms of its
  due time in 1,799 of 1,800 trials (laptop VM, arm64, 200 connections per timeout). Before
  celeris#1484 the close came a median of 0.1 to 0.6 s late, and up to about 1 s late. The tests
  allow 200 ms on a loaded runner.
- epoll, HTTP/1: a 1 s `IdleTimeout` closed an idle connection at 1.00 to 1.03 s (Docker, arm64,
  2 CPUs).
- HTTP/2 on a CI runner, measured before celeris#1484 (which changes neither figure on
  io_uring): with a 1 s `ReadTimeout`, a request that never arrives closed the connection at
  1.00 to 1.03 s on epoll and at 2.02 to 2.06 s on io_uring. With a 2 s
  `WriteTimeout`, a client that stopped reading an 8 MiB response had its connection closed at
  2.0 to 2.2 s on epoll and, for handlers on the worker pool, at 3.1 to 4.0 s on io_uring. The
  io_uring reset of an HTTP/2 request is tested but not measured.

No bare-metal figures exist yet.

How the rows come about:

- **HTTP/1 write.** On epoll `WriteTimeout` is a minimum rate: a client that takes at least 64 KiB
  in each `WriteTimeout` is never cut, however long the response takes, and one that takes less is
  closed at the end of the window it fell short in. On io_uring a connection with a response
  waiting on a client that takes nothing is closed after `WriteTimeout`; how soon after is not
  tested, so no bound is promised.
- **HTTP/2 request.** The check resets the stream when `ReadTimeout` falls due and closes the
  connection at the next check. On epoll that is about two 25 ms checks. On io_uring the reset
  is made when due, but the 408 that carries it restarts the connection's idle clock, so the
  close comes about one more `ReadTimeout` (or `IdleTimeout`, if shorter) later, at a periodic
  check.
- **HTTP/2 response.** A response the client does not take is reset and then closed at the
  following checks: about `WriteTimeout` plus three checks. On io_uring the write window of a
  handler on the worker pool, the default, is met by the periodic checks. The code looks at the
  window of an inline handler when it falls due, but no test checks that, so no promise is made
  for it.
- **Detached streams.** A stream that has bytes queued for a client (bytes the engine holds because the kernel's send buffer for the connection was full; a write the kernel takes is not queued, so a client that reads nothing is first noticed when that buffer is full, and the buffer can grow to the maximum of `net.ipv4.tcp_wmem`, 4 MiB by default; `Config.SocketSendBuf` fixes it) that takes none of them is
  closed; a client that reads, however slowly, is not. Progress is sampled every quarter of
  `WriteTimeout`.
- **Header deadlines.** The HTTP/1 header deadline (`ReadHeaderTimeout`) and the budget of a
  connection whose protocol is not decided yet are met when due on io_uring, which has a kernel
  timer for them, and within about 30 ms on epoll. The HTTP/2 header-block bound
  of `ReadHeaderTimeout` is late by up to one check period on both engines.
- **`std`.** `ReadTimeout`, `WriteTimeout` and `IdleTimeout` are handed to `http.Server`.

### `ReadHeaderTimeout` is your slow-loris defence

`ReadHeaderTimeout` caps the read of the request line and headers *separately* from
the body (which `ReadTimeout` covers). This is the canonical defence against
slow-loris attacks: a client that dribbles one header byte every few hundred
milliseconds gets its connection killed within 10 seconds instead of holding a
worker and a listener-backlog slot for the full `ReadTimeout` window. The default
of 10s defeats slow-loris while still letting legitimate proxies and high-latency
(satellite) clients finish their headers. The std engine wires this to
`http.Server.ReadHeaderTimeout`; the io_uring/epoll engines enforce the same budget
inside their H1 header read loop (`celeris/config.go` (`Config.ReadHeaderTimeout`),
`celeris/internal/resource/config.go` (`Config.ReadHeaderTimeout`)).

### SSE needs no `-1`; other long-lived responses do

An SSE stream is a **detached** stream (the middleware calls
[`Context.Detach`](/docs/streaming#detach)), and a detached stream is not subject to
`ReadTimeout` or `WriteTimeout` as a whole on any engine
([celeris#855](https://github.com/goceleris/celeris/issues/855)). You do not need
`WriteTimeout: -1` for SSE, and a server-wide `WriteTimeout` of 30s or 60s does not
end a stream:

| Engine | What a detached stream (SSE) sees |
| ------ | --------------------------------- |
| `std` | `net/http` arms one write deadline for the whole response, and `Detach` clears it for that request. Before celeris#855 it stayed armed and cut the stream at `WriteTimeout`, over HTTP/1.1 (the next `Send` failed) and over h2c (the stream was reset with `INTERNAL_ERROR`). `ReadTimeout` never cut a stream on Go 1.27: `net/http` has stopped it by the time the handler runs. In its place each write of the detached stream (a `Write` or `Flush`) is bounded by `WriteTimeout`: one that has not finished within it fails. For an SSE event, which is small, a write blocks only when the kernel's send buffer for the connection is full, so a client that stopped reading ends the stream one `WriteTimeout` after that (the buffer grows on its own up to the maximum of `net.ipv4.tcp_wmem`, 4 MiB by default, and `Config.SocketSendBuf` does not apply to `Std`); a stream that is idle between events is not cut, and `-1` sets no such bound. |
| `epoll`, `io_uring`, `adaptive` | `ReadTimeout` and `IdleTimeout` are not applied to a detached connection. `WriteTimeout` is, as "no progress for `WriteTimeout`": a detached connection with bytes queued for its peer (bytes the engine holds because the kernel's send buffer for the connection was full; a write the kernel takes is not queued, so a client that reads nothing is first noticed when that buffer is full, and the buffer can grow to the maximum of `net.ipv4.tcp_wmem`, 4 MiB by default; `Config.SocketSendBuf` fixes it), which takes none of them for `WriteTimeout`, is closed (the stream's context ends and `OnDisconnect` runs), whatever the middleware's idle deadline or the last read of the connection says. A peer that reads, however slowly (there is no minimum rate), and a connection with nothing queued are not closed; `-1` sets no such bound. The close comes between about 3/4 and 5/4 of `WriteTimeout` after the peer last took a byte (its progress is sampled every quarter of `WriteTimeout`; on `io_uring` a send completion that took bytes restarts the clock at once), plus the engine's check interval (up to 25 ms on `epoll`, up to 2 s on `io_uring`; a `WriteTimeout` shorter than that can double) ([celeris#888](https://github.com/goceleris/celeris/issues/888) items 38 and 39). |

What bounds a detached stream is what its owner sets: the handler returning, the
client closing the connection, a shutdown. A client that stays connected but stops
reading ends its stream too, once the kernel's send buffer for the connection is full, on HTTP/1.1 on every engine (an h2c stream is not covered yet). On `std` a write that has not finished
within `WriteTimeout` fails (the handler, or the queue's drain goroutine, is parked in
it, so returning or `ClientPolicyClose` cannot end the stream sooner), and when
`ShutdownTimeout` runs out the writes of the streams still running fail. On the native
engines `Send` does not wait for a client that reads nothing, so there it is the engine
that closes the connection once the client has taken none of the bytes queued for it for
`WriteTimeout`; the engine queues only what the kernel did not take, so on the native engines `Config.SocketSendBuf`
fixes the size at which a client that reads nothing is noticed, and to end such streams sooner on every engine return
from the handler after a maximum age.

A response that is **not** detached is still under `WriteTimeout`: a slow large
download, or a chunked body written with `StreamWriter` without `Detach`. On `std` the
deadline is absolute for the whole response, so a response that takes longer than
`WriteTimeout` ends however steadily the client reads (measured: a streaming body that
sends every 200 ms is cut at `WriteTimeout`). On HTTP/2 over `epoll`, `io_uring` and
`adaptive` a write that waits for the client's flow-control window is bounded by
`WriteTimeout` ([HTTP/2 response writes](/docs/core-concepts)). Raise the timeout for
those routes, or disable it server-wide only when such responses dominate:

```go
celeris.Config{
    WriteTimeout: -1, // never time out the write side of a non-detached response
}
```

If only *some* of your routes are long-lived, prefer keeping the 60s default for
normal routes and make the long-lived ones SSE or [Streaming](/docs/streaming)
routes that `Detach`.

### `ShutdownTimeout` only applies to context-based start

`ShutdownTimeout` is the deadline of the graceful shutdown a cancelled context starts:
one deadline for the drain of in-flight requests and then the `OnShutdown` hooks. It is
consumed by `StartWithContext` and `StartWithListenerAndContext`
(`celeris/server.go` (`listenUntilCancelled`)), which default it to 30s when left zero.
Plain `Start()` blocks until you call `Shutdown(ctx)` yourself, in which case the
deadline comes from the context *you* pass to `Shutdown`, not from this field.

```go
ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
defer stop()

s := celeris.New(celeris.Config{
    Addr:            ":8080",
    ShutdownTimeout: 15 * time.Second, // drain deadline on SIGINT
})
// StartWithContext drains using ShutdownTimeout when ctx is cancelled.
if err := s.StartWithContext(ctx); err != nil {
    log.Fatal(err)
}
```

## Body, form, and header limits

| Field                | Type    | Default        | `-1` means | Constraint            |
| -------------------- | ------- | -------------- | ---------- | --------------------- |
| `MaxRequestBodySize` | `int64` | `4 MiB` (`4 << 20`)    | unlimited  | —                     |
| `MaxFormSize`        | `int64` | `32 MB` (`32 << 20`)   | unlimited  | per-request           |
| `MaxHeaderBytes`     | `int`   | `16 MB` (`16 << 20`)   | —          | `>= 4096` if set      |

### `MaxRequestBodySize`

The maximum request body, enforced uniformly across all protocols (H1, H2, and the
std bridge). Zero applies the **4 MiB** default; `-1` disables the limit
(`celeris/config.go`, `celeris/internal/resource/config.go`).

The whole body is buffered in memory before your handler runs, so this limit times
the number of requests in flight is what clients can make the server hold (each
HTTP/2 stream is a request, up to `MaxConcurrentStreams` per connection). The limit
is server-wide: set it to the largest body any route accepts, and cap the other
routes lower with [`bodylimit`](/docs/middleware-traffic#body-limits). A body over
the limit is refused before your handler runs: with `413` on HTTP/1.1 and on HTTP/2
under the `Std` engine, and with `RST_STREAM` on HTTP/2 under the `Epoll`, `IOUring`
and `Adaptive` engines (which currently also end the connection).

> **Upgrading to v1.6.0.** The default was `100 MB` before v1.6.0. An app that
> accepts uploads larger than 4 MiB must set `MaxRequestBodySize` explicitly
> (`-1` disables the limit). A multipart body is a request body like any other,
> so with the default limit the default `MaxFormSize` (32 MB) is never reached:
> raise both for larger multipart uploads.

```go
celeris.Config{MaxRequestBodySize: 10 << 20}  // cap uploads at 10 MiB
celeris.Config{MaxRequestBodySize: -1}        // no limit (use with care)
```

### `MaxFormSize`

The maximum **memory** used for multipart form parsing, **per request** (default
32 MB, the same as `net/http`). Zero applies the default
(`DefaultMaxFormSize`, `celeris/types.go` (`DefaultMaxFormSize`)); a negative value (`-1`) disables
the limit, parsing with no in-memory ceiling (`celeris/config.go` (`Config.MaxFormSize`),
`celeris/handler.go` (`routerAdapter.HandleStream`), enforced at `celeris/context_request.go` (`Context.parseForm`)). It
bounds the in-memory portion of
`multipart/form-data` parsing — see [Request handling](/docs/request-handling) for
form access (`FormValue`, files) and per-context overrides.

```go
celeris.Config{MaxFormSize: 8 << 20}  // 8 MiB of in-memory form data per request
```

### `MaxHeaderBytes`

The maximum size of a request's header block (default 16 MB). If you set it, it
must be **at least 4096**; a smaller positive value is a config error
(`maxHeaderBytes must be >= 4096 if set`, `celeris/config.go` (`Config.MaxHeaderBytes`),
`celeris/internal/resource/config.go` (`Config.Validate`) and `celeris/internal/resource/config.go` (`Config.WithDefaults`)).

```go
celeris.Config{MaxHeaderBytes: 64 << 10}  // 64 KiB
```

## HTTP/2 tuning

These apply when HTTP/2 (h2c) is in play — via `Protocol: H2C`, an h2c upgrade, or
`Protocol: Auto`.

| Field                  | Type     | Default            | Constraint                |
| ---------------------- | -------- | ------------------ | ------------------------- |
| `MaxConcurrentStreams` | `uint32` | `100`              | `<= 2147483647`           |
| `MaxFrameSize`         | `uint32` | `1 MiB` (`1 << 20`) | `16384 – 16777215` if set |
| `InitialWindowSize`    | `uint32` | `1 MiB` (`1 << 20`) | `<= 2147483647`           |

Sources: `celeris/config.go` (`Config.MaxConcurrentStreams`, `Config.MaxFrameSize`, `Config.InitialWindowSize`),
defaults at `celeris/internal/resource/config.go` (`Config.WithDefaults`),
validation at `celeris/internal/resource/config.go` (`Config.Validate`).

The real defaults for both `MaxFrameSize` and `InitialWindowSize` are **1 MiB**
(`1 << 20`), as set by `WithDefaults` (`celeris/internal/resource/config.go` (`Config.WithDefaults`)).

```go
celeris.Config{
    MaxConcurrentStreams: 250,        // more parallel streams per H2 connection
    MaxFrameSize:         16384,      // smallest legal frame (must be >= 16384)
    InitialWindowSize:    4 << 20,    // 4 MiB flow-control window
}
```

`MaxFrameSize` has a hard floor of `16384` (the H2 spec minimum) — setting, say,
`8192` is a config error. Leaving it `0` uses the 1 MiB default, which is *above*
the floor.

## Connection, socket, and I/O

| Field              | Type   | Default        | Constraint              | Effect                                         |
| ------------------ | ------ | -------------- | ----------------------- | ---------------------------------------------- |
| `DisableKeepAlive` | `bool` | `false`        | —                       | One request per connection when `true`         |
| `BufferSize`       | `int`  | `8192`         | `>= 4096`; clamped to `262144` | Per-connection I/O buffer size in bytes  |
| `SocketRecvBuf`    | `int`  | OS default (0) | —                       | `SO_RCVBUF` for accepted connections           |
| `SocketSendBuf`    | `int`  | OS default (0) | —                       | `SO_SNDBUF` for accepted connections           |
| `SocketBusyPoll`   | `time.Duration` | `0` (off) | `0` or at least 1 µs | `SO_BUSY_POLL` for accepted connections; Linux, native engines only (`Std` ignores it) |
| `MaxConns`         | `int`  | unlimited (0)  | —                       | Max simultaneous connections **per worker**    |

Sources: `celeris/config.go` (`Config.DisableKeepAlive`, `Config.BufferSize`, `Config.SocketRecvBuf`, `Config.SocketSendBuf`, `Config.SocketBusyPoll`, `Config.MaxConns`),
`celeris/internal/resource/resource.go` (`Resources`),
`celeris/internal/resource/preset.go` (`MinBufferSize`).

- **`DisableKeepAlive`** — when `true`, each request runs on its own connection and
  the connection closes after the response. Leave `false` (the default) for
  performance; keep-alive is what makes the engine fast.
- **`BufferSize`** — the per-connection I/O buffer. Zero uses the engine default
  (8192 bytes, `celeris/internal/resource/preset.go` (`resolveDefaults`)). If you set it, a value below 4096 is
  a config error (`bufferSize must be >= 4096 if set`,
  `celeris/internal/resource/config.go` (`Config.Validate`)), while a value above 262144 is silently
  clamped down to that ceiling (`MaxBufferSize`, `celeris/internal/resource/resource.go` (`Resources.Resolve`)).
- **`SocketRecvBuf` / `SocketSendBuf`** — set `SO_RCVBUF` / `SO_SNDBUF` on accepted
  sockets. **Leave them at 0** unless you have a measured reason: 0 lets the kernel's
  TCP auto-tuning own buffer sizing (up to `net.ipv4.tcp_rmem`/`tcp_wmem` maxima),
  which is usually better (one measured reason to set `SocketSendBuf`: it bounds how long a stream whose client reads nothing lives, see "Detached streams" in the timer section above; `Std` ignores it). Forcing a fixed size can cap the receive window and
  *throttle* large-body POSTs on hosts where `net.core.rmem_max` is small
  (`celeris/internal/resource/preset.go` (`resolveDefaults`)).
- **`SocketBusyPoll`** — off by default: v1.5.x always set `SO_BUSY_POLL` to 50 us on
  every accepted socket, v1.6.0 does not. To turn it on, set
  `Config.SocketBusyPoll: 50 * time.Microsecond` (any positive value behaves alike).
  It applies on Linux to the native engines (`epoll`, `io_uring`, `adaptive`) and needs a
  kernel built with `CONFIG_NET_RX_BUSY_POLL` and a network driver that supports busy
  polling; `Std` ignores it. A negative value, or one under a microsecond, is a
  configuration error. What it measured, per host and scenario, is under
  [Worker and buffer knobs](/docs/performance#worker-and-buffer-knobs).
- **`MaxConns`** — the cap is **per worker**, not server-wide. With `Workers: 8` and
  `MaxConns: 1000`, the server tolerates up to ~8000 connections. Zero means
  unlimited.

```go
celeris.Config{
    Workers:   8,
    MaxConns:  2000,    // ~16000 connections across 8 workers
    BufferSize: 16384,  // 16 KiB per-connection buffer
}
```

## Memory

### `MemoryLimitBytes`

An **optional** soft heap ceiling (in bytes) applied via
`runtime/debug.SetMemoryLimit` at `Start`. It is **opt-in only** and, when set,
clips the peak-RSS balloon that a connection-ramp burst would otherwise produce.

| Field              | Type    | Default     | Effect                                            |
| ------------------ | ------- | ----------- | ------------------------------------------------- |
| `MemoryLimitBytes` | `int64` | `0` (unset) | Soft heap ceiling via `debug.SetMemoryLimit`      |

- **`0` (default)** — Celeris does **not** touch the process GC; the runtime
  default (`GOGC=100`, no limit) stands, and embedders keep full control
  (`celeris/config.go` (`Config.MemoryLimitBytes`), applied at `celeris/server.go` (`Server.doPrepare`)).
- **`> 0`** — the GC collects *before* the heap balloons during a connection-ramp
  burst, trading a few extra GC cycles during the ramp for a lower high-water
  mark. Steady-state RSS sits far below the limit, so steady throughput is
  unaffected. A negative value is a config error
  (`memoryLimitBytes must be >= 0`, `celeris/internal/resource/config.go` (`Config.Validate`)).

> **`SetMemoryLimit` is process-global.** Set this only when Celeris owns the
> process (e.g. a dedicated server binary), never when Celeris is embedded
> alongside other heap-sensitive code that manages its own GC target.

`celeris.DeriveMemoryLimit(workers)` returns a generous, ready-to-use ceiling —
`max(256 MiB, workers*32 MiB)` (`celeris/config.go` (`DeriveMemoryLimit`)). It is sized **high**
on purpose: the goal is to clip the ramp balloon, not to run the heap tight (a
too-tight limit GC-thrashes under load). It is never applied implicitly — you
must pass it explicitly.

```go
cfg := celeris.Config{Addr: ":8080", Workers: 8}
cfg.MemoryLimitBytes = celeris.DeriveMemoryLimit(cfg.Workers) // soft heap ceiling
s := celeris.New(cfg)
```

## Behaviour, observability, and callbacks

### `DisableMetrics`

Built-in metrics are **on by default**. Set `DisableMetrics: true` to turn off the
collector — `Server.Collector()` then returns `nil` and per-request recording is
skipped (`celeris/config.go` (`Config.DisableMetrics`), `celeris/server.go` (`New`, `Server.Collector`)).

```go
snap := s.Collector().Snapshot() // requests, errors, latency, active conns, CPU
// or, to opt out entirely:
s := celeris.New(celeris.Config{DisableMetrics: true})
```

### `AsyncHandlers`

The **server-level default** for how handlers are dispatched. When `false` (the
default) handlers run inline on the I/O worker — best for CPU/cache-bound work. When
`true`, handlers run on spawned goroutines so blocking I/O (DB drivers, upstream
HTTP, file reads) does not stall the event loop (`celeris/config.go` (`Config.AsyncHandlers`)).

Individual routes and groups override this with `Route.Async()` / `RouteGroup.Async()`
(most-specific wins: route > group > server default). The common pattern is to keep
this `false` and mark just the I/O routes `.Async()` / `.UsesDriver()`. See
[Routing](/docs/routing) for the per-route controls and [Engines](/docs/engines) for
the full dispatch model. A request no route matches runs the global middleware
too. With `AsyncHandlers: true` it is dispatched like a route that inherits that
default: inline until a timed run of its chain blocks, then async. All unmatched
requests share that one decision, and a run of fast ones (scanner 404s, health
checks) settles it as it settles a route; from then on an unmatched request whose
chain blocks runs inline on the engine worker, unless it is the one re-timed after a
settle re-open (every 5 s). With `AsyncHandlers: false` unmatched requests always run
inline, even when routes are `.Async()`. So a global middleware that can block (a
remote session store, an auth upstream, `pprof`'s profile) can hold an engine worker,
and every connection on it, for an unmatched request; mount it on `.Async()` routes
where that matters.

```go
celeris.Config{AsyncHandlers: false}            // default: inline; mark I/O routes .Async()
celeris.Config{AsyncHandlers: true}             // default async; mark hot CPU routes .Sync()
```

> **Driver fast path keys off the *effective* async state.** Celeris drivers opened
> `WithEngine(srv)` pick their netpoll-park fast path from whether the server is
> *effectively* async — i.e. `AsyncHandlers: true` **or** any route opted in via
> `.Async()` / `.UsesDriver()` (`celeris/config.go` (`Config.AsyncHandlers`)). The effective state is
> read at driver construction, so if you keep `AsyncHandlers: false` and rely on
> per-route `.Async()` / `.UsesDriver()`, **open the driver *after* registering those
> routes** — or set `AsyncHandlers: true` to be order-independent. See
> [Data stores](/docs/data-stores).

### `OnExpectContinue`

Called when an H1 request carries `Expect: 100-continue`. Return `false` to respond
`417 Expectation Failed` and skip reading the body; return `true` (or leave the
callback `nil`) to send `100 Continue` and read the body
(`celeris/config.go` (`Config.OnExpectContinue`)).

```go
celeris.Config{
    OnExpectContinue: func(method, path string, headers [][2]string) bool {
        return method == "POST" && path == "/uploads" // only accept uploads here
    },
}
```

### `OnConnect` / `OnDisconnect`

Connection lifecycle callbacks, invoked with the remote peer address when a
connection is accepted and closed (`celeris/config.go` (`Config.OnConnect`, `Config.OnDisconnect`)).

> **These run on the event loop — they must not block.** A slow `OnConnect` /
> `OnDisconnect` stalls the I/O worker and degrades every connection it handles. Do
> only cheap, non-blocking work (e.g. an atomic counter increment). Push any logging
> or I/O to a buffered channel a separate goroutine drains.

```go
var live int64
celeris.Config{
    OnConnect:    func(addr string) { atomic.AddInt64(&live, 1) },
    OnDisconnect: func(addr string) { atomic.AddInt64(&live, -1) },
}
```

### `TrustedProxies`

A list of trusted proxy CIDR ranges (or bare IPs). It controls how `Context.ClientIP()`
interprets `X-Forwarded-For` (`celeris/config.go` (`Config.TrustedProxies`), parsed at
`celeris/server.go` (`Server.doPrepare`)).

> **Security-critical.** When `TrustedProxies` is **empty**, `ClientIP()` trusts
> proxy headers from *anyone* (legacy behaviour) — a client can spoof its IP by
> sending its own `X-Forwarded-For`. **If you sit behind a proxy or load balancer,
> set this** to the proxy's network(s) so only forwarded headers from trusted hops
> are honoured. See [Deployment](/docs/deployment).

Entries may be CIDR (`10.0.0.0/8`) or a bare IP (`192.168.1.10`, normalised to a
`/32` or `/128`). An unparseable entry is a `Start` error
(`celeris: invalid TrustedProxies entry: …`, `celeris/server.go` (`Server.doPrepare`)).

```go
celeris.Config{
    TrustedProxies: []string{
        "10.0.0.0/8",
        "172.16.0.0/12",
        "192.168.0.0/16",
    },
}
```

### `Logger`

The structured logger for server diagnostics. Defaults to `slog.Default()` when
`nil` (`celeris/config.go` (`Config.Logger`), `celeris/internal/resource/config.go` (`Config.WithDefaults`)).

```go
celeris.Config{
    Logger: slog.New(slog.NewJSONHandler(os.Stdout, nil)),
}
```

### `EnableH2Upgrade`

A **`*bool`** (three-state) controlling whether the server honours RFC 7540 §3.2
`Upgrade: h2c` requests — promoting an HTTP/1 connection to cleartext HTTP/2. Being
a pointer lets Celeris distinguish "not set" from "explicitly false"
(`celeris/config.go` (`Config.EnableH2Upgrade`), resolved at `celeris/config.go` (`Config.toResourceConfig`)):

| Value         | Behaviour                                                             |
| ------------- | -------------------------------------------------------------------- |
| `nil` (default) | **Inferred from `Protocol`:** enabled for `Auto`; disabled for `H2C` (clients already speak H2) and `HTTP1` (no H2 stack) |
| `&true`       | Force enabled — e.g. opt into upgrade on `Protocol: H2C`             |
| `&false`      | Force disabled, even on `Protocol: Auto`                             |

Because it is a pointer, you need an addressable `bool`. A tiny helper reads best:

```go
func boolPtr(b bool) *bool { return &b }

celeris.Config{
    Protocol:        celeris.Auto,
    EnableH2Upgrade: boolPtr(false), // Auto, but explicitly refuse h2c upgrades
}
```

## Validation behaviour

Configuration is validated **at `Start`** (and `StartWithContext` /
`StartWithListener…`), not at `celeris.New`. `New` never fails; the validation runs
inside the one-time prepare step and is reported as the error returned by `Start`
(`celeris/server.go` (`Server.doPrepare`)). All field errors are collected and joined, so one
`Start` call surfaces every problem at once, prefixed with `config validation:`.

Common errors under the `config validation:` prefix (`celeris/internal/resource/config.go` (`Config.Validate`)):

| Error message (substring)                          | Cause                                            |
| -------------------------------------------------- | ------------------------------------------------ |
| `invalid addr "…"` / `port must be 0-65535`        | Malformed `Addr` or out-of-range port            |
| `engine epoll requires Linux` (or `adaptive`/`iouring`) | A native engine requested off-Linux         |
| `workers must be >= 2 if set`                       | `Workers: 1`                                      |
| `bufferSize must be >= 4096 if set`                 | `BufferSize` below 4096                           |
| `maxHeaderBytes must be >= 4096 if set`             | `MaxHeaderBytes` below 4096                       |
| `maxFrameSize must be 16384-16777215`              | `MaxFrameSize` out of range                       |
| `initialWindowSize must be 0-2147483647`           | `InitialWindowSize` too large                     |
| `maxConcurrentStreams must be <= 2147483647`       | `MaxConcurrentStreams` too large                  |
| `readTimeout must be >= -1` (also write/idle)      | A timeout set below `-1`                          |

`TrustedProxies` is parsed *after* validation passes and surfaces its own error
(not under the `config validation:` prefix): `celeris: invalid TrustedProxies entry: …`
for an unparseable CIDR/IP (`celeris/server.go` (`Server.doPrepare`)).

```go
s := celeris.New(celeris.Config{Workers: 1, Engine: celeris.IOUring}) // off-Linux
if err := s.Start(); err != nil {
    // err: "config validation: workers must be >= 2 if set, got 1\nengine iouring requires Linux"
    log.Fatal(err)
}
```

## Common pitfalls

- **Zero is the default, not "off".** Leaving `ReadTimeout`/`WriteTimeout`/
  `MaxRequestBodySize` at zero gives you the *default*, not unlimited. Use `-1` to
  disable. (See [the convention](#the-zero---1-convention).)
- **A long non-SSE response is cut off at 60s.** SSE is detached and is not subject to
  `WriteTimeout` on any engine, but a slow large download or an undetached
  `StreamWriter` body hits the default. Raise or disable `WriteTimeout` for those.
- **Native engine off-Linux fails at `Start`.** Don't hardcode `Engine: Adaptive`
  in portable code — leave it zero and you get `Std` off-Linux automatically.
- **`MaxConns` is per worker.** Multiply by `Workers` to reason about the total.
- **`OnConnect`/`OnDisconnect` must not block.** They run on the event loop.
- **Empty `TrustedProxies` trusts spoofed `X-Forwarded-For`.** Always set it behind
  a proxy.
- **`WorkloadHint` only affects `Adaptive`'s start engine.** It is a no-op on
  `Std`/`Epoll`/`IOUring`.
- **Errors come from `Start`, not `New`.** `New` always succeeds; check the error
  from `Start`.

## FAQ

**How do I get truly unbounded timeouts/body sizes?**
Set the field to `-1`. Zero gives the default.

**Where do defaults get applied?**
In `WithDefaults` (`celeris/internal/resource/config.go` (`Config.WithDefaults`)), called by the server's prepare
step at `Start`. You can read the source to see every default value.

**Does `Start()` use `ShutdownTimeout`?**
No. `ShutdownTimeout` is used by `StartWithContext` /
`StartWithListenerAndContext`. Plain `Start()` drains using the context you pass to
`Shutdown(ctx)`.

**Can I change the listening port at runtime?**
No — `Addr` is read once at `Start`. Use `Addr: ":0"` to let the OS pick a port, or
pass your own pre-bound listener via `StartWithListener`.

**Why is `EnableH2Upgrade` a `*bool`?**
So Celeris can tell "unset" (infer from `Protocol`) apart from an explicit
`false`. Use a `*bool` helper to set it.

## See also

- [Engines](/docs/engines) — `Engine`, `WorkloadHint`, `AsyncHandlers`, and the
  dispatch model in depth.
- [Deployment](/docs/deployment) — TLS termination, `TrustedProxies`, and running
  behind a proxy or load balancer.
- [Request handling](/docs/request-handling) — body and form access, where
  `MaxRequestBodySize` / `MaxFormSize` bite.
- [Routing](/docs/routing) — per-route `Async` / `Sync` / `UsesDriver` overrides of
  `AsyncHandlers`.
- [Streaming](/docs/streaming) and [SSE](/docs/sse) — long-lived responses: a detached
  stream such as SSE is not subject to `ReadTimeout` or `WriteTimeout` as a whole (a
  client that reads nothing of it is closed after `WriteTimeout` once the kernel's send buffer for the connection is full); other long-lived
  responses are.
