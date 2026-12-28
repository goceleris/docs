/**
 * Which compared servers are web frameworks, decided by what each project calls
 * itself on its own site or README. Where that is ambiguous the server is
 * counted as a framework, the harder reading for Celeris.
 *
 * Keys are the harness's framework names, so every configuration of a server has
 * one class. The same table is printed in docs/benchmark-method.md (a test keeps
 * the two together).
 */
export type ServerClass = "framework" | "library" | "standard library";

export interface SelfDescription {
  name: string;
  /** The project's own words, quoted. */
  calls: string;
  source: string;
  is: ServerClass;
  /** Set when the project's words alone do not settle it. */
  note?: string;
}

const gh = (repo: string) => `https://github.com/${repo}`;

export const SERVER_CLASSES: Record<string, SelfDescription> = {
  gin: { name: "Gin", calls: "a high-performance HTTP web framework written in Go", source: gh("gin-gonic/gin"), is: "framework" },
  echo: { name: "Echo", calls: "High performance, extensible, minimalist Go web framework", source: gh("labstack/echo"), is: "framework" },
  chi: { name: "chi", calls: "a lightweight, idiomatic and composable router for building Go HTTP services", source: gh("go-chi/chi"), is: "framework", note: "Ambiguous: calls itself a router." },
  fiber: { name: "Fiber", calls: "an Express inspired web framework built on top of Fasthttp", source: gh("gofiber/fiber"), is: "framework" },
  iris: { name: "Iris", calls: "a fast, batteries-included web framework for Go", source: gh("kataras/iris"), is: "framework" },
  hertz: { name: "Hertz", calls: "a high-usability, high-performance and high-extensibility Golang HTTP framework", source: gh("cloudwego/hertz"), is: "framework" },
  fasthttp: { name: "fasthttp", calls: "Fast HTTP package for Go", source: gh("valyala/fasthttp"), is: "library" },
  gnet: { name: "gnet", calls: "a high-performance, lightweight, non-blocking, event-driven networking framework written in pure Go", source: gh("panjf2000/gnet"), is: "library", note: "A networking framework, not a web framework. The handler measured on it is hand-written, with no router." },
  nbio: { name: "nbio", calls: "NON-BLOCKING IO", source: gh("lesismal/nbio"), is: "library" },
  gorilla: { name: "gorilla/websocket", calls: "a Go implementation of the WebSocket protocol", source: gh("gorilla/websocket"), is: "library" },
  stdhttp: { name: "net/http", calls: "Package http provides HTTP client and server implementations.", source: "https://pkg.go.dev/net/http", is: "standard library" },
  "actix-web": { name: "Actix Web", calls: "a powerful, pragmatic, and extremely fast web framework for Rust", source: gh("actix/actix-web"), is: "framework" },
  axum: { name: "Axum", calls: "an HTTP routing and request-handling library", source: gh("tokio-rs/axum"), is: "framework", note: "Ambiguous: calls itself a library, and is a routing layer applications are written in." },
  ntex: { name: "ntex", calls: "Framework for composable network services.", source: gh("ntex-rs/ntex"), is: "framework", note: "Ambiguous: the words are about network services. The handler measured uses its web module." },
  hyper: { name: "Hyper", calls: "A protective and efficient HTTP library for all", source: gh("hyperium/hyper"), is: "library" },
  drogon: { name: "Drogon", calls: "a C++17/20 based HTTP application framework", source: gh("drogonframework/drogon"), is: "framework" },
  lithium: { name: "Lithium", calls: "Easy to use C++17 HTTP Server", source: gh("matt-42/lithium"), is: "framework", note: "Ambiguous: calls itself an HTTP server and a set of libraries; the repository is tagged webframework. The handler measured uses its router." },
  h2o: { name: "H2O", calls: "an optimized HTTP server", source: gh("h2o/h2o"), is: "framework", note: "Ambiguous: calls itself a server that can also be used as a library. The handler measured registers paths on it." },
  netty: { name: "Netty", calls: "an asynchronous event-driven network application framework", source: "https://netty.io/", is: "library", note: "A networking framework, not a web framework. The handler measured on it is hand-written, with no router." },
  vertx: { name: "Vert.x Web", calls: "a set of building blocks for building web applications with Vert.x", source: gh("vert-x3/vertx-web"), is: "framework", note: "Ambiguous: calls itself building blocks." },
  aspnet: { name: "ASP.NET Core", calls: "an open-source and cross-platform framework for building modern cloud-based internet-connected applications, such as web apps", source: gh("dotnet/aspnetcore"), is: "framework" },
  fastapi: { name: "FastAPI", calls: "a modern, fast (high-performance), web framework for building APIs with Python", source: gh("fastapi/fastapi"), is: "framework" },
  starlette: { name: "Starlette", calls: "a lightweight ASGI framework/toolkit", source: gh("encode/starlette"), is: "framework" },
  express: { name: "Express", calls: "Fast, unopinionated, minimalist web framework for Node.js", source: gh("expressjs/express"), is: "framework" },
  fastify: { name: "Fastify", calls: "a web framework highly focused on providing the best developer experience", source: gh("fastify/fastify"), is: "framework" },
  "uWebSockets.js": { name: "uWebSockets.js", calls: "a standards-compliant web server written in 10,000 lines of C++", source: gh("uNetworking/uWebSockets.js"), is: "framework", note: "Ambiguous: calls itself a web server. The handler measured uses its router." },
  hono: { name: "Hono", calls: "a small, simple, and ultrafast web framework built on Web Standards", source: gh("honojs/hono"), is: "framework" },
  elysia: { name: "Elysia", calls: "Ergonomic Framework for Humans", source: "https://elysiajs.com/", is: "framework" },
  bunraw: { name: "Bun.serve", calls: "Use Bun.serve to start a high-performance HTTP server in Bun", source: "https://bun.com/docs/runtime/http/server", is: "library", note: "The runtime's built-in server." },
  httpzig: { name: "http.zig", calls: "An HTTP/1.1 server for zig", source: gh("karlseguin/http.zig"), is: "framework", note: "Ambiguous: calls itself a server, with its own router and middleware." },
};
