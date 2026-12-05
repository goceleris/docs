---
title: Streaming responses
description: Send a response in pieces, send a reader's content, or take over the connection.
group: Real-Time
order: 1
---

`StreamWriter` sends a response while your handler is still producing it. This route sends a line at a time on every engine:

```go file=streaming/streaming.go region=stream
```

## How it works

- `c.StreamWriter()` returns the writer. It returns `nil` behind a middleware that buffers the response, such as one for compression or caching.
- `c.Detach()` lets the response outlive the handler. Call the function it returns when you are done.
- `c.EngineSupportsAsyncDetach()` reports whether the handler may return now. It is `false` on `Std` and over HTTP/2.
- A write fails once the client has gone. Stop then.

Mark the route `Async`. Over HTTP/2 on the Linux engines the handler runs for as long as the stream, and without the mark it holds an event loop.

`WriteTimeout` does not cut a detached stream that the client keeps reading.

> `Detach` copies the request values the context holds. It cannot copy a string you read before the call, or a value stored with `c.Set`. Clone those with `strings.Clone` before a goroutine uses them.

<!-- table: stream-writer -->

| Method of `StreamWriter` | What it does |
|---|---|
| `WriteHeader(status int, headers [][2]string) error` | Sends the status and headers. Call it once, before `Write`. |
| `Write(data []byte) (int, error)` | Sends a piece of the body. |
| `Flush() error` | Asks the engine to send what it holds. |
| `Close() error` | Ends the body. |
| `BytesWritten() int64` | Returns the number of body bytes written. |
<!-- end table -->

On the Linux engines over HTTP/1.1, `Flush` sends nothing by itself: after `Detach` each `Write` goes to the connection at once. Unsent data is limited to 64 MiB. A write past it returns `celeris.ErrStreamRefused`.

An error returned before the first use of the writer is answered as [any error](/docs/error-handling) is. After that the response belongs to the stream.

For events a browser reads with `EventSource`, use [server-sent events](/docs/sse).

## A reader's content

`StreamReader` sends what an `io.Reader` gives, with a status and a content type:

```go file=streaming/streaming.go region=reader
```

It reads everything before it writes anything, so it is not a way to stream. A reader of more than 100 MiB gets 413.

## Taking over the connection

On HTTP/1.1, `Hijack` hands you the `net.Conn`, and the server stops using it:

```go file=streaming/streaming.go region=hijack
```

Over HTTP/2 it returns `ErrHijackNotSupported`.
