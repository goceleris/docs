---
title: Routing
description: Map a method and a path to a handler, read path parameters, group routes and build URLs.
group: Routing & Handlers
order: 1
---

A route is a method, a path pattern and one or more handlers.

## Register routes

```go file=routing/routing.go region=register
```

The last handler answers the request. The ones before it are middleware for that route.

<!-- table: register -->

| Method of `Server` | Registers |
|---|---|
| `GET(path string, handlers ...HandlerFunc) *Route` | One method. `POST`, `PUT`, `DELETE`, `PATCH`, `HEAD` and `OPTIONS` have the same signature. |
| `Any(path string, handlers ...HandlerFunc) []*Route` | Those seven methods. |
| `Handle(method, path string, handlers ...HandlerFunc) *Route` | Any method string, such as `PROPFIND`. |
| `Static(prefix, root string) *Route` | `GET` for the files under `root`. See [Static files](/docs/static-files). |
<!-- end table -->

Registering the same method and pattern again replaces the handler and logs a warning.

## Path patterns

```go file=routing/routing.go region=patterns
```

A pattern is made of three kinds of segment:

| Segment | Matches | Parameter value |
|---|---|---|
| `users` | That text. | None. |
| `:id` | One segment that is not empty. | `42` for `/users/42` |
| `*path` | The rest of the path. It must come last. | `/img/a.png` for `/files/img/a.png` |

Where several routes could match, a static segment wins over `:name`, and `:name` wins over `*name`. The order of registration does not matter.

With the three routes above:

| Request path | Result |
|---|---|
| `/users/me` | `showMe` |
| `/users/42` | `showUser` |
| `/users/42/posts` | 404 |
| `/users/42/` | 404 |
| `//users//42` | `showUser`, because repeated slashes are collapsed |
| `/files/` | The file route, with an empty `path` |
| `/files` | 404 |

These patterns panic when you register them:

| Pattern | Panic message |
|---|---|
| `users` | `path must begin with '/'` |
| `/users/:` | `path contains empty parameter name` |
| `/files/*` | `path contains empty catchAll name` |
| `/files/*p/more` | `catchAll parameter must be the last path segment` |

## Path parameters

```go file=routing/routing.go region=params
```

<!-- table: params -->

| Method of `Context` | Returns |
|---|---|
| `Param(key string) string` | The value, or `""` if the route has no such parameter. |
| `ParamDefault(key, defaultValue string) string` | The value, or `defaultValue` if it is absent or empty. |
| `ParamInt(key string) (int, error)` | The value parsed as an integer, or an error. |
| `ParamInt64(key string) (int64, error)` | The same, as an `int64`. |
| `FullPath() string` | The pattern that matched, such as `/users/:id`. |
<!-- end table -->

A parameter value is valid until the handler returns. On the Linux engines it points into the connection's read buffer, which the next request overwrites. To keep a value, copy it:

```go file=routing/routing.go region=keep
```

## Groups

```go file=routing/routing.go region=groups
```

A group puts its prefix in front of every path registered on it. Server middleware runs first, then the group's, then the route's own.

- A sub-group starts with its parent's prefix and middleware.
- A group's `Use` applies to the routes registered after it.
- `Server.Use` panics once a route is registered.

## Unmatched requests

A path with no route gets 404. A path with routes, but none for the method, gets 405 and an `Allow` header. You can replace both answers:

```go file=routing/routing.go region=unmatched
```

Server middleware runs for unmatched requests. Group and route middleware do not. `c.FullPath()` returns `<unmatched>` for a 404 and `<method-not-allowed>` for a 405.

## HEAD and OPTIONS are answered for you

A `HEAD` request runs the `GET` route and gets the headers without the body. An `OPTIONS` request gets 200 and an `Allow` header that lists the path's methods. A route you register for either method is used instead.

Two fields turn the automatic answers off, and the request then gets 405:

<!-- table: auto-methods -->

| `Config` field | Type | Default | When `true` |
|---|---|---|---|
| `DisableAutoHEAD` | `bool` | `false` | A `GET` route no longer answers `HEAD`. |
| `DisableAutoOPTIONS` | `bool` | `false` | The router no longer answers `OPTIONS`. |
<!-- end table -->

## Named routes and URLs

```go file=routing/routing.go region=names
```

`URL` takes the values in pattern order, and `URLMap` takes them by name. Both return `ErrRouteNotFound` for an unknown name, and an error for a missing value. Values are inserted as they are, so pass user input through `url.PathEscape`.

## Dispatch mode: Async, Sync, UsesDriver

On the Linux engines a handler runs on the event loop that read the request. While it blocks, the other connections on that loop wait. Mark a route that waits on a disk, a network or a lock as `Async`:

```go file=routing/routing.go region=dispatch
```

On a group, `Async` and `Sync` apply to the routes registered after them. A route's own setting wins over its group's. The `Std` engine gives every request its own goroutine, so neither changes anything there. [`Config.AsyncHandlers`](/docs/configuration) sets the default for the whole server.

<!-- table: route -->

| Method of `Route` | Effect |
|---|---|
| `Name(name string) *Route` | Names the route. Panics if the name is taken. |
| `TryName(name string) error` | Names the route. Returns `ErrDuplicateRouteName` if the name is taken. |
| `Use(middleware ...HandlerFunc) *Route` | Adds middleware to this route, after any it already has. |
| `Async() *Route` | Runs the handlers off the event loop. |
| `Sync() *Route` | Runs the handlers on the event loop. |
| `UsesDriver() *Route` | Same as `Async`, for a handler that calls a data store. |
<!-- end table -->

## List the routes

`Routes` returns one `RouteInfo` for each route:

```go file=routing/routing.go region=list
```

<!-- table: route-info -->

| `RouteInfo` field | Type | Holds |
|---|---|---|
| `Method` | `string` | The HTTP method. |
| `Path` | `string` | The pattern. |
| `HandlerCount` | `int` | The number of handlers, middleware included. |
<!-- end table -->
