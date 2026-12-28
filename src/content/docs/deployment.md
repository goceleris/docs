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

The server has no TLS settings and no method that starts TLS. Terminate TLS in the proxy or the load balancer, and the server sees cleartext. The proxy talks HTTP/1.1 to it, or HTTP/2 if the proxy can speak h2c, and [Engines](/docs/engines#protocols) shows what each `Protocol` accepts.

This nginx configuration keeps connections to the server open, and forwards the host and the client address:

```nginx
upstream app {
    server 127.0.0.1:8080;
    keepalive 16;
    keepalive_timeout 60s;
}

server {
    listen 80;

    location / {
        proxy_pass http://app;
        proxy_http_version 1.1;
        proxy_set_header Connection "";
        proxy_set_header Host $host;
        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
    }
}
```

Behind it, the handler sees the host the client asked for. Keep the `keepalive_timeout` of the upstream below [`IdleTimeout`](/docs/configuration#idletimeout), which is 600 seconds by default, so that nginx closes an idle connection before the server does.

`TrustedProxies` lists the networks of your proxies. For nginx on the same host that is `127.0.0.0/8`, and for a load balancer it is its subnet. When the peer is inside one of them, the server reads `X-Forwarded-For` from right to left. It returns the first address outside them, so an address a client puts at the front is ignored.

A network that holds more than your proxies lets other hosts in it set any client address. Without `TrustedProxies`, `ClientIP` returns the address of the peer and ignores forwarding headers. [Client address and proxies](/docs/middleware-routing-helpers#client-address-and-proxies) has the rest.

## Probes

The [`healthcheck`](https://pkg.go.dev/github.com/goceleris/celeris/middleware/healthcheck) middleware answers `/livez`, `/readyz` and `/startupz`. A `ReadyChecker` that returns false makes `/readyz` answer 503. Kubernetes can poll them like this:

```yaml
livenessProbe:
  httpGet: {path: /livez, port: 8080}
readinessProbe:
  httpGet: {path: /readyz, port: 8080}
  periodSeconds: 2
```

[Health checks](/docs/middleware-routing-helpers#health-checks) covers the options.

## Stopping

A load balancer keeps sending requests for a moment after the signal. The example above therefore fails `/readyz` first, keeps serving for `notice`, and only then stops accepting connections. After that a new connection is not answered, which is what [Graceful shutdown](/docs/graceful-shutdown) describes.

Whatever polls `/readyz` must see the 503 before the drain begins, so `notice` has to be longer than its polling period times the failures it tolerates. The probe above polls every 2 seconds.

Give your orchestrator a grace period longer than `notice` plus `ShutdownTimeout`, which is 25 seconds in the example. Kubernetes waits `terminationGracePeriodSeconds`, 30 seconds by default, and `docker stop -t` waits 10 seconds by default, so run `docker stop -t 30`.

## Build an image

This `main.go`, in `cmd/server`, takes its settings from environment variables, and `production` gets them as arguments. `NOTICE` defaults to 5 seconds:

```go file=deployment/cmd/server/main.go region=main
```

This Dockerfile builds that server and runs it as an unprivileged user:

```dockerfile file=deployment/Dockerfile
```

Build it and run it:

```sh
docker build -t app .
docker run -p 8080:8080 -e TRUSTED_PROXIES=10.0.1.0/24 app
```

The probe then answers:

```text file=deployment/output.txt
```

## Containers

The default engine, `Adaptive`, needs no change in a container. With Docker's default seccomp profile `IOUring` does not start, and `Epoll` and `Adaptive` serve. A seccomp profile that allows io_uring, or `--security-opt seccomp=unconfined`, lets every engine serve.

`IOUring` needs 12 MiB of locked memory for each loop. With a lower limit it starts fewer loops and logs a warning, so the usual 8 MiB of a container gives one loop. The kernel can also refuse the start, with an error that names `RLIMIT_MEMLOCK`. With its default settings, `Adaptive` serves in either case.

`docker run --ulimit memlock=-1:-1` removes the limit, and so does `LimitMEMLOCK=infinity` under systemd.

In a container with a CPU limit, `GOMAXPROCS` is the limit, and `Workers` defaults to it. Set [`MemoryLimitBytes`](/docs/configuration#memorylimitbytes) below the memory limit of the container, so that the collector keeps the heap under it.

## Run under systemd

On a host without containers, this unit starts the binary, restarts it when it fails, and lifts the locked-memory limit that `IOUring` needs:

```ini file=deployment/app.service
```

Enable it with `sudo systemctl enable --now app`. `TimeoutStopSec` is above the 5 seconds of `notice` and the 20 of `ShutdownTimeout`, so that systemd waits for the drain.
