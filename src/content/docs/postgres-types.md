---
title: PostgreSQL types
description: Which Go values each PostgreSQL column type reads into, and which you can pass as arguments.
group: Data & Integration
order: 6
---

These types are the same for `Pool` and `database/sql` unless this page says otherwise. [PostgreSQL](/docs/postgres) shows how to connect and run queries.

## Reading columns

This function reads a `numeric` as its decimal text, a `timestamptz` as a `time.Time` and a column that can be NULL:

```go file=postgrestypes/types.go region=scan
```

The package is `github.com/goceleris/celeris/driver/postgres`, and its [API reference](https://pkg.go.dev/github.com/goceleris/celeris/driver/postgres) lists every method.

Scanning into `any` gives one Go type per column type. The other destinations in the table work too:

<!-- table: columns -->

| Column type | `any` holds | Also scans into | NULL into |
|---|---|---|---|
| `bool` | `bool` | `*bool` | `*sql.NullBool` |
| `int2` | `int64` | `*int16`, `*int64`, `*int`, `*string` | `*sql.NullInt64` |
| `int4` | `int64` | `*int32`, `*int64`, `*int`, `*string` | `*sql.NullInt64` |
| `int8` | `int64` | `*int64`, `*int`, `*string` | `*sql.NullInt64` |
| `float4` | `float64` | `*float32`, `*float64` | `*sql.NullFloat64` |
| `float8` | `float64` | `*float64` | `*sql.NullFloat64` |
| `numeric`, `uuid` | `string` | `*string` | `*sql.NullString` |
| `text`, `varchar(n)` | `string` | `*string`, `*[]byte` | `*sql.NullString` |
| `char(n)`, `name`, `json`, an `enum` | `[]byte` | `*string`, `*[]byte` | `*sql.NullString` |
| `bytea` | `[]byte` | `*[]byte` | `*sql.NullString` |
| `date`, `timestamp`, `timestamptz` | `time.Time` | `*time.Time` | `*sql.NullTime` |
<!-- end table -->

Dates and timestamps read the same before year 1 and far from the present. A `char(n)` value keeps its padding spaces. A `jsonb` column reads into a `string` as JSON text, and into `any` as the same text in a `[]byte`.

On `Pool`, a NULL in a plain destination such as `*int64` gives the zero value with no error. `database/sql` returns an error. A `sql.Null*` destination tells NULL apart on both.

On `Pool`, a `*[]byte` gets the bytes as the server sent them. For `int`, `numeric`, `uuid` and `jsonb` columns on a query with arguments those bytes are not text, so scan into a `string`, as in `Scan(&total)` above.

## Arrays

<!-- table: arrays -->

The driver decodes these arrays: `int2[]`, `int4[]`, `int8[]`, `text[]`, `varchar[]`, `float8[]`, `bool[]`, `uuid[]` and `bytea[]`.

<!-- end table -->

On a query with arguments they read into `any` as `[]driver.Value`:

```go file=postgrestypes/types.go region=array
```

A query without arguments gives the PostgreSQL literal instead, such as `{1,NULL}`, as a `[]byte`.

## Types without a decoder

<!-- table: undecoded -->

The driver has no decoder for `time`, `timetz`, `interval`, `numeric[]`, `date[]`, `timestamptz[]`, `inet`, `cidr`, `macaddr`, `oid` and an array of an `enum`.

<!-- end table -->

Cast such a column to text in the query, and it reads into a `string`:

```go file=postgrestypes/types.go region=cast
```

## Passing arguments

Pass a type that has no Go value, such as an array or an `inet`, as its PostgreSQL text in a `string`:

```go file=postgrestypes/types.go region=args
```

`nil` writes NULL to a column of any type. These Go values are written correctly to these column types:

<!-- table: arguments -->

| Go value | Column types |
|---|---|
| `bool` | `bool` |
| `int` | `int2`, `int4` |
| `int32` | `int4` |
| `int64` | `int8`, `numeric` |
| `float64` | `numeric`, `float8` |
| `string` | `numeric`, `text`, `char(4)`, `json`, `uuid`, `time`, `interval`, `int4[]`, `text[]`, `inet`, `cidr` |
| `float32` | `float4` |
| `[]byte` | `text`, `bytea`, `json`, `uuid` |
| `time.Time` | `date`, `timestamp`, `timestamptz` |
<!-- end table -->

<!-- table: sql-only -->

`database/sql` also converts these, and the native `Pool` rejects them: `int16`, `uint8`, `uint32`, `uint64`, your own string types, your own integer types, any `driver.Valuer`, `sql.NullString`, `sql.NullInt64`, `sql.NullBool`, `sql.NullFloat64`, `sql.NullTime`, `sql.Null[T]`, pointers such as `*string` and `json.RawMessage`.

<!-- end table -->

## Known limits

Without a cast, a column without a decoder gives this on a query with arguments. Tracked in [celeris#1352](https://github.com/goceleris/celeris/issues/1352) and [celeris#1411](https://github.com/goceleris/celeris/issues/1411):

| Destination | Native `Pool` | `database/sql` |
|---|---|---|
| `*string` | an error that names the type | the raw binary bytes, with no error |
| `*[]byte` and `*any` | the raw binary bytes | the raw binary bytes |

An array of an `enum` gives the raw binary bytes in a `*string` on both, with no error. A query without arguments returns text for all of these.

- An array does not scan into a `string` or a `[]byte` on a query with arguments, and its type in `any` depends on the query. Tracked in [celeris#1351](https://github.com/goceleris/celeris/issues/1351).
- A two-dimensional array is an error on a query with arguments. Cast it to text. Tracked in [celeris#1350](https://github.com/goceleris/celeris/issues/1350).
- The native `Pool` rejects the `database/sql` conversions listed above as arguments. Tracked in [celeris#1359](https://github.com/goceleris/celeris/issues/1359).
- A Go slice such as `[]string` is not accepted as an array argument. Tracked in [celeris#1348](https://github.com/goceleris/celeris/issues/1348).
- A `time.Time` is rejected for a `time` column, and one before year 1 for `timestamptz`. Tracked in [celeris#1349](https://github.com/goceleris/celeris/issues/1349).
- A `[16]byte` is not accepted as a `uuid` argument. Tracked in [celeris#1361](https://github.com/goceleris/celeris/issues/1361).
- A `[]byte` is rejected as a `jsonb` argument. Pass a `string`. Tracked in [celeris#1347](https://github.com/goceleris/celeris/issues/1347).
