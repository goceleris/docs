---
title: Known limits in v1.6.0
description: What is still open in celeris v1.6.0 and what a change in the release costs, one line per item with its issue.
group: Reference
order: 5
---

This page lists what is still open in celeris v1.6.0, and what a change in the
release costs. It is the full list behind the short "Known limits" section of the
[README](https://github.com/goceleris/celeris#known-limits), and it matches the
"Known limits and costs" section of the
[v1.6.0 release notes](https://github.com/goceleris/celeris/releases/tag/v1.6.0).
Nothing here is a fix. Each item names its issue or pull request.

## Before you adopt

- **TLS.** celeris has no TLS configuration and no `StartTLS`. The native engines (io_uring, epoll and the `Adaptive` default on Linux) serve cleartext only. The `Std` engine serves HTTPS when you pass `StartWithListener` a TLS listener, over HTTP/1.1 and at the std engine's speed. Otherwise terminate TLS in a proxy in front of celeris ([Deployment and TLS](/docs/deployment), [#446](https://github.com/goceleris/celeris/issues/446)).
- **Platforms.** Linux is the production platform: io_uring needs kernel 5.19 or later, epoll 5.10 or later. macOS and Windows run the `Std` engine, for development and testing ([Engines](/docs/engines)).
- **Database clients.** The PostgreSQL, Redis and memcached clients are beta. The exported API stays under the compatibility check; behaviour fixes may land in minor releases and are listed in the release notes ([Stores and database drivers](/docs/data-stores)).

## Engines and timing

- **Idle CPU.** An idle server on the native engines (epoll, io_uring and adaptive) uses more CPU than the same server on `net/http` or the `Std` engine.
- **Simple GET on arm64.** On the arm64 benchmark host, whose CPUs differ in capacity, the median latency of a simple GET was 18 to 38 % higher than v1.5.11's on the epoll and adaptive configurations, at 0 to 3 % more throughput and, in four of the five, a lower p99. Measured; the cause is not isolated, and the loop plan for such hosts ([#1049](https://github.com/goceleris/celeris/pull/1049)) is the suspect.
- **WebSocket echo on arm64.** On the same host, WebSocket echo ran 13 to 17 % faster than v1.5.11 on all eight engines, with a p99 11 to 30 % higher. Measured; the cause is not isolated, and the same loop plan ([#1049](https://github.com/goceleris/celeris/pull/1049)) is the suspect.
- **The amd64 request path.** In paired runs on the amd64 benchmark host, simple GET (0.98 of v1.5.11), WebSocket echo (0.98), large-message WebSocket echo (0.99) and the native PostgreSQL read (0.98), each the median over the eight engine configurations, ran about 2 % below v1.5.11; this is measured, and no function in a profile of simple GET explains it.
- **io_uring deadline corner cases.** A few connection deadlines (a detached connection, an HTTP/2 connection) are still checked at the old period, so a timeout can fire up to about a second after it falls due, never later than in v1.5.11. A fix is planned for v1.6.1. [#1489](https://github.com/goceleris/celeris/issues/1489), [#1490](https://github.com/goceleris/celeris/issues/1490), [#1491](https://github.com/goceleris/celeris/issues/1491)
- **Light-load tail latency on the loop engines.** In two WebSocket echo measurements on arm64, the native loop engines' p99 at light load was higher than the `Std` engine's. On a cluster host, with 128 connections and 7-byte messages at the rated pass of a quarter of the cell's saturation rate, the median over five runs of the p99 was 1.80 to 2.03 times the std engine's (HTTP/1, measured at a fixed 60,000 requests a second) in all eight loop-engine columns, and single runs ranged from 1.69 to 2.15 ([#1318](https://github.com/goceleris/celeris/issues/1318)). In a container on a shared host, with async handlers, 64 connections, 64-byte frames, a 10 ms think time (about 6,000 messages a second) and 13 repetitions per cell, the median round-trip p99 was 492 us for epoll and 540 to 1,118 us for adaptive at default settings, against 202 to 315 us for std (about twice), at nearly the same goroutine scheduler latency (p99 115 to 197 us against 98 to 115 us) ([#1380](https://github.com/goceleris/celeris/issues/1380)). celeris's event-loop engines are tuned for throughput under load; where tail latency at light load matters more to you than peak throughput, use the Std engine. Neither is measured for HTTP: the latency passes of the HTTP rated cells in our published runs have a known load-generator limit (the rate pacing, see [loadgen#102](https://github.com/goceleris/loadgen/issues/102)), so they neither confirm nor refute these figures for HTTP. The cause is not known, and nothing is claimed beyond these runs.
- **`Config.Workers` below 2 is refused** at start on every engine, so `runtime.GOMAXPROCS(0)` fails on a one-CPU host; use `max(2, runtime.GOMAXPROCS(0))`. [#1379](https://github.com/goceleris/celeris/issues/1379)
- **A port passed in a listener can be taken during the hand-over.** `Listen` closes a supplied listener and every loop then re-binds the port with nothing holding it, so a `bind(0)` elsewhere in the process in that gap can take it and `Listen` returns `address already in use`. It was not seen after the background TCP check moved. [#1404](https://github.com/goceleris/celeris/issues/1404)
- **A failed epoll start is only partly covered by tests.** The listen-registration failure and the locking of the loop's first descriptor write have the same fix as the listen-socket failure, but no test of their own. [#1377](https://github.com/goceleris/celeris/issues/1377)
- **A 64 MiB HTTP/2 response on a busy host.** To x/net's `http2.Transport` it completes in about 0.1 s on a quiet machine on the native engines (v1.5.11 failed it), but while the host is busy with other work an occasional transfer takes seconds, up to about 2.2 s in the measurements. [#1423](https://github.com/goceleris/celeris/issues/1423), and the part of [#809](https://github.com/goceleris/celeris/issues/809) that is left.
- **An unread HTTP/2 response can now live longer.** `WriteTimeout` bounds a response that waits for the client's window, so a stream whose client never reads is reset after up to eight `WriteTimeout` windows where v1.5.11 closed it at `ReadTimeout`; set `WriteTimeout` lower if that is too long for your clients. [#1167](https://github.com/goceleris/celeris/pull/1167)
- **Stalls on big.LITTLE arm64 hosts.** On an arm64 host with CPUs of different capacity, loop engines have stalled for over a second under load (io_uring at 512 connections, 2 of 8 runs, in v1.5.11 as well); the cause is not settled. [#1036](https://github.com/goceleris/celeris/issues/1036)

## Middleware

- **`compress` and `Vary`.** An uncompressed response, where no encoding was negotiated, can lack `Accept-Encoding` in `Vary` when the handler set its own `Vary`; v1.5.11 does the same. [#1420](https://github.com/goceleris/celeris/issues/1420)

## Database clients (beta)

- **PostgreSQL reads on a native Pool, amd64.** In paired runs on the amd64 benchmark host, a native Pool read ran 1 to 4 % below v1.5.11 on the configurations that run handlers async (p99 5 to 14 % higher, most on io_uring) and 1 to 2 % below on sync handlers (p99 2 % higher). This is the price of ending a cancelled or timed-out query ([#1447](https://github.com/goceleris/celeris/pull/1447)); a cheaper form is planned for v1.6.1 ([#1501](https://github.com/goceleris/celeris/issues/1501)).
- **A statement cancelled at its deadline returns late.** On the direct path, a statement whose deadline passes before any row has arrived is cancelled, and the call still waits for the cancel to be answered and for the server to finish its reply (that second wait is bounded at 30 seconds) before it returns the context's error, so it returns when those waits end and not at its deadline. Since [#1482](https://github.com/goceleris/celeris/pull/1482) the rows read in that wait are no longer buffered; how late the call returns was not measured ([#1466](https://github.com/goceleris/celeris/issues/1466)).
- **A write error does not prove the write was not applied.** A reply that was delivered completely can be reported as a failure when the connection closes right after it (about one call in a thousand in a test that closes at that exact moment), so do not blindly retry `Exec`, `QueryRow` with `RETURNING` or `Commit` in PostgreSQL after a connection error. [#1470](https://github.com/goceleris/celeris/issues/1470)
- **The same for memcached** on the event-loop path: a `Set`, `Delete` or `Incr` that was executed can be reported as failed, so do not blindly retry `Incr` or `Decr`. [#1460](https://github.com/goceleris/celeris/issues/1460)
- **PostgreSQL does not deliver notifications.** `LISTEN` and `UNLISTEN` return `ErrDirectModeUnsupported` on direct connections; on the event-loop path the statement is accepted and notifications are discarded. [#1480](https://github.com/goceleris/celeris/issues/1480)
- **Behind a pooler without prepared-statement support,** named statements pile up on the shared server connections until the pooler recycles them; `auto_cache_statements=false` avoids it. [#1462](https://github.com/goceleris/celeris/issues/1462)
- **PostgreSQL on the event-loop path:** calls made right after the server closes or resets connections can fail several times in a row with `file descriptor not registered`, for a few milliseconds. [#1465](https://github.com/goceleris/celeris/issues/1465)
- **Redis `DoSlice`** on a RESP3 reply of `[member, score]` pairs from a command without `WITHSCORES` or `WITHVALUES` (`ZPOPMIN` and `ZPOPMAX` with a count, `ZMPOP`) returns an error that names `array`, where RESP2 gives a flat list: use `Do`. [#1353](https://github.com/goceleris/celeris/pull/1353)

The [Stores and database drivers](/docs/data-stores) page lists the other known limits of the beta clients, such as the pool's soft `MaxOpen`, `MaxIdleTime`, the cached-query error after `DEALLOCATE ALL`, `statement_cache_size=0`, the limits of `WithStreaming` and `CopyFrom` after a context error.
