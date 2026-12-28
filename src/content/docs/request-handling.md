---
title: Request handling
description: Read the query, headers, cookies, body and forms of a request.
group: Routing & Handlers
order: 3
---

A handler reads the request through its `*celeris.Context`. This one reads a search term, a page number and a list:

```go file=requesthandling/requests.go region=query
```

Path parameters are in [Routing](/docs/routing#path-parameters), and decoding a body into a struct is in [Binding and validation](/docs/binding-and-validation). The strings and slices the context returns are valid until the handler returns. [Core concepts](/docs/core-concepts) shows how to keep one.

## Query parameters

<!-- table: query -->

| Method of `Context` | What it does |
|---|---|
| `Query` | The first value of a parameter, or an empty string. |
| `QueryDefault` | Your default when the parameter is absent or empty. |
| `QueryInt` | A number, or your default when the parameter is absent or not a number. |
| `QueryInt64` | The same for an `int64`. |
| `QueryBool` | `true`, `1` or `yes`, `false`, `0` or `no`, or your default. |
| `QueryValues` | Every value of a parameter, or nil. |
| `QueryParams` | All the parameters, as `url.Values`. |
<!-- end table -->

## Headers and cookies

This handler reads a header and a cookie that may not be there:

```go file=requesthandling/requests.go region=headers
```

<!-- table: request -->

| Method of `Context` | What it does |
|---|---|
| `Method` | The request method. |
| `Path` | The path, without the query. |
| `RawQuery` | The query string. |
| `ContentLength` | The declared length of the body, or -1. |
| `Header` | A request header, whatever the case of its name. |
| `RequestHeaders` | All the request headers, as name and value pairs. The slice is read-only and valid until the handler returns. |
| `Cookie` | A cookie, or an error when it is not there. |
| `BasicAuth` | The user and password of a basic `Authorization` header. |
| `Host` | The host the client asked for. |
| `Scheme` | The scheme of the request. |
| `Protocol` | The HTTP version. |
| `IsWebSocket` | Whether the request asks for a WebSocket upgrade. |
| `IsTLS` | Whether the connection is TLS. |
| `RemoteAddr` | The address of the peer, with its port. |
| `AcceptsEncodings` | The best of your offers for `Accept-Encoding`. |
| `AcceptsLanguages` | The best of your offers for `Accept-Language`. |
<!-- end table -->

## The body

The engine reads the whole body before your handler runs, and the limit is [`MaxRequestBodySize`](/docs/configuration#maxrequestbodysize). `Body` is valid only until the handler returns, so copy it before you hand it to another goroutine:

```go file=requesthandling/requests.go region=body
```

<!-- table: body -->

| Method of `Context` | What it does |
|---|---|
| `Body` | The body. It is valid until the handler returns. |
| `BodyCopy` | A copy you may keep, or nil when the body is empty. |
| `BodyReader` | An `io.Reader` over the body. |
<!-- end table -->

## Forms and uploads

This handler reads an uploaded file and a field next to it:

```go file=requesthandling/requests.go region=upload
```

<!-- table: form -->

| Method of `Context` | What it does |
|---|---|
| `FormValue` | The first value of a form field, or an empty string. |
| `FormValueOK` | The value, and whether the field was there. |
| `FormValues` | Every value of a field. |
| `FormFile` | An uploaded file and its header. |
| `MultipartForm` | The whole parsed form. |
<!-- end table -->
