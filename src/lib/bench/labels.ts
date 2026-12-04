/**
 * Plain-language names for workloads and frameworks. Everything has a fallback,
 * so a new scenario or adapter in the data still renders.
 */

export interface WorkloadLabel {
  name: string;
  what: string;
}

const WORKLOADS: Record<string, WorkloadLabel> = {
  "get-simple": { name: "Plain-text GET", what: "A short fixed response" },
  "get-simple-1c": { name: "Plain-text GET, 1 connection", what: "One request at a time over a single connection" },
  "get-simple-128c": { name: "Plain-text GET, 128 connections", what: "Concurrency sweep" },
  "get-simple-256c": { name: "Plain-text GET, 256 connections", what: "Concurrency sweep" },
  "get-simple-512c": { name: "Plain-text GET, 512 connections", what: "Concurrency sweep" },
  "get-simple-1024c": { name: "Plain-text GET, 1,024 connections", what: "A short fixed response under many connections" },
  "get-json": { name: "JSON GET", what: "Encode and return a small JSON object" },
  "get-json-1k": { name: "JSON GET, 1 KiB", what: "Encode and return about 1 KiB of JSON" },
  "post-4k": { name: "POST 4 KiB", what: "Read a 4 KiB request body" },
  "churn-close": { name: "New connection per request", what: "Connection: close on every request" },
  "get-json-h2": { name: "JSON GET over HTTP/2", what: "Cleartext HTTP/2" },
  "post-4k-h2": { name: "POST 4 KiB over HTTP/2", what: "Cleartext HTTP/2" },
  "driver-pg-read": { name: "PostgreSQL: read one row", what: "One SELECT per request" },
  "driver-pg-read-range": { name: "PostgreSQL: read 50 rows", what: "SELECT returning a JSON array" },
  "driver-pg-write": { name: "PostgreSQL: insert", what: "One INSERT per request" },
  "driver-pg-update-tx": { name: "PostgreSQL: transaction", what: "BEGIN, UPDATE, COMMIT" },
  "driver-redis-get": { name: "Redis: GET", what: "One key read per request" },
  "driver-redis-set": { name: "Redis: SET", what: "One key write per request" },
  "driver-redis-pipeline": { name: "Redis: pipeline of 10", what: "Ten GETs in one pipeline" },
  "driver-mc-get": { name: "Memcached: get", what: "One key read per request" },
  "driver-mc-set": { name: "Memcached: set", what: "One key write per request" },
  "driver-mc-multiget": { name: "Memcached: get 10 keys", what: "Multi-key read" },
  "driver-session-rw": { name: "Session read and write", what: "Read and write a session per request" },
  "ws-echo": { name: "WebSocket echo", what: "Small messages echoed back" },
  "ws-large-echo": { name: "WebSocket echo, 64 KiB", what: "Large messages echoed back" },
  "ws-hub-broadcast-128": { name: "WebSocket broadcast, 128 clients", what: "One message fanned out to every client" },
  "ws-hub-broadcast-1024": { name: "WebSocket broadcast, 1,024 clients", what: "One message fanned out to every client" },
  "sse-fanout-128": { name: "Server-sent events, 128 clients", what: "One event fanned out to every client" },
  "sse-fanout-1024": { name: "Server-sent events, 1,024 clients", what: "One event fanned out to every client" },
};

export function workloadLabel(id: string, fallback: string): WorkloadLabel {
  return WORKLOADS[id] ?? { name: fallback, what: "" };
}

export type FamilyId = "http" | "concurrency" | "data" | "realtime" | "other";

export const FAMILIES: { id: FamilyId; name: string }[] = [
  { id: "http", name: "HTTP requests" },
  { id: "concurrency", name: "Concurrency sweep" },
  { id: "data", name: "Databases and caches" },
  { id: "realtime", name: "WebSocket and SSE" },
  { id: "other", name: "Other" },
];

export function familyOf(category: string): FamilyId {
  if (category === "static") return "http";
  if (category === "concurrency") return "concurrency";
  if (category === "driver") return "data";
  if (category === "streaming") return "realtime";
  return "other";
}

/** Keyed by the `framework` field the results carry for each server. */
const FRAMEWORKS: Record<string, string> = {
  celeris: "Celeris",
  gin: "Gin",
  echo: "Echo",
  chi: "chi",
  iris: "Iris",
  hertz: "Hertz",
  fiber: "Fiber",
  stdhttp: "net/http",
  fasthttp: "fasthttp",
  gnet: "gnet",
  nbio: "nbio",
  gorilla: "gorilla/websocket",
  "actix-web": "Actix Web",
  axum: "Axum",
  hyper: "Hyper",
  ntex: "ntex",
  drogon: "Drogon",
  lithium: "Lithium",
  h2o: "H2O",
  netty: "Netty",
  vertx: "Vert.x",
  aspnet: "ASP.NET Core",
  fastapi: "FastAPI",
  starlette: "Starlette",
  express: "Express",
  fastify: "Fastify",
  uWebSockets: "uWebSockets.js",
  "uWebSockets.js": "uWebSockets.js",
  hono: "Hono",
  elysia: "Elysia",
  bunraw: "Bun.serve",
  httpzig: "http.zig",
};

export function frameworkName(key: string): string {
  return FRAMEWORKS[key] ?? key;
}

const LANGUAGE_NAMES: Record<string, string> = {
  go: "Go",
  rust: "Rust",
  cpp: "C++",
  c: "C",
  python: "Python",
  csharp: "C#",
  java: "Java",
  node: "Node.js",
  bun: "Bun",
  zig: "Zig",
};

export function languageName(key: string): string {
  return LANGUAGE_NAMES[key] ?? key;
}

/**
 * The Celeris column run as a user gets it: `celeris.New` with only an address.
 * The benchmark names it with the word "default".
 */
export const isDefaultConfig = (id: string) => /(^|[-_+ ])default($|[-_+ ])/i.test(id);

/** "adaptive-auto+upg-async" -> "adaptive, auto H1/H2, async handlers". */
export function configName(isCeleris: boolean, engine: string, id: string): string {
  if (isCeleris) {
    if (isDefaultConfig(id)) return "default configuration";
    const e = engine || id.replace(/^celeris-/, "");
    const parts: string[] = [e.split("-")[0].replace("iouring", "io_uring")];
    parts.push(e.includes("auto") ? "HTTP/1 + HTTP/2" : "HTTP/1");
    if (e.endsWith("-async")) parts.push("async handlers");
    else if (e.endsWith("-sync")) parts.push("inline handlers");
    return parts.join(", ");
  }
  const e = engine || "";
  if (e.includes("h2")) return "HTTP/2 cleartext";
  if (e === "hybrid") return "HTTP/1 + HTTP/2";
  return "HTTP/1";
}
