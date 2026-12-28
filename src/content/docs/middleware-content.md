---
title: Content middleware
description: Compression, ETags, response caching, Protocol Buffers and OpenAPI documentation.
group: Middleware
order: 7
---

These middleware change what a response carries. This one compresses a response of 512 bytes or more for a client that accepts gzip, brotli or zstd:

```go file=content/content.go region=compress
```

The packages are under `github.com/goceleris/celeris/middleware/`, and each section links its API reference. `compress` and `protobuf` are modules of their own, so `go get` them separately.

## Compression

[`middleware/compress`](https://pkg.go.dev/github.com/goceleris/celeris/middleware/compress) picks an encoding from `Accept-Encoding`. A response below `MinLength`, an excluded content type such as an image, and a client that accepts no encoding get the bytes as they are:

<!-- table: compress -->

| Field | Type | What it does |
|---|---|---|
| `MinLength` | `int` | The smallest response body that is compressed, in bytes. 256 by default. |
| `Encodings` | `[]string` | The encodings to offer, in the order of the server's preference. |
| `GzipLevel` | `Level` | The gzip level. |
| `BrotliLevel` | `Level` | The brotli level. |
| `ZstdLevel` | `Level` | The zstd level. |
| `DeflateLevel` | `Level` | The deflate level. |
| `ExcludedContentTypes` | `[]string` | The content type prefixes that are never compressed. |
<!-- end table -->

The encoding with the highest `q` wins. On equal `q` the first of `Encodings` wins, whatever order the client wrote: `gzip`, `zstd`, `br` by default. A `q=0` refuses an encoding, and `deflate` is offered only if you list it.

Only the first 64 entries of the first `Accept-Encoding` line are read.

## ETags

[`middleware/etag`](https://pkg.go.dev/github.com/goceleris/celeris/middleware/etag) adds a weak `ETag` to a `GET` response. A request that sends the tag back in `If-None-Match` gets 304 with no body. Install it after `compress`, so that the tag is computed on the bytes before they are compressed:

```go file=content/content.go region=etag
```

The middleware buffers the response, so a request it handles cannot stream. Skip the routes that stream.

<!-- table: etag -->

| Field | Type | What it does |
|---|---|---|
| `Strong` | `bool` | Sends strong tags instead of weak ones. |
| `HashFunc` | function | Computes the tag from the body. |
<!-- end table -->

## Response caching

[`middleware/cache`](https://pkg.go.dev/github.com/goceleris/celeris/middleware/cache) stores a response, and answers the next request for the same key without running the handler. The `X-Cache` header says `MISS` or `HIT`:

```go file=content/content.go region=cache
```

Concurrent misses on one key wait for a single run of the handler, unless `DisableSingleflight` is set. So put `.Async()` on the route, as here: on a native engine a route without it waits on the event loop, which serves no other connection meanwhile. With `.Async()`, eight misses that came during a 600 ms run all took its response, and other requests were answered at once.

The middleware buffers the response, so a request it handles cannot stream. Skip the routes that stream. Install it with `Use`, or on a group or route. In `Pre` it cannot see the response of the handler.

<!-- table: cache -->

| Field | Type | What it does |
|---|---|---|
| `Store` | `store.KV` | The backend that keeps the responses. |
| `TTL` | `time.Duration` | How long a response is kept. |
| `KeyGenerator` | function | Derives the cache key from a request. |
| `Methods` | `[]string` | The methods that can be cached. |
| `StatusFilter` | function | Decides which responses are stored. |
| `VaryHeaders` | `[]string` | The request headers that are part of the default key. |
| `HeaderName` | `string` | The response header that holds `HIT` or `MISS`. |
| `MaxBodyBytes` | `int` | The largest body that is stored. |
| `IncludeHeaders` | `[]string` | The response headers that are stored. When it is set, no others are. |
| `ExcludeHeaders` | `[]string` | The response headers that are not stored. |
| `IgnoreCacheControl` | `bool` | Stores responses whatever their `Cache-Control` says. |
| `DisableSingleflight` | `bool` | Does not coalesce concurrent misses. |
| `SetTimeout` | `time.Duration` | How long to wait for the store to save a response. |
<!-- end table -->

## Protocol Buffers

[`middleware/protobuf`](https://pkg.go.dev/github.com/goceleris/celeris/middleware/protobuf) reads and writes messages as `application/x-protobuf`. `Bind` checks the content type first, and `Write` sets it:

```go file=content/content.go region=protobuf
```

<!-- table: protobuf -->

| Field | Type | What it does |
|---|---|---|
| `MarshalOptions` | `proto.MarshalOptions` | The options for writing messages. |
| `UnmarshalOptions` | `proto.UnmarshalOptions` | The options for reading messages. |
| `KeepUnknownFields` | `bool` | Lets `UnmarshalOptions.DiscardUnknown` decide what happens to fields the message does not define. |
<!-- end table -->

## OpenAPI documentation

[`middleware/swagger`](https://pkg.go.dev/github.com/goceleris/celeris/middleware/swagger) serves a viewer for your OpenAPI specification at its base path, and the specification itself at `/spec` beside it. The base path without its slash redirects to the one with it:

```go file=content/content.go region=swagger
```

<!-- table: swagger -->

| Field | Type | What it does |
|---|---|---|
| `BasePath` | `string` | The URL prefix of the endpoints. |
| `SpecContent` | `[]byte` | The OpenAPI specification, as JSON or YAML. |
| `SpecURL` | `string` | The URL of a specification that is hosted elsewhere. |
| `SpecFile` | `string` | The file name of the specification. |
| `Renderer` | `UIRenderer` | The viewer: Swagger UI, Scalar or ReDoc. Swagger UI by default. |
| `UI` | `UIConfig` | The settings of the Swagger UI viewer. |
| `Options` | `map[string]any` | The settings of the ReDoc and Scalar viewers. |
| `AssetsPath` | `string` | Loads the viewer's files from a URL prefix that you serve. |
| `CDN` | `bool` | Loads the viewer's files from jsDelivr instead of the copy in the package. |
<!-- end table -->
