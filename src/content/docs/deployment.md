---
title: Deployment
description: Run Celeris behind a TLS-terminating proxy, with probes, a clean stop and the settings a container needs.
group: Operations
order: 1
---

Celeris serves cleartext HTTP, so a proxy or load balancer in front of it terminates TLS. This server takes the client address from that proxy, answers the probes and stops when its context ends:

```go file=deployment/deployment.go region=production
```

## The proxy

The server has no TLS settings and no method that starts TLS. The proxy talks HTTP/1.1 or h2c to it, and [Engines](/docs/engines#protocols) shows what each `Protocol` accepts. A minimal nginx location forwards the host and appends the client address to `X-Forwarded-For`:

```nginx
location / {
    proxy_pass http://127.0.0.1:8080;
    proxy_set_header Host $host;
    proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
}
```

`TrustedProxies` lists the networks of your proxies. When the peer is inside one of them, the server reads `X-Forwarded-For` from right to left. It returns the first address outside them, so an address a client puts at the front is ignored. Trust only your own proxies, because a trusted peer can set any client address.

Without `TrustedProxies`, `ClientIP` returns the address of the peer and ignores forwarding headers. [Client address and proxies](/docs/middleware-routing-helpers) has the rest.

## Probes

The [`healthcheck`](https://pkg.go.dev/github.com/goceleris/celeris/middleware/healthcheck) middleware answers `/livez`, `/readyz` and `/startupz`. A `ReadyChecker` that returns false makes `/readyz` answer 503. Kubernetes can use them like this:

```yaml
livenessProbe:
  httpGet: {path: /livez, port: 8080}
readinessProbe:
  httpGet: {path: /readyz, port: 8080}
```

While the server drains, it does not answer a new connection, so the probes fail. [Health checks](/docs/middleware-routing-helpers) covers the options.

## Stopping

Cancel the context on `SIGTERM`, as `run` does in [Graceful shutdown](/docs/graceful-shutdown). Set the grace period of your orchestrator, `terminationGracePeriodSeconds` in Kubernetes or `docker stop -t`, above `ShutdownTimeout`, so that the drain can finish before the process is killed.

## Containers

In a container with Docker's default seccomp profile, `IOUring` does not start, and `Epoll` and `Adaptive` serve. Run the container with `--security-opt seccomp=unconfined`, or a profile that allows io_uring, and every engine serves.

A limit on locked memory that is too small stops `IOUring`, with an error that names `RLIMIT_MEMLOCK`, and `Adaptive` serves. `docker run --ulimit memlock=-1:-1` removes the limit, and so does `LimitMEMLOCK=infinity` under systemd.

In a container with a CPU limit, `GOMAXPROCS` is the limit, and `Workers` defaults to it. Set [`MemoryLimitBytes`](/docs/configuration#memorylimitbytes) below the memory limit of the container, so that the garbage collector works harder before the kernel kills the process.
