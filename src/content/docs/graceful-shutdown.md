---
title: Graceful shutdown
description: Stop a server without dropping requests, run cleanup hooks, and restart without refusing connections.
group: Operations
order: 2
---

Give `StartWithContext` a context that a signal cancels, and register the cleanup you need with `OnShutdown`. This server closes its database when it stops, and `main` passes it to `run`:

```go file=shutdown/shutdown.go region=signal
```

When the context is cancelled, the server stops accepting connections and finishes the requests in flight. Then it runs the hooks in the order you registered them, and `StartWithContext` returns nil.

## Shutdown sequence

The server closes the idle connections and answers a request already in progress. The hooks run last, and they share one deadline with the drain, [`ShutdownTimeout`](/docs/configuration#shutdowntimeout), 30 seconds by default.

When that deadline passes, `StartWithContext` returns even if a request is still running, and the handler is not stopped.

What a connection gets depends on what it has sent when the shutdown begins:

| The connection | Linux engines | `Std` |
|---|---|---|
| Idle between requests | Closed at once. | Closed at once. |
| Half a request head, or a bare CRLF | The server waits for the rest and answers with `Connection: close`, at most until `ReadHeaderTimeout` or `WriteTimeout`. | Closed at once, with no answer. |
| A request being handled | Answered with `Connection: close`, then closed. | The same. |
| A response being sent | Sent in full to a client that keeps reading. Cut off when `ShutdownTimeout` ends, for one that has stopped. | Sent in full to a client that keeps reading. When `ShutdownTimeout` ends, `Start` returns and the response goes on in the background. |
| A new connection that has sent nothing | Closed, with no answer. | Not answered. It can hold `Shutdown` for about 5 seconds. |

On the Linux engines over HTTP/1.1, the server does not wait for a request you took over with `Detach`. It sends what is queued and closes the connection, so a response still being written is cut. Finish such work before you stop the server.

The Linux engines let an HTTP/2 client finish reading a response that is already sent. A client that has stopped reading can hold the shutdown until `WriteTimeout` has passed or the deadline, whichever comes first. With `WriteTimeout` at `-1` it is 5 seconds.

On the Linux engines the server first answers the connections already waiting on its listener, with `Connection: close`, and takes none past `MaxConns`. While the server drains, a new connection is not answered, so a probe fails. [Deployment](/docs/deployment#stopping) shows how to fail readiness first, so that a load balancer stops sending before the drain begins.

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

A process manager can restart the program on the same host without refusing new connections. Kubernetes rolling updates do not need it. How depends on the engine.

On the Linux engines, start the new process on the same address with `Config.ReusePort`, and stop the old one once the new one answers:

```go file=shutdown/shutdown.go region=successor
```

New connections are not refused across the switch. A request already on its way on a kept-alive connection when the old process closes it gets no answer. The client sends it again, as with any HTTP/1.1 server.

On `Std`, the old process hands its listening socket to the new one. It starts its successor with a copy of the socket as descriptor 3, and names that number in an environment variable. The name is yours:

```go file=shutdown/shutdown.go region=handoff
```

The new process calls `InheritListener` with the name of the variable, which returns the listener, or nil when the variable is not set. `start` falls back to a listener of its own, which is what the first start needs, and gives either one to a `Std` server:

```go file=shutdown/shutdown.go region=inherit
```

Leave `Config.Addr` empty, because an address that differs from the listener's is a configuration error. Do not accept on or close the listener yourself. The Linux engines cannot serve a socket that is still open in another process, as with systemd socket activation or a descriptor from a parent. There the start fails with `ErrAddrInUse`.

## Known limits

On the Linux engines, `StartWithListener` closes the listener it is given and binds its address again. If another socket takes the port in that moment, the start fails with `ErrAddrInUse`. Tracked in [celeris#1657](https://github.com/goceleris/celeris/issues/1657).
