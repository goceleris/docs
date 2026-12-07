---
title: Sending responses
description: Write JSON, XML, HTML, text and bytes, set headers and cookies, redirect, and answer by the Accept header.
group: Routing & Handlers
order: 4
---

A handler answers with one call that sends the status, the headers and the body together. This route answers with JSON:

```go file=responses/responses.go region=json
```

`GET /users/7` gets `{"id":7,"name":"Ada"}` with status 200 and `Content-Type: application/json`.

## The body

Each of these methods sends the whole response, and a handler calls one of them once. A second call returns `ErrResponseWritten`, and the first answer stands.

<!-- table: body -->

| Method of `Context` | What it does |
|---|---|
| `JSON` | Encodes a value as JSON. |
| `XML` | Encodes a value as XML. |
| `HTML` | Sends an HTML string. |
| `String` | Sends text, formatted as `fmt.Sprintf` does. |
| `Blob` | Sends bytes with the content type you give. |
| `NoContent` | Sends a status with no body. |
| `StreamReader` | Sends what an `io.Reader` gives. [Streaming](/docs/streaming#sending-an-ioreader) has the details. |
| `Status` | Sets a status for the `Status...` methods that follow, and returns the context. |
| `StatusJSON`, `StatusXML`, `StatusString`, `StatusBlob` | The same as `JSON`, `XML`, `String` and `Blob`, with the status that `Status` set. |
<!-- end table -->

A handler that returns an error instead is answered as [Error handling](/docs/error-handling) describes. A response sent in pieces is in [Streaming](/docs/streaming), and a file is in [Static files](/docs/static-files).

## Headers

Set the headers before the body, because the body method sends them. `SetHeader` leaves one value for a name, and `AddHeader` adds another line:

```go file=responses/responses.go region=headers
```

The response carries one `Cache-Control`, two `Link` lines and `Content-Disposition: attachment; filename="report.csv"`. A name is sent in lower case. A line break in a name or a value is removed, so a value cannot add a header of its own.

<!-- table: headers -->

| Method of `Context` | What it does |
|---|---|
| `SetHeader` | Sets a header to one value, replacing every value it had. |
| `AddHeader` | Adds a value, for a header sent more than once. |
| `ResponseHeaders` | The headers set so far, to read and not to change. |
| `Attachment` | Asks the client to download the body under a file name. |
| `Inline` | Asks the client to show the body, under a file name. |
<!-- end table -->

## Cookies

`SetCookie` adds a `Set-Cookie` line, and `DeleteCookie` tells the client to drop one. Give `DeleteCookie` the path the cookie was set with:

```go file=responses/responses.go region=cookies
```

The first route sends `theme=dark; Path=/; Max-Age=2592000; Secure; HttpOnly; SameSite=Lax`. The second sends `Max-Age=0` for the same name and path. A semicolon in a name, a value, a path or a domain is removed.

<!-- table: cookie -->

| Field | Type | What it does |
|---|---|---|
| `Name` | `string` | The name. |
| `Value` | `string` | The value, sent as it is: encode it yourself if it needs it. |
| `Path` | `string` | The paths the cookie is sent for. |
| `Domain` | `string` | The domain the cookie is sent for. |
| `MaxAge` | `int` | Seconds the cookie lives. 0 sends no `Max-Age`, a negative value deletes the cookie. |
| `Expires` | `time.Time` | An expiry date, for old clients. `MaxAge` is the one to use. |
| `Secure` | `bool` | Sends the cookie over HTTPS only. |
| `HTTPOnly` | `bool` | Keeps the cookie from scripts. |
| `SameSite` | `SameSite` | `SameSiteLaxMode`, `SameSiteStrictMode` or `SameSiteNoneMode`, the last with `Secure`. |
<!-- end table -->

## Redirects

`Redirect` sends a status and a `Location` header:

```go file=responses/responses.go region=redirect
```

301 and 302 let a client change a `POST` into a `GET`, and 307 and 308 keep the method. A code outside 300 to 308 returns `ErrInvalidRedirectCode`.

## Answering by the Accept header

`Respond` picks JSON, XML or text from the client's `Accept` header, and falls back to JSON. `Negotiate` returns the best of the types you offer, or an empty string when none fits:

```go file=responses/responses.go region=negotiate
```

A client that accepts only `image/png` gets JSON from `/me` and 406 from `/page`. Both methods add `Accept` to the `Vary` header, so a cache keeps one copy for each kind of client. `Negotiate` weighs `q` values, and a more specific range wins over `*/*`.
