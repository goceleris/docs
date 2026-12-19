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
| `Adaptive` | Linux | Starts on one native engine and switches to the other when its measurements favour it. |

## Protocols

`Protocol` decides what a connection may speak, on every engine. Each row is a client and the answer it gets:

| `Protocol` | HTTP/1.1 request | HTTP/2 with prior knowledge | `Upgrade: h2c` request |
|---|---|---|---|
| `HTTP1` | answered | refused | answered over HTTP/1.1 |
| `H2C` | answered on `Std`, refused on the native engines | answered | answered over HTTP/1.1 on `Std`, connection closed on the native engines |
| `Auto` | answered | answered | switches to HTTP/2 |

`Auto` is the default. All three are cleartext: Celeris does not terminate TLS, so put a proxy in front of it. [Deployment](/docs/deployment) shows how.

## Choosing the start engine

`Adaptive` starts on epoll, or on io_uring when you set `WorkloadHint` to `WorkloadHighConcurrency`. [Configuration](/docs/configuration#workloadhint) has the field.

By default `Adaptive` uses io_uring only on Linux 6.10 or later, or on 6.1 or later when the kernel offers `DEFER_TASKRUN`, `SINGLE_ISSUER`, multishot receive and provided buffers. In both cases `RLIMIT_MEMLOCK` must cover its workers. Otherwise it runs on epoll.

## Which engine runs

`EngineInfo` is nil until the server starts, and then names the engine in use:

```go file=engines/engines.go region=running
```

## What differs

- The native engines run a handler on the event loop that read the request. [Routing](/docs/routing#dispatch-mode-async-sync-usesdriver) says how to move a handler that blocks.
- `Std` does not support `PauseAccept`. See [Graceful shutdown](/docs/graceful-shutdown#pause-and-resume-accepting).
- `Std` alone applies `MaxHeaderBytes`. See [Configuration](/docs/configuration#maxheaderbytes).
