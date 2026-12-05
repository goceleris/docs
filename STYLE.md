# Documentation style

The bar is the documentation of Go, Django, Stripe, Tailwind CSS, PostgreSQL and SvelteKit.
**[S]** means `bun run check:docs` fails on a breach. **[R]** means a reviewer checks it.

## How a page opens

1. The title names the thing. The `description` is the lead: one sentence, 20 words at most, saying what the reader gets. [S] The body does not repeat it. [R]
2. Before the first code block or heading: two sentences and 50 words at most. [S] They state a fact the reader needs. They do not say what the page will cover. [R]
3. The first code block comes within 120 words. [S]

## Writing

4. Show the code, then say what it does or what the reader sees. Then stop. [R]
5. Present tense, active voice, "you" for the reader. [R]
6. A sentence has 28 words at most. A paragraph has four sentences and 70 words at most. [S]
7. Say each thing once. A fact another page owns gets a link. [R]
8. A guide follows one path. A reference has one section per task. [R]
9. Guides run 200 to 1,300 words, references 600 to 5,600. Shorter is fine. [R]
10. Headings name a thing or a task, in sentence case. Keep the anchors other pages link to. [R]

## Options, methods and cases

11. Options and methods go in a table: name, default if any, one line saying what it does. The line does not argue for the default. [R]
12. Those tables are generated from the celeris source. A hand-written table with a Field, Option or Default column fails. [S]
13. A table of cases (input and result) is written by hand, and a test reads its rows. [R]

## Code and claims

14. Go code and program output come from files under `examples/`. [S]
15. A sentence a reader would rely on ("X happens when Y") is listed in `examples/claims.json` with the test or source line that backs it. The script checks listed sentences. [S] The reviewer looks for unlisted ones. [R]
16. Do not write around a library defect. State the intended behaviour, mark the claim `contradicted_by` with the test that shows the defect, and report it. [R]

## Notes

17. One note per page at most [S], and only for lost data, a security hole or a crash. [R]

## What never appears

- Bold or italics for emphasis. [S]
- Dashes between clauses, semicolons, exclamation marks. [S]
- Parentheses beyond 6 per 1,000 words. [S]
- Source file paths, line numbers, issue or pull request numbers, internal package names. [S]
- History in reference text: "before v1.6", "previously". The upgrade guide is the place. [S]
- Hedges: might, typically, generally, usually, probably, perhaps. [S]
- Fillers and praise: simply, just, easily, note that, worth noting, under the hood, by design, powerful, seamless, robust. [S]
- Sections named FAQ, Common pitfalls, See also, Summary or Recap. [S]
- Slogans, rhetorical questions, "it is not X, it is Y", reasons nobody asked for. [R]

A guide may end with a list of up to four next pages, one line each. [R]

## Before and after

### Configuration

Before:

> Everything about a Celeris server is configured through one struct, `celeris.Config`, passed to `celeris.New`. Every field has a sensible default, so the zero `Config{}` is a valid, production-shaped server; set only what you need to change.
>
> (a code block that sets ten fields)
>
> The `Config` struct is defined in `celeris/config.go:71-233`. Defaults are filled in at `Start` by `celeris/resource/config.go:167` (`WithDefaults`) and validated by `celeris/resource/config.go:89` (`Validate`).

After:

> `celeris.New` takes one struct, `celeris.Config`. The zero value listens on `:8080` and serves HTTP/1.1 and h2c.
>
> ```go
> s := celeris.New(celeris.Config{
>     Addr:               ":8080",
>     ReadTimeout:        30 * time.Second,
>     MaxRequestBodySize: 16 << 20, // 16 MiB
> })
> ```
>
> `New` never fails. `Start` reports every invalid value at once.

### Graceful shutdown

Before:

> When an orchestrator sends your process a `SIGTERM` (a Kubernetes rolling update, a `systemctl restart`, a `docker stop`), you want two things: every request already in flight should finish, and — if you can manage it — the new process should start accepting on the same socket before the old one lets go, so no client ever sees a connection refused. Celeris gives you both.
>
> This page covers stopping cleanly (`StartWithContext` / `Shutdown`), the exact sequence Celeris runs during a drain, the `OnShutdown` hook for releasing your own resources, pausing the accept loop without a full shutdown, and inheriting the listening socket across a restart for true zero-downtime deploys.

After:

> Start the server with a context that a signal cancels:
>
> ```go
> ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
> defer stop()
>
> s := celeris.New(celeris.Config{Addr: ":8080", ShutdownTimeout: 15 * time.Second})
> s.OnShutdown(func(ctx context.Context) { db.Close() })
>
> if err := s.StartWithContext(ctx); err != nil {
>     log.Fatal(err)
> }
> ```
>
> On `SIGTERM` the server finishes the requests in flight, runs your `OnShutdown` hooks and returns. `ShutdownTimeout` is one deadline for both.
