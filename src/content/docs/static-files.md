---
title: Serving files and static assets
description: Serve a directory, a single-page app, embedded files or one file from a handler.
group: Routing & Handlers
order: 6
---

`Static` serves a directory. The static middleware does the same with options, and `Context` has methods that send one file.

## A directory

```go file=static-files/files.go region=directory
```

A missing file is a 404. A path that leads out of the directory, through `..` or a symlink, is not served. Files and directories whose names start with a dot, such as `.env` and `.git`, are a 404. `.well-known` is the exception.

## The static middleware

```go file=static-files/files.go region=middleware
```

It answers `GET` and `HEAD`, sets `ETag` and `Last-Modified`, and answers 304 to a client that already has the file. A path with no file goes on to your routes.

> With `SPA` on, every `GET` that matches no file gets `index.html`, your `GET` routes included. Mount the application under a `Prefix` if it shares paths with an API.

<!-- table: static -->

| `static.Config` field | Default | What it does |
|---|---|---|
| `Root` | none | Serves the files below this directory. |
| `FS` | none | Serves the files of an `fs.FS`. It wins over `Root`. |
| `Prefix` | `"/"` | Serves under this URL path and strips it. |
| `Index` | `"index.html"` | Names the file served for a directory. |
| `Browse` | `false` | Lists a directory that has no index file. |
| `SPA` | `false` | Serves the index file for a path with no file. |
| `MaxAge` | none | Sends `Cache-Control` with this `max-age`. |
| `Compress` | none | Serves the `.br` or `.gz` file beside the one asked for. |
| `Dotfiles` | `DotfilesIgnore` | Hides, serves or refuses names that start with a dot. |
| `AllowFilesystemRoot` | `false` | Accepts a `Root` that is the whole filesystem. |
| `Skip` | none | Skips the middleware for the requests it returns `true` for. |
| `SkipPaths` | none | Skips the middleware for these exact paths. |
<!-- end table -->

`New` panics without `Root` or `FS`, and on a `Root` that is the whole filesystem unless `AllowFilesystemRoot` is set.

## Embedded files

```go file=static-files/files.go region=embed
```

## One file from a handler

```go file=static-files/files.go region=one
```

| Method | The path | Outside the directory |
|---|---|---|
| `File` | Opened as given. | Not checked. |
| `FileFromDir` | Joined to a directory. | A 400. |
| `FileFromFS` | Opened in an `fs.FS`. | Up to the `fs.FS`. |

Pass a path from a client only to `FileFromDir`. `File` and `FileFromDir` also serve hidden files.

`Attachment` asks the browser to download the response, and `Inline` to display it.

## Large files and ranges

`File`, `FileFromDir` and `FileFromFS` send files up to 100 MiB. A larger file is a 413, so send it with a [stream](/docs/streaming).

A request for one byte range gets 206 and that part. A range outside the file gets 416. A request for several ranges gets the whole file.
