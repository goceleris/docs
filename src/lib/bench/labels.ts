/**
 * Plain-language names for workloads and frameworks. Everything has a fallback,
 * so a new scenario or adapter in the data still renders.
 */

export interface WorkloadLabel {
  name: string;
  what: string;
}

const WORKLOADS: Record<string, WorkloadLabel> = {
  "get-simple": { name: "Plain-text GET, 128 connections", what: "A short fixed response" },
  "get-simple-1c": { name: "Plain-text GET, 1 connection", what: "One request at a time over a single connection" },
  "get-simple-128c": { name: "Plain-text GET, 128 connections (sweep)", what: "The 128-connection point of the concurrency sweep" },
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

/** Column headings narrow enough for a phone. Unknown workloads use their id. */
const SHORT: Record<string, string> = {
  "get-simple": "GET, 128 conns",
  "get-simple-1c": "1 conn",
  "get-simple-128c": "128 conns",
  "get-simple-256c": "256 conns",
  "get-simple-512c": "512 conns",
  "get-simple-1024c": "1,024 conns",
  "get-json": "JSON",
  "get-json-1k": "JSON 1\u00a0KiB",
  "post-4k": "POST 4\u00a0KiB",
  "churn-close": "New conn",
  "get-json-h2": "JSON h2",
  "post-4k-h2": "POST 4\u00a0KiB h2",
  "driver-pg-read": "Read 1 row",
  "driver-pg-read-range": "Read 50 rows",
  "driver-pg-write": "Insert",
  "driver-pg-update-tx": "Tx",
  "driver-redis-get": "GET",
  "driver-redis-set": "SET",
  "driver-redis-pipeline": "Pipeline 10",
  "driver-mc-get": "Get",
  "driver-mc-set": "Set",
  "driver-mc-multiget": "Get 10 keys",
  "driver-session-rw": "Read + write",
  "ws-echo": "WS echo",
  "ws-large-echo": "WS 64 KiB",
  "ws-hub-broadcast-128": "WS cast 128",
  "ws-hub-broadcast-1024": "WS cast 1k",
  "sse-fanout-128": "SSE 128",
  "sse-fanout-1024": "SSE 1k",
};

export const shortName = (id: string) => SHORT[id] ?? id.replace(/^driver-/, "").replace(/-/g, " ");

/** A short name that still says which database or sweep it belongs to, for use outside a category. */
const PREFIX: Partial<Record<CategoryId, string>> = {
  concurrency: "GET, ",
  postgres: "Postgres ",
  redis: "Redis ",
  memcached: "Memcached ",
  sessions: "Session ",
};
export const fullShortName = (id: string) => {
  const prefix = PREFIX[categoryOf(id)] ?? "";
  const short = shortName(id);
  if (!prefix) return short;
  // Keep acronyms and verbs in capitals; lower-case an ordinary first word.
  return prefix + (/^[A-Z][a-z]/.test(short) ? short.charAt(0).toLowerCase() + short.slice(1) : short);
};

/** Position of a workload within its category: the order they are listed above. */
export const workloadOrder = (id: string) => {
  const i = Object.keys(SHORT).indexOf(id);
  return i < 0 ? Number.MAX_SAFE_INTEGER : i;
};

/**
 * The explorer's workload categories, derived from the id so a new scenario
 * lands somewhere sensible (and in "Other" at worst).
 */
export const CATEGORIES = [
  { id: "plain", name: "Plain HTTP" },
  { id: "concurrency", name: "Concurrency sweep" },
  { id: "h2", name: "HTTP/2" },
  { id: "postgres", name: "PostgreSQL" },
  { id: "redis", name: "Redis" },
  { id: "memcached", name: "Memcached" },
  { id: "sessions", name: "Sessions" },
  { id: "realtime", name: "WebSocket and SSE" },
  { id: "tls", name: "TLS" },
  { id: "other", name: "Other" },
] as const;

export type CategoryId = (typeof CATEGORIES)[number]["id"];

export function categoryOf(id: string): CategoryId {
  if (id.startsWith("tls-")) return "tls";
  if (id.startsWith("driver-pg-")) return "postgres";
  if (id.startsWith("driver-redis-")) return "redis";
  if (id.startsWith("driver-mc-")) return "memcached";
  if (id.startsWith("driver-session")) return "sessions";
  if (id.startsWith("ws-") || id.startsWith("sse-")) return "realtime";
  if (/-h2$/.test(id)) return "h2";
  if (/-\d+c$/.test(id) || id.startsWith("auto-mix")) return "concurrency";
  if (/^(get|post|churn)-/.test(id)) return "plain";
  return "other";
}

/** Languages as a visitor would pick them: C with C++, Node.js with Bun. */
const LANGUAGE_GROUPS: Record<string, string> = { c: "c", cpp: "c", node: "js", bun: "js" };
const GROUP_NAMES: Record<string, string> = { c: "C and C++", js: "JavaScript (Node.js, Bun)" };
const GROUP_ORDER = ["go", "rust", "c", "java", "csharp", "js", "python", "zig"];

export const languageGroup = (lang: string) => LANGUAGE_GROUPS[lang] ?? lang;
export const languageGroupName = (group: string) => GROUP_NAMES[group] ?? languageName(group);
export const languageGroupOrder = (group: string) => {
  const i = GROUP_ORDER.indexOf(group);
  return i < 0 ? GROUP_ORDER.length : i;
};

/**
 * The card a workload is counted on. A count never mixes them: the HTTP server
 * itself, the database clients, and WebSocket with server-sent events. The
 * session workload is a Redis GET and SET with no cookie (probatorium
 * scenarios/driver.go), so it measures the Redis client.
 */
export const GROUPS = ["core", "data", "realtime", "other"] as const;
export type Group = (typeof GROUPS)[number];
export const GROUP_TITLES: Record<Group, string> = {
  core: "HTTP server",
  data: "Database clients",
  realtime: "Real-time",
  other: "Other workloads",
};

export function groupOf(id: string): Group {
  const c = categoryOf(id);
  if (c === "postgres" || c === "redis" || c === "memcached" || c === "sessions") return "data";
  if (c === "realtime") return "realtime";
  return c === "other" ? "other" : "core";
}

/** Product status, which no results file records. */
export const BETA = {
  data: true,
  /** Not decided by the owner: the card can carry the label and does not. */
  realtime: false,
};
export const DATA_BETA_LINE = "The database clients are beta in Celeris v1.6.0.";
