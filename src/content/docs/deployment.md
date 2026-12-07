---
title: Deployment
description: Run Celeris behind a TLS-terminating proxy, with probes, a clean stop and the settings a container needs.
group: Operations
order: 1
---

Celeris serves cleartext HTTP, so a proxy in front of it terminates TLS. This server answers the probes, fails readiness before it drains, and shows at `/whoami` what a handler sees:

```go file=deployment/deployment.go region=production
```

## The proxy

The server has no TLS settings and no method that starts TLS. The proxy talks HTTP/1.1 to it, or HTTP/2 if the proxy can speak h2c, and [Engines](/docs/engines#protocols) shows what each `Protocol` accepts. An nginx location speaks HTTP/1.1 to the server, and forwards the host and the client address:

```nginx
location / {
    proxy_pass http://127.0.0.1:8080;
    proxy_http_version 1.1;
    proxy_set_header Connection "";
    proxy_set_header Host $host;
    proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
}
```

Behind that location, the handler sees the host the client asked for.

`TrustedProxies` lists the networks of your proxies, such as the subnet of your load balancer. When the peer is inside one of them, the server reads `X-Forwarded-For` from right to left. It returns the first address outside them, so an address a client puts at the front is ignored. A network that holds more than your proxies lets other hosts in it set any client address.

Without `TrustedProxies`, `ClientIP` returns the address of the peer and ignores forwarding headers. [Client address and proxies](/docs/middleware-routing-helpers) has the rest. Set the idle timeout of the proxy below [`IdleTimeout`](/docs/configuration#idletimeout), so that the proxy closes an idle connection before the server does.

## Build an image

This Dockerfile builds the server of the example and runs it as an unprivileged user:

```dockerfile file=deployment/Dockerfile
```

Build it and run it, and the probe answers:

```text file=deployment/output.txt
```

## Run under systemd

On a host without containers, this unit starts the binary, restarts it when it fails, and lifts the locked-memory limit that `IOUring` needs:

```ini file=deployment/app.service
```

`TimeoutStopSec` is above the 5 seconds of `notice` and the 20 of `ShutdownTimeout` in the example, so that systemd waits for the drain.

## Probes

The [`healthcheck`](https://pkg.go.dev/github.com/goceleris/celeris/middleware/healthcheck) middleware answers `/livez`, `/readyz` and `/startupz`. A `ReadyChecker` that returns false makes `/readyz` answer 503. Kubernetes can use them like this:

```yaml
livenessProbe:
  httpGet: {path: /livez, port: 8080}
readinessProbe:
  httpGet: {path: /readyz, port: 8080}
```

[Health checks](/docs/middleware-routing-helpers) covers the options.

## Stopping

A load balancer keeps sending requests for a moment after the signal. The example above therefore fails `/readyz` first, keeps serving for `notice`, and only then stops accepting connections. After that a new connection is not answered, which is what [Graceful shutdown](/docs/graceful-shutdown) describes.

Give your orchestrator a grace period longer than `notice` plus `ShutdownTimeout`. Kubernetes waits `terminationGracePeriodSeconds`, 30 seconds by default, and `docker stop -t` waits 10 seconds by default.

## Containers

`Adaptive` is the default engine on Linux. In a container with Docker's default seccomp profile, `IOUring` does not start, and `Epoll` and `Adaptive` serve. A seccomp profile that allows io_uring, or `--security-opt seccomp=unconfined`, lets every engine serve.

A limit on locked memory that is too small stops `IOUring`, with an error that names `RLIMIT_MEMLOCK`, and `Adaptive` serves. `docker run --ulimit memlock=-1:-1` removes the limit, and so does `LimitMEMLOCK=infinity` under systemd.

In a container with a CPU limit, `GOMAXPROCS` is the limit, and `Workers` defaults to it. Set [`MemoryLimitBytes`](/docs/configuration#memorylimitbytes) below the memory limit of the container, so that the collector keeps the heap under it.
