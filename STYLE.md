# Documentation style

The bar is the documentation of Go, Django, Stripe, Tailwind CSS, PostgreSQL and SvelteKit.
**[S]** means `bun run check:docs` fails on a breach. **[R]** means a reviewer checks it.

## How a page opens

1. The title names the thing. The `description` is the lead: one sentence, 20 words at most, saying what the reader gets. [S] The body does not repeat it. [R]
2. Before the first code block or heading: two sentences and 50 words at most. [S] They state a fact the reader needs. They do not say what the page will cover. [R]
3. The first code block comes within 120 words. [S]

## Writing

4. Say what a block does before it, then show it, then say what the reader sees. Every code block has a sentence in front of it. [S]
5. Present tense, active voice, "you" for the reader. [R]
6. A sentence has 28 words at most, and a paragraph four sentences and 70 words. [S] These are ceilings, not targets. State a fact once, in as many words as it needs. [R]
7. Use the field's own terms: authentication, eviction, ejection, compare-and-swap. Do not paraphrase them. [R]
8. Say each thing once. A fact another page owns gets a link. [R]
9. A guide follows one path. A reference has one section per task. [R]
10. Guides run 200 to 1,300 words, references 600 to 5,600. A shorter page is fine only if nothing a newcomer needs is missing. [R]
11. Headings name a thing or a task, in sentence case. Keep the anchors other pages link to. [R]

## Members, options and cases

12. A table lists members by name. It holds no Go signatures. [S] Show a signature only in text or code that explains that call. [R]
13. Member and option tables are generated from the celeris source. A hand-written table with a Field, Option or Default column fails. [S]
14. The line beside a name adds a fact the name does not. "Closes the client" beside `Close` adds none. [R]
15. Members that differ only in the type they take share a row. Members a reader of the page does not need are left to the API reference, which the page links to once. [R]
16. A table of cases, input and result, is written by hand, and a test reads its rows. [R]
17. A driver or middleware page shows the import line once and links to the package on pkg.go.dev once. [S]

## Code and claims

18. Go code and program output come from files under `examples/`. [S]
19. A shown block declares what it uses or shows its enclosing function. Left-out code is shown as `// ...`. Errors from constructors are checked, and no `err` is shadowed. [R]
20. A sentence a reader would rely on ("X happens when Y") is listed in `examples/claims/` with the test or source line that backs it. The script checks listed sentences. [S] The reviewer looks for unlisted ones. [R]
21. A library defect is never written as behaviour, and a page is not written around it. A guide states the intended behaviour, with the claim marked `contradicted_by`. A limit that stays goes to the known limits of the page that lists behaviour, with its issue number. [R]

## Layout

22. A warning is for lost data, a security hole or a crash. A page has one at most, written as a blockquote and shown as a warning. [S count, R reason]
23. Shown code is 80 columns at most, so nothing scrolls on a desktop. [S] At 390 px a code block scrolls inside itself, tables stack, no table cell is clipped and the page never scrolls sideways. [S]

## What never appears

- Bold or italics for emphasis. [S]
- Dashes between clauses, semicolons, exclamation marks. [S]
- Parentheses beyond 6 per 1,000 words. [S]
- Source file paths, line numbers, internal package names, and issue numbers outside a list of known limits or the warning it belongs to. [S]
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
