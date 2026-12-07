---
title: Graceful shutdown
description: Stop a server without dropping requests, run cleanup hooks, and restart without refusing connections.
group: Operations
order: 2
---

Give `StartWithContext` a context that a signal cancels, and register the cleanup you need with `OnShutdown`:

```go file=shutdown/shutdown.go region=signal
```

When the context is cancelled, the server finishes the requests in flight, runs the `OnShutdown` hooks in the order you registered them, and `StartWithContext` returns. In `main`, `signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)` makes that context.

## Shutdown sequence

The server stops accepting connections and closes the idle ones. A request already in progress is answered. The hooks run last, in the order registered, and they share one deadline with the drain, [`ShutdownTimeout`](/docs/configuration#shutdowntimeout), 30 seconds by default.

A hook must not wait for `StartWithContext` to return, because that call returns only after the hooks have.

A running server can also be stopped from any goroutine:

```go file=shutdown/shutdown.go region=shutdown
```

`Shutdown` returns nil once the requests in flight are done. If the context ends first, it returns the error of that context.

## Pause and resume accepting

`PauseAccept` stops new connections and keeps the open ones. It is for taking a server out of rotation while you reload something, and `ResumeAccept` undoes it:

```go file=shutdown/shutdown.go region=pause
```

The `Std` engine does not support it, and returns `ErrAcceptControlNotSupported`. On the other engines the call waits about 1.5 seconds so that clients that have connected but not yet sent a request are carried across the pause. [`DisableDeferAccept`](/docs/configuration#disabledeferaccept) removes that wait.

## Restart without refusing connections

A new process can take over the listening socket of the old one. The old process passes the socket's file descriptor number in an environment variable, and `InheritListener` returns a listener for it, or nil when the variable is not set:

```go file=shutdown/shutdown.go region=inherit
```

Give that listener to `StartWithListenerAndContext`. Leave `Config.Addr` empty, because an address that differs from the listener's is a configuration error. Do not accept on or close the listener yourself.

[Deployment](/docs/deployment) shows how containers and orchestrators start and stop a server.
