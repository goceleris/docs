---
title: PostgreSQL
description: Query PostgreSQL through a connection pool or database/sql, with transactions and COPY.
group: Data & Integration
order: 3
---

`driver/postgres` is Celeris's PostgreSQL driver, in beta. Its API is stable, and a minor release may fix how a call behaves.

## A first program

Start a server on your machine:

```sh
docker run --rm -p 5432:5432 -e POSTGRES_PASSWORD=docs postgres:17
```

Save this as `main.go` in a module that requires Celeris:

```go file=postgres/first/main.go region=program
```

Run it:

```text file=postgres/first/output.txt
```

The address is a `postgres://` URL or a `key=value` string, as for `libpq`.

## Limits

- There is no TLS. Data and passwords cross the network unprotected, so connect over a private network or through a local proxy.
- `sslmode` is `disable` unless you set it. `require` is refused, and `prefer` connects without TLS.
- Sign-in is by trust, password, MD5 or SCRAM-SHA-256.
- There is no `LISTEN`, `NOTIFY` or pipeline mode.

## Pool or database/sql

Use `postgres.Open` and its pool in your own code. Use `database/sql` when a library asks for a `*sql.DB`:

```go file=postgres/postgres.go region=sql
```

## Pool methods

<!-- table: pool -->

| Method of `postgres.Pool` | What it does |
|---|---|
| `QueryContext(ctx context.Context, query string, args ...any) (*Rows, error)` | Runs a statement and returns its rows. |
| `QueryRow(ctx context.Context, query string, args ...any) *Row` | Runs a statement that returns one row. |
| `ExecContext(ctx context.Context, query string, args ...any) (res Result, err error)` | Runs a statement and returns what it changed. |
| `BeginTx(ctx context.Context, opts *sql.TxOptions) (*Tx, error)` | Starts a transaction. |
| `CopyFrom(ctx context.Context, tableName string, columns []string, src CopyFromSource) (int64, error)` | Loads rows with COPY. |
| `CopyTo(ctx context.Context, query string, dest func(row []byte) error) error` | Streams the output of a COPY statement. |
| `Ping(ctx context.Context) error` | Checks that the server answers. |
| `Stats() PoolStats` | Returns the state of the pool. |
| `IdleConnWorkers() []int` | Returns the worker of each idle connection. |
| `Close() error` | Closes the pool. |
<!-- end table -->

A context deadline ends a statement that runs too long. A server error is a `*postgres.PGError`, and its `Code` is the SQLSTATE.

## Reading rows

```go file=postgres/postgres.go region=query
```

`QueryRow` reads one row, and `Scan` returns `sql.ErrNoRows` when there is none:

```go file=postgres/postgres.go region=row
```

[PostgreSQL types](/docs/postgres-types) says how each column type scans.

## Transactions

```go file=postgres/postgres.go region=tx
```

`Commit` and `Rollback` end the transaction whatever they return. A later call changes nothing and returns `postgres.ErrTxDone`. Start one with `BeginTx`: a `BEGIN` sent with `ExecContext` returns `postgres.ErrTxLeftOpen`.

> An error from a write or a `Commit` does not prove that nothing was applied. Before you repeat a statement that must run once, look for what it would have written.

## COPY

COPY loads and exports many rows at once:

```go file=postgres/postgres.go region=copy
```

## Options

`Open` takes any of these:

<!-- table: options -->

| Option | Default | What it does |
|---|---|---|
| `WithMaxOpen(n int) Option` | 4 per CPU | Limits the open connections. |
| `WithMaxIdlePerWorker(n int) Option` | a share of the open limit | Limits the idle connections kept for each CPU. |
| `WithMaxLifetime(d time.Duration) Option` | `30m` | Replaces a connection after this long. |
| `WithMaxIdleTime(d time.Duration) Option` | `5m` | Closes a connection idle for this long. |
| `WithHealthCheck(d time.Duration) Option` | `30s` | Sets how often idle connections are checked. |
| `WithStatementCacheSize(n int) Option` | `256` | Sets how many prepared statements a connection keeps. |
| `WithMaxResultBytes(n int) Option` | 64 MiB | Limits the size of one result. |
| `WithApplication(name string) Option` | none | Sets the `application_name` the server sees. |
| `WithEngine(sp ServerProvider) Option` | none | Ties the pool to a Celeris server. |
<!-- end table -->

## From a handler

A query waits for the network, so mark its route `UsesDriver`. `WithEngine` ties the pool to the server. Open it after you register the routes, because the pool looks at them when it opens:

```go file=postgres/postgres.go region=server
```
