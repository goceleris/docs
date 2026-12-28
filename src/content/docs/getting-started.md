---
title: Getting started
description: Install Celeris, serve your first request and read a path parameter.
group: Getting Started
order: 2
---

You need Go 1.27.4 or newer. The same code runs on Celeris's io_uring and epoll engines on Linux, and on `net/http` on macOS and Windows.

## Install

Create a module and add Celeris to it:

```sh file=getting-started/install.sh
```

## Serve a request

Save this as `main.go`:

```go file=getting-started/hello/main.go
```

A handler takes a `*celeris.Context` and returns an `error`. `c.String` writes a plain-text response.

Run it:

```sh
go run .
```

The server logs the engine and the address it is listening on, then waits.

Call it from another terminal:

```text file=getting-started/hello/curl.txt
```

## Read a path parameter

Stop the server with Ctrl-C and add a second route above `s.Start()`:

```go file=getting-started/app/main.go region=route
```

`:id` matches one segment of the path. An error made with `NewHTTPError` becomes the response, here status 400 and the message. Run the program again and try both:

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
- The [engine](/docs/engines) is `Adaptive` on Linux and `Std` elsewhere.
- A panic in a handler is answered with 500, and the server keeps serving.
- A request body over `MaxRequestBodySize` is refused before the handler runs.

The server also applies these limits:

<!-- table: limits -->

| `Config` field | Default | What it cuts off |
|---|---|---|
| `ReadHeaderTimeout` | `10s` | A client that is slow to send its headers. |
| `ReadTimeout` | `60s` | A request that takes this long to arrive. |
| `WriteTimeout` | `60s` | A response the client takes this long to accept. |
| `IdleTimeout` | `600s` | A keep-alive connection with no requests. |
| `MaxRequestBodySize` | `4 MiB` | Larger bodies are refused. |
| `ShutdownTimeout` | `30s` | How long shutdown waits for requests in flight. |
<!-- end table -->

[Configuration](/docs/configuration) covers every field of `Config`.

On Linux, mark a handler that blocks as [`Async`](/docs/routing#dispatch-mode-async-sync-usesdriver).

## Next

- [Routing](/docs/routing): patterns, groups and named routes.
- [Handling requests](/docs/request-handling): the query, headers and body.
- [Middleware](/docs/middleware): logging, recovery, authentication and more.
- [Deployment](/docs/deployment): containers, Linux settings and probes.
