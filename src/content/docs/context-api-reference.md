---
title: Context API reference
description: Every method of the Context a handler receives, by what it does, with the guide that explains it.
group: Reference
order: 3
---

A handler reads the request and answers through its `*celeris.Context`. This one uses methods from three sections below:

```go file=contextref/ref.go region=profile
```

`GET /users/7` with `Accept-Language: fr` gets `{"id":7,"lang":"fr"}`. Each name below links to its signature in the API reference, and each section names the guide that explains its methods.

## The request line and parameters

[Routing](/docs/routing#path-parameters) and [Request handling](/docs/request-handling) explain these with examples.

<!-- table: request -->

| Method | What it does |
|---|---|
| [`Method`](https://pkg.go.dev/github.com/goceleris/celeris#Context.Method) | The method. |
| [`Path`](https://pkg.go.dev/github.com/goceleris/celeris#Context.Path) | The path, without the query. |
| [`RawQuery`](https://pkg.go.dev/github.com/goceleris/celeris#Context.RawQuery) | The query string, without `?`. |
| [`FullPath`](https://pkg.go.dev/github.com/goceleris/celeris#Context.FullPath) | The route pattern that matched, such as `/users/:id`. |
| [`Param`](https://pkg.go.dev/github.com/goceleris/celeris#Context.Param) | A path parameter, or an empty string. |
| [`ParamDefault`](https://pkg.go.dev/github.com/goceleris/celeris#Context.ParamDefault) | A path parameter, or your default when it is absent or empty. |
| [`ParamInt`](https://pkg.go.dev/github.com/goceleris/celeris#Context.ParamInt) | A path parameter as an `int`, or an error when it is missing or not a number. |
| [`ParamInt64`](https://pkg.go.dev/github.com/goceleris/celeris#Context.ParamInt64) | The same for an `int64`. |
| [`Query`](https://pkg.go.dev/github.com/goceleris/celeris#Context.Query) | The first value of a query parameter, or an empty string. |
| [`QueryDefault`](https://pkg.go.dev/github.com/goceleris/celeris#Context.QueryDefault) | A query parameter, or your default when it is absent or empty. |
| [`QueryInt`](https://pkg.go.dev/github.com/goceleris/celeris#Context.QueryInt) | A query parameter as an `int`, or your default. |
| [`QueryInt64`](https://pkg.go.dev/github.com/goceleris/celeris#Context.QueryInt64) | The same for an `int64`. |
| [`QueryBool`](https://pkg.go.dev/github.com/goceleris/celeris#Context.QueryBool) | A query parameter as a `bool`, or your default. |
| [`QueryValues`](https://pkg.go.dev/github.com/goceleris/celeris#Context.QueryValues) | Every value of a query parameter. |
| [`QueryParams`](https://pkg.go.dev/github.com/goceleris/celeris#Context.QueryParams) | All the query parameters, as `url.Values`. |
<!-- end table -->

## Headers, cookies and the body

[Request handling](/docs/request-handling) explains these with examples.

<!-- table: headers -->

| Method | What it does |
|---|---|
| [`Header`](https://pkg.go.dev/github.com/goceleris/celeris#Context.Header) | A request header, by a name in any case. |
| [`RequestHeaders`](https://pkg.go.dev/github.com/goceleris/celeris#Context.RequestHeaders) | All the request headers, as name and value pairs. |
| [`Cookie`](https://pkg.go.dev/github.com/goceleris/celeris#Context.Cookie) | A cookie's value, or `ErrNoCookie`. |
| [`BasicAuth`](https://pkg.go.dev/github.com/goceleris/celeris#Context.BasicAuth) | The user and password of `Authorization: Basic`, and whether there were any. |
| [`ContentLength`](https://pkg.go.dev/github.com/goceleris/celeris#Context.ContentLength) | The declared length of the body, or -1 when the header is absent or not a number. |
| [`Body`](https://pkg.go.dev/github.com/goceleris/celeris#Context.Body) | The body, valid until the handler returns. |
| [`BodyCopy`](https://pkg.go.dev/github.com/goceleris/celeris#Context.BodyCopy) | A copy of the body you may keep. |
| [`BodyReader`](https://pkg.go.dev/github.com/goceleris/celeris#Context.BodyReader) | An `io.Reader` over the body. |
| [`AcceptsEncodings`](https://pkg.go.dev/github.com/goceleris/celeris#Context.AcceptsEncodings) | The best of your encodings for `Accept-Encoding`, or an empty string. |
| [`AcceptsLanguages`](https://pkg.go.dev/github.com/goceleris/celeris#Context.AcceptsLanguages) | The best of your languages for `Accept-Language`, or an empty string. |
<!-- end table -->

## Forms and binding

[Request handling](/docs/request-handling#forms-and-uploads) and [Binding and validation](/docs/binding-and-validation) explain these.

<!-- table: forms -->

| Method | What it does |
|---|---|
| [`FormValue`](https://pkg.go.dev/github.com/goceleris/celeris#Context.FormValue) | The first value of a form field. |
| [`FormValueOK`](https://pkg.go.dev/github.com/goceleris/celeris#Context.FormValueOK) | The value, and whether the field was there. |
| [`FormValues`](https://pkg.go.dev/github.com/goceleris/celeris#Context.FormValues) | Every value of a form field. |
| [`FormFile`](https://pkg.go.dev/github.com/goceleris/celeris#Context.FormFile) | An uploaded file and its header. |
| [`MultipartForm`](https://pkg.go.dev/github.com/goceleris/celeris#Context.MultipartForm) | The whole parsed multipart form. |
| [`Bind`](https://pkg.go.dev/github.com/goceleris/celeris#Context.Bind) | Decodes the body as JSON, or as XML when the `Content-Type` says so. |
| [`BindJSON`](https://pkg.go.dev/github.com/goceleris/celeris#Context.BindJSON) | Decodes the body as JSON. |
| [`BindXML`](https://pkg.go.dev/github.com/goceleris/celeris#Context.BindXML) | Decodes the body as XML. |
| [`BindParams`](https://pkg.go.dev/github.com/goceleris/celeris#Context.BindParams) | Fills a struct from the path parameters. |
| [`BindQuery`](https://pkg.go.dev/github.com/goceleris/celeris#Context.BindQuery) | Fills a struct from the query. |
| [`BindHeader`](https://pkg.go.dev/github.com/goceleris/celeris#Context.BindHeader) | Fills a struct from the headers. |
| [`BindForm`](https://pkg.go.dev/github.com/goceleris/celeris#Context.BindForm) | Fills a struct from a form. |
| [`BindAll`](https://pkg.go.dev/github.com/goceleris/celeris#Context.BindAll) | Fills a struct from every source, the body last. |
| [`BindAndValidate`](https://pkg.go.dev/github.com/goceleris/celeris#Context.BindAndValidate) | `BindAll`, then the installed validator. |
| [`Validate`](https://pkg.go.dev/github.com/goceleris/celeris#Context.Validate) | Runs the installed validator, or returns `ErrNoValidator`. |
<!-- end table -->

## The connection and the client

[Request handling](/docs/request-handling) shows these, and [Deployment](/docs/deployment#the-proxy) explains the client address behind a proxy.

<!-- table: connection -->

| Method | What it does |
|---|---|
| [`Host`](https://pkg.go.dev/github.com/goceleris/celeris#Context.Host) | The host the client asked for. |
| [`Scheme`](https://pkg.go.dev/github.com/goceleris/celeris#Context.Scheme) | `http` or `https`. |
| [`Protocol`](https://pkg.go.dev/github.com/goceleris/celeris#Context.Protocol) | `1.1` or `2`. |
| [`IsTLS`](https://pkg.go.dev/github.com/goceleris/celeris#Context.IsTLS) | Whether the request came over TLS. |
| [`IsWebSocket`](https://pkg.go.dev/github.com/goceleris/celeris#Context.IsWebSocket) | Whether the request asks for a WebSocket upgrade. |
| [`RemoteAddr`](https://pkg.go.dev/github.com/goceleris/celeris#Context.RemoteAddr) | The address of the TCP peer. |
| [`ClientIP`](https://pkg.go.dev/github.com/goceleris/celeris#Context.ClientIP) | The client's address, from the forwarded headers when the peer is a trusted proxy. |
| [`RequestID`](https://pkg.go.dev/github.com/goceleris/celeris#Context.RequestID) | The request ID, which `middleware/requestid` sets. Empty without it. |
| [`WorkerID`](https://pkg.go.dev/github.com/goceleris/celeris#Context.WorkerID) | The number of the event loop that serves the request, or -1 on `Std`. |
| [`StartTime`](https://pkg.go.dev/github.com/goceleris/celeris#Context.StartTime) | When the server began on the request. |
<!-- end table -->

## Changing the request before routing

[Routing helpers](/docs/middleware-routing-helpers) shows the middleware that use these in `Pre`.

<!-- table: rewrite -->

| Method | What it does |
|---|---|
| [`SetMethod`](https://pkg.go.dev/github.com/goceleris/celeris#Context.SetMethod) | Replaces the method. |
| [`SetPath`](https://pkg.go.dev/github.com/goceleris/celeris#Context.SetPath) | Replaces the path. |
| [`SetRawQuery`](https://pkg.go.dev/github.com/goceleris/celeris#Context.SetRawQuery) | Replaces the query string. |
| [`SetHost`](https://pkg.go.dev/github.com/goceleris/celeris#Context.SetHost) | Replaces what `Host` returns. |
| [`SetScheme`](https://pkg.go.dev/github.com/goceleris/celeris#Context.SetScheme) | Replaces what `Scheme` returns. |
| [`SetClientIP`](https://pkg.go.dev/github.com/goceleris/celeris#Context.SetClientIP) | Replaces what `ClientIP` returns. |
| [`SetRequestID`](https://pkg.go.dev/github.com/goceleris/celeris#Context.SetRequestID) | Stores the request ID. |
<!-- end table -->

## Writing the response

[Sending responses](/docs/responses) explains these with examples, and [Static files](/docs/static-files) the `File` methods.

<!-- table: respond -->

| Method | What it does |
|---|---|
| [`JSON`](https://pkg.go.dev/github.com/goceleris/celeris#Context.JSON) | Sends a value as JSON. |
| [`XML`](https://pkg.go.dev/github.com/goceleris/celeris#Context.XML) | Sends a value as XML. |
| [`HTML`](https://pkg.go.dev/github.com/goceleris/celeris#Context.HTML) | Sends an HTML string. |
| [`String`](https://pkg.go.dev/github.com/goceleris/celeris#Context.String) | Sends formatted text. |
| [`Blob`](https://pkg.go.dev/github.com/goceleris/celeris#Context.Blob) | Sends bytes with a content type. |
| [`NoContent`](https://pkg.go.dev/github.com/goceleris/celeris#Context.NoContent) | Sends a status with no body. |
| [`Status`](https://pkg.go.dev/github.com/goceleris/celeris#Context.Status) | Sets the status the `Status...` methods use, and returns the context. |
| [`StatusJSON`](https://pkg.go.dev/github.com/goceleris/celeris#Context.StatusJSON) | `JSON` with the status `Status` set. |
| [`StatusXML`](https://pkg.go.dev/github.com/goceleris/celeris#Context.StatusXML) | `XML` with the status `Status` set. |
| [`StatusString`](https://pkg.go.dev/github.com/goceleris/celeris#Context.StatusString) | Text with the status `Status` set. |
| [`StatusBlob`](https://pkg.go.dev/github.com/goceleris/celeris#Context.StatusBlob) | `Blob` with the status `Status` set. |
| [`Redirect`](https://pkg.go.dev/github.com/goceleris/celeris#Context.Redirect) | Sends a redirect with a 3xx status. |
| [`Respond`](https://pkg.go.dev/github.com/goceleris/celeris#Context.Respond) | Sends JSON, XML or text, by the `Accept` header. |
| [`Negotiate`](https://pkg.go.dev/github.com/goceleris/celeris#Context.Negotiate) | The best of your content types for the `Accept` header. |
| [`StreamReader`](https://pkg.go.dev/github.com/goceleris/celeris#Context.StreamReader) | Sends what an `io.Reader` gives. Over 100 MB it answers 413. |
| [`File`](https://pkg.go.dev/github.com/goceleris/celeris#Context.File) | Sends a file. |
| [`FileFromDir`](https://pkg.go.dev/github.com/goceleris/celeris#Context.FileFromDir) | Sends a file from inside a directory, refusing a path that leaves it. |
| [`FileFromFS`](https://pkg.go.dev/github.com/goceleris/celeris#Context.FileFromFS) | Sends a file from an `fs.FS`. |
<!-- end table -->

## Response headers and cookies

[Sending responses](/docs/responses#headers) explains these.

<!-- table: respheaders -->

| Method | What it does |
|---|---|
| [`SetHeader`](https://pkg.go.dev/github.com/goceleris/celeris#Context.SetHeader) | Sets a header to one value. |
| [`AddHeader`](https://pkg.go.dev/github.com/goceleris/celeris#Context.AddHeader) | Adds a value to a header. |
| [`ResponseHeaders`](https://pkg.go.dev/github.com/goceleris/celeris#Context.ResponseHeaders) | The headers set so far. |
| [`Attachment`](https://pkg.go.dev/github.com/goceleris/celeris#Context.Attachment) | Asks the client to download the body under a file name. |
| [`Inline`](https://pkg.go.dev/github.com/goceleris/celeris#Context.Inline) | Asks the client to show the body, under a file name. |
| [`SetCookie`](https://pkg.go.dev/github.com/goceleris/celeris#Context.SetCookie) | Adds a `Set-Cookie` line. |
| [`DeleteCookie`](https://pkg.go.dev/github.com/goceleris/celeris#Context.DeleteCookie) | Tells the client to drop a cookie. |
<!-- end table -->

## The handler chain

[Middleware](/docs/middleware) explains the chain.

<!-- table: flow -->

| Method | What it does |
|---|---|
| [`Next`](https://pkg.go.dev/github.com/goceleris/celeris#Context.Next) | Runs the rest of the chain and returns its first error. |
| [`Abort`](https://pkg.go.dev/github.com/goceleris/celeris#Context.Abort) | Stops the handlers that have not run yet. |
| [`AbortWithStatus`](https://pkg.go.dev/github.com/goceleris/celeris#Context.AbortWithStatus) | `Abort`, and sends a status with no body. |
| [`IsAborted`](https://pkg.go.dev/github.com/goceleris/celeris#Context.IsAborted) | Whether the chain was stopped. |
<!-- end table -->

## Values, the request context and the lifetime

[Middleware](/docs/middleware#passing-data-to-a-handler) shows the stored values, and [Core concepts](/docs/core-concepts#the-contexts-lifetime) the lifetime.

<!-- table: store -->

| Method | What it does |
|---|---|
| [`Set`](https://pkg.go.dev/github.com/goceleris/celeris#Context.Set) | Stores a value for the handlers after this one. |
| [`Get`](https://pkg.go.dev/github.com/goceleris/celeris#Context.Get) | Reads a stored value, and whether it was there. |
| [`SetString`](https://pkg.go.dev/github.com/goceleris/celeris#Context.SetString) | Stores a string. |
| [`GetString`](https://pkg.go.dev/github.com/goceleris/celeris#Context.GetString) | Reads a stored string, and whether it was there. |
| [`Keys`](https://pkg.go.dev/github.com/goceleris/celeris#Context.Keys) | A copy of the stored values. |
| [`Context`](https://pkg.go.dev/github.com/goceleris/celeris#Context.Context) | The request's `context.Context`. |
| [`SetContext`](https://pkg.go.dev/github.com/goceleris/celeris#Context.SetContext) | Replaces the request's `context.Context`. |
| [`OnRelease`](https://pkg.go.dev/github.com/goceleris/celeris#Context.OnRelease) | Registers a function to run when the context goes back to the pool, in the reverse order of registration. |
<!-- end table -->

## Streaming and the connection

[Streaming](/docs/streaming) explains these with examples.

<!-- table: stream -->

| Method | What it does |
|---|---|
| [`StreamWriter`](https://pkg.go.dev/github.com/goceleris/celeris#Context.StreamWriter) | A writer for a response sent in pieces. |
| [`Detach`](https://pkg.go.dev/github.com/goceleris/celeris#Context.Detach) | Keeps the context after the handler returns, until you call the function it returns. |
| [`EngineSupportsAsyncDetach`](https://pkg.go.dev/github.com/goceleris/celeris#Context.EngineSupportsAsyncDetach) | Whether the [engine](/docs/engines) can keep the stream going after the handler returns. |
| [`Hijack`](https://pkg.go.dev/github.com/goceleris/celeris#Context.Hijack) | Takes over the TCP connection. |
<!-- end table -->

## For middleware authors

The middleware in `middleware/` use these hooks, and a handler does not need them. [Middleware](/docs/middleware) explains the chain they run in, and [WebSocket](/docs/websocket) the connection the `WS` methods serve.

<!-- table: middleware -->

| Method | What it does |
|---|---|
| [`IsWritten`](https://pkg.go.dev/github.com/goceleris/celeris#Context.IsWritten) | Whether the response has been sent. |
| [`StatusCode`](https://pkg.go.dev/github.com/goceleris/celeris#Context.StatusCode) | The status of the response the handler sent. |
| [`BytesWritten`](https://pkg.go.dev/github.com/goceleris/celeris#Context.BytesWritten) | The size of the body that was sent. |
| [`BufferResponse`](https://pkg.go.dev/github.com/goceleris/celeris#Context.BufferResponse) | Holds the next response back instead of sending it, until `FlushResponse`. |
| [`FlushResponse`](https://pkg.go.dev/github.com/goceleris/celeris#Context.FlushResponse) | Sends the captured response. |
| [`DiscardBufferedResponse`](https://pkg.go.dev/github.com/goceleris/celeris#Context.DiscardBufferedResponse) | Drops the captured response. |
| [`CaptureResponse`](https://pkg.go.dev/github.com/goceleris/celeris#Context.CaptureResponse) | Sends the response and keeps a copy of its body, for a logger. |
| [`ResponseStatus`](https://pkg.go.dev/github.com/goceleris/celeris#Context.ResponseStatus) | The status of the held or captured response. |
| [`ResponseBody`](https://pkg.go.dev/github.com/goceleris/celeris#Context.ResponseBody) | The body of the held or captured response. |
| [`ResponseContentType`](https://pkg.go.dev/github.com/goceleris/celeris#Context.ResponseContentType) | The content type of the held or captured response. |
| [`SetResponseBody`](https://pkg.go.dev/github.com/goceleris/celeris#Context.SetResponseBody) | Replaces the body of the held response. |
| [`SetResponseHeaders`](https://pkg.go.dev/github.com/goceleris/celeris#Context.SetResponseHeaders) | Replaces the response headers. |
| [`SetHeaderTrust`](https://pkg.go.dev/github.com/goceleris/celeris#Context.SetHeaderTrust) | `SetHeader` without checking the name and value, for names and values already known to be clean. |
| [`AppendRespHeader`](https://pkg.go.dev/github.com/goceleris/celeris#Context.AppendRespHeader) | Adds a header without checking it or looking for an earlier value. |
| [`UpgradeWebSocket`](https://pkg.go.dev/github.com/goceleris/celeris#Context.UpgradeWebSocket) | Hands the connection's data to a WebSocket implementation. |
| [`WSRawWriteFn`](https://pkg.go.dev/github.com/goceleris/celeris#Context.WSRawWriteFn) | The engine's raw write function for WebSocket frames. |
| [`WSReadPauser`](https://pkg.go.dev/github.com/goceleris/celeris#Context.WSReadPauser) | The engine's functions that pause and resume reading. |
| [`SetWSDetachClose`](https://pkg.go.dev/github.com/goceleris/celeris#Context.SetWSDetachClose) | A function the engine calls when it closes a detached connection. |
| [`SetWSErrorHandler`](https://pkg.go.dev/github.com/goceleris/celeris#Context.SetWSErrorHandler) | A function the engine calls with the cause when an error ends the connection. On epoll and io_uring it is called for a receive error, the peer's EOF and a send error, whether or not the connection has detached. |
| [`SetWSIdleDeadline`](https://pkg.go.dev/github.com/goceleris/celeris#Context.SetWSIdleDeadline) | When the engine closes an idle detached connection. |
<!-- end table -->

The handler can be called more than once for one connection, so write it to tolerate a second call. The `Std` engine and HTTP/2 streams have no hook, and the handler is never called there. With async handlers, a request read on the handler's goroutine that ends in an error does not call it, and neither does a failed write of its response.

Call `SetWSErrorHandler` on the route handler's own goroutine, before `Detach`. An error that arrives before that call is not reported.
