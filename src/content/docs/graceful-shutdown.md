---
title: Graceful shutdown
description: Stop a server without dropping requests, run cleanup hooks, and restart without refusing connections.
group: Operations
order: 2
---

Give `StartWithContext` a context that a signal cancels, and register the cleanup you need with `OnShutdown`. This server closes its database when it stops, and `main` calls `run`:

```go file=shutdown/shutdown.go region=signal
```

When the context is cancelled, the server stops accepting connections and finishes the requests in flight. Then it runs the hooks in the order you registered them, and `StartWithContext` returns nil.

## Shutdown sequence

The server closes the idle connections and answers a request already in progress. The hooks run last, and they share one deadline with the drain, [`ShutdownTimeout`](/docs/configuration#shutdowntimeout), 30 seconds by default.

When that deadline passes, `StartWithContext` returns even if a request is still running, and the handler is not stopped.

While the server drains, a new connection is not answered, so a probe fails. [Deployment](/docs/deployment#stopping) shows how to fail readiness first, so that a load balancer stops sending before the drain begins.

A running server can also be stopped from any goroutine:

```go file=shutdown/shutdown.go region=shutdown
```

`Shutdown` returns nil once the requests in flight are done. If its context ends first, it returns the error of that context. It runs the hooks with that context, so `ShutdownTimeout` does not apply to it.

## Pause and resume accepting

`PauseAccept` stops new connections and keeps the open ones. It is for taking a server out of rotation while you reload something, and `ResumeAccept` undoes it:

```go file=shutdown/shutdown.go region=pause
```

`ResumeAccept` returns before the workers listen again, so a connection made at that moment can be refused. A client that retries gets through.

A connection made during the pause is not served. A client that connected before the pause and has not sent its request yet is still served. To allow for it, `PauseAccept` blocks for about 1.5 seconds on the native engines. [`DisableDeferAccept`](/docs/configuration#disabledeferaccept) removes that wait.

The `Std` engine cannot pause, and returns `ErrAcceptControlNotSupported`.

## Restart without refusing connections

A process manager can restart the program on the same host without refusing connections, because the new process takes over the listening socket of the old one. Kubernetes rolling updates do not need it.

The old process starts its successor with a copy of the socket as descriptor 3, and names that number in an environment variable. The name is yours:

```go file=shutdown/shutdown.go region=handoff
```

The new process calls `InheritListener` with the name of the variable, which returns the listener, or nil when the variable is not set. `start` falls back to a listener of its own, which is what the first start needs, and gives either one to `StartWithListenerAndContext`:

```go file=shutdown/shutdown.go region=inherit
```

Leave `Config.Addr` empty, because an address that differs from the listener's is a configuration error. Do not accept on or close the listener yourself.
