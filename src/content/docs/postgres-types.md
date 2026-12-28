---
title: PostgreSQL types
description: Which Go values each PostgreSQL column type reads into, and which you can pass as arguments.
group: Data & Integration
order: 6
---

A column reads into `any` as the same Go type through `Pool` and through `database/sql`. The package is [`github.com/goceleris/celeris/driver/postgres`](https://pkg.go.dev/github.com/goceleris/celeris/driver/postgres), and [PostgreSQL](/docs/postgres) shows how to connect.

## Reading columns

This function reads a `numeric` as its decimal text, a `timestamptz` as a `time.Time` and a column that can be NULL:

```go file=postgrestypes/types.go region=scan
```

A query with arguments, or a prepared statement, gets its results in PostgreSQL's binary form, and a query without them gets text. The two read the same except where noted.

Into a `*string`, a `bool` reads as `t` or `f` without arguments and as `true` or `false` with them. A date or timestamp reads as PostgreSQL's text without arguments and as RFC 3339 with them.

The table gives the type in `any` and the other destinations that work:

<!-- table: columns -->

| Column type | `any` holds | Also scans into |
|---|---|---|
| `bool` | `bool` | `*bool` |
| `int2` | `int64` | `*int16`, `*int64`, `*int`, `*string` |
| `int4` | `int64` | `*int32`, `*int64`, `*int`, `*string` |
| `int8` | `int64` | `*int64`, `*int`, `*string` |
| `float4` | `float64` | `*float32`, `*float64` |
| `float8` | `float64` | `*float64` |
| `numeric`, `uuid`, `time`, `timetz`, `interval`, `inet`, `cidr`, `macaddr`, `macaddr8` | `string` | `*string` |
| `text`, `varchar(n)` | `string` | `*string`, `*[]byte` |
| `char(n)`, `name`, `json`, an `enum` | `[]byte` | `*string`, `*[]byte` |
| `bytea` | `[]byte` | `*[]byte` |
| `date`, `timestamp`, `timestamptz` | `time.Time` | `*time.Time` |
| `oid` | `int64` | `*string` |
<!-- end table -->

A `jsonb` column reads into a `string` as JSON text, and into `any` as the same text in a `[]byte`. A `char(n)` value keeps its padding spaces. Dates and timestamps come back in UTC. A date before the year 1, and a timestamp before 1708 or after 2292, read back unchanged.

> On `Pool`, a NULL in a plain destination such as `*int64` gives zero with no error, where `database/sql` returns an error. Tracked in [celeris#1558](https://github.com/goceleris/celeris/issues/1558).

To tell NULL from zero on `Pool`, scan into a pointer or into the matching `sql.Null*` type:

```go file=postgrestypes/types.go region=null
```

Both work through `database/sql` too, and a NULL `bytea` leaves a `[]byte` nil.

A `numeric` scans into `*float64` through `database/sql` and is an error on `Pool`.

On `Pool`, a `*[]byte` gets the bytes as the server sent them. On a query with arguments, an integer, `numeric`, `uuid`, `jsonb`, array, time or network column then gives binary data, where `database/sql` gives the text. So the table leaves `*[]byte` out for those types. Read the value through a typed destination or a `string`, and an array through `any`.

A built-in type without a decoder, such as `point` or `money`, comes back as the server's text in a `*string`, a `*[]byte` and an `any`. A query with arguments is cached by default, and the cached query asks for text.

## Time, interval and network types

`time`, `timetz`, `interval`, `inet`, `cidr`, `macaddr`, `macaddr8` and `oid` read as the text PostgreSQL prints for them. A `*string` gets that text through both APIs, and `any` holds it as a `string`, or an `oid` as an `int64`.

A query without arguments gives the same value as a query with them. A `sql.Scanner` of your own on `Pool` gets that value too, not the bytes the server sent.

These types do not read into a Go time or duration. Scan them into a `string`, and parse an address from it:

```go file=postgrestypes/types.go region=network
```

An `inet` prints without `/32` or `/128`, as PostgreSQL's output does, so a host address parses with `netip.ParseAddr`. Use `netip.ParsePrefix` when the text has a `/`.

Through `database/sql`, a `*net.HardwareAddr`, `*net.IP` or `*netip.Addr` destination is an error. Scan a `macaddr` into a `string` and parse it with `net.ParseMAC`.

An `interval` read on a query with arguments is in the `postgres` style, whatever the session's `IntervalStyle`. On a query without arguments it is the server's own text, which follows `IntervalStyle`. So under `IntervalStyle=iso_8601`, `'1 day 2 hours'::interval` reads `1 day 02:00:00` with arguments and `P1DT2H` without. Under the default style the two are the same.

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

The driver has no decoder for `numeric[]`, `date[]`, `timestamptz[]` and an array of an `enum`.

<!-- end table -->

Cast such a column to text in the query, and it reads into a `string`:

```go file=postgrestypes/types.go region=cast
```

Without the cast, a query with arguments does not give you the text. [Known limits](#known-limits) lists what each destination gets.

## Passing arguments

Pass a type that has no Go value, such as an array or an `inet`, as its PostgreSQL text in a `string`:

```go file=postgrestypes/types.go region=args
```

`nil` writes NULL to a column of any type, so pass `nil` or the value itself for a column that can be NULL. These pairs work, and the last column says through which API:

<!-- table: arguments -->

| Go value | Column types | Accepted by |
|---|---|---|
| `bool` | `bool` | both |
| `int` | `int2`, `int4` | both |
| `int32` | `int4` | both |
| `int64` | `int8`, `numeric` | both |
| `float64` | `numeric`, `float8` | both |
| `string` | `numeric`, `text`, `char(n)`, `json`, `uuid`, `time`, `interval`, `int4[]`, `text[]`, `inet`, `cidr` | both |
| `float32` | `float4` | both |
| `[]byte` | `text`, `bytea`, `json`, `uuid` | both |
| `time.Time` | `date`, `timestamp`, `timestamptz` | both |
| `int16` | `int2` | `database/sql` |
| `uint8`, your own integer types, `sql.Null[T]` | `int4` | `database/sql` |
| `uint32`, `uint64`, `sql.NullInt64` | `int8` | `database/sql` |
| your own string types, any `driver.Valuer`, `sql.NullString`, pointers such as `*string` | `text` | `database/sql` |
| `sql.NullBool` | `bool` | `database/sql` |
| `sql.NullFloat64` | `float8` | `database/sql` |
| `sql.NullTime` | `timestamptz` | `database/sql` |
| `json.RawMessage` | `json` | `database/sql` |
<!-- end table -->

An `int` also works for `int8`, and a `string` for `varchar` and `jsonb`. A `[]byte` for a `uuid` column holds its 16 bytes.

## Known limits

With `auto_cache_statements=false` in the DSN, a column without a decoder gives this on a query with arguments. Tracked in [celeris#1352](https://github.com/goceleris/celeris/issues/1352) and [celeris#1411](https://github.com/goceleris/celeris/issues/1411):

| Destination | `Pool` | `database/sql` |
|---|---|---|
| `*string` | an error that names the type | the raw binary bytes, with no error |
| `*[]byte` and `*any` | the raw binary bytes | the raw binary bytes |

A query without arguments returns text for all of these. An array of an `enum` gives the raw binary bytes in a `*string` on both, with no error, cached or not.

On `Pool`, the arguments marked `database/sql` above are errors, and so are `int8`, `uint` and `uint16`. Tracked in [celeris#1359](https://github.com/goceleris/celeris/issues/1359).

- A role or database with `DateStyle` set to `SQL`, `Postgres` or `German` makes a date or timestamp from a query without arguments an error that names `DateStyle`. Set it to `ISO`, or give the query an argument.
- With `extra_float_digits` at 0 or less, a `float8` such as `0.30000000000000004` reads as `0.3` from a query without arguments. Set it to 1 or more, or give the query an argument. Tracked in [celeris#1364](https://github.com/goceleris/celeris/issues/1364).
- An array does not scan into a `string` on a query with arguments, nor into a `[]byte` through `database/sql`. Its type in `any` depends on the query. Tracked in [celeris#1351](https://github.com/goceleris/celeris/issues/1351).
- A two-dimensional array is an error on a query with arguments. Cast it to text. Tracked in [celeris#1350](https://github.com/goceleris/celeris/issues/1350).
- A Go slice such as `[]string` is not accepted as an array argument. Tracked in [celeris#1348](https://github.com/goceleris/celeris/issues/1348).
- A `time.Time` is rejected for a `time` column, and one before year 1 for `timestamptz`. Tracked in [celeris#1349](https://github.com/goceleris/celeris/issues/1349).
- A `[16]byte` is not accepted as a `uuid` argument. Tracked in [celeris#1361](https://github.com/goceleris/celeris/issues/1361).
- A `[]byte` is rejected as a `jsonb` argument. Pass a `string`. Tracked in [celeris#1347](https://github.com/goceleris/celeris/issues/1347).
