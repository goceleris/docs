---
title: Getting started
description: Install Celeris, serve your first request and read a path parameter.
group: Getting Started
order: 2
---

You need Go 1.27.4 or newer. The same code runs on Celeris's io_uring and epoll engines on Linux, and on `net/http` on macOS and Windows.

## Install

```sh file=getting-started/install.sh
```

## Serve a request

Save this as `main.go`:

```go file=getting-started/hello/main.go
```

A handler takes a `*celeris.Context` and returns an `error`. `c.String` writes a plain-text response. `Start` serves until the server stops.

Run it:

```sh
go run .
```

Call it from another terminal:

```text file=getting-started/hello/curl.txt
```

## Read a path parameter

Add a second route above `s.Start()`:

```go file=getting-started/app/main.go region=route
```

`:id` matches one segment of the path. An error made with `NewHTTPError` becomes the response, with that status and message. Restart the program and try both cases:

```text file=getting-started/app/curl.txt
```

## Stop cleanly

To stop without cutting off requests, give `StartWithContext` a context that a signal cancels. This is the whole program:

```go file=getting-started/app/main.go region=program
```

On Ctrl-C or `SIGTERM` the server finishes the requests in flight, closes its connections and returns.

## What you get

With only `Addr` set:

- The port serves HTTP/1.1 and HTTP/2 without TLS (h2c).
- The engine is `Adaptive` on Linux and `Std` elsewhere.
- A panic in a handler is answered with 500, and the server keeps serving.
- A request body over `MaxRequestBodySize` is refused before the handler runs.

These limits are on:

<!-- table: limits -->

| `Config` field | Type | Default | Bounds |
|---|---|---|---|
| `ReadHeaderTimeout` | `time.Duration` | `10s` | Reading the request line and headers. |
| `ReadTimeout` | `time.Duration` | `60s` | Reading the whole request. |
| `WriteTimeout` | `time.Duration` | `60s` | Writing the response. |
| `IdleTimeout` | `time.Duration` | `600s` | An idle keep-alive connection. |
| `MaxRequestBodySize` | `int64` | `4 MiB` | The request body. |
| `ShutdownTimeout` | `time.Duration` | `30s` | Finishing the requests in flight on shutdown. |
<!-- end table -->

[Configuration](/docs/configuration) covers every field of `Config`.

## Next

- [Routing](/docs/routing): patterns, groups and named routes.
- [Request handling](/docs/request-handling): the query, headers and body.
- [Middleware](/docs/middleware): logging, recovery, authentication and more.
- [Deployment](/docs/deployment): containers, Linux settings and probes.
