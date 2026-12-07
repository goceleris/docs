---
title: Graceful shutdown
description: Stop a server without dropping requests, run cleanup hooks, and restart without refusing connections.
group: Operations
order: 2
---

Give `StartWithContext` a context that a signal cancels, and register the cleanup you need with `OnShutdown`. `main` calls `run`:

```go file=shutdown/shutdown.go region=signal
```

When the context is cancelled, the server stops accepting connections and finishes the requests in flight. Then it runs the `OnShutdown` hooks in the order you registered them, and `StartWithContext` returns nil.

## Shutdown sequence

The server closes the idle connections and answers a request already in progress. The hooks run last, and they share one deadline with the drain, [`ShutdownTimeout`](/docs/configuration#shutdowntimeout), 30 seconds by default.

When that deadline passes, `StartWithContext` returns even if a request is still running, and the handler is not stopped.

While the server drains, a new connection is not answered, so a probe fails. A hook that waits for `StartWithContext` to return waits forever, because that call returns only after the hooks have.

A running server can also be stopped from any goroutine:

```go file=shutdown/shutdown.go region=shutdown
```

`Shutdown` returns nil once the requests in flight are done. If its context ends first, it returns the error of that context. It runs the hooks with that context, so `ShutdownTimeout` does not apply to it.

## Pause and resume accepting

`PauseAccept` stops new connections and keeps the open ones. It is for taking a server out of rotation while you reload something, and `ResumeAccept` undoes it:

```go file=shutdown/shutdown.go region=pause
```

A connection made during the pause is not served. The `Std` engine does not support it, and returns `ErrAcceptControlNotSupported`. On the other engines `PauseAccept` blocks for about 1.5 seconds so that clients that have connected but not yet sent a request are carried across the pause. [`DisableDeferAccept`](/docs/configuration#disabledeferaccept) removes that wait.

## Restart without refusing connections

A new process can take over the listening socket of the old one. The old process starts it with a copy of the socket as descriptor 3, and names that number in an environment variable:

```go file=shutdown/shutdown.go region=handoff
```

The new process calls `InheritListener` with the name of the variable. It returns the listener, or nil when the variable is not set:

```go file=shutdown/shutdown.go region=inherit
```

Give that listener to `StartWithListenerAndContext`. Leave `Config.Addr` empty, because an address that differs from the listener's is a configuration error. Do not accept on or close the listener yourself. Start the new process, wait until it answers, and then stop the old one.

[Deployment](/docs/deployment) shows what to set in a container.
