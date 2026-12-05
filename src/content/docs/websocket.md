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

One goroutine may read while others write. Writes are safe from any number of goroutines.

<!-- table: conn -->

| Method of `websocket.Conn` | What it does |
|---|---|
| `ReadMessage() (MessageType, []byte, error)` | Returns the next message, in a copy you may keep. |
| `ReadMessageReuse() (MessageType, []byte, error)` | Returns the next message in a buffer the next read reuses. |
| `ReadJSON(v any) error` | Reads a message and decodes it. |
| `NextReader() (MessageType, io.Reader, error)` | Returns a reader over the next message. |
| `WriteMessage(messageType MessageType, data []byte) error` | Sends a message. |
| `WriteText(data []byte) error` | Sends a text message. |
| `WriteBinary(data []byte) error` | Sends a binary message. |
| `WriteJSON(v any) error` | Encodes a value and sends it. |
| `NextWriter(messageType MessageType) (io.WriteCloser, error)` | Returns a writer for one message. Close it to send. |
| `WritePreparedMessage(pm *PreparedMessage) error` | Sends a message encoded once for many connections. |
| `WritePing(data []byte) error` | Sends a ping. |
| `WriteControl(messageType int, data []byte, deadline time.Time) error` | Sends a control frame by a deadline. |
| `GracefulClose(code int, text string) error` | Sends a close frame and waits for the answer. |
| `Close() error` | Closes the connection. |
| `Context() context.Context` | Returns a context that is cancelled when the connection ends. |
| `Param(key string) string` | Returns a route parameter of the upgrade request. |
| `Query(key string) string` | Returns a query value of the upgrade request. |
| `Header(key string) string` | Returns a header of the upgrade request. |
| `Locals(key string) any` | Returns a value stored on the connection. |
| `SetLocals(key string, val any)` | Stores a value on the connection. |
| `Subprotocol() string` | Returns the negotiated subprotocol. |
| `IP() string` | Returns the peer address without the port. |
| `RemoteAddr() net.Addr` | Returns the peer address. |
| `LocalAddr() net.Addr` | Returns the local address. |
| `SetReadLimit(limit int64)` | Changes the largest message for this connection. |
| `SetReadDeadline(t time.Time) error` | Sets a read deadline on `Std`. |
| `SetWriteDeadline(t time.Time) error` | Sets a write deadline. |
| `SetPingHandler(h func(data []byte) error)` | Replaces the answer to a ping. |
| `SetPongHandler(h func(data []byte) error)` | Is called for each pong. |
| `SetCloseHandler(h func(code int, text string) error)` | Is called for a close frame. |
| `EnableWriteCompression(enable bool)` | Turns compression of later writes on or off. |
| `SetCompressionLevel(level int) error` | Sets the compression level. |
| `BackpressureDropped() uint64` | Returns the number of inbound chunks dropped. |
| `NetConn() net.Conn` | Returns the `net.Conn`, which is `nil` on the Linux engines. |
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
| `Register(c *Conn) func()` | Adds a connection. Defer the function it returns. |
| `Broadcast(messageType MessageType, data []byte) (delivered int, err error)` | Sends a message to every connection. |
| `BroadcastPrepared(pm *PreparedMessage) (int, error)` | Sends a message you encoded before. |
| `BroadcastFilter(messageType MessageType, data []byte, pred func(*Conn) bool) (int, error)` | Sends to the connections your function selects. |
| `Len() int` | Returns the number of connections. |
| `Close()` | Closes every connection in the hub. |
<!-- end table -->

<!-- table: hub-config -->

| `websocket.HubConfig` field | Default | What it does |
|---|---|---|
| `OnSlowConn` | `func(c *Conn, err error) HubPolicy` | Decides what happens to a connection a write fails on. Without it the connection is closed. |
| `MaxConcurrency` | `int` | Limits the writes in progress at once. Zero means four per CPU. |
<!-- end table -->

## Large messages and the garbage collector

A server that echoes or forwards large messages allocates for every one. Under high load, garbage collection can raise the slowest response times on the Linux engines. `Config.GCPercent` raises the collector's target:

```go file=websocket/chat.go region=gc
```

The value is applied when the server starts and put back when it stops. It is a setting of the whole process, and a higher target uses more memory. Measure with and without it on your own load.
