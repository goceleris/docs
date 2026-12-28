# Plan for the rewrite

5 December 2026. Branch `docs/v1.6-rewrite`, checked against celeris `main` 6fa62244.

## The site

37 pages. All 28 live pages keep their URLs. Nine are added: known limits, three database type pages and CPU pinning from the open drafts, plus an upgrade guide and one page each for the Redis, PostgreSQL and memcached drivers. The results page belongs to the benchmark work and is not counted.

Targets are words outside code, as ceilings. The bar runs 200 to 1,300 for guides and 600 to 5,600 for references. "Now" is the audit's count on `main` or in the draft.

### Getting Started

| Page | For whom and what | Action | Now | Target |
|---|---|---|---:|---:|
| introduction | Someone deciding: what Celeris is, where it runs, what is beta | Rewrite | 1,314 | 400 |
| getting-started | A first server | Done, pilot | 1,808 | 400 |
| core-concepts | After the first server: server, context, handler chain, how long values live | Rewrite | 3,040 | 900 |
| upgrading | A v1.5.x user: what stops compiling, what behaves differently | New | | 1,500 |

### Routing and handlers

| Page | For whom and what | Action | Now | Target |
|---|---|---|---:|---:|
| routing | Matching, parameters, groups, URLs, dispatch | Done, pilot | 2,832 | 1,100 |
| request-handling | Reading the query, headers, cookies, body and client address | Rewrite | 2,213 | 1,500 |
| binding-and-validation | Filling structs from a request and validating them | Rewrite, adds the undocumented `Bind*`, tags and validator hook | 1,757 | 1,500 |
| responses | Writing each kind of response | Rewrite | 2,185 | 1,300 |
| error-handling | Returning errors and shaping what the client sees | Rewrite | 3,338 | 1,200 |
| static-files | Serving files safely | Rewrite | 3,542 | 1,500 |

### Middleware

| Page | For whom and what | Action | Now | Target |
|---|---|---|---:|---:|
| middleware | Using, ordering and writing middleware. The one list of all of them | Rewrite | 4,111 | 1,200 |
| middleware-security | Reference: CORS, CSRF, secure headers and the rest | Rewrite | 3,467 | 2,000 |
| middleware-auth | Reference: JWT, API key, basic auth, sessions | Rewrite | 4,478 | 2,500 |
| middleware-traffic | Reference: rate limit, breaker, overload, timeout, body limit | Rewrite | 5,866 | 2,500 |
| middleware-content | Reference: compress, ETag, cache, Swagger, protobuf | Rewrite | 5,644 | 2,500 |
| middleware-routing-helpers | Reference: rewrite, redirect, method override, proxy, health checks | Rewrite | 3,112 | 1,800 |

### Real-time

| Page | For whom and what | Action | Now | Target |
|---|---|---|---:|---:|
| streaming | Writing a response in pieces, and detaching | Rewrite | 3,347 | 1,200 |
| sse | Server-sent events | Rewrite | 4,090 | 1,800 |
| websocket | WebSocket server and hub. Keeps the anchor the README links | Rewrite | 4,557 | 2,200 |

### Data and integration

| Page | For whom and what | Action | Now | Target |
|---|---|---|---:|---:|
| data-stores | Choosing where sessions, cache, limits and CSRF tokens live, including the PostgreSQL and memcached stores | Rewrite, driver material moves out | 3,957 | 1,500 |
| redis | The Redis client, with Cluster and Sentinel | New, split from data-stores | | 2,000 |
| postgres | The PostgreSQL driver, `database/sql`, transactions, COPY | New, split from data-stores | | 2,000 |
| memcached | The memcached client | New, split from data-stores | | 800 |
| postgres-types | Reference: how each type reads and writes | From draft, still generated | 5,671 | as generated |
| redis-replies | Reference: how each reply reads | From draft, still generated | 2,565 | as generated |
| memcached-behavior | Reference: behaviour that surprises | From draft, still generated | 1,082 | as generated |
| net-http-interop | Using `net/http` handlers and middleware | Rewrite | 2,635 | 1,200 |

### Reference

| Page | For whom and what | Action | Now | Target |
|---|---|---|---:|---:|
| configuration | Every `Config` field, in generated tables | Rewrite | 4,639 | 2,500 |
| context-api-reference | Every `Context` method, signatures from source | Rewrite | 4,036 | 2,000 |
| engines | Which engine runs where, kernel floors, selection | Rewrite, takes what is useful from runtime notes | 4,547 | 2,000 |
| known-limits | What does not work or costs more | From draft | 1,717 | 1,000 |
| cpu-pinning | Where event loops run, for operators | From draft, measurements go | 4,561 | 900 |

### Operations

