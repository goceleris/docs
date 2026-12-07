---
title: Deployment and TLS
description: Run Celeris behind a TLS proxy, with probes, a clean stop, and the settings a container needs.
group: Operations
order: 1
---

Celeris serves cleartext HTTP, so a proxy or load balancer in front of it terminates TLS. This server takes the client address from that proxy, answers the probes and stops when its context ends:

```go file=deployment/deployment.go region=production
```

## TLS and the proxy

The server has no TLS settings and no method that starts TLS. The proxy talks HTTP/1.1 or h2c to it, and [Engines](/docs/engines#protocols) shows what each `Protocol` accepts.

`TrustedProxies` lists the networks of your proxies. A request from one of them gets its client address from `X-Forwarded-For`. Without it, `ClientIP` returns the address of the peer, and forwarding headers are ignored. [Client address and proxies](/docs/middleware-routing-helpers) has the rest.

## Probes

The [`healthcheck`](https://pkg.go.dev/github.com/goceleris/celeris/middleware/healthcheck) middleware answers `/livez`, `/readyz` and `/startupz`, and `ReadyChecker` decides the second. [Health checks](/docs/middleware-routing-helpers) covers the options.

## Stopping

Cancel the context on `SIGTERM`, and give your orchestrator a grace period longer than `ShutdownTimeout`. [Graceful shutdown](/docs/graceful-shutdown) has the sequence.

## Containers

In a container with Docker's default seccomp profile, `IOUring` does not start, and `Epoll` and `Adaptive` serve. With the profile unconfined, every engine serves.

A limit on locked memory that is too small stops `IOUring`, with an error that names `RLIMIT_MEMLOCK`, and `Adaptive` serves. Raise it with `ulimit -l unlimited`, or `LimitMEMLOCK=infinity` under systemd.

In a container with a CPU limit, `GOMAXPROCS` is the limit, and `Workers` defaults to it. Set [`MemoryLimitBytes`](/docs/configuration#memorylimitbytes) below the memory limit of the container, so that the garbage collector works harder before the kernel kills the process.
