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

The examples on this page import:

```go file=responses/responses.go region=imports
```

Each body method sends the whole response, and a handler calls one of them once. A second call returns `ErrResponseWritten`, and the first answer stands. These routes use the others:

```go file=responses/responses.go region=writers
```

`String` formats as `fmt.Sprintf` does. `HTML` sends the string as it is, without escaping, so build a page from user input with `html/template`. `Status` sets the status that `StatusJSON`, `StatusXML`, `StatusString` and `StatusBlob` then use, and the last route answers 201.

<!-- table: body -->

| Method of `Context` | What it does |
|---|---|
| `JSON` | Encodes a value with `encoding/json`, as `application/json`. |
| `XML` | Encodes a value with `encoding/xml`, as `application/xml`. |
| `HTML` | Sends a string as `text/html`, without escaping it. |
| `String` | Sends text, formatted as `fmt.Sprintf` does. |
| `Blob` | Sends bytes with the content type you give. |
| `NoContent` | Sends a status with no body. |
| `StreamReader` | Sends what an `io.Reader` gives, up to 100 MB. [Streaming](/docs/streaming#sending-an-ioreader) has the details. |
<!-- end table -->

A handler that returns an error instead is answered as [Error handling](/docs/error-handling) describes. A response sent in pieces is in [Streaming](/docs/streaming), and a file is in [Static files](/docs/static-files).

## Headers

Set the headers before the body, because the body method sends them, and a header set after it is not sent. `SetHeader` leaves one value for a name, and `AddHeader` adds another line:

```go file=responses/responses.go region=headers
```

The response carries one `cache-control`, two `link` lines and `content-disposition: attachment; filename="report.csv"`. Names are sent in lower case, whatever case you give. A line break in a name or a value is removed, so a value cannot add a header of its own.

A response has one `Content-Type` and one `Content-Length`. A `Content-Type` you set replaces the one the body method would send. The length is that of the body the method sends.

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

The first route sends `theme=dark; Path=/; Max-Age=2592000; Secure; HttpOnly; SameSite=Lax`. The second sends `Max-Age=0` for the same name and path. For a cookie set with a `Domain`, call `SetCookie` with the same name, path and domain and a negative `MaxAge`, which sends `Max-Age=0` too. A semicolon in a name, a value, a path or a domain is removed.

<!-- table: cookie -->

| Field | Type | What it does |
|---|---|---|
| `Name`, `Value` | `string` | The cookie, its value sent as it is: encode it yourself if it needs it. |
| `Path` | `string` | The paths the cookie is sent for. |
| `Domain` | `string` | The domain the cookie is sent for. |
| `MaxAge` | `int` | Seconds the cookie lives. 0 sends no `Max-Age`, and a negative value sends `Max-Age=0`, which deletes it. |
| `Expires` | `time.Time` | An expiry date, for old clients. `MaxAge` is the one to use. |
| `Secure` | `bool` | Sends the cookie over HTTPS only. |
| `HTTPOnly` | `bool` | Keeps the cookie from scripts. |
| `SameSite` | `SameSite` | `SameSiteLaxMode`, `SameSiteStrictMode` or `SameSiteNoneMode`. Browsers drop a `None` cookie without `Secure`, and the server does not check it. |
<!-- end table -->

## Redirects

`Redirect` sends a status and a `Location` header:

```go file=responses/responses.go region=redirect
```

301 and 302 let a client change a `POST` into a `GET`, 303 asks it to, and 307 and 308 keep the method. A code outside 300 to 308 returns `ErrInvalidRedirectCode`.

## Answering by the Accept header

`Respond` picks JSON, XML or text from the client's `Accept` header, and falls back to JSON. Text is the value formatted with `%v`. `Negotiate` returns the best of the types you offer, or an empty string when none fits:

```go file=responses/responses.go region=negotiate
```

A client that accepts only `image/png` gets JSON from `/me` and 406 from `/page`. Both methods add `Accept` to the `Vary` header, so a cache keeps one copy for each kind of client. `Negotiate` weighs `q` values, and a more specific range wins over `*/*`.
