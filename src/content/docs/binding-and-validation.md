---
title: Binding and validation
description: Fill a struct from the body, the path, the query, headers and forms, and check it.
group: Routing & Handlers
order: 3
---

`Bind` decodes the request body into a struct, and `BindAll` fills one struct from the path, the query, the headers, a form and the body. A request that does not fit is answered with 400, and your handler sees the error first.

## The body

`Bind` reads XML when the `Content-Type` is `application/xml` or `text/xml`, and JSON otherwise. The media type is compared without regard to case or parameters such as `charset`:

```go file=binding/binding.go region=body
```

`BindJSON` and `BindXML` read one format whatever the header says. An empty body returns `ErrEmptyBody`, and the default error handler answers it with 400. A body that does not decode is an `HTTPError` with status 400 that wraps the decoder's error.

## Path, query, headers and forms

A tag names the source and the key: `param`, `query`, `header` or `form`. A `default` tag gives the value when no source has the key. `BindAll` reads every source, and the body last:

```go file=binding/binding.go region=all
```

`GET /orgs/acme/search?q=gophers` with an `X-Trace-Id: t1` header gives `{"Org":"acme","Query":"gophers","Page":1,"Trace":"t1"}`. When two sources have the same key, the later one wins, in the order param, query, header, then form or body.

`BindParams`, `BindQuery`, `BindHeader` and `BindForm` read one source each. Each applies the defaults for its own missing keys, so a second one on the same struct can replace what the first set. Use `BindAll` to combine sources.

These rules hold for every binder:

- A key with an empty value, as in `?page=`, counts as absent for a field that is not a string. The default applies, and a string field gets the empty string.
- A `bool` takes what `strconv.ParseBool` takes. A bare `?debug` or `?debug=` is true.
- A key given twice fills every element of a slice. A string or a bool takes the first value, and any other field the first value that is not empty.
- A string field holds the request's own string, valid until the handler returns. Copy it with `strings.Clone` before you keep it.

## Errors

The binders return an error for a request that does not fit, and the error carries its status:

| Request | Status |
|---|---|
| A value that does not convert, such as `n=abc` for an `int` | 400 |
| A query string that does not decode, such as `n=%zz` | 400 |
| A form body that does not parse | 400 |
| A JSON or XML body that does not decode | 400 |
| An empty body, to `Bind` | 400 |
| A body over `MaxRequestBodySize` | 413 |
| A field type the binders cannot fill, or a `default` that does not convert | 500 |

The 500 cases are mistakes in your code, not in the request. A 413 is answered before your handler runs. `BindAll` reports a malformed query string or form only when the struct has a field for that source. A tracking parameter it never reads does not fail the request.

A value that does not convert wraps a `BindError`, which names the source, the key and the value. This handler answers with them:

```go file=binding/binding.go region=bad
```

`GET /items?limit=ten` gets `{"field":"limit","value":"ten"}` with 400.

## Validation

Celeris ships no validator. Install one with `SetValidator`, once for the process, and `BindAndValidate` runs `BindAll` and then the validator:

```go file=binding/binding.go region=validate
```

The validator's error is the answer, here 422 for an address without `@`. A wrapper around a library such as `go-playground/validator` fits the same `Validate(any) error` method. Without an installed validator, `Validate` returns `ErrNoValidator`, so a missing call to `SetValidator` does not pass every request.