| Page | For whom and what | Action | Now | Target |
|---|---|---|---:|---:|
| deployment | Containers, TLS, kernel settings, probes | Rewrite | 4,532 | 1,300 |
| graceful-shutdown | Stopping and restarting without dropping requests | Rewrite | 5,980 | 1,000 |
| observability | Logs, metrics, traces. Keeps `#request-ids` | Rewrite | 4,594 | 2,000 |
| testing | Testing handlers and servers | Rewrite | 3,389 | 1,000 |
| performance | The few things to set under load | Rewrite, cut to what no other page owns | 4,710 | 1,000 |

The written pages come to about 51,000 words, against 103,720 on the live site.

## What goes

- FAQ, "Common pitfalls" and "See also" sections, and every recap.
- Release history in reference text. It moves to the upgrade guide.
- Source file citations and internal package names.
- Repetition. One page owns each subject: dispatch (routing), client address and proxies (routing helpers), resilience (traffic), probes (routing helpers).
- `runtime-notes` as a page. It is README text moved as it stood. Its facts go to engines, configuration and graceful shutdown.

## Redirects and anchors

No live URL changes. One redirect, in `public/_redirects`: `/docs/runtime-notes` to `/docs/engines`, because the pending celeris README links it. Keep these anchors: `observability#request-ids`, the WebSocket GC anchor, `routing#dispatch-mode-async-sync-usesdriver`, `routing#head-and-options-are-answered-for-you`.

## How a page is kept true

`bun run check:docs`, described in `examples/README.md`. CI runs it in the existing `build` job. The site build itself needs no Go.

- Code blocks are files that are compiled and tested on every engine.
- Option and method tables are generated. A new exported field or method with no row fails the check.
- Behaviour sentences are listed with the test or source line behind them. A sentence a known defect contradicts is marked and printed on every run.
- `examples/behaviour/pending_test.go` asserts what is expected to change. Moving the celeris pin turns the changed one red. This happened once during the pilot, with the client address fix.

What it does not do:

- It cannot find a behaviour sentence nobody listed. Review has to.
- It does not run what `STYLE.md` or this plan say.
- It cannot judge voice. The style gate catches only the listed marks.
- A listed test shows the cases it tries, not every case.
- The dispatch tests measure time (a 400 ms block, a 200 ms threshold) and could be flaky on a loaded runner.
- CI has not run, because nothing was pushed. The open risk is whether GitHub's Ubuntu runners allow io_uring. The tests fail, not skip, if an engine does not start.

To add before the batches that need it: Redis, PostgreSQL and memcached servers in CI for the driver pages, and an exemption from the history rule for the upgrade guide.

## Batches

Hours are agent working time, estimated from one data point: the method and both pilot pages took about 1.5 hours. Reference pages with outside services carry more than the pilot did, so treat the upper figure as likely there.

The audit estimated 15 to 25 agent days and 4 to 6 of your days for a full rewrite. That was before the method existed or any page had been timed. The figures here replace it, and they are still thin evidence: re-check them after batch 1.

| Batch | Pages | Waits for | Hours |
|---|---|---|---:|
| 1. Handlers | core-concepts, request-handling, binding-and-validation, responses, error-handling, static-files, context-api-reference (7) | Your answer on the voice. request-handling also waits for celeris #1528 | 4 to 6 |
| 2. Streams and tools | streaming, sse, websocket, net-http-interop, testing (5) | Nothing. websocket and known limits change if #1517 or #1520 land | 4 to 6 |
| 3. Data | data-stores, redis, postgres, memcached, three type pages (7) | The docs draft #120 rebased. celeris #1418, #1432, #1367, #1362 merged or ruled out | 6 to 10 |
| 4. Middleware | middleware, security, auth, traffic, content, routing helpers, observability (7) | #1524 (healthcheck, recovery, csrf), #1526 (compress), #1527 (protobuf), #1528 (forwarded headers) | 7 to 10 |
| 5. Running it | configuration, engines, cpu-pinning, deployment, graceful-shutdown, performance (6) | `MaxConns` (no pull request yet), #1525 (`PauseAccept` on Adaptive). Confirm with the coordinator that cpu-pinning and runtime notes are this work's: they came in the same draft as the results page | 4 to 7 |
| 6. Release | introduction, upgrading, known-limits (3) | Every library change merged and the release notes final | 3 to 4 |

35 pages, 28 to 43 hours. Your reading is the slower part: up to 51,000 words plus the introductions of the type pages, which at 200 words a minute is four to five hours before any rereading. One pull request per batch keeps each reading to about an hour.

Already merged: celeris #1523, the client address default. The pilot is checked against it.

Publishing: the pages describe celeris `main`. Until v1.6.0 is tagged, `go get ...@latest` installs v1.5.11, so merge the batches to one branch and publish it with the tag.
