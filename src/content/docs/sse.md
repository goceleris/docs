---
title: Server-Sent Events
description: Push events to a browser over one long response, to one client or to many.
group: Real-Time
order: 2
---

`sse.New` turns a route into an event stream. Your `Handler` gets a client and sends events until it returns, which ends the stream.

## A stream

```go file=sse/events.go region=basic
```

Import `github.com/goceleris/celeris/middleware/sse`. The context is cancelled when the client goes away, so return then.

> Mark the route `Async`. Without it, the Linux engines refuse a stream over HTTP/2 with a 500.

<!-- table: client -->

| Method of `sse.Client` | What it does |
|---|---|
| `Send(e Event) error` | Sends an event. |
| `SendData(data string) error` | Sends an event that has only data. |
| `SendComment(text string) error` | Sends a comment line, which browsers ignore. |
| `Context() context.Context` | Returns a context that is cancelled when the stream ends. |
| `LastEventID() string` | Returns the `Last-Event-ID` header the client sent. |
| `Close() error` | Ends the stream. |
| `QueueDepth() int` | Returns the number of events waiting to be written. |
| `DroppedEvents() uint64` | Returns the number of events dropped for a slow client. |
<!-- end table -->

An `Event` has these fields:

<!-- table: event -->

| `sse.Event` field | Type | What it holds |
|---|---|---|
| `ID` | `string` | The event ID, which a browser sends back when it reconnects. |
| `Event` | `string` | The event type. A browser treats an empty one as `message`. |
| `Data` | `string` | The payload. Each line of it is sent as a `data:` line. |
| `Retry` | `int` | The reconnection delay, in milliseconds. |
<!-- end table -->

## Configuration

<!-- table: config -->

| `sse.Config` field | Default | What it does |
|---|---|---|
| `Handler` | none | Runs once for each client. `New` panics without it. |
| `HeartbeatInterval` | `15s` | Sends a comment line this often, so that proxies keep the connection. A negative value turns it off. |
| `RetryInterval` | none | Tells the browser how long to wait before reconnecting, in milliseconds. |
| `MaxQueueDepth` | none | Queues up to this many events for each client, so `Send` does not wait. |
| `OnSlowClient` | `ClientPolicyDrop` | Decides what happens when the queue is full. |
| `ReplayStore` | none | Records events and replays them to a client that reconnects. |
| `OnConnect` | none | Runs before the stream starts and can reject the client. |
| `OnDisconnect` | none | Runs after the stream ends. |
| `Skip` | none | Skips the middleware for the requests it returns `true` for. |
| `SkipPaths` | none | Skips the middleware for these exact paths. |
<!-- end table -->

The response has `Content-Type: text/event-stream`, `Cache-Control: no-cache` and `X-Accel-Buffering: no`.

## Rejecting a client

`OnConnect` runs before the stream starts. An error from it is the response, and `Handler` does not run:

```go file=sse/events.go region=connect
```

## Many clients

A `Broker` sends each published event to every subscriber and does not wait for a slow one:

```go file=sse/events.go region=broker
```

<!-- table: broker-config -->

| `sse.BrokerConfig` field | Default | What it does |
|---|---|---|
| `SubscriberBuffer` | `64` | Queues up to this many events for each subscriber. |
| `OnSlowSubscriber` | none | Decides what happens when a queue is full. Without it the event is dropped. |
| `SlowSubscriberConcurrency` | none | Limits how many slow subscribers are handled at once. Zero means four per CPU. |
<!-- end table -->

## Resuming

A browser reconnects by itself and sends the last event ID it saw. With a `ReplayStore`, the middleware sends what came after that ID before `Handler` runs:

```go file=sse/events.go region=replay
```

The store records what a client's `Send` sends, and assigns the IDs. Events published through a `Broker` are not recorded, so they cannot be replayed.

`NewRingBuffer` keeps events in memory. `NewKVReplayStore` keeps them in a [store](/docs/data-stores).

## Clients that stop reading

A client that stays connected and reads nothing is not noticed until the kernel's send buffer for its connection is full. `WriteTimeout` then ends the stream. For a stream with few events that can take hours, so return from `Handler` after a maximum age.

