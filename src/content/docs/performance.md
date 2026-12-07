---
title: Performance
description: Find where the time goes, and the few settings that matter when the server is busy.
group: Operations
order: 6
---

Measure before you change a setting: the counters in [Observability](/docs/observability) show the load, and a profile shows where the time goes. This mounts the profile endpoints on a goroutine of their own:

```go file=performance/performance.go region=pprof
```

The middleware is in [`github.com/goceleris/celeris/middleware/pprof`](https://pkg.go.dev/github.com/goceleris/celeris/middleware/pprof). It answers peers on the loopback and returns 403 to everyone else, so set `AuthFunc` when the profiler is reached through a proxy.

## Profiles and the event loop

On the native engines a handler runs on the event loop that read the request, and a profile of `seconds=30` is a handler that lasts 30 seconds. Mounted with `Use`, it holds that loop, and every request on it waits. The `Async` route above avoids that. The `Std` engine runs a goroutine for each connection and is not held.

## What to set

Most servers need none of these. When one is busy, these are the settings that matter:

- A handler that waits on a disk, a network or a lock belongs on an [`Async`](/docs/routing#dispatch-mode-async-sync-usesdriver) route, so that it does not hold an event loop.
- [`MaxConns`](/docs/configuration#maxconns) and [`MaxRequestBodySize`](/docs/configuration#maxrequestbodysize) bound what clients can make the server hold.
- [`GCPercent`](/docs/configuration#gcpercent) and [`MemoryLimitBytes`](/docs/configuration#memorylimitbytes) set the garbage collector, which matters most for large messages, as [WebSocket](/docs/websocket#large-messages-and-the-garbage-collector) shows.
- [`Workers`](/docs/configuration#workers) defaults to one loop for each CPU.

[Benchmarks](/benchmarks) shows how the engines compare, and [Methodology](/methodology) how that is measured.
