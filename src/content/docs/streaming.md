---
title: Streaming responses
description: Send a response in pieces, send a reader's content, or take over the connection.
group: Real-Time
order: 1
---

`StreamWriter` sends a response while your handler is still producing it. This route sends a line every half second, on every [engine](/docs/engines):

```go file=streaming/streaming.go region=stream
```

## What each part does

- `c.StreamWriter()` returns the writer. It returns `nil` behind a middleware that buffers the response, such as one for compression or caching.
- `c.Detach()` hands the request over to your code. Call the function it returns when you are done.
- `c.EngineSupportsAsyncDetach()` reports whether the handler may return before the stream ends. It is `false` on `Std` and over HTTP/2, where the handler sends the stream itself.
- A write fails once the client has gone. Stop then.

Mark the route `Async`. Over HTTP/2 on the Linux engines the handler runs for as long as the stream, and without the mark it holds an event loop.

`WriteTimeout` does not cut a detached stream whose client reads as data arrives.

A context is valid until its handler returns, so call `Detach` before it returns to keep writing, as the route above does. `Detach` copies the request values the context holds. It cannot copy a string you read before the call, or a value stored with `c.Set`. Clone those with `strings.Clone` before a goroutine uses them.

On `Std` and over HTTP/2 the stream ends with the handler, and a write after that returns `ErrStreamEnded` and sends nothing. On the Linux engines over HTTP/1.1, call `Detach` first and start the goroutines that write to the stream after it, as the route above does.

<!-- table: stream-writer -->

| Method of `StreamWriter` | What it does |
|---|---|
| `WriteHeader` | Sends the status and headers, once, before the body. |
| `Write` | Appends to the body. Before `Close`, it fails once the client has gone. |
| `Flush` | Pushes what you wrote towards the client. |
| `Close` | Marks the body complete. A return from the handler does it too. |
| `BytesWritten` | Body bytes so far. |
| `Unsent` | Bytes written and not yet handed to the kernel. |
| `WaitDrain` | Waits until at most the given number of bytes are unsent. |
<!-- end table -->

On the Linux engines over HTTP/1.1, each `Write` after `Detach` goes to the connection at once and `Flush` adds nothing. Before `Detach`, `Flush` returns only an error that an earlier write or `Close` returned. After `Detach` it also reports a client that has gone. Elsewhere `Flush` pushes what you wrote to the client.

On the Linux engines over HTTP/1.1, `Write` and `Close` return an error that matches `net.ErrClosed` once the client has gone.

After a `Close` that returned nil, nothing more is sent. While the request lasts, a later `Write` drops its bytes and returns no error, also when the client has gone. `WriteHeader` returns `ErrStreamEnded`.

An error returned before the first use of the writer is answered as [any error](/docs/error-handling) is. After that the response belongs to the stream.

For events a browser reads with `EventSource`, use [server-sent events](/docs/sse).

## A client slower than the stream

On the Linux engines over HTTP/1.1 `Write` queues the bytes and returns, so a handler can produce faster than its client reads. A stream with more than 64 MiB unsent is cut. `Unsent` says how much is queued, and `WaitDrain` waits until the client has taken enough:

```go file=streaming/streaming.go region=drain
```

With the wait, a client that reads slowly gets all 96 MiB, on every engine. On `Std` the write itself waits for the kernel, so `Unsent` is 0 and `WaitDrain` returns at once.

Before `Detach` nothing is sent, so a stream that writes 64 MiB without `Detach` is refused there: `Write` returns `ErrStreamRefused` and the connection closes.

`WaitDrain` waits only on a goroutine. Called before `Detach` on a Linux engine, it returns `ErrWaitBeforeDetach` at once, and on an event loop `ErrWaitOnLoop`. A wait ends when the client has caught up, when the connection ends or when the context is done. A client that takes nothing for `WriteTimeout`, 60 seconds by default, is disconnected, which ends the wait too.

On the Linux engines over HTTP/2, `Write` on an `Async` route waits for the client's flow-control window instead of queueing. The server resets the stream when the client grants less than 64 KiB in each `WriteTimeout`.

## Sending an io.Reader

`StreamReader` sends what an `io.Reader` gives, with a status and a content type:

```go file=streaming/streaming.go region=reader
```

It reads the whole reader into memory and then sends it. A reader of more than 100 MiB is answered with 413.

## Taking over the connection

On HTTP/1.1, `Hijack` hands you the `net.Conn`, and the server stops using it:

```go file=streaming/streaming.go region=hijack
```

Over HTTP/2 it returns `celeris.ErrHijackNotSupported`.
