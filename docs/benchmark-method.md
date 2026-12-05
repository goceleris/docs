# Benchmark method

The full method behind the numbers on goceleris.dev. The short version is the
[methodology page](https://goceleris.dev/methodology). The code it describes is
named in each section, so it can be checked.

## What is measured

Probatorium (the harness) drives one server at a time with loadgen. A *cell* is
one (server configuration, workload) pair: warm-up, then a fixed measured window.

- **Requests per second at saturation.** The only figure ranked.
- **p99 at full load.** The median of the second half of the per-second p99
  series of the saturation pass, averaged over runs. Shown, never ranked.
- **Memory.** Resident memory of the server process; see "Memory" below.
- **In the result files only:** rated-pass p99 (an open-loop, paced pass with a
  known load-generator limit, loadgen issue 102), requests per second within a
  latency bound, CPU use, the file-descriptor high-water mark and the load
  generator's own CPU.

This is benchmarking, run weekly and on demand. Probatorium's separate
validation suite (nightly, plus a weekend soak) tests correctness and stability
and produces none of these numbers.

## Runs and averaging

(`src/lib/results/aggregate.ts`)

- A published version can hold several runs on different dates. Each figure is
  the arithmetic mean over every included run, with minimum, maximum, standard
  deviation and run count kept in the aggregated data (`/data/v/<version>/<arch>.json`).
- A missing measurement is never treated as zero.
- Runs shorter than 30 seconds are smoke tests and are left out. Every run,
  included or not, is recorded with the reason.
- Cell status: `ok`; `not_applicable` (the server cannot serve that route or
  protocol; no figure); `dnf` (crash, timeout or dial failure; no figure, but
  counted as a failure); `suspect` (completed over the error budget; the figure
  is kept and marked in the data).

## What a result set does not publish

(`src/lib/results/publish.ts`)

Two things are removed before anything is averaged, so they appear on no page, in
no count and in no aggregated download. The raw result files still hold them.

- **HTTP/2 and connection-churn cells measured with loadgen older than v1.4.14.**
  Its HTTP/2 and reconnecting clients were defective; v1.4.14 fixed them. The
  result files do not mark these cells as invalid (the churn cells carry
  `suspect`, the HTTP/2 cells carry nothing), so the rule is applied run by run
  from the loadgen version each run records. In the v1.5.8 sets this removes
  `get-json-h2`, `post-4k-h2` and `churn-close`, and with them the
  configurations that ran only HTTP/2.
- **`get-simple-128c`, when `get-simple` is in the same set.** Both drive `/`
  with 128 connections; it is one test under two names.

## How the comparison is made

(`src/lib/bench/rules.ts`, `src/lib/bench/model.ts`)

- On each workload Celeris is compared with the fastest other web framework:
  among Go frameworks, or among all frameworks in any language.
- A difference of 5% or less either way is level; more is ahead or behind.
- Libraries and standard libraries are shown and never counted.
- Every server is at its fastest tested configuration on that workload. For
  Celeris that is its fastest native engine; its `std` engine is left out.
- HTTP server, database clients and real-time are counted on separate cards and
  never added together. The database workloads measure the client library inside
  the server; the session workload is a Redis GET and SET with no cookie.
- Every published workload that has a rival is counted. A workload that no other
  framework in the comparison runs has nothing to be compared with: Celeris's
  figure is shown alone.
- Where both sides are held by the same limit, the row is counted and the figures
  say what they say, which is level. In v1.5.8 those are `post-4k` (the network
  link) on x86-64 and some WebSocket broadcast and SSE fan-out rows (the server's
  1 ms publish tick allows at most 1,000 messages per client per second).
  Probatorium's own ranking leaves the tick-paced rows and the single-connection
  row out; this site counts them.
- If the only Celeris result for a workload is `suspect`, the row is not counted.
  A `suspect` Celeris configuration is never preferred over a clean one. A rival
  is not discounted for being `suspect`. In v1.5.8 no row is affected by the
  first of these.

## Memory

A result set carries one of two kinds of memory figure, and the pages never mix
them.

- **Per workload.** Peak memory is the highest resident set size of the server process during the scenario's measured window, sampled once a second, including the rated runs that follow the saturation run; it is a per-scenario figure, not a high-water mark of the whole column.
- **Whole run** (the v1.5.8 sets). Each figure is the high-water mark of one
  server process over its whole run, which covers every workload it ran. Each
  server shows the configuration that ran the most workloads; servers ran
  different numbers of them, and the explorer lists how many.

A memory figure is the mean of the runs.

## Framework or library

A server is a web framework if its own project calls it one, on its own site or
README. Where the project's words do not settle it, it is counted as a
framework, which is the harder reading for Celeris: that covers the projects that
call themselves a router, a library of routing, building blocks or a server and
whose benchmark handler uses their own routing. Netty and gnet call themselves
networking frameworks, not web frameworks, and Bun.serve is the runtime's
server; the handlers measured on these are hand-written with no router, so they
are counted as libraries. The class is one per server, whatever the
configuration (`src/lib/results/kinds.ts`).

| Server | What it calls itself | Source | Counted as | Note |
|---|---|---|---|---|
| Actix Web | “a powerful, pragmatic, and extremely fast web framework for Rust” | https://github.com/actix/actix-web | framework |  |
| ASP.NET Core | “an open-source and cross-platform framework for building modern cloud-based internet-connected applications, such as web apps” | https://github.com/dotnet/aspnetcore | framework |  |
| Axum | “an HTTP routing and request-handling library” | https://github.com/tokio-rs/axum | framework | Ambiguous: calls itself a library, and is a routing layer applications are written in. |
| chi | “a lightweight, idiomatic and composable router for building Go HTTP services” | https://github.com/go-chi/chi | framework | Ambiguous: calls itself a router. |
| Drogon | “a C++17/20 based HTTP application framework” | https://github.com/drogonframework/drogon | framework |  |
| Echo | “High performance, extensible, minimalist Go web framework” | https://github.com/labstack/echo | framework |  |
| Elysia | “Ergonomic Framework for Humans” | https://elysiajs.com/ | framework |  |
| Express | “Fast, unopinionated, minimalist web framework for Node.js” | https://github.com/expressjs/express | framework |  |
| FastAPI | “a modern, fast (high-performance), web framework for building APIs with Python” | https://github.com/fastapi/fastapi | framework |  |
| Fastify | “a web framework highly focused on providing the best developer experience” | https://github.com/fastify/fastify | framework |  |
| Fiber | “an Express inspired web framework built on top of Fasthttp” | https://github.com/gofiber/fiber | framework |  |
| Gin | “a high-performance HTTP web framework written in Go” | https://github.com/gin-gonic/gin | framework |  |
| H2O | “an optimized HTTP server” | https://github.com/h2o/h2o | framework | Ambiguous: calls itself a server that can also be used as a library. The handler measured registers paths on it. |
| Hertz | “a high-usability, high-performance and high-extensibility Golang HTTP framework” | https://github.com/cloudwego/hertz | framework |  |
| Hono | “a small, simple, and ultrafast web framework built on Web Standards” | https://github.com/honojs/hono | framework |  |
| http.zig | “An HTTP/1.1 server for zig” | https://github.com/karlseguin/http.zig | framework | Ambiguous: calls itself a server, with its own router and middleware. |
| Iris | “a fast, batteries-included web framework for Go” | https://github.com/kataras/iris | framework |  |
| Lithium | “Easy to use C++17 HTTP Server” | https://github.com/matt-42/lithium | framework | Ambiguous: calls itself an HTTP server and a set of libraries; the repository is tagged webframework. The handler measured uses its router. |
| ntex | “Framework for composable network services.” | https://github.com/ntex-rs/ntex | framework | Ambiguous: the words are about network services. The handler measured uses its web module. |
| Starlette | “a lightweight ASGI framework/toolkit” | https://github.com/encode/starlette | framework |  |
| uWebSockets.js | “a standards-compliant web server written in 10,000 lines of C++” | https://github.com/uNetworking/uWebSockets.js | framework | Ambiguous: calls itself a web server. The handler measured uses its router. |
| Vert.x Web | “a set of building blocks for building web applications with Vert.x” | https://github.com/vert-x3/vertx-web | framework | Ambiguous: calls itself building blocks. |
| Bun.serve | “Use Bun.serve to start a high-performance HTTP server in Bun” | https://bun.com/docs/runtime/http/server | library | The runtime's built-in server. |
| fasthttp | “Fast HTTP package for Go” | https://github.com/valyala/fasthttp | library |  |
| gnet | “a high-performance, lightweight, non-blocking, event-driven networking framework written in pure Go” | https://github.com/panjf2000/gnet | library | A networking framework, not a web framework. The handler measured on it is hand-written, with no router. |
| gorilla/websocket | “a Go implementation of the WebSocket protocol” | https://github.com/gorilla/websocket | library |  |
| Hyper | “A protective and efficient HTTP library for all” | https://github.com/hyperium/hyper | library |  |
| nbio | “NON-BLOCKING IO” | https://github.com/lesismal/nbio | library |  |
| Netty | “an asynchronous event-driven network application framework” | https://netty.io/ | library | A networking framework, not a web framework. The handler measured on it is hand-written, with no router. |
| net/http | “Package http provides HTTP client and server implementations.” | https://pkg.go.dev/net/http | standard library |  |

## Reproducing

- Raw results: `results/<version>/` in this repository.
- Harness: https://github.com/goceleris/probatorium
- Load generator: https://github.com/goceleris/loadgen
- Site build: `bun run build` reads `results/` and derives every figure;
  `bun test` holds the counting rule to the published files.
