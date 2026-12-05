---
title: PostgreSQL
description: Query PostgreSQL through a connection pool or database/sql, with transactions and COPY.
group: Data & Integration
order: 3
---

`driver/postgres` is Celeris's PostgreSQL driver. It is in beta: its API is stable, and fixes to how it behaves may arrive in minor releases.

## Querying

```go file=postgres/postgres.go region=query
```

Import `github.com/goceleris/celeris/driver/postgres`. A server error is a `*postgres.PGError`, whose `Code` is the SQLSTATE. A context deadline ends a statement that runs too long.

`QueryRow` reads one row, and `Scan` returns `sql.ErrNoRows` when there is none:

```go file=postgres/postgres.go region=row
```

The options of `Open`:

<!-- table: options -->

| Function | What it does |
|---|---|
| `WithMaxOpen(n int) Option` | Limits the open connections. |
| `WithMaxIdlePerWorker(n int) Option` | Limits the idle connections each worker keeps. |
| `WithMaxLifetime(d time.Duration) Option` | Replaces a connection after this long. |
| `WithMaxIdleTime(d time.Duration) Option` | Closes a connection idle for this long. |
| `WithHealthCheck(d time.Duration) Option` | Sets how often idle connections are checked. |
| `WithStatementCacheSize(n int) Option` | Sets how many prepared statements a connection keeps. |
| `WithMaxResultBytes(n int) Option` | Limits the size of one result. |
| `WithApplication(name string) Option` | Sets the `application_name` the server sees. |
| `WithEngine(sp ServerProvider) Option` | Ties the pool to a Celeris server. |
<!-- end table -->

There is no TLS: `sslmode=require` is refused. There is no `LISTEN`, `NOTIFY` or pipeline mode.

## Transactions

```go file=postgres/postgres.go region=tx
```

`Commit` and `Rollback` end the transaction whatever they return. A later call on it returns `postgres.ErrTxDone`. Run `BEGIN` through `BeginTx`: sent with `ExecContext`, it returns `postgres.ErrTxLeftOpen`.

> An error from a write does not prove that the write was not applied, `Commit` included. Check the state before you repeat a statement that must run once.

## database/sql

```go file=postgres/postgres.go region=sql
```

Libraries that take a `*sql.DB` work with it.

## COPY

`CopyFrom` loads many rows at once, and `CopyTo` streams them out:

```go file=postgres/postgres.go region=copy
```

## From a handler

A query waits for the network, so mark its route `UsesDriver`. `WithEngine` ties the pool to the server. Open such a pool after you register the routes:

```go file=postgres/postgres.go region=server
```

[PostgreSQL types](/docs/postgres-types) says how each column type scans.
