---
title: WebSocket
description: Accept WebSocket connections, read and write messages, and broadcast to many clients.
group: Real-Time
order: 3
---

`websocket.New` upgrades a request on its route and runs your `Handler` for the connection. The connection closes when `Handler` returns.

`middleware/websocket` {{beta}}

## A server

This route answers every message with itself:

```go file=websocket/chat.go region=echo
```

Import `github.com/goceleris/celeris/middleware/websocket`. A request that is not an upgrade goes on to the next handler. Pings are answered for you. WebSocket runs over HTTP/1.1, and an upgrade over HTTP/2 gets 426.

The route needs no `Async` mark. Mark it only if code before the upgrade blocks, and then every connection on it runs on a goroutine for as long as it lasts.

## The connection

One goroutine may read while others write, and any number of goroutines may write. A message is written whole, so messages from different goroutines never mix, and their order is not fixed. Only one goroutine may read.

On a native engine, a client that stops reading is cut off once 64 MiB wait unsent. The write that finds that much unsent is dropped and returns nil. Every write after it returns an error that matches both `websocket.ErrWriteClosed` and `celeris.ErrStreamRefused` with `errors.Is`, so stop writing then.

Signatures are in the [API reference](https://pkg.go.dev/github.com/goceleris/celeris/middleware/websocket).

<!-- table: conn -->

| Method of `websocket.Conn` | What it does |
|---|---|
| `ReadMessage` | Returns a copy of the next message, yours to keep. |
| `ReadMessageReuse` | Avoids the copy: the buffer is overwritten by the next read. |
| `ReadJSON` | Reads a message and decodes it. |
| `NextReader` | An `io.Reader` over the next message. |
| `WriteMessage` | Sends one message of the type you give. |
| `WriteText`, `WriteBinary` | The two common types. |
| `WriteJSON` | Encodes a value as a text message. |
| `NextWriter` | Writes one message in pieces. Nothing is complete until `Close`. |
| `WritePreparedMessage` | A message encoded once, for sending to many connections. |
| `WritePing` | Sends a ping. Pings from the client are answered for you. |
| `WriteControl` | A ping, pong or close frame with a write deadline. |
| `GracefulClose` | Sends a close frame with a code and waits for the client's. |
| `Close` | Drops the connection without the close handshake. |
| `Context` | Cancelled when the connection ends. |
| `Param`, `Query`, `Header` | What the upgrade request carried, readable for the whole connection. |
| `Locals`, `SetLocals` | Values you keep on the connection. |
| `Subprotocol` | The one agreed in the handshake. |
| `IP`, `RemoteAddr` | The peer address, without and with its port. |
| `SetReadLimit` | Replaces `ReadLimit` for this connection. |
| `SetPingHandler`, `SetPongHandler`, `SetCloseHandler` | Replace the default handling of control frames. |
| `EnableWriteCompression`, `SetCompressionLevel` | Compression of later writes, when it was negotiated. |
<!-- end table -->

`NextWriter` is the exception: only one writer may be open at a time. A second `NextWriter` returns an error, and so does `WriteMessage` until the first writer is closed.

> A connection is never closed for being idle unless you set `IdleTimeout`. On the Linux engines `SetReadDeadline` returns `nil` and does nothing.

## Origins

By default a browser's `Origin` must match the request's `Host`, or the upgrade gets 403. A request without an `Origin` is accepted on plain HTTP and refused on HTTPS. `CheckOrigin` replaces the rule:

```go file=websocket/chat.go region=origin
```

## Configuration

<!-- table: config -->

| `websocket.Config` field | Default | What it does |
|---|---|---|
| `Handler` | none | Runs for each connection. `New` panics without it. |
| `CheckOrigin` | none | Accepts or refuses the upgrade, instead of the same-origin rule. |
| `Subprotocols` | none | Lists the subprotocols the server speaks, in order of preference. |
| `IdleTimeout` | `0` | Closes a connection that sends nothing for this long. |
| `ReadLimit` | `64MB` | Sets the largest message. |
| `ReadBufferSize` | `4096` | Sets the read buffer, in bytes. |
| `WriteBufferSize` | `4096` | Sets the write buffer, in bytes. |
| `WriteBufferPool` | none | Shares write buffers between connections. |
| `HandshakeTimeout` | `0` | Limits the time for the upgrade. |
| `EnableCompression` | `false` | Offers `permessage-deflate`. |
| `CompressionLevel` | `1` | Sets the compression level. |
| `CompressionThreshold` | `128` | Sends smaller messages uncompressed. |
| `MaxBackpressureBuffer` | `256` | Buffers this many inbound chunks on the Linux engines. |
| `BackpressureHighPct` | `75` | Pauses reading when the buffer is this full. |
| `BackpressureLowPct` | `25` | Resumes reading when the buffer falls to this. |
| `OnConnect` | none | Runs after the upgrade. An error closes the connection. |
| `OnDisconnect` | none | Runs after `Handler` returns. |
| `Skip` | none | Skips the middleware for the requests it returns `true` for. |
| `SkipPaths` | none | Skips the middleware for these exact paths. |
<!-- end table -->

## Broadcasting

A `Hub` holds connections and sends one message to all of them:

```go file=websocket/chat.go region=hub
```

<!-- table: hub -->

| Method of `websocket.Hub` | What it does |
|---|---|
| `Register` | Adds a connection and returns the function that removes it: defer it. |
| `Broadcast` | Encodes once and sends to all. A failed write goes to `OnSlowConn`. |
| `BroadcastPrepared` | For a message you send again and again. |
| `BroadcastFilter` | Sends where your function returns `true`, as for a room. |
| `Len` | The number registered now. |
| `Close` | Closes every registered connection, and the hub takes no more. |
<!-- end table -->

<!-- table: hub-config -->

| `websocket.HubConfig` field | Default | What it does |
|---|---|---|
| `OnSlowConn` | function | Decides what happens to a connection a write fails on. Without it the connection is closed. |
| `MaxConcurrency` | `int` | Limits the writes in progress at once. Zero means four per CPU. |
<!-- end table -->

## Large messages and the garbage collector

A server that echoes or forwards large messages allocates for every one. Under high load, garbage collection can raise the slowest response times on the Linux engines. `Config.GCPercent` raises the collector's target:

```go file=websocket/chat.go region=gc
```

The value is applied when the server starts and put back when it stops. It is a setting of the whole process, and a higher target uses more memory. Measure with and without it on your own load.

A `MemoryLimitBytes` close to the live heap brings the frequent collections back and undoes the gain.
