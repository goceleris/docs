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

`WriteTimeout` does not cut a detached stream that the client keeps reading.

`Detach` copies the request values the context holds. It cannot copy a string you read before the call, or a value stored with `c.Set`. Clone those with `strings.Clone` before a goroutine uses them.

<!-- table: stream-writer -->

| Method of `StreamWriter` | What it does |
|---|---|
| `WriteHeader(status int, headers [][2]string) error` | Sends the status and headers. Call it once, before the first `Write`. |
| `Write(data []byte) (int, error)` | Sends a piece of the body. It returns an error once the client has gone. |
| `Flush() error` | Pushes written bytes towards the client. |
| `Close() error` | Ends the body. Without it the body ends when the handler returns. |
| `BytesWritten() int64` | Returns the number of body bytes written. |
<!-- end table -->

On the Linux engines over HTTP/1.1, each `Write` after `Detach` goes to the connection at once and `Flush` adds nothing. Elsewhere `Flush` pushes what you wrote to the client. > The writer does not wait for the client. On the Linux engines a response with more than 64 MiB unsent is cut: the write returns `celeris.ErrStreamRefused`. For a large response, write no faster than the client reads.

An error returned before the first use of the writer is answered as [any error](/docs/error-handling) is. After that the response belongs to the stream.

For events a browser reads with `EventSource`, use [server-sent events](/docs/sse).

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
