---
title: Server-Sent Events
description: Push events to a browser over one long response, to one client or to many.
group: Real-Time
order: 2
---

`sse.New` turns a route into an event stream. Your `Handler` gets a client and sends events until it returns, which ends the stream.

## A stream

This route sends the time until the client leaves:

```go file=sse/events.go region=basic
```

Import `github.com/goceleris/celeris/middleware/sse`. The context is cancelled when the client goes away, so return then.

Over HTTP/1.1 the route needs no mark. Over HTTP/2, mark it `Async`: without it the stream holds an [event loop](/docs/engines), so the Linux engines refuse it with a 500. `AsyncHandlers` does not replace the mark.

Signatures are in the [API reference](https://pkg.go.dev/github.com/goceleris/celeris/middleware/sse).

<!-- table: client -->

| Method of `sse.Client` | What it does |
|---|---|
| `Send` | Writes an event. It returns an error once the stream has ended, and several goroutines may call it. |
| `SendData` | An event with data only. |
| `SendComment` | A line browsers ignore, useful as a keep-alive of your own. |
| `Context` | Cancelled when the stream ends. |
| `LastEventID` | What a reconnecting browser sent, empty on a first connect. |
| `Close` | Ends the stream: later sends fail. |
| `QueueDepth`, `DroppedEvents` | With `MaxQueueDepth`, what waits and what was thrown away. |
<!-- end table -->

An `Event` has these fields:

<!-- table: event -->

| `sse.Event` field | Type | What it holds |
|---|---|---|
| `ID` | `string` | The event ID, which a browser sends back when it reconnects. A `Broker`'s `ReplayStore` replaces it. |
| `Event` | `string` | The event type. A browser treats an empty one as `message`. |
| `Data` | `string` | The payload. Each line of it is sent as a `data:` line. |
| `Retry` | `int` | The reconnection delay, in milliseconds. |
<!-- end table -->

## Configuration

<!-- table: config -->

| `sse.Config` field | Default | What it does |
|---|---|---|
| `Handler` | required | Runs once for each client. |
| `HeartbeatInterval` | `15s` | Sends a comment line this often, so that proxies keep the connection. A negative value turns it off. |
| `RetryInterval` | none | Tells the browser how long to wait before it reconnects. An `int`, in milliseconds. |
| `MaxQueueDepth` | none | Queues up to this many events for each client. At 0 there is no queue. |
| `OnSlowClient` | `ClientPolicyDrop` | Decides what happens when the queue is full. |
| `OnConnect` | none | Runs before the stream starts. It can reject the client, send to it or subscribe it. |
| `OnDisconnect` | none | Runs after the stream ends. |
| `Skip` | none | Passes the requests it returns `true` for to the next handler. |
| `SkipPaths` | none | Passes these exact paths to the next handler. |
<!-- end table -->

The response has `Content-Type: text/event-stream`, `Cache-Control: no-cache` and `X-Accel-Buffering: no`.

## Rejecting a client

`OnConnect` runs before the stream starts. An error from it is the response, and `Handler` does not run:

```go file=sse/events.go region=connect
```

## Sending before the stream starts

`OnConnect` can also send to the client, or subscribe it to a `Broker`. Nothing reaches the connection before the response headers, which are written after `OnConnect` returns. What the client was given follows them, ahead of the events a `Broker` replays to a reconnecting browser:

```go file=sse/events.go region=greet
```

Until the headers are written, the client counts as one that reads nothing, and nothing waits. A blocking `Send` holds up to 4 MiB and then returns `celeris.ErrWaitBeforeDetach`. With `MaxQueueDepth` the queue fills and `OnSlowClient` runs, but `ClientPolicyBlock` returns `celeris.ErrWaitBeforeDetach` instead of waiting.

A `Broker` subscriber's queue fills the same way, and `OnSlowSubscriber` runs. `SendComment` holds up to 64 MiB, and the comment past that returns `celeris.ErrStreamRefused` and ends the stream.

If `OnConnect` rejects the client, what it was given is dropped and the error is the response. A `HEAD` request drops it too.

## Many clients

A `Broker` sends each published event to every subscriber and does not wait for a slow one:

```go file=sse/events.go region=broker
```

<!-- table: broker-config -->

| `sse.BrokerConfig` field | Default | What it does |
|---|---|---|
| `SubscriberBuffer` | `64` | Queues up to this many events for each subscriber. |
| `OnSlowSubscriber` | none | Decides what happens when a queue is full. Without it a `Broker` with a `ReplayStore` closes the client, and one without a store drops the event. |
| `SlowSubscriberConcurrency` | four per CPU | Limits how many slow subscribers are handled at once. |
| `ReplayStore` | none | Records published events and replays them to a client that reconnects. |
<!-- end table -->

## Resuming

A browser reconnects by itself and sends the last event ID it saw. A `Broker` with a `ReplayStore` sends a client that reconnects what it missed, and then the live events:

```go file=sse/events.go region=replay
```

`Publish` records each event and gives it the ID the store assigns, replacing any `ID` you set. Only the `Broker` is recorded. A client's own `Send` is not, and neither is `PublishPrepared`.

An ID the store does not know, such as one that has aged out, gives the client a fresh start with live events only.

A `Broker` with a `ReplayStore` and no `OnSlowSubscriber` closes a subscriber that cannot keep up. A client that has received an event reconnects with its last ID and is caught up from the store, so it loses nothing the store still holds.

With a `ReplayStore`, a subscriber that cannot finish catching up because the publishers outpace it goes to the slow-subscriber policy. That is Close by default, and the client reconnects from its last ID. Give a `Broker` whose store answers in a time L a `SubscriberBuffer` of at least the publish rate times L.

To keep Drop with a store, set `OnSlowSubscriber` to a function that returns `BrokerPolicyDrop`. Drop loses events: the next event a live client receives moves its last ID past the ones it missed, so no reconnect recovers them.

> A store belongs to one `Broker`, which is one topic. A returning client gets what was published to every subscriber, so use one only for events that all of them may see.

`NewRingBuffer` keeps events in memory. `NewKVReplayStore` keeps them in a [store](/docs/data-stores).

## Slow clients

`MaxQueueDepth` puts a queue in front of each client, and `OnSlowClient` decides what happens when it is full: `ClientPolicyDrop` drops the event, `ClientPolicyClose` ends the stream and `ClientPolicyBlock` waits.

On the Linux engines over HTTP/1.1 a write queues and returns, and a stream with 64 MiB unsent is cut. `Send` without a queue paces itself: while more than 4 MiB are unsent, it waits until the client has read them down to 1 MiB. So a slow client gets every event, as here:

```go file=sse/events.go region=paced
```

With a queue and `OnSlowClient`, the queue waits the same way, so a slow client fills it and the policy runs. Over HTTP/1.1, without `OnSlowClient` a client that reads more slowly than you send is cut at 64 MiB.

A `Broker` subscriber's queue waits the same way, so it fills for a slow client and `OnSlowSubscriber` runs. The default of `OnSlowSubscriber` closes the client with a `ReplayStore` and drops events without one. `Publish` does not wait for a slow client. Do not call `Publish` or `PublishPrepared` from `OnSlowSubscriber`.

On the Linux engines over HTTP/2, a write from an `Async` route waits for the client's flow-control window. The server resets the stream when the client grants less than 64 KiB in each `WriteTimeout`.

A close from `OnSlowClient`, `OnSlowSubscriber` or `Client.Close` ends an HTTP/2 stream on every engine, also with `WriteTimeout` at `-1`. A close from `OnSlowClient` sends the events still queued first, and the other two drop them. A client that still reads gets the end of the stream instead of a reset. A client that grants no window for 2 seconds after the close is reset.

A wait ends when the client leaves, the handler returns, the connection ends or the server shuts down. Nothing waits on an event loop. On `Std` the write itself waits for the client, and the middleware does not pace.

A client that stays connected and reads nothing is not noticed until a buffer is full. Over HTTP/1.1 that is the kernel's send buffer for its connection. Over HTTP/2 it is the stream's flow-control window, or that send buffer if it fills first.

`WriteTimeout` then ends the stream. For a stream with few events that can take hours, so return from `Handler` after a maximum age.

Middleware can end or refuse a stream. `timeout` ends it at the deadline, and `etag`, `cache` and `singleflight` answer it with 500. Skip the route of the stream in each of them.

