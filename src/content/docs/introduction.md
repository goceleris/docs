---
title: Introduction
description: What Celeris is, where it runs, and how this documentation is organised.
group: Getting Started
order: 1
---

Celeris is an HTTP server for Go with its own router, middleware and I/O engines. This is a complete server:

```go file=getting-started/hello/main.go
```

## What it is

On Linux, Celeris reads and writes sockets itself, through io_uring or epoll, and `Adaptive` is the default engine. On every other platform it runs on `net/http`. The same handlers, router and middleware run on all of them. [Engines](/docs/engines) says what each engine does.

Celeris needs Go 1.27.4 or later. It serves cleartext HTTP/1.1 and HTTP/2, so a proxy in front of it terminates TLS, as [Deployment](/docs/deployment) shows.

## What is in the box

- A [router](/docs/routing) with parameters, catch-alls and groups.
- [Middleware](/docs/middleware) for authentication, rate limiting, compression, CORS, sessions and more.
- [WebSocket](/docs/websocket), [server-sent events](/docs/sse) and [streaming](/docs/streaming).
- Clients for [PostgreSQL](/docs/postgres), [Redis](/docs/redis) and [memcached](/docs/memcached) that can run on the server's event loops.

## What is in beta

Four packages are in beta, and each says so on its page: [PostgreSQL](/docs/postgres), [Redis](/docs/redis), [memcached](/docs/memcached) and [WebSocket](/docs/websocket).

## Where to start

[Getting started](/docs/getting-started) installs Celeris and runs a first server. [Core concepts](/docs/core-concepts) explains the context, the handler and the error model. [Routing](/docs/routing) covers paths, groups and dispatch.
