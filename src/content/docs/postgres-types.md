---
title: PostgreSQL types
description: Which Go values each PostgreSQL column type reads into, and which you can pass as arguments.
group: Data & Integration
order: 6
---

Import `github.com/goceleris/celeris/driver/postgres`, whose [API reference](https://pkg.go.dev/github.com/goceleris/celeris/driver/postgres) lists every method. [PostgreSQL](/docs/postgres) shows how to connect, and what follows holds for `Pool` and `database/sql` unless it says otherwise.

## Reading columns

This function reads a `numeric` as its decimal text, a `timestamptz` as a `time.Time` and a column that can be NULL:

```go file=postgrestypes/types.go region=scan
```

A query with arguments, or a prepared statement, gets its results in PostgreSQL's binary form, and a query without them gets text. The two read the same except where noted.

Scanning into `any` gives one Go type per column type. The other destinations in the table work too:

<!-- table: columns -->

| Column type | `any` holds | Also scans into |
|---|---|---|
| `bool` | `bool` | `*bool` |
| `int2` | `int64` | `*int16`, `*int64`, `*int`, `*string` |
| `int4` | `int64` | `*int32`, `*int64`, `*int`, `*string` |
| `int8` | `int64` | `*int64`, `*int`, `*string` |
| `float4` | `float64` | `*float32`, `*float64` |
| `float8` | `float64` | `*float64` |
| `numeric`, `uuid` | `string` | `*string` |
| `text`, `varchar(n)` | `string` | `*string`, `*[]byte` |
| `char(n)`, `name`, `json`, an `enum` | `[]byte` | `*string`, `*[]byte` |
| `bytea` | `[]byte` | `*[]byte` |
| `date`, `timestamp`, `timestamptz` | `time.Time` | `*time.Time` |
<!-- end table -->

A `jsonb` column reads into a `string` as JSON text, and into `any` as the same text in a `[]byte`. A `char(n)` value keeps its padding spaces. Dates and timestamps come back in UTC, and BC dates and years past 2292 read correctly.

For a column that can be NULL, scan into the matching `sql.Null*` type, such as `sql.NullInt64` or `sql.NullString`. A NULL `bytea` leaves a `[]byte` nil. On `Pool`, a NULL in a plain destination such as `*int64` gives zero with no error, where `database/sql` returns an error.

A `numeric` scans into `*float64` through `database/sql` and is an error on `Pool`. On `Pool`, a `*[]byte` gets the bytes as the server sent them. For `int2`, `int4`, `int8`, `numeric`, `uuid`, `jsonb` and arrays on a query with arguments those are not text. Scan into a typed destination or a `string`, as `readOrder` does for `Total`.

## Arrays

<!-- table: arrays -->

The driver decodes these arrays: `int2[]`, `int4[]`, `int8[]`, `text[]`, `varchar[]`, `float8[]`, `bool[]`, `uuid[]` and `bytea[]`.

<!-- end table -->

On a query with arguments they read into `any` as `[]driver.Value`, a type from `database/sql/driver`. Each element has the Go type of its column type:

```go file=postgrestypes/types.go region=array
```

A query without arguments gives the PostgreSQL literal instead, such as `{1,NULL}`, as a `[]byte`. An array does not scan into a Go slice such as `[]string`.

## Types without a decoder

<!-- table: undecoded -->

The driver has no decoder for `time`, `timetz`, `interval`, `numeric[]`, `date[]`, `timestamptz[]`, `inet`, `cidr`, `macaddr`, `oid` and an array of an `enum`.

<!-- end table -->

Cast such a column to text in the query, and it reads into a `string`:

```go file=postgrestypes/types.go region=cast
```

Without the cast, a query with arguments does not give you the text. [Known limits](#known-limits) lists what each destination gets.

## Passing arguments

Pass a type that has no Go value, such as an array or an `inet`, as its PostgreSQL text in a `string`:

```go file=postgrestypes/types.go region=args
```

`nil` writes NULL to a column of any type, so pass `nil` or the value itself for a column that can be NULL. These Go values work for these column types:

<!-- table: arguments -->

| Go value | Column types |
|---|---|
| `bool` | `bool` |
| `int` | `int2`, `int4` |
| `int32` | `int4` |
| `int64` | `int8`, `numeric` |
| `float64` | `numeric`, `float8` |
| `string` | `numeric`, `text`, `char(n)`, `json`, `uuid`, `time`, `interval`, `int4[]`, `text[]`, `inet`, `cidr` |
| `float32` | `float4` |
| `[]byte` | `text`, `bytea`, `json`, `uuid` |
| `time.Time` | `date`, `timestamp`, `timestamptz` |
<!-- end table -->

An `int` also works for `int8`, and a `string` for `varchar` and `jsonb`.

## Known limits

Without a cast, a column without a decoder gives this on a query with arguments. Tracked in [celeris#1352](https://github.com/goceleris/celeris/issues/1352) and [celeris#1411](https://github.com/goceleris/celeris/issues/1411):

| Destination | `Pool` | `database/sql` |
|---|---|---|
| `*string` | an error that names the type | the raw binary bytes, with no error |
| `*[]byte` and `*any` | the raw binary bytes | the raw binary bytes |

An array of an `enum` gives the raw binary bytes in a `*string` on both, with no error. A query without arguments returns text for all of these.

On `Pool`, some arguments that `database/sql` converts are errors. Tracked in [celeris#1359](https://github.com/goceleris/celeris/issues/1359).

<!-- table: sql-only -->

`Pool` rejects these: `int16`, `uint8`, `uint32`, `uint64`, your own string types, your own integer types, any `driver.Valuer`, `sql.NullString`, `sql.NullInt64`, `sql.NullBool`, `sql.NullFloat64`, `sql.NullTime`, `sql.Null[T]`, pointers such as `*string` and `json.RawMessage`.

<!-- end table -->

- An array does not scan into a `string` on a query with arguments, nor into a `[]byte` through `database/sql`. Its type in `any` depends on the query. Tracked in [celeris#1351](https://github.com/goceleris/celeris/issues/1351).
- A two-dimensional array is an error on a query with arguments. Cast it to text. Tracked in [celeris#1350](https://github.com/goceleris/celeris/issues/1350).
- A Go slice such as `[]string` is not accepted as an array argument. Tracked in [celeris#1348](https://github.com/goceleris/celeris/issues/1348).
- A `time.Time` is rejected for a `time` column, and one before year 1 for `timestamptz`. Tracked in [celeris#1349](https://github.com/goceleris/celeris/issues/1349).
- A `[16]byte` is not accepted as a `uuid` argument. Tracked in [celeris#1361](https://github.com/goceleris/celeris/issues/1361).
- A `[]byte` is rejected as a `jsonb` argument. Pass a `string`. Tracked in [celeris#1347](https://github.com/goceleris/celeris/issues/1347).
