---
title: Traffic control
description: Rate limits, circuit breakers, timeouts, load shedding, body limits, request coalescing and idempotency keys.
group: Middleware
order: 5
---

These middleware decide which requests reach a handler, and how many at once. This one allows each client address three requests at once and one more a second:

```go file=traffic/traffic.go region=ratelimit
```

The packages are under `github.com/goceleris/celeris/middleware/`, and each section links its API reference.

## Rate limiting

[`middleware/ratelimit`](https://pkg.go.dev/github.com/goceleris/celeris/middleware/ratelimit) keeps a token bucket for each key. The key is the client address, which is the address of the peer unless you [trust a proxy](/docs/middleware-routing-helpers#client-address-and-proxies). A request that finds no token gets 429 with `Retry-After`. The others carry `X-RateLimit-Limit`, `X-RateLimit-Remaining` and `X-RateLimit-Reset`.

<!-- table: ratelimit -->

| Field | Type | What it does |
|---|---|---|
| `RPS` | `float64` | The refill rate for each key, in requests per second. |
| `Burst` | `int` | The most tokens a key can hold. |
| `Rate` | `string` | A rate as a string, such as `100-M` for 100 a minute. |
| `RateFunc` | function | Chooses the rate string for each request. |
| `KeyFunc` | function | Chooses the key. The client address by default. |
| `SlidingWindow` | `bool` | Uses a sliding window instead of a token bucket. |
| `SkipFailedRequests` | `bool` | Gives the token back for a request that failed with a status of 400 or more, or panicked. |
| `SkipSuccessfulRequests` | `bool` | Gives the token back for a request that answered below 400. |
| `DisableHeaders` | `bool` | Leaves out the `X-RateLimit` headers. |
| `ErrorHandler` | function | Writes the 429 response. |
| `Store` | `Store` | An external backend, such as Redis, in place of the built-in limiter. |
| `MaxDynamicLimiters` | `int` | The most distinct rate strings `RateFunc` may use. |
| `Shards` | `int` | The number of lock shards. |
| `CleanupInterval` | `time.Duration` | How often expired buckets are removed. |
| `CleanupContext` | `context.Context` | Stops the cleanup goroutines when it is cancelled. |
<!-- end table -->

## Circuit breakers

[`middleware/circuitbreaker`](https://pkg.go.dev/github.com/goceleris/celeris/middleware/circuitbreaker) stops sending requests to a handler that keeps failing. While it is open it answers 503, and after the cooldown it lets probes through and closes again when they succeed:

```go file=traffic/traffic.go region=breaker
```

<!-- table: circuitbreaker -->

| Field | Type | What it does |
|---|---|---|
| `Threshold` | `float64` | The share of failures that opens the breaker. 0.5 by default. |
| `MinRequests` | `int` | The requests a window needs before the breaker can open. 10 by default. |
| `WindowSize` | `time.Duration` | The length of the observation window. 10 seconds by default. |
| `CooldownPeriod` | `time.Duration` | How long the breaker stays open before it lets probes through. 30 seconds by default. |
| `HalfOpenMax` | `int` | The probe requests allowed through while half open. |
| `IsError` | function | Decides whether a response counts as a failure. |
| `OnStateChange` | function | Called when the breaker changes state. |
| `ErrorHandler` | function | Writes the response while the breaker is open. |
| `CountUnmatched` | `bool` | Counts, and refuses, requests that no route matched. |
<!-- end table -->

## Timeouts

[`middleware/timeout`](https://pkg.go.dev/github.com/goceleris/celeris/middleware/timeout) gives each request a context with a deadline. The handler has to watch `c.Context()`, and a request that outlives the deadline is answered with 503:

```go file=traffic/traffic.go region=timeout
```

A stream of server-sent events, or any stream that watches its request context, ends at the deadline. With `Preemptive` it is refused with a 500. Skip the routes that stream.

<!-- table: timeout -->

| Field | Type | What it does |
|---|---|---|
| `Timeout` | `time.Duration` | The deadline of a request. 5 seconds by default. |
| `TimeoutFunc` | function | Chooses the deadline for each request. |
| `ErrorHandler` | function | Writes the response when the deadline passes. 503 by default. |
| `TimeoutErrors` | `[]error` | Errors that count as a timeout even before the deadline. |
| `Preemptive` | `bool` | Runs the handler on a goroutine of its own and discards its response at the deadline. |
<!-- end table -->

## Load shedding

[`middleware/overload`](https://pkg.go.dev/github.com/goceleris/celeris/middleware/overload) samples the CPU use of the server and moves through stages. In `Reorder` it refuses low-priority requests with 503. In `Backpressure` it delays the others, and in `Reject` it refuses every request that is not exempt, with `Retry-After`. Priority is whatever your `PriorityFunc` says.

<!-- table: overload -->

| Field | Type | What it does |
|---|---|---|
| `CollectorProvider` | function | Returns the collector the CPU use is sampled from. |
| `Thresholds` | `Thresholds` | The CPU fraction that starts each stage. |
| `DepthThresholds` | `DepthThresholds` | The number of requests in flight that starts each stage. |
| `LatencyThresholds` | `LatencyThresholds` | The tail latency that starts each stage. |
| `LatencyEMAAlpha` | `float64` | The smoothing of the latency average. |
| `PollInterval` | `time.Duration` | How often the stage is updated. |
| `PriorityFunc` | function | Gives a request a priority, for the Reorder and Backpressure stages. |
| `PriorityThreshold` | `int` | The priority below which a request is refused or delayed. |
| `ExemptPaths` | `[]string` | Paths that are never degraded. |
| `ExemptFunc` | function | Requests it returns true for are never degraded. |
| `BackpressureDelay` | `time.Duration` | The delay added in the Backpressure stage. |
| `BackpressureStatus` | `int` | The status of a request refused in the Backpressure stage. |
| `RejectStatus` | `int` | The status of a request refused in the Reject stage. |
| `RetryAfter` | `time.Duration` | The `Retry-After` of a 503. |
| `EnableReap` | `bool` | Runs `runtime.GC` on entering the Reap stage. |
| `ReapAggressiveness` | `int` | 1 or more runs that collection once. |
| `StopContext` | `context.Context` | Stops the sampling goroutine when it is cancelled. |
<!-- end table -->

## Body limits

[`middleware/bodylimit`](https://pkg.go.dev/github.com/goceleris/celeris/middleware/bodylimit) caps the body of a route below the limit of the server. A body over it is answered with 413:

```go file=traffic/traffic.go region=bodylimit
```

The engine reads the body before the middleware runs, so a cap above [`MaxRequestBodySize`](/docs/configuration#maxrequestbodysize) never takes effect.

<!-- table: bodylimit -->

| Field | Type | What it does |
|---|---|---|
| `Limit` | `string` | The largest body, as a string such as `10MB`. It wins over `MaxBytes`. |
| `MaxBytes` | `int64` | The largest body in bytes. 4 MiB by default. |
| `ContentLengthRequired` | `bool` | Answers 411 to a request without a `Content-Length`. |
| `ErrorHandler` | function | Writes the response for a body that is too large. |
<!-- end table -->

## Request coalescing

[`middleware/singleflight`](https://pkg.go.dev/github.com/goceleris/celeris/middleware/singleflight) lets one of several identical concurrent requests run the handler, and gives the others a copy of its response. They carry `x-singleflight: HIT`. This route gives a slow report to every caller at once:

```go file=traffic/traffic.go region=singleflight
```

Put `.Async()` on a route that uses `singleflight`. A follower waits for the leader, and on a native engine a route without `.Async()` waits on the event loop, which serves no other connection meanwhile. With `.Async()`, eight followers of a leader that took 600 ms all got its response, and requests to other routes were answered at once.

If the first request fails, the others get the same error, unless it failed because its own client left or its deadline passed. Then each of them runs the handler. They also do when the first one sent its response itself or took over the connection.

The middleware buffers the response, so a request it handles cannot stream. Skip the routes that stream. Install it with `Use`, or on a group or route. In `Pre` it cannot see the response of the handler.

<!-- table: singleflight -->

| Field | Type | What it does |
|---|---|---|
| `KeyFunc` | function | Chooses which requests are the same. The method, the path, the sorted query and a few headers by default. |
<!-- end table -->

## Idempotency keys

[`middleware/idempotency`](https://pkg.go.dev/github.com/goceleris/celeris/middleware/idempotency) runs a write once for each `Idempotency-Key`. A retry gets the stored response, a duplicate while the first request runs gets 409, and a request without a key passes through:

```go file=traffic/traffic.go region=idempotency
```

A handler that blocks, as a write to a database does, needs an `Async` route on a native engine, as [Blocking handlers](/docs/core-concepts#blocking-handlers) explains. On an inline route a duplicate that lands on the event loop of the first request waits for it, and gets its stored response instead of 409.

If the first request fails, its key is released, and a retry runs the handler again. The same holds for a response larger than `MaxBodyBytes`, which is sent and not stored. When the first response cannot be given again, because it was streamed or the handler took over the connection, a retry gets the `OnConflict` answer.

The middleware buffers the response, so a request it handles cannot stream. Skip the routes that stream. Install it with `Use`, or on a group or route. In `Pre` it cannot see the response of the handler.

<!-- table: idempotency -->

| Field | Type | What it does |
|---|---|---|
| `Store` | `KVStore` | Keeps the locks and the finished responses. An in-memory store by default. |
| `KeyHeader` | `string` | The header that carries the key. `Idempotency-Key` by default. |
| `TTL` | `time.Duration` | How long a finished response is kept. |
| `LockTimeout` | `time.Duration` | How long a lock is held before it expires, in case the process died. |
| `Methods` | `[]string` | The methods the middleware applies to. |
| `OnConflict` | function | Writes the response for a duplicate that arrives while the first request runs, and for a retry whose first response cannot be given again. 409 by default. |
| `MaxKeyLength` | `int` | The longest key. |
| `BodyHash` | `bool` | Compares the body of a retry with the first, and answers 422 when they differ. |
| `MaxBodyBytes` | `int` | The most bytes that are hashed and stored. A larger response is sent and not stored. |
| `CleanupContext` | `context.Context` | Stops the cleanup of the in-memory store when it is cancelled. |
<!-- end table -->
