---
title: WebSocket
description: Accept WebSocket connections, read and write messages, and broadcast to many clients.
group: Real-Time
order: 3
---

`websocket.New` upgrades a request on its route and runs your `Handler` for the connection. The connection closes when `Handler` returns.

## A server

```go file=websocket/chat.go region=echo
```

Import `github.com/goceleris/celeris/middleware/websocket`. A request that is not an upgrade goes on to the next handler. Pings are answered for you. WebSocket runs over HTTP/1.1, and an upgrade over HTTP/2 gets 426.

## The connection

One goroutine may read while another writes.

<!-- table: conn -->

| Method of `websocket.Conn` | What it does |
|---|---|
| `ReadMessage` | Returns the next message, in a copy you may keep. |
| `ReadMessageReuse` | Returns the next message in a buffer the next read reuses. |
| `ReadJSON` | Reads a message and decodes it. |
| `NextReader` | Returns a reader over the next message. |
| `WriteMessage` | Sends a message. |
| `WriteText` | Sends a text message. |
| `WriteBinary` | Sends a binary message. |
| `WriteJSON` | Encodes a value and sends it. |
| `NextWriter` | Returns a writer for one message. Close it to send. |
| `WritePreparedMessage` | Sends a message encoded once for many connections. |
| `WritePing` | Sends a ping. |
| `WriteControl` | Sends a control frame by a deadline. |
| `GracefulClose` | Sends a close frame and waits for the answer. |
| `Close` | Closes the connection. |
| `Context` | Returns a context that is cancelled when the connection ends. |
| `Param` | Returns a route parameter of the upgrade request. |
| `Query` | Returns a query value of the upgrade request. |
| `Header` | Returns a header of the upgrade request. |
| `Locals` | Returns a value stored on the connection. |
| `SetLocals` | Stores a value on the connection. |
| `Subprotocol` | Returns the negotiated subprotocol. |
| `IP` | Returns the peer address without the port. |
| `RemoteAddr` | Returns the peer address. |
| `LocalAddr` | Returns the local address. |
| `SetReadLimit` | Changes the largest message for this connection. |
| `SetReadDeadline` | Sets a read deadline on `Std`. |
| `SetWriteDeadline` | Sets a write deadline. |
| `SetPingHandler` | Replaces the answer to a ping. |
| `SetPongHandler` | Is called for each pong. |
| `SetCloseHandler` | Is called for a close frame. |
| `EnableWriteCompression` | Turns compression of later writes on or off. |
| `SetCompressionLevel` | Sets the compression level. |
| `BackpressureDropped` | Returns the number of inbound chunks dropped. |
| `NetConn` | Returns the `net.Conn`, which is `nil` on the Linux engines. |
<!-- end table -->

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
| `Register` | Adds a connection. Defer the function it returns. |
| `Broadcast` | Sends a message to every connection. |
| `BroadcastPrepared` | Sends a message you encoded before. |
| `BroadcastFilter` | Sends to the connections your function selects. |
| `Len` | Returns the number of connections. |
| `Close` | Closes every connection in the hub. |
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
