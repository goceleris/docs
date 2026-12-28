---
title: Engines and the I/O model
description: Which engine runs where, what each protocol setting serves on each, and how to see which one runs.
group: Reference
order: 2
---

`Std` runs on `net/http` everywhere, and `Epoll`, `IOUring` and `Adaptive`, the default on Linux, run only there. This chooses one:

```go file=engines/engines.go region=choose
```

An engine that needs Linux, selected anywhere else, is a configuration error and `Start` returns it.

| Engine | Runs on | What it does |
|---|---|---|
| `Std` | Every platform | Serves from `net/http`, so a blocking handler holds up only its own request. |
| `Epoll` | Linux | Event loops on epoll. |
| `IOUring` | Linux 5.19 or later | Event loops on io_uring. |
| `Adaptive` | Linux | Starts on one native engine and can switch to the other while it runs. |

Celeris is tested on linux/amd64 and linux/arm64. It also builds for linux/386 and linux/arm, which are not tested regularly.

## Protocols

`Protocol` decides what a connection may speak, on every engine. Each row is a client and the answer it gets:

| `Protocol` | HTTP/1.1 request | HTTP/2 with prior knowledge | `Upgrade: h2c` request |
|---|---|---|---|
| `HTTP1` | answered | refused | answered over HTTP/1.1 |
| `H2C` | answered on `Std`, refused on the native engines | answered | answered over HTTP/1.1 on `Std`, connection closed on the native engines |
| `Auto` | answered | answered | switches to HTTP/2 |

`Auto` is the default. All three are cleartext: Celeris does not terminate TLS, so put a proxy in front of it. [Deployment](/docs/deployment) shows how.

## Choosing the start engine

`Adaptive` starts on epoll, or on io_uring when you set `WorkloadHint` to `WorkloadHighConcurrency` and `Protocol` is not `H2C`. [Configuration](/docs/configuration#workloadhint) has the field.

By default `Adaptive` uses io_uring only on Linux 6.10 or later, or on 6.1 or later when the kernel offers `DEFER_TASKRUN`, `SINGLE_ISSUER`, multishot receive and provided buffers. In both cases `RLIMIT_MEMLOCK` must cover its workers. Otherwise it runs on epoll.

## When Adaptive switches

Where io_uring can run, a server that starts on epoll switches to it when many connections are open on each event loop. It goes back to epoll when their number falls. Traffic with large bodies does not cause the switch to io_uring.

A server that starts on io_uring, or that sets `Protocol` to `H2C`, does not switch for load. When io_uring fails at a high rate, `Adaptive` goes back to epoll at any load.

At least 30 seconds pass between two switches. After three switches within five minutes, a falling load does not move the server back to epoll for at least five minutes.

A switch moves idle HTTP/1.1 keep-alive connections to the other engine. HTTP/2, WebSocket and SSE connections stay where they are and are served until they close. While a database connection [runs on the server's event loops](/docs/postgres#from-a-handler), `Adaptive` does not switch.

## Which engine runs

`EngineInfo` is nil until the server starts, and then names the engine in use:

```go file=engines/engines.go region=running
```

## Tuning variables

Three environment variables change how the Linux engines start. The server reads them when it starts:

| Variable | Values | What it does |
|---|---|---|
| `CELERIS_ADAPTIVE_START` | `epoll`, `iouring`, `auto` | The engine `Adaptive` starts on, and can leave. `iouring` is a request that the kernel may refuse. `auto` is the default. |
| `CELERIS_MAX_IOURING_TIER` | `optional`, `high`, `base`, `none` | The most that io_uring may use. `base` keeps `Adaptive` on epoll. `none` turns io_uring off: `Adaptive` stays on epoll and `IOUring` fails to start. Write it in lower case: any other value counts as `none`. |
| `CELERIS_IOURING_SEND_ZC` | `on`, `off`, `auto` | Zero-copy send. `on` has no effect where the kernel lacks it. `auto` is the default. |

Other `CELERIS_` variables are experimental or for diagnosis, and may change in any release. Do not set `CELERIS_IOURING_FIXED_FILES`: that mode is unfinished and can mix up connections.

## What differs

- The native engines run a handler on the event loop that read the request. [Routing](/docs/routing#dispatch-mode-async-sync-usesdriver) says how to move a handler that blocks.
- `Std` does not support `PauseAccept`. See [Graceful shutdown](/docs/graceful-shutdown#pause-and-resume-accepting).
- `Std` alone applies `MaxHeaderBytes`. See [Configuration](/docs/configuration#maxheaderbytes).
