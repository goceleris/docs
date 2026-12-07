---
title: Context API reference
description: Every method of the Context a handler receives, by what it does, with the guide that explains it.
group: Reference
order: 3
---

A handler receives a `*celeris.Context` and answers through it. This page lists every method by what it does:

```go file=responses/responses.go region=json
```

Each section names the guide that explains its methods with examples, and the [API reference](https://pkg.go.dev/github.com/goceleris/celeris#Context) has the signatures.

## The request line and parameters

[Routing](/docs/routing#path-parameters) and [Request handling](/docs/request-handling) explain these with examples.

<!-- table: request -->

| Method | What it does |
|---|---|
| `Method` | The method. |
| `Path` | The path, without the query. |
| `RawQuery` | The query string, without `?`. |
| `FullPath` | The route pattern that matched, such as `/users/:id`. |
| `Param` | A path parameter, or an empty string. |
| `ParamDefault` | A path parameter, or your default when it is absent or empty. |
| `ParamInt` | A path parameter as an `int`, with an error when it is not one. |
| `ParamInt64` | The same for an `int64`. |
| `Query` | The first value of a query parameter, or an empty string. |
| `QueryDefault` | Your default when the parameter is absent or empty. |
| `QueryInt` | A query parameter as an `int`, or your default. |
| `QueryInt64` | The same for an `int64`. |
| `QueryBool` | A query parameter as a `bool`, or your default. |
| `QueryValues` | Every value of a query parameter. |
| `QueryParams` | All the query parameters, as `url.Values`. |
<!-- end table -->

## Headers, cookies and the body

[Request handling](/docs/request-handling) explains these with examples.

<!-- table: headers -->

| Method | What it does |
|---|---|
| `Header` | A request header, by a name in any case. |
| `RequestHeaders` | All the request headers, as name and value pairs. |
| `Cookie` | A cookie's value, or `ErrNoCookie`. |
| `BasicAuth` | The user and password of `Authorization: Basic`, and whether there were any. |
| `ContentLength` | The declared length of the body, or -1. |
| `Body` | The body, valid until the handler returns. |
| `BodyCopy` | A copy of the body you may keep. |
| `BodyReader` | An `io.Reader` over the body. |
| `AcceptsEncodings` | The best of your encodings for `Accept-Encoding`, or an empty string. |
| `AcceptsLanguages` | The best of your languages for `Accept-Language`, or an empty string. |
<!-- end table -->

## Forms and binding

[Request handling](/docs/request-handling#forms-and-uploads) and [Binding and validation](/docs/binding-and-validation) explain these.

<!-- table: forms -->

| Method | What it does |
|---|---|
| `FormValue` | The first value of a form field. |
| `FormValueOK` | The value, and whether the field was there. |
| `FormValues` | Every value of a form field. |
| `FormFile` | An uploaded file and its header. |
| `MultipartForm` | The whole parsed multipart form. |
| `Bind` | Decodes the body as JSON, or as XML when the `Content-Type` says so. |
| `BindJSON` | Decodes the body as JSON. |
| `BindXML` | Decodes the body as XML. |
| `BindParams` | Fills a struct from the path parameters. |
| `BindQuery` | Fills a struct from the query. |
| `BindHeader` | Fills a struct from the headers. |
| `BindForm` | Fills a struct from a form. |
| `BindAll` | Fills a struct from every source, the body last. |
| `BindAndValidate` | `BindAll`, then the installed validator. |
| `Validate` | Runs the installed validator, or returns `ErrNoValidator`. |
<!-- end table -->

## The connection and the client

[Deployment](/docs/deployment#the-proxy) explains the client address behind a proxy.

<!-- table: connection -->

| Method | What it does |
|---|---|
| `Host` | The host the client asked for. |
| `Scheme` | `http` or `https`. |
| `Protocol` | `1.1` or `2`. |
| `IsTLS` | Whether the request came over TLS. |
| `IsWebSocket` | Whether the request asks for a WebSocket upgrade. |
| `RemoteAddr` | The address of the TCP peer. |
| `ClientIP` | The client's address, from the forwarded headers when the peer is a trusted proxy. |
| `RequestID` | The request ID that `SetRequestID` stored. |
| `WorkerID` | The event loop that serves the request, or -1. |
| `StartTime` | When the server began on the request. |
<!-- end table -->

## Changing the request before routing

[Routing helpers](/docs/middleware-routing-helpers) shows the middleware that use these in `Pre`.

<!-- table: rewrite -->

| Method | What it does |
|---|---|
| `SetMethod` | Replaces the method. |
| `SetPath` | Replaces the path. |
| `SetRawQuery` | Replaces the query string. |
| `SetHost` | Replaces what `Host` returns. |
| `SetScheme` | Replaces what `Scheme` returns. |
| `SetClientIP` | Replaces what `ClientIP` returns. |
| `SetRequestID` | Stores the request ID. |
<!-- end table -->

## Writing the response

[Sending responses](/docs/responses) explains these with examples.

<!-- table: respond -->

| Method | What it does |
|---|---|
| `JSON` | Sends a value as JSON. |
| `XML` | Sends a value as XML. |
| `HTML` | Sends an HTML string. |
| `String` | Sends formatted text. |
| `Blob` | Sends bytes with a content type. |
| `NoContent` | Sends a status with no body. |
| `Status` | Sets the status the `Status...` methods use, and returns the context. |
| `StatusJSON` | `JSON` with the status `Status` set. |
| `StatusXML` | `XML` with the status `Status` set. |
| `StatusString` | Text with the status `Status` set. |
| `StatusBlob` | `Blob` with the status `Status` set. |
| `Redirect` | Sends a redirect with a 3xx status. |
| `Respond` | Sends JSON, XML or text, by the `Accept` header. |
| `Negotiate` | The best of your content types for the `Accept` header. |
| `StreamReader` | Sends what an `io.Reader` gives, up to 100 MB. |
| `File` | Sends a file. |
| `FileFromDir` | Sends a file from inside a directory, refusing a path that leaves it. |
| `FileFromFS` | Sends a file from an `fs.FS`. |
| `Attachment` | Asks the client to download the body under a file name. |
| `Inline` | Asks the client to show the body, under a file name. |
<!-- end table -->

## Response headers and cookies

[Sending responses](/docs/responses#headers) explains these.

<!-- table: respheaders -->

| Method | What it does |
|---|---|
| `SetHeader` | Sets a header to one value. |
| `AddHeader` | Adds a value to a header. |
| `ResponseHeaders` | The headers set so far. |
| `SetCookie` | Adds a `Set-Cookie` line. |
| `DeleteCookie` | Tells the client to drop a cookie. |
<!-- end table -->

## The handler chain

[Middleware](/docs/middleware) explains the chain.

<!-- table: flow -->

| Method | What it does |
|---|---|
| `Next` | Runs the rest of the chain and returns its first error. |
| `Abort` | Stops the handlers that have not run yet. |
| `AbortWithStatus` | `Abort`, and sends a status with no body. |
| `IsAborted` | Whether the chain was stopped. |
<!-- end table -->

## Values, the request context and the lifetime

[Core concepts](/docs/core-concepts#the-contexts-lifetime) explains the lifetime.

<!-- table: store -->

| Method | What it does |
|---|---|
| `Set` | Stores a value for the handlers after this one. |
| `Get` | Reads a stored value, and whether it was there. |
| `SetString` | Stores a string. |
| `GetString` | Reads a stored string, and whether it was there. |
| `Keys` | A copy of the stored values. |
| `Context` | The request's `context.Context`. |
| `SetContext` | Replaces the request's `context.Context`. |
| `OnRelease` | Registers a function to run when the context goes back to the pool, in the reverse order of registration. |
<!-- end table -->

## Streaming and the connection

[Streaming](/docs/streaming) explains these with examples.

<!-- table: stream -->

| Method | What it does |
|---|---|
| `StreamWriter` | A writer for a response sent in pieces. |
| `Detach` | Keeps the context after the handler returns, until you call the function it returns. |
| `EngineSupportsAsyncDetach` | Whether the stream can go on after the handler returns. |
| `Hijack` | Takes over the TCP connection. |
<!-- end table -->

## For middleware authors

These are the hooks the shipped middleware use. A handler does not need them.

<!-- table: middleware -->

| Method | What it does |
|---|---|
| `IsWritten` | Whether the response has been sent. |
| `StatusCode` | The status the handler set. |
| `BytesWritten` | The size of the body that was sent. |
| `BufferResponse` | Captures the next response instead of sending it. |
| `FlushResponse` | Sends the captured response. |
| `DiscardBufferedResponse` | Drops the captured response. |
| `CaptureResponse` | Keeps a copy of the body that is sent. |
| `ResponseStatus` | The captured status. |
| `ResponseBody` | The captured body. |
| `ResponseContentType` | The captured content type. |
| `SetResponseBody` | Replaces the captured body. |
| `SetResponseHeaders` | Replaces the response headers. |
| `SetHeaderTrust` | `SetHeader` without checking the name and value, for names and values already known to be clean. |
| `AppendRespHeader` | Adds a header without checking it or looking for an earlier value. |
| `UpgradeWebSocket` | Hands the connection's data to a WebSocket implementation. |
| `WSRawWriteFn` | The engine's raw write function for WebSocket frames. |
| `WSReadPauser` | The engine's functions that pause and resume reading. |
| `SetWSDetachClose` | A function the engine calls when it closes a detached connection. |
| `SetWSErrorHandler` | A function the engine calls on an I/O error of a detached connection. |
| `SetWSIdleDeadline` | When the engine closes an idle detached connection. |
<!-- end table -->
