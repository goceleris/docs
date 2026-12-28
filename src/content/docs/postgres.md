---
title: PostgreSQL
description: Query PostgreSQL through a connection pool or database/sql, with transactions and COPY.
group: Data & Integration
order: 3
---

This is Celeris's PostgreSQL driver.

`driver/postgres` {{beta}}

## A first program

Start a server on your machine:

```sh
docker run --rm -p 5432:5432 -e POSTGRES_PASSWORD=docs postgres:17
```

Create a module and add Celeris to it:

```sh
mkdir hello && cd hello
go mod init hello
go get github.com/goceleris/celeris@latest
```

Save this as `main.go`. It opens a pool and asks the server to add two numbers:

```go file=postgres/first/main.go region=program
```

`go run .` prints the sum:

```text file=postgres/first/output.txt
```

The address is a `postgres://` URL or a `key=value` string, as for `libpq`.

## Encryption and authentication

> There is no TLS. Queries and results cross the network in the clear, and so does the password under cleartext `password` authentication. Use a private network, or a proxy beside your program that adds TLS.

`sslmode` is `disable` unless you set it. `require` and the stricter modes are refused. `prefer` and `allow` connect without TLS.

Authentication methods are trust, cleartext password, MD5 and SCRAM-SHA-256 without channel binding.

## Pool or database/sql

`postgres.Open` returns the driver's own pool, which has COPY. Use `database/sql` when a library asks for a `*sql.DB`:

```go file=postgres/postgres.go region=sql
```

The options further down belong to `postgres.Open`. With `sql.Open`, settings go in the address.

## Pool methods

These are the methods of `postgres.Pool`. Their signatures are in the [API reference](https://pkg.go.dev/github.com/goceleris/celeris/driver/postgres).

<!-- table: pool -->

| Method | What it does |
|---|---|
| `QueryContext` | Runs a statement and returns its rows, which you must close. |
| `QueryRow` | Runs a statement that yields at most one row. It takes a context, and its error comes from `Scan`. |
| `ExecContext` | Runs a statement that returns no rows. `RowsAffected` counts what changed. |
| `BeginTx` | Starts a transaction on one connection. |
| `CopyFrom` | Loads rows into a table with COPY. |
| `CopyTo` | Streams the output of a `COPY ... TO STDOUT` statement. |
| `Ping` | A round trip to the server, for health checks. |
<!-- end table -->

A context deadline ends a statement that runs too long. A server error is a `*postgres.PGError`, and its `Code` is the SQLSTATE. `connect_timeout` in the address bounds a connect, 10 seconds unless set. `NOTIFY` works, and there is no `LISTEN` or pipeline mode.

## Reading rows

The examples from here use this table:

```sql file=postgres/schema.sql
```

`QueryContext` returns `*postgres.Rows`, which you loop over like a `*sql.Rows`:

```go file=postgres/postgres.go region=query
```

`QueryRow` reads one row, and `Scan` returns `sql.ErrNoRows` when there is none:

```go file=postgres/postgres.go region=row
```

A server error carries its code, such as the one for a duplicate key:

```go file=postgres/postgres.go region=unique
```

## Transactions

`BeginTx` gives a transaction one connection until you end it:

```go file=postgres/postgres.go region=tx
```

`Commit` and `Rollback` end the transaction whatever they return, and a later call returns `postgres.ErrTxDone`. A `BEGIN` sent with `ExecContext` returns `postgres.ErrTxLeftOpen`, because the next statement could run on another connection.

A write or a `Commit` that returns a connection error may have been applied. Before you repeat a statement that must run once, look for what it would have written.

A connection keeps its session state when it goes back to the pool: a `SET`, a temporary table or an advisory lock. Use `SET LOCAL` inside a transaction, which ends with it.

## COPY

`CopyFrom` loads rows in bulk, and `CopyTo` streams a table out:

```go file=postgres/postgres.go region=copy
```

If the context ends during `CopyFrom`, the rows may already be committed. Check the table before you load them again.

## Options

`Open` takes these options:

<!-- table: options -->

| Option | Default | What it does |
|---|---|---|
| `WithMaxOpen` | 4 × the I/O workers | Caps the connections to the server, which the pool never goes past: at the cap a call waits for one. |
| `WithMaxIdlePerWorker` | the cap ÷ workers, rounded up, and at least 2 | Caps the idle connections each I/O worker keeps ready. A worker is an event loop: one per CPU of the machine, or per loop of the server you give to `WithEngine`. A negative value sets no cap per worker, and the total cap still holds. |
| `WithMaxLifetime` | `30m` | Retires a connection that has reached this age. |
| `WithMaxIdleTime` | `5m` | Closes a connection unused for this long. The health check counts as a use, so set `WithHealthCheck` longer than this. |
| `WithHealthCheck` | `30s` | How often idle connections are checked in the background. 0 means the default, and a negative value turns the check off. |
| `WithStatementCacheSize` | `256` | Prepared statements kept on each connection. 0 means 256, and does not turn the cache off. `auto_cache_statements=false` in the address does. |
| `WithMaxResultBytes` | 64 MiB | Fails a larger result with `ErrResultTooBig`. Check `rows.Err`. |
| `WithApplication` | none | The `application_name` shown in `pg_stat_activity`. |
| `WithEngine` | none | Runs the pool for a Celeris server. |
<!-- end table -->

## At the server's connection limit

The pool opens connections as calls need them, up to `WithMaxOpen`, and a call at that cap waits for one to come back, under its context. When PostgreSQL refuses a new connection for too many clients, SQLSTATE `53300`, a call waits the same way while the pool holds or is opening a connection. With nothing open, the server's error is returned.

While calls wait there, the pool asks the server again after 100 ms, then at intervals that double up to 2 s. Each refusal is a line in the server's log. A negative `WithMaxOpen` sets no cap, and the pool then returns the refusal instead of waiting, so give a cap at or under the server's limit.

PgBouncer refuses a client over its own limit with a different error, which the pool returns. Keep `WithMaxOpen` within PgBouncer's client limits. A call still waiting when the pool is closed gets `ErrPoolClosed` and opens no connection.

## From a handler

A query waits for the network. `UsesDriver` marks the route so that its handler runs off the [event loop](/docs/routing#dispatch-mode-async-sync-usesdriver), where it may wait. `WithEngine` ties the pool to the server's loops. Open it after you register the routes: it reads their settings once, as it opens.

```go file=postgres/postgres.go region=server
```

`GET /users/2` answers `{"name":"grace"}`. [PostgreSQL types](/docs/postgres-types) says how each column type scans.
