---
title: Observability
description: Count requests, log each one with an ID, and export metrics and traces.
group: Operations
order: 4
---

The server counts requests itself, and middleware adds logs, IDs, Prometheus metrics and OpenTelemetry traces. This function reads the counters:

```go file=observability/observability.go region=collector
```

The packages used on this page are [`middleware/logger`](https://pkg.go.dev/github.com/goceleris/celeris/middleware/logger), [`middleware/requestid`](https://pkg.go.dev/github.com/goceleris/celeris/middleware/requestid), [`middleware/metrics`](https://pkg.go.dev/github.com/goceleris/celeris/middleware/metrics) and [`middleware/otel`](https://pkg.go.dev/github.com/goceleris/celeris/middleware/otel), under `github.com/goceleris/celeris/`. `metrics` and `otel` are modules of their own, so `go get` them separately.

## Built-in counters

`Collector` returns nil when `DisableMetrics` is set. `Snapshot` copies the numbers at that moment, so call it again for newer ones:

<!-- table: snapshot -->

| Field | Type | What it does |
|---|---|---|
| `RequestsTotal` | `uint64` | The number of requests handled. |
| `ErrorsTotal` | `uint64` | The number of requests that answered 5xx. |
| `ActiveConns` | `int64` | The number of open connections. |
| `EngineSwitches` | `uint64` | How many times the `Adaptive` engine has switched. |
| `LatencyBuckets` | `[]uint64` | The request count in each latency bucket. |
| `BucketBounds` | `[]float64` | The upper bound of each bucket, in seconds. |
| `EngineMetrics` | `EngineMetrics` | The counters of the engine itself. |
| `CPUUtilization` | `float64` | The CPU use of the system from 0 to 1, or -1 when it cannot be sampled. |
<!-- end table -->

## Request logs

The `logger` middleware writes one entry for each request, and `requestid` gives each request an ID that the entry can carry:

```go file=observability/observability.go region=logs
```

An entry has the `method`, `path`, `status`, `latency`, `bytes` and `client_ip` of the request, and the header values it redacts. The `authorization`, `cookie`, `set-cookie` and `x-api-key` headers are logged as `[REDACTED]`. Everything else is opt-in:

<!-- table: logger -->

| Field | Type | What it does |
|---|---|---|
| `Output` | `*slog.Logger` | The `*slog.Logger` that receives the entries. `slog.Default()` when it is nil. |
| `Level` | function | Maps a status code to a level. The default is Error for 5xx, Warn for 4xx and Info for the rest. |
| `Fields` | function | Adds attributes to an entry, after the handler has run. |
| `Done` | function | Called after each entry, even when its level is disabled. |
| `Skip` | function | Leaves out the requests it returns true for. |
| `SkipPaths` | `[]string` | Leaves out these paths, matched exactly. |
| `LogHost` | `bool` | Adds `host`. |
| `LogUserAgent` | `bool` | Adds `user_agent`. |
| `LogReferer` | `bool` | Adds `referer`. |
| `LogRoute` | `bool` | Adds `route`, the pattern that matched. |
| `LogPID` | `bool` | Adds `pid`. |
| `LogQueryParams` | `bool` | Adds `query`, the raw query string. |
| `LogFormValues` | `bool` | Adds `form`, the fields of a URL-encoded form. |
| `LogCookies` | `bool` | Adds `cookies`, the names without the values. |
| `LogBytesIn` | `bool` | Adds `bytes_in`, the `Content-Length` of the request. |
| `LogScheme` | `bool` | Adds `scheme`. |
| `LogResponseHeaders` | `[]string` | Adds the response headers you name, as `resp_header.<name>`. |
| `LogContextKeys` | `[]string` | Adds the values you stored on the context, as `ctx.<key>`. |
| `CaptureRequestBody` | `bool` | Adds `request_body`, cut at `MaxCaptureBytes`. |
| `CaptureResponseBody` | `bool` | Adds `response_body`, cut at `MaxCaptureBytes`. |
| `MaxCaptureBytes` | `int` | The most bytes of a body that is logged, 4096 by default. |
| `SensitiveHeaders` | `[]string` | Headers whose values are replaced with `[REDACTED]`. When nil, `authorization`, `cookie`, `set-cookie` and `x-api-key`. An empty slice turns redaction off. |
| `SensitiveFormFields` | `[]string` | Form fields whose values are replaced with `[REDACTED]`. When nil, none are. |
| `TimeZone` | `*time.Location` | The zone of the timestamps. |
| `TimeFormat` | `string` | The layout of the timestamps of `FastHandler`. |
| `DisableColors` | `bool` | Turns off the colours of `FastHandler`. |
<!-- end table -->

## Request IDs

`requestid` reads the ID from the `x-request-id` header and keeps it. A request without one gets a new UUID. The ID is sent back in the response header, and `requestid.FromContext` returns it to a handler. Set `DisableTrustProxy` when clients are not trusted, so that every request gets an ID of the server's own:

<!-- table: requestid -->

| Field | Type | What it does |
|---|---|---|
| `Generator` | function | Makes a new ID. A UUID version 4 by default. |
| `Header` | `string` | The header that carries the ID, `x-request-id` by default. |
| `DisableTrustProxy` | `bool` | Ignores an ID the client sends and always makes a new one. |
| `EnableStdContext` | `bool` | Also stores the ID in the `context.Context`, for code that has only that. |
| `Skip` | function | Leaves out the requests it returns true for. |
| `SkipPaths` | `[]string` | Leaves out these paths, matched exactly. |
<!-- end table -->

## Prometheus

`metrics` serves a Prometheus endpoint from the same server:

```go file=observability/observability.go region=prometheus
```

It records `celeris_requests_total`, `celeris_request_duration_seconds`, `celeris_response_size_bytes` and `celeris_active_requests`. The first three carry the `method`, the `path` as the route pattern, and the `status`.

<!-- table: metrics -->

| Field | Type | What it does |
|---|---|---|
| `Path` | `string` | Where the endpoint is served, `/metrics` by default. |
| `Namespace` | `string` | The prefix of the metric names, `celeris` by default. |
| `Subsystem` | `string` | A second prefix. None by default. |
| `Buckets` | `[]float64` | The bounds of the latency histogram. |
| `SizeBuckets` | `[]float64` | The bounds of the size histograms. |
| `Registry` | `*prometheus.Registry` | The Prometheus registry to use. A new one with the Go runtime and process collectors when it is nil. |
| `ConstLabels` | `map[string]string` | Labels added to every metric. |
| `LabelFuncs` | function | Extra labels, each computed from the request after the handler has run. |
| `IgnoreStatusCodes` | `[]int` | Status codes that are not recorded. |
| `AuthFunc` | function | Decides who may read the endpoint. Without it everyone can. |
| `Skip` | function | Leaves out the requests it returns true for. |
| `SkipPaths` | `[]string` | Leaves out these paths, matched exactly. The endpoint itself is never recorded. |
<!-- end table -->

## OpenTelemetry

`otel` starts a span for each request, named `METHOD /route`. It reads the trace of the caller only when you give it a propagator, as here:

```go file=observability/observability.go region=otel
```

A span carries `http.request.method`, `http.route`, `url.path` and `http.response.status_code`. The client address is not recorded unless `CollectClientIP` is set.

<!-- table: otel -->

| Field | Type | What it does |
|---|---|---|
| `TracerProvider` | `trace.TracerProvider` | The tracer provider. The global one by default. |
| `MeterProvider` | `metric.MeterProvider` | The meter provider. The global one by default. |
| `Propagators` | `propagation.TextMapPropagator` | Reads the trace of the caller from the request. The global propagator by default. |
| `SpanNameFormatter` | function | Replaces the span name, `METHOD /route` by default. |
| `CustomAttributes` | function | Adds attributes to each span. |
| `CustomMetricAttributes` | function | Adds attributes to each metric. |
| `CollectClientIP` | `bool` | Records `client.address` on the span. Off by default. |
| `CollectUserAgent` | `*bool` | Records `user_agent.original` on the span. On by default. |
| `ServerPort` | `int` | Adds `server.port` when it is above 0. |
| `MetricServerAddress` | `bool` | Adds `server.address` to the metrics. Off by default, because each different `Host` makes a new series. |
| `DisableMetrics` | `bool` | Records spans only. |
| `Skip` | function | Leaves out the requests it returns true for. |
| `SkipPaths` | `[]string` | Leaves out these paths, matched exactly. |
| `Filter` | function | Records only the requests it returns true for. |
<!-- end table -->

## Profiling and debug endpoints

[`middleware/debug`](https://pkg.go.dev/github.com/goceleris/celeris/middleware/debug) serves JSON about the running server, and [`middleware/pprof`](https://pkg.go.dev/github.com/goceleris/celeris/middleware/pprof) serves the Go profiles. Both answer only a peer on the machine itself, unless your `AuthFunc` says otherwise:

```go file=observability/observability.go region=profiling
```

`debug` answers under `/debug/celeris` with `/status`, `/metrics`, `/config`, `/routes`, `/memory`, `/build` and `/runtime`. The `/config` endpoint returns the Go runtime facts, and not the configuration of your application.

<!-- table: debug -->

| Field | Type | What it does |
|---|---|---|
| `Prefix` | `string` | The URL prefix of the endpoints. `/debug/celeris` by default. |
| `AuthFunc` | function | Decides who may read the endpoints. Only a loopback peer by default. |
| `Server` | `*celeris.Server` | The server whose routes `/routes` lists. Without it `/routes` returns an empty list. |
| `Collector` | `*observe.Collector` | The collector that `/metrics` reads. Without it `/metrics` returns 501. |
| `Endpoints` | `map[string]bool` | Turns single endpoints on or off by name. All are on when it is nil. |
| `MemStatsTTL` | `time.Duration` | How long `/memory` keeps its result. One second by default. |
| `Skip` | function | Leaves out the requests it returns true for. |
| `SkipPaths` | `[]string` | Leaves out these paths, matched exactly. |
<!-- end table -->

The peer is the raw TCP address, and never `X-Forwarded-For`. Behind a proxy on the same host, every client is that peer, so set an `AuthFunc` of your own, such as a check of a secret header.

A profile of `pprof` runs for `?seconds=N`, 30 by default, and has no upper limit. On a native engine the handler holds the worker that reads the connection, and every other request on that worker waits. Mount it as an async route, as above, so that it does not.

<!-- table: pprof -->

| Field | Type | What it does |
|---|---|---|
| `Prefix` | `string` | The URL prefix of the endpoints. `/debug/pprof` by default. |
| `AuthFunc` | function | Decides who may read the endpoints. Only a loopback peer by default. |
| `Skip` | function | Leaves out the requests it returns true for. |
| `SkipPaths` | `[]string` | Leaves out these paths, matched exactly. |
<!-- end table -->
