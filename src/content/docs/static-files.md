---
title: Serving files and static assets
description: Serve a directory, a single-page app, embedded files or one file from a handler.
group: Routing & Handlers
order: 6
---

Use `Static` for a directory, the static middleware for a single-page app, caching or embedded files, and a `Context` method for one file.

## A directory

`Static` takes a URL prefix and a directory:

```go file=static-files/files.go region=directory
```

A missing file is a 404. A path that leads out of the directory, through `..` or a symlink, is not served. Files and directories whose names start with a dot, such as `.env` and `.git`, are a 404. `.well-known` is the exception.

## The static middleware

Import `github.com/goceleris/celeris/middleware/static` and add it with `Use`:

```go file=static-files/files.go region=middleware
```

It answers `GET` and `HEAD`, sets `ETag` and `Last-Modified`, and answers 304 to a client that already has the file. A path with no file goes on to your routes. With `SPA` on it gets `index.html` instead, even where a route matches. So give the application a `Prefix` of its own.

The [API reference](https://pkg.go.dev/github.com/goceleris/celeris/middleware/static) has the types.

<!-- table: static -->

| `static.Config` field | Default | What it does |
|---|---|---|
| `Root` | none | Serves the files below this directory. |
| `FS` | none | Serves the files of an `fs.FS`. It wins over `Root`. |
| `Prefix` | `"/"` | Serves under this URL path and strips it. |
| `Index` | `"index.html"` | Names the file served for a directory. |
| `Browse` | `false` | Lists a directory that has no index file. |
| `SPA` | `false` | Serves the index file for a path with no file. |
| `MaxAge` | `0` | Sends `Cache-Control` with this `max-age`. |
| `Compress` | `false` | Serves the `.br` or `.gz` file beside the one asked for. |
| `Dotfiles` | `DotfilesIgnore` | `DotfilesIgnore` answers 404 for a hidden name, `DotfilesDeny` 403, `DotfilesAllow` serves it. |
| `AllowFilesystemRoot` | `false` | Accepts a `Root` that is the whole filesystem. |
| `Skip` | none | Skips the middleware for the requests it returns `true` for. |
| `SkipPaths` | none | Skips the middleware for these exact paths. |
<!-- end table -->

`New` panics without `Root` or `FS`, and on a `Root` that is the whole filesystem unless `AllowFilesystemRoot` is set. The file and its validators are opened and checked beneath the `Root`, so a link or a directory swap cannot serve or describe a file outside it.

On Linux, prefer relative links inside the `Root`: an absolute link takes a slower path on every request.

## Embedded files

The middleware serves any `fs.FS`, such as files built into the binary:

```go file=static-files/files.go region=embed
```

`fs.Sub` drops the `public` directory from the names, so `/static/css/site.css` serves `public/css/site.css`.

## One file from a handler

Three methods of `Context` send a file:

```go file=static-files/files.go region=one
```

| Method | What it does with the path | A path that leads elsewhere |
|---|---|---|
| `File` | Opens it as given. | Is not checked. |
| `FileFromDir` | Joins it to your directory. | Is refused with 400. |
| `FileFromFS` | Opens it in an `fs.FS`. | Is up to the `fs.FS`. |

> Pass a path from a client only to `FileFromDir`. It serves hidden files too, so keep none in that directory.

`Attachment` asks the browser to download the response, and `Inline` to display it.

## Range requests and resumable downloads

These methods, `Static` and the middleware send files up to 100 MiB. A larger file is refused with 413.

A request for one byte range gets 206 and that part. A range outside the file gets 416. A request for several ranges gets the whole file.
