/**
 * The explorer: state, URL, filtering and the four views, as pure functions.
 * The page calls them at build time for its first view and the browser calls
 * the same ones on every change, so there is one renderer and no framework.
 * Nothing here may import server-only code.
 */
import { barList, type Row as BarRow } from "./chart";
import * as f from "./format";
import { GROUP_TITLES, languageGroupName, languageGroupOrder, type Group } from "./labels";
import { inScope, inView, scopeFrom, type ExclusionId, type Scope, type Tally } from "./rules";

// ---- data ----

export type Verdict3 = "f" | "l" | "s"; // faster than Celeris, level, slower
export type XKind = "framework" | "lib" | "stdlib" | "celeris" | "runtime";

export interface XCell {
  /** Requests per second at saturation. */
  r?: number;
  /** p99 at full load, ms. Shown, never sorted. */
  p?: number | null;
  /** Standing against Celeris's best on this workload; absent when it cannot be compared. */
  v?: Verdict3;
  /** r / Celeris best - 1. */
  d?: number;
  /** Why there is no verdict. */
  n?: "suspect";
  q?: "suspect" | "dnf";
  /** Per-scenario peak and steady memory, when the results publish them. */
  m?: [number, number | null];
  /** Rated: p99 at the top rated load, ms. */
  t?: number | null;
  /** Rated: for each latency bound, the highest offered rate that stayed under it. */
  u?: (number | null)[];
  /** Rated: [share of saturation, offered rate, p99 ms, p50 ms, p99.9 ms] per load. */
  l?: RatedPoint[];
}

export type RatedPoint = [number, number, number, number | null, number | null];

export interface XRow {
  id: string;
  server: string;
  name: string;
  /** Configuration, empty on a per-server row. */
  cfg: string;
  group: string;
  lang: string;
  kind: string;
  version: string;
  runtime: string;
  /** Whole-run memory (only when there is no per-scenario figure). */
  mem?: { p: number; s: number | null; w: number; cfg?: string };
  cells: Record<string, XCell>;
  /** Per-server rows: which configuration each workload shows. */
  pick?: Record<string, string>;
}

export interface XWorkload {
  id: string;
  name: string;
  short: string;
  cat: string;
  /** The card it is counted on. */
  group: Group;
  what: string;
  /** Why this workload is not counted, per comparison scope; "" when it counts. */
  why: Record<Scope, ExclusionId | "">;
}

export interface XArch {
  arch: string;
  version: string;
  /** When it was measured: one date, or the first and the last. */
  when: string;
  memoryScope: "workload" | "run";
  memoryNote: string;
  runCount: number;
  celerisConfigs: number;
  /** One count per card and scope. */
  tallies: Record<Group, Record<Scope, Tally>>;
  reasons: Record<string, string>;
  categories: { id: string; name: string }[];
  /** The latency bounds of the rated summary, ms. */
  bounds: number[];
  workloads: XWorkload[];
  /** One row per server, Celeris included. */
  servers: XRow[];
  /** One row per configuration (the default one apart). */
  configs: XRow[];
  def: XRow | null;
  configCount: number;
}

// ---- the packed form built into the page ----

/** [rps, p99, verdict, gap, flags, peak, steady, top p99, bounds, loads]; 0 for a workload the row did not run. */
type PackedValue = number | string | null | (number | null)[] | RatedPoint[];
type PackedCell = 0 | PackedValue[];
type PackedRow = Omit<XRow, "cells" | "pick"> & { c?: PackedCell[]; k?: number[] };
export type PackedArch = Omit<XArch, "servers" | "configs" | "def"> & {
  servers: PackedRow[];
  configs: PackedRow[];
  def: PackedRow | null;
};

const packCell = (c: XCell | undefined): PackedCell => {
  if (!c) return 0;
  const out: PackedValue[] = [c.r ?? null, c.p ?? null, c.v ?? c.n ?? "", c.d ?? null, c.q ?? "", c.m?.[0] ?? null, c.m?.[1] ?? null, c.t ?? null, c.u ?? null, c.l ?? null];
  while (out.length && (out[out.length - 1] === "" || out[out.length - 1] === null)) out.pop();
  return out;
};

function unpackCell(v: PackedCell): XCell | undefined {
  if (!v) return undefined;
  const [r, p, verdict, d, q, peak, steady, top, under, loads] = v;
  const c: XCell = {};
  if (typeof r === "number") c.r = r;
  if (r != null) c.p = typeof p === "number" ? p : null;
  if (verdict === "f" || verdict === "l" || verdict === "s") c.v = verdict;
  else if (verdict === "suspect") c.n = verdict;
  if (typeof d === "number") c.d = d;
  if (q === "suspect" || q === "dnf") c.q = q;
  if (typeof peak === "number") c.m = [peak, typeof steady === "number" ? steady : null];
  if (Array.isArray(under)) {
    c.t = typeof top === "number" ? top : null;
    c.u = under as (number | null)[];
  }
  if (Array.isArray(loads)) c.l = loads as RatedPoint[];
  return c;
}

/** Server rows repeat their configurations' cells, so they only store which one. */
export function pack(a: XArch): PackedArch {
  const order = [...a.configs, ...(a.def ? [a.def] : [])];
  const index = new Map(order.map((r, i) => [r.id, i]));
  const config = ({ cells, pick, ...row }: XRow): PackedRow => ({ ...row, c: a.workloads.map((w) => packCell(cells[w.id])) });
  return {
    ...a,
    configs: a.configs.map(config),
    def: a.def ? config(a.def) : null,
    servers: a.servers.map(({ cells, pick, ...row }) => ({
      ...row,
      k: a.workloads.map((w) => {
        const shown = cells[w.id];
        if (!shown) return -1;
        const picked = pick?.[w.id] ?? order.find((r) => r.server === row.server && r.cells[w.id]?.q === "dnf")?.id;
        return index.get(picked ?? "") ?? -1;
      }),
    })),
  };
}

export function unpack(p: PackedArch): XArch {
  const config = ({ c, k, ...row }: PackedRow): XRow => {
    const cells: Record<string, XCell> = {};
    p.workloads.forEach((w, i) => {
      const cell = unpackCell(c?.[i] ?? 0);
      if (cell) cells[w.id] = cell;
    });
    return { ...row, cells };
  };
  const configs = p.configs.map(config);
  const def = p.def ? config(p.def) : null;
  const order = [...configs, ...(def ? [def] : [])];
  const servers = p.servers.map(({ c, k, ...row }) => {
    const cells: Record<string, XCell> = {};
    const pick: Record<string, string> = {};
    p.workloads.forEach((w, i) => {
      const from = order[k?.[i] ?? -1];
      const cell = from?.cells[w.id];
      if (!cell) return;
      cells[w.id] = cell;
      if (cell.r != null) pick[w.id] = from.id;
    });
    return { ...row, cells, pick };
  });
  return { ...p, servers, configs, def };
}

// ---- state and URL ----

export type View = "matrix" | "rank" | "latency" | "compare" | "servers";
export const VIEWS: { id: View; name: string }[] = [
  { id: "matrix", name: "Matrix" },
  { id: "rank", name: "Ranking" },
  { id: "latency", name: "Latency" },
  { id: "compare", name: "Compare" },
  { id: "servers", name: "Servers" },
];
export const MAX_PICKS = 4;
/** Most workload (or server) columns in one table; wider sets are split, never scrolled. */
export const MAX_COLUMNS = 6;
/** The same on a phone, so the figures stay readable. */
export const NARROW_COLUMNS = 3;
const RANK_DEFAULT = ["get-json", "get-simple", "get-simple-1024c"];

export interface State {
  view: View;
  arch: string;
  /** Who Celeris is compared with: the same choice as on the story page. */
  scope: Scope;
  /** Category id, "all", or "" for the view's own default. */
  cat: string;
  langs: string[];
  /** Libraries and standard libraries on screen: they are never counted. */
  libs: boolean;
  q: string;
  configs: boolean;
  w: string;
  vs: string[];
  sort: string;
  asc: boolean;
  p99: boolean;
  /** Which set of columns is shown where they do not all fit. */
  part: number;
}

export const emptyState = (arch: string): State => ({
  view: "matrix",
  arch,
  scope: "go",
  cat: "",
  langs: [],
  libs: true,
  q: "",
  configs: false,
  w: "",
  vs: [],
  sort: "",
  asc: false,
  p99: false,
  part: 0,
});

const list = (v: string | null) => [...new Set((v ?? "").split(",").filter(Boolean))];

export function parseState(search: string, arches: string[]): State {
  const p = new URLSearchParams(search);
  const arch = p.get("arch") ?? "";
  const view = p.get("view") as View;
  return {
    view: VIEWS.some((v) => v.id === view) ? view : "matrix",
    arch: arches.includes(arch) ? arch : arches[0],
    scope: scopeFrom(p.get("scope")),
    cat: p.get("cat") ?? "",
    langs: list(p.get("lang")),
    libs: p.get("libs") !== "0",
    q: p.get("q") ?? "",
    configs: p.get("configs") === "1",
    w: p.get("w") ?? "",
    vs: list(p.get("vs")).slice(0, MAX_PICKS),
    sort: p.get("sort") ?? "",
    asc: p.get("dir") === "asc",
    p99: p.get("p99") === "1",
    part: Math.max(0, Math.floor(Number(p.get("part")) || 0)),
  };
}

export function toQuery(s: State, arches: string[]): string {
  const p = new URLSearchParams();
  if (s.arch !== arches[0]) p.set("arch", s.arch);
  if (s.scope !== "go") p.set("scope", s.scope);
  if (s.view !== "matrix") p.set("view", s.view);
  if (s.cat) p.set("cat", s.cat);
  if (s.langs.length) p.set("lang", s.langs.join(","));
  if (!s.libs) p.set("libs", "0");
  if (s.q) p.set("q", s.q);
  if (s.configs) p.set("configs", "1");
  if (s.w && (s.view === "rank" || s.view === "latency")) p.set("w", s.w);
  if (s.vs.length) p.set("vs", s.vs.join(","));
  if (s.sort) p.set("sort", s.sort);
  if (s.sort && s.asc) p.set("dir", "asc");
  if (s.p99) p.set("p99", "1");
  if (s.part) p.set("part", String(s.part));
  const q = p.toString().replace(/%2C/g, ",").replace(/%3A/g, ":");
  return q ? `?${q}` : "";
}

/** The category in force: matrix opens on the first one, the other views on all. */
export function category(a: XArch, s: State): string {
  const known = s.cat === "all" || a.categories.some((c) => c.id === s.cat);
  if (s.cat && known) return s.cat;
  return s.view === "matrix" ? a.categories[0]?.id ?? "all" : "all";
}

// ---- filtering ----

const celerisOf = (a: XArch) => a.servers.find((r) => r.id === "celeris")!;
/** A library or a standard library: shown beside the frameworks, never counted. */
export const isLibrary = (r: XRow) => r.kind === "lib" || r.kind === "stdlib";
/** Libraries switch, language and search. */
const chips = (r: XRow, s: State) =>
  (s.libs || !isLibrary(r)) &&
  (!s.langs.length || s.langs.includes(r.group)) &&
  (!s.q || `${r.name} ${r.cfg} ${r.lang}`.toLowerCase().includes(s.q.trim().toLowerCase()));

/**
 * The rows under the pinned Celeris row. The scope, the switch and the chips all narrow: a
 * contradiction shows nothing rather than overriding either. Celeris's own
 * configurations belong to every scope.
 */
export function visibleRows(a: XArch, s: State): XRow[] {
  const pool = s.configs ? a.configs : a.servers.filter((r) => r.id !== "celeris");
  return pool.filter(
    (r) => (r.server === "celeris" || inView(s.scope, { key: r.server, kind: r.kind, language: r.group })) && chips(r, s),
  );
}

/** How many are on screen: a server that ran nothing in view is not counted as shown. */
export function statusText(a: XArch, s: State): string {
  if (s.view === "compare") return `Comparing ${picks(a, s).length} of up to ${MAX_PICKS} servers with Celeris`;
  const cat = category(a, s);
  const one = s.view === "rank" || s.view === "latency";
  const inView =
    one ? [rankWorkload(a, s).id] : s.view === "matrix" ? a.workloads.filter((w) => cat === "all" || w.cat === cat).map((w) => w.id) : null;
  const rows = visibleRows(a, s).filter((r) => !inView || inView.some((id) => (one ? r.cells[id]?.r != null : r.cells[id])));
  return s.configs ? `${rows.length + (a.def ? 1 : 0)} of ${a.configCount} configurations` : `${rows.length + 1} of ${a.servers.length} servers`;
}

/**
 * The card whose count the explorer shows, so a figure never mixes the HTTP
 * server with the parts reported apart: the group of what is on screen, and the
 * HTTP server when everything is.
 */
export function groupShown(a: XArch, s: State): Group {
  if (s.view === "servers") return "core";
  if (s.view === "rank" || s.view === "latency") return rankWorkload(a, s).group;
  const cat = category(a, s);
  return (cat !== "all" && a.workloads.find((w) => w.cat === cat)?.group) || "core";
}

export const languageChoices = (a: XArch) =>
  [...new Set(a.servers.map((r) => r.group))]
    .sort((x, y) => languageGroupOrder(x) - languageGroupOrder(y) || x.localeCompare(y))
    .map((id) => ({ id, name: languageGroupName(id) }));

// ---- shared pieces ----

export const esc = (v: string) =>
  v.replace(/[&<>"']/g, (c) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" })[c]!);

/** Why a workload is left out is spoken and shown on hover, never footnoted. */
const mark = (a: XArch, w: XWorkload, scope: Scope) => {
  const why = w.why[scope];
  return why ? `<span class="sr-only">, not counted: ${esc(a.reasons[why])}</span>` : "";
};
const whyLine = (a: XArch, w: XWorkload, scope: Scope) => (w.why[scope] ? [`Not counted: ${a.reasons[w.why[scope] as ExclusionId]}`] : []);

/** A server's name, allowed to wrap after a slash rather than mid-word. */
const label = (name: string) => esc(name).replace(/\//g, "/<wbr>");

/** The small tag after a library's name. */
export const libTag = (kind: string) =>
  kind === "lib" ? `<em class="libtag">library</em>` : kind === "stdlib" ? `<em class="libtag">standard library</em>` : "";
const ref = (r: XRow, s: State) => (s.configs ? `c:${r.id}` : r.id);
const ordinal = (n: number) => {
  const t = n % 100;
  const u = n % 10;
  return `${n}${t > 10 && t < 14 ? "th" : u === 1 ? "st" : u === 2 ? "nd" : u === 3 ? "rd" : "th"}`;
};

/** In a ranked list a library's name and tag stay together at every width. */
export const named = (name: string, kind: string) => (libTag(kind) ? `<span class="id">${name}${libTag(kind)}</span>` : name);

/**
 * The cue beside a server's figure speaks about Celeris, like the story page
 * does. The key is the server's standing: faster (f), level (l) or slower (s)
 * than Celeris.
 */
const WORDS: Record<Verdict3, [string, "ahead" | "level" | "behind"]> = {
  f: ["Celeris behind", "behind"],
  l: ["level", "level"],
  s: ["Celeris ahead", "ahead"],
};
const WHY_NOT: Record<string, string> = {
  suspect: "Not compared: the Celeris result is flagged suspect",
};

/** Celeris's lead over the cell's server; `d` is the server over Celeris. */
export const lead = (d: number) => 1 / (1 + d) - 1;
const gapText = (c: XCell) => `${Math.abs(Math.round(lead(c.d!) * 100))}%`;

/** A dash where there is nothing to show; the words are for those who cannot see it. */
/** Milliseconds with the unit set apart, so a narrow cell can drop it. */
const msShort = (v: number | null) => f.ms(v).replace(/ ms$/, `<span class="u"> ms</span>`);

const dash = (words: string) => `<span aria-hidden="true">–</span><span class="sr-only">${esc(words)}</span>`;

/** Sign, weight and words say it; colour only repeats "behind". */
function cue(c: XCell): string {
  if (!c.v) return c.n ? `<span class="cue none">${dash(WHY_NOT[c.n])}</span>` : "";
  const [words, verdict] = WORDS[c.v];
  return `<span class="ld v-${c.v}">${f.leadText(lead(c.d!), verdict)}<span class="sr-only"> ${words}</span></span>`;
}

/** What hovering or focusing a figure shows: the exact value, the difference to Celeris, p99. */
export function tipLines(c: XCell | undefined, celeris: boolean): string[] {
  if (!c) return ["Not run"];
  if (c.q === "dnf" && c.r == null) return ["Did not finish"];
  const lines = [`${f.exact(c.r!)} requests per second`];
  if (!celeris) {
    if (c.v === "l") lines.push(`Level: Celeris ${f.pct(lead(c.d!))}`);
    else if (c.v) lines.push(`Celeris is ${gapText(c)} ${c.v === "s" ? "ahead of" : "behind"} this server`);
    else if (c.n) lines.push(WHY_NOT[c.n]);
  }
  lines.push(`p99 at full load ${f.ms(c.p ?? null)}`);
  if (c.m) lines.push(`Peak memory ${f.bytes(c.m[0])}`);
  if (c.q === "suspect") lines.push("Flagged suspect by the harness");
  return lines;
}
/** Off for the build-time first view: only the script reads these, and it redraws. */
let withTips = true;
const tip = (title: string, lines: string[]) => (withTips ? ` data-tip-title="${esc(title)}" data-tip="${esc(lines.join("|"))}"` : "");

/** A suspect result is said aloud and shown on hover, not marked on the figure. */
const suspect = (c: XCell) => (c.q === "suspect" ? `<span class="sr-only">, flagged suspect</span>` : "");
const memoryLine = (c: XCell) => (c.m ? `<small>peak ${f.bytes(c.m[0])}, steady ${f.bytes(c.m[1])}</small>` : `<small>peak ${dash("memory not recorded")}</small>`);
/** What the figures and the percentages are, once above a view. */
const unit = () => `<p class="unit">Requests per second · % is Celeris’s lead</p>`;

const workloadsIn = (a: XArch, cat: string) => (cat === "all" ? a.workloads : a.workloads.filter((w) => w.cat === cat));
const chunk = <T>(xs: T[], n: number) => Array.from({ length: Math.ceil(xs.length / n) }, (_, i) => xs.slice(i * n, i * n + n));
const catName = (a: XArch, id: string) => a.categories.find((c) => c.id === id)?.name ?? id;

/** One set of columns at a time: rows are never repeated and nothing scrolls sideways. */
function switcher(s: State, labels: string[], key: string): string {
  if (labels.length < 2) return "";
  const on = Math.min(s.part, labels.length - 1);
  return `<div class="seg parts" role="group" aria-label="Which columns">${labels
    .map((text, i) => `<button type="button" data-part="${i}" data-k="part:${key}:${i}" aria-pressed="${i === on}">${esc(text)}</button>`)
    .join("")}</div>`;
}

const empty = (message: string, s: State) => {
  const wider = s.scope !== "all" ? `<button type="button" data-scope="all" data-k="widen">Compare with all frameworks</button>` : "";
  const clear = s.langs.length || !s.libs || s.q ? `<button type="button" data-reset data-k="reset">Clear filters</button>` : "";
  return `<div class="b-empty"><p>${esc(message)}</p>${wider}${clear}</div>`;
};

// ---- matrix ----

/** Rows in table order: by one workload's throughput (never by latency) or by name. */
export function sortRows(rows: XRow[], key: string, asc: boolean): XRow[] {
  const byName = (x: XRow, y: XRow) => x.name.localeCompare(y.name) || x.cfg.localeCompare(y.cfg);
  if (key === "name") return [...rows].sort((x, y) => (asc ? -byName(x, y) : byName(x, y)));
  return [...rows].sort((x, y) => {
    const a = x.cells[key]?.r;
    const b = y.cells[key]?.r;
    if (a == null || b == null) return a == null ? (b == null ? byName(x, y) : 1) : -1; // not run: always last
    return (asc ? a - b : b - a) || byName(x, y);
  });
}

function matrixCell(c: XCell | undefined, s: State, w: XWorkload, who: string, me: boolean, why: string[] = []): string {
  // `me`: a Celeris row, which is the reference and carries no cue.
  const at = `data-stop data-cell="${w.id}"${tip(`${who} · ${w.name}`, [...tipLines(c, me), ...why])}`;
  if (!c) return `<td ${at} class="x">${dash("not run")}</td>`;
  if (c.q === "dnf" && c.r == null) return `<td ${at} class="x">${dash("did not finish")}</td>`;
  const p99 = s.p99 ? `<small>p99 ${msShort(c.p ?? null)}</small>` : "";
  // One figure per cell, tinted by verdict (data-v); the lead comes with hover and focus.
  const v = !me && c.v ? ` data-v="${c.v}"` : "";
  return `<td ${at}${me ? ' class="me"' : ""}${v}><span class="c"><span class="v">${f.rps(c.r!)}${suspect(c)}</span>${me ? "" : cue(c)}</span>${p99}</td>`;
}

/**
 * One category. The sort column and the rows belong to the whole category
 * (`group`); `cols` is the set of its columns currently shown.
 */
function matrixTable(a: XArch, s: State, group: XWorkload[], columns: number, rows: XRow[], title: string, id: string, solo: boolean): string {
  const parts = chunk(group, columns);
  const cols = parts[Math.min(s.part, parts.length - 1)];
  const key = s.sort === "name" || group.some((w) => w.id === s.sort) ? s.sort : group[0].id;
  const asc = key === s.sort && s.asc;
  const ranOne = (r: XRow) => group.some((w) => r.cells[w.id]);
  const sorted = sortRows(rows.filter(ranOne), key, asc);
  const cel = celerisOf(a);
  const arrow = (k: string) => (k !== key ? "" : `<span class="dir" aria-hidden="true">${k === "name" ? (asc ? "↑" : "↓") : asc ? "↑" : "↓"}</span>`);
  const aria = (k: string) =>
    k !== key ? "" : ` aria-sort="${(k === "name" ? !asc : asc) ? "ascending" : "descending"}"`;
  const head = [
    `<th scope="col"${aria("name")}><button type="button" data-sort="name" data-k="sort:${id}:name">Server${arrow("name")}</button></th>`,
    ...cols.map(
      (w) =>
        `<th scope="col"${aria(w.id)}><button type="button" data-sort="${w.id}" data-k="sort:${w.id}" title="${esc([w.name, ...whyLine(a, w, s.scope)].join(". "))}">${esc(w.short)}${arrow(w.id)}</button>${mark(a, w, s.scope)}</th>`,
    ),
  ].join("");

  let place = "";
  if (key !== "name" && cel.cells[key]?.r != null) {
    // Celeris's place is among the frameworks; libraries are on screen, not placed.
    const placed = sorted.filter((r) => r.server !== "celeris" && !isLibrary(r) && r.cells[key]?.r != null);
    const above = placed.filter((r) => r.cells[key].r! > cel.cells[key].r!).length;
    const ran = placed.length + 1;
    place = `${ordinal(above + 1)} of ${ran}<span class="sr-only"> on ${esc(group.find((w) => w.id === key)!.short)}</span>`;
  }
  const own = (row: XRow, cls: string, who: string, sub: string) =>
    `<tr class="${cls}" data-row><th scope="row" data-stop tabindex="-1"><span class="nm">Celeris</span><small>${sub}</small></th>${cols.map((w) => matrixCell(row.cells[w.id], s, w, who, true, whyLine(a, w, s.scope))).join("")}</tr>`;
  const pinned =
    own(cel, "me", "Celeris", place) +
    (a.def ? own(a.def, "me def", "Celeris default", "default configuration") : "");

  const body = sorted
    .map(
      (r) =>
        `<tr${isLibrary(r) ? ' class="lib"' : ""} data-row><th scope="row" data-stop><button type="button" class="nm" data-compare="${esc(ref(r, s))}" data-k="row:${id}:${esc(r.id)}" title="Compare ${esc(r.name)} with Celeris">${label(r.name)}</button>${libTag(r.kind)}<small>${esc(s.configs ? r.cfg : r.lang)}</small></th>${cols.map((w) => matrixCell(r.cells[w.id], s, w, s.configs ? `${r.name} (${r.cfg})` : r.name, r.server === "celeris")).join("")}</tr>`,
    )
    .join("");

  const rankLinks = cols
    .map((w) => `<button type="button" data-rank="${w.id}" data-k="rank:${w.id}">${esc(w.short)}</button>`)
    .join("");
  const hidden = key !== "name" && !cols.some((w) => w.id === key) ? group.find((w) => w.id === key) : undefined;

  return `<section class="cat"><header><h2${solo ? ' class="sr-only"' : ""}>${esc(title)}</h2>${switcher(s, parts.map((p) => (p.length > 1 ? `${p[0].short} – ${p[p.length - 1].short}` : p[0].short)), id)}</header>
${hidden ? `<p class="hint">Sorted by ${esc(hidden.short)}, in the other set of columns.</p>` : ""}
<table class="mx" data-grid style="--cols:${cols.length}"><caption class="sr-only">${esc(title)}, ${f.archName(a.arch)}: requests per second, servers down, workloads across. Arrow keys move between figures.</caption>
<thead><tr>${head}</tr></thead><tbody class="pin">${pinned}</tbody><tbody>${body || `<tr><td class="x" colspan="${cols.length + 1}">No other server here ran these.</td></tr>`}</tbody></table>
<footer><p class="ranklinks"><span>Ranking:</span>${rankLinks}</p></footer></section>`;
}

function matrix(a: XArch, s: State, columns: number): string {
  const cat = category(a, s);
  const rows = visibleRows(a, s);
  const cats = cat === "all" ? a.categories.map((c) => c.id) : [cat];
  const none = !rows.some((r) => cats.some((id) => workloadsIn(a, id).some((w) => r.cells[w.id])));
  const nothing = none ? empty(!rows.length ? "No server matches these filters." : "No server in view runs these.", s) : "";
  const tables = cats.map((id) => matrixTable(a, s, workloadsIn(a, id), columns, rows, catName(a, id), id, cats.length === 1)).join("");
  return `<div class="viewhead"><p class="unit">Requests per second · Celeris <span class="key s">ahead</span> <span class="key l">level</span> <span class="key f">behind</span> · point at or focus a figure for the lead</p></div>${nothing}${tables}`;
}

// ---- rank one workload ----

export function rankWorkload(a: XArch, s: State): XWorkload {
  const pool = workloadsIn(a, category(a, s));
  // The latency view opens where there is something to read: Celeris and the
  // framework rival both with a published rated figure.
  const rated = (w: XWorkload) => !!celerisOf(a).cells[w.id]?.u && !!rivalOn(a, s.scope, w.id)?.cells[w.id]?.u;
  const first = s.view === "latency" ? [...RANK_DEFAULT.map((id) => pool.find((w) => w.id === id)), ...pool].find((w) => w && rated(w)) : undefined;
  return (
    pool.find((w) => w.id === s.w) ?? first ??
    RANK_DEFAULT.map((id) => pool.find((w) => w.id === id)).find(Boolean) ??
    pool[0]
  );
}

/** The workload menu above a one-workload view. `attr` is what a chip sets. */
function workloadChooser(a: XArch, s: State, w: XWorkload, attr: "rank" | "w"): string {
  const cat = category(a, s);
  const menu = (cls: string, key: string) =>
    `<label class="pick ${cls}"><span>Workload</span><select data-workload data-k="${key}">${a.categories
      .map(
        (c) =>
          `<optgroup label="${esc(c.name)}">${workloadsIn(a, c.id)
            .map((x) => `<option value="${x.id}"${x.id === w.id ? " selected" : ""}>${esc(x.name)}</option>`)
            .join("")}</optgroup>`,
      )
      .join("")}</select></label>`;
  return cat === "all"
    ? menu("always", "workload")
    : `<div class="seg wl" role="group" aria-label="Workload">${workloadsIn(a, cat)
        .map((x) => `<button type="button" data-${attr}="${x.id}" data-k="w:${x.id}" aria-pressed="${x.id === w.id}">${esc(x.short)}</button>`)
        .join("")}</div>${menu("narrow", "workload-narrow")}`;
}

function rank(a: XArch, s: State): string {
  const w = rankWorkload(a, s);
  const chooser = workloadChooser(a, s, w, "rank");

  const cel = celerisOf(a);
  const filtered = visibleRows(a, s);
  const rows = [cel, ...filtered];
  const ran = sortRows(rows.filter((r) => r.cells[w.id]?.r != null), w.id, false);
  const d = a.def?.cells[w.id];
  const max = Math.max(...ran.map((r) => r.cells[w.id].r!), d?.r ?? 0, 1);
  const celCell = cel.cells[w.id];
  // Places are among the frameworks: libraries sit where their figure puts them, unnumbered.
  const placed = ran.filter((r) => r === cel || !isLibrary(r));
  const celPlace = placed.indexOf(cel) + 1;
  const decimals = f.msDecimals(Math.max(0, ...ran.map((r) => r.cells[w.id].p ?? 0)));

  const line = (r: XRow, c: XCell, n: string, me: boolean, title: string, sub: string, cls: string): BarRow => {
    const own = me || r.server === "celeris";
    const lib = !own && isLibrary(r);
    const name = me
      ? `<span class="nm">${esc(title)}</span>`
      : `<button type="button" class="nm" title="${esc(title)}" data-compare="${esc(ref(r, s))}" data-k="rk:${esc(r.id)}">${label(title)}</button>`;
    // Only what is not already on the row is worth a hover: a flag, or why there is no comparison.
    const more = [
      ...(c.q === "suspect" ? ["Flagged suspect by the harness"] : []),
      ...(!own && !c.v && c.n ? [WHY_NOT[c.n]] : []),
      ...(r === cel ? whyLine(a, w, s.scope) : []),
    ];
    const verdict = !own && c.v ? WORDS[c.v][1] : "";
    return {
      cls: lib ? "lib" : cls,
      rank: n,
      attrs: more.length ? tip(`${title} · ${w.name}`, more) : "",
      who: `${named(name, lib ? r.kind : "")}${sub ? `<span class="meta" title="${esc(sub)}">${esc(sub)}</span>` : ""}`,
      value: c.r!,
      shown: `${f.rps(c.r!)}${suspect(c)}`,
      // Where it cannot be compared, the reason is on hover as well as spoken.
      lead: own ? "" : cue(c),
      verdict: verdict ? `v-${verdict}` : "",
      p99: f.msAt(c.p ?? null, decimals),
      after: a.memoryScope === "workload" ? `<span class="mem">${memoryLine(c)}</span>` : "",
    };
  };

  const items = ran.map((r, i) => {
    const me = r === cel;
    const picked = r.pick?.[w.id];
    const cfg = picked ? a.configs.find((c) => c.id === picked)?.cfg ?? "" : r.cfg;
    const place = placed.indexOf(r);
    return line(r, r.cells[w.id], place < 0 ? "" : String(place + 1), me, r.name, me ? cfg : `${r.lang}${cfg ? `, ${cfg}` : ""}`, me ? "me" : "");
  });
  // The default configuration sits where it falls and takes no place in the ranking.
  if (a.def && d?.r != null) {
    const at = ran.findIndex((r) => r.cells[w.id].r! < d.r!);
    items.splice(at < 0 ? items.length : at, 0, line(a.def, d, "–", true, "Celeris", "default configuration", "me def"));
  }
  const list = barList(
    items,
    {
      max,
      head: { who: "Server", value: "req/s", lead: "Celeris lead", p99: "p99" },
      line: celCell?.r,
    },
  );
  const stats =
    celCell?.r != null
      ? `<div class="rankstats"><p><b>${f.rps(celCell.r)}</b><span>Celeris, requests per second</span></p><p><b>${ordinal(celPlace)}</b><span>of ${placed.length}${placed.length < ran.length ? " · libraries not placed" : ""}</span></p></div>`
      : "";
  const why = w.why[s.scope] ? `<span class="sr-only">${esc(whyLine(a, w, s.scope)[0])}.</span>` : "";

  return `${chooser}<div class="rankhead"><div><h2>${esc(w.name)}</h2><p class="hint">${esc(w.what)}${why}</p></div>${stats}</div>
${ran.length > 1 ? "" : empty(s.scope === "go" && s.libs && !s.langs.length && !s.q ? "No Go server runs this." : "No server in view runs this.", s)}
<div class="chartcard" data-grow>${list}</div>`;
}

// ---- latency at rated load ----

/** "10 ms", "1 s": the bounds of a results file, as column headings. */
const boundName = (ms: number) => (ms >= 1000 ? `${ms / 1000} s` : `${ms} ms`);
/** The framework the count compares Celeris with: the fastest of the scope on this workload. */
export const rivalOn = (a: XArch, scope: Scope, workload: string): XRow | null =>
  sortRows(
    a.servers.filter((r) => inScope(scope, { key: r.server, kind: r.kind, language: r.group }) && r.cells[workload]?.r != null),
    workload,
    false,
  )[0] ?? null;

/**
 * Latency below saturation, one workload. Rows are in throughput order, as the
 * ranking has them: latency is shown, never ranked and never counted. Where the
 * results record each rated pass: p99 at each load, drawn against the offered
 * rate. Where they hold only the summary: how far up the load each server's p99
 * stayed under each bound, and its p99 at the top load.
 */
function latency(a: XArch, s: State, columns: number): string {
  const w = rankWorkload(a, s);
  const cel = celerisOf(a);
  const rival = rivalOn(a, s.scope, w.id);
  const others = sortRows(visibleRows(a, s).filter((r) => r.cells[w.id]?.r != null), w.id, false);
  // Celeris and the framework rival stay whatever is filtered: they are the pair being read.
  const rows = [cel, ...(a.def?.cells[w.id]?.r != null ? [a.def] : []), ...(rival ? [rival] : []), ...others.filter((r) => r !== cel && r.id !== rival?.id)];
  const cellOf = (r: XRow) => r.cells[w.id];
  const rated = rows.filter((r) => cellOf(r)?.u);
  const head = `${workloadChooser(a, s, w, "w")}<div class="rankhead"><div><h2>${esc(w.name)}</h2><p class="hint">${esc(w.what)}</p></div></div>`;
  if (!rated.length) return `${head}<div class="b-empty"><p>No rated figures are published for this workload.</p></div>`;

  const loads = [...new Set(rated.flatMap((r) => (cellOf(r)!.l ?? []).map((p) => p[0])))].sort((x, y) => x - y);
  const perLoad = loads.length > 0;
  type Col = { id: string; name: string };
  const cols: Col[] = perLoad
    ? loads.map((f_) => ({ id: String(f_), name: `${Math.round(f_ * 100)}%` }))
    : [...a.bounds.map((ms, i) => ({ id: `u${i}`, name: boundName(ms) })), { id: "top", name: "p99, top load" }];
  const parts = chunk(cols, columns);
  const shown = parts[Math.min(s.part, parts.length - 1)];
  // The bars of the ladder share one scale: the highest rate anyone held.
  const scale = Math.max(1, ...rated.flatMap((r) => cellOf(r)!.u!.map((x) => x ?? 0)));

  const value = (r: XRow, c: XCell, col: Col, who: string): string => {
    const at = (lines: string[]) => `data-stop data-cell="${col.id}"${tip(`${who} · ${w.name}`, lines)}`;
    const mine = r.server === "celeris" ? " me" : isLibrary(r) ? " lib" : "";
    if (perLoad) {
      const p = c.l?.find((x) => String(x[0]) === col.id);
      if (!p) return `<td ${at(["No figure published at this load"])} class="x">${dash("no figure published")}</td>`;
      const lines = [`p99 ${f.ms(p[2])}`, ...(p[3] == null ? [] : [`p50 ${f.ms(p[3])}`]), ...(p[4] == null ? [] : [`p99.9 ${f.ms(p[4])}`]), `Offered ${f.exact(p[1])} requests per second`];
      return `<td ${at(lines)} class="lat${mine}"><span class="v">${msShort(p[2])}</span><small>${f.rps(p[1])}/s</small></td>`;
    }
    if (col.id === "top") {
      if (c.t == null) return `<td ${at(["No figure published"])} class="x">${dash("no figure published")}</td>`;
      return `<td ${at([`p99 ${f.ms(c.t)} at the top rated load`])} class="lat${mine}"><span class="v">${msShort(c.t)}</span></td>`;
    }
    const i = Number(col.id.slice(1));
    const rate = c.u![i];
    const words = `p99 under ${boundName(a.bounds[i]!)}`;
    if (rate == null) return `<td ${at([`No figure published for ${words}`])} class="x">${dash(`no figure published for ${words}`)}</td>`;
    return `<td ${at([`${f.exact(rate)} requests per second`, `The highest rated load with ${words}`])} class="held${mine}"><span class="hv"><span class="bar" aria-hidden="true"><i style="--v:${(rate / scale).toFixed(4)}"></i></span><span class="v">${f.rps(rate)}</span></span></td>`;
  };

  const body = rows
    .map((r) => {
      const def = r === a.def;
      const me = r.server === "celeris";
      const isRival = rival != null && r.id === rival.id;
      const title = def ? "Celeris default" : r.name;
      const who = me
        ? `<span class="nm">${esc(title)}</span>`
        : `<button type="button" class="nm" data-compare="${esc(ref(r, s))}" data-k="lt:${esc(r.id)}" title="Compare ${esc(r.name)} with Celeris">${label(r.name)}</button>`;
      const sub = def ? "default configuration" : me ? "" : s.configs ? r.cfg : r.lang;
      const c = cellOf(r)!;
      const cells = shown
        .map((col) => (c.u ? value(r, c, col, title) : `<td data-stop data-cell="${col.id}" class="x">${dash("no figure published")}</td>`))
        .join("");
      const cls = def ? "me def" : me ? "me" : isRival ? "rival" : isLibrary(r) ? "lib" : "";
      return `<tr${cls ? ` class="${cls}"` : ""} data-row data-server="${esc(r.id)}"><th scope="row" data-stop>${who}${isRival ? `<em class="libtag rivaltag">framework rival</em>` : me ? "" : libTag(r.kind)}${sub ? `<small>${esc(sub)}</small>` : ""}</th>${cells}</tr>`;
    });
  // Celeris and the rival lead the table, so the pair is read together.
  const pinned = body.filter((x) => /^<tr class="(me|me def|rival)"/.test(x)).sort((x, y) => Number(/class="rival"/.test(x)) - Number(/class="rival"/.test(y)));
  const rest = body.filter((x) => !pinned.includes(x));

  const unitText = perLoad
    ? "p99 response time at a fixed rate · each server’s loads are shares of its own top throughput"
    : "Highest rated load held with p99 under each bound, requests per second · Last column: p99 at the highest rated load";
  const group = perLoad ? "p99 at this share of the server’s top throughput" : "Highest rate held with p99 under";
  const chart = perLoad ? latencyChart(a, w, rated, rival, columns <= NARROW_COLUMNS) : "";
  return `${head}${chart}<div class="viewhead"><p class="unit">${unitText}</p></div>
${switcher(s, parts.map((p) => (p.length > 1 ? `${p[0]!.name} – ${p[p.length - 1]!.name}` : p[0]!.name)), "lat")}
<table class="mx lt${perLoad ? "" : " ladder"}" data-grid style="--cols:${shown.length}"><caption class="sr-only">${esc(w.name)}, ${f.archName(a.arch)}: ${group}. Servers down, in throughput order.</caption>
<thead><tr><th scope="col">Server</th>${shown.map((c) => `<th scope="col">${c.id.startsWith("u") ? `<span class="pre">under </span>` : ""}${c.name}</th>`).join("")}</tr></thead>
<tbody class="pin">${pinned.join("")}</tbody><tbody>${rest.join("")}</tbody></table>`;
}

/** Tick values of a log axis, in ms, from the data's range. */
function logTicks(lo: number, hi: number): number[] {
  const ticks: number[] = [];
  for (let d = Math.floor(Math.log10(lo)); d <= Math.ceil(Math.log10(hi)); d++) ticks.push(10 ** d);
  return ticks;
}

/**
 * p99 against offered rate, latency on a log scale: the way load tests are
 * usually read. Celeris and the framework rival are drawn over everything else,
 * labelled at their ends; the rest are thin lines for the lie of the land. The
 * table under it holds every figure, so the drawing is hidden from screen readers.
 */
function latencyChart(a: XArch, w: XWorkload, rows: XRow[], rival: XRow | null, narrow: boolean): string {
  const points = (r: XRow) => r.cells[w.id]?.l ?? [];
  const all = rows.flatMap(points);
  if (!all.length) return "";
  const W = narrow ? 340 : 960;
  const H = narrow ? 260 : 320;
  const m = { l: 46, r: narrow ? 62 : 130, t: 10, b: 34 };
  const xMax = Math.max(...all.map((p) => p[1])) * 1.02;
  const ticks = logTicks(Math.min(...all.map((p) => p[2])), Math.max(...all.map((p) => p[2])) * 1.01);
  const [lo, hi] = [ticks[0]!, ticks[ticks.length - 1]!];
  const x = (v: number) => m.l + (v / xMax) * (W - m.l - m.r);
  const y = (v: number) => m.t + (1 - (Math.log10(v) - Math.log10(lo)) / (Math.log10(hi) - Math.log10(lo) || 1)) * (H - m.t - m.b);
  const n = (v: number) => v.toFixed(1);
  const line = (r: XRow, cls: string, dots: boolean) => {
    const ps = [...points(r)].sort((p, q) => p[1] - q[1]);
    const d = ps.map((p, i) => `${i ? "L" : "M"}${n(x(p[1]))} ${n(y(p[2]))}`).join("");
    return `<g class="${cls}" data-series="${esc(r.id)}"><path d="${d}"/>${dots ? ps.map((p) => `<circle cx="${n(x(p[1]))}" cy="${n(y(p[2]))}" r="3.5"/>`).join("") : ""}</g>`;
  };
  const cel = rows.find((r) => r.id === "celeris");
  const riv = rival && rows.find((r) => r.id === rival.id);
  const context = rows.filter((r) => r !== cel && r !== riv && r.server !== "celeris").map((r) => line(r, isLibrary(r) ? "ctx lib" : "ctx", false));
  // Names at the line ends, pushed apart where they would sit on each other.
  const ends = [cel && { r: cel, name: "Celeris", cls: "me" }, riv && { r: riv, name: riv.name, cls: "rival" }]
    .flatMap((e) => {
      const last = e && [...points(e.r)].sort((p, q) => p[1] - q[1]).at(-1);
      return e && last ? [{ ...e, x: x(last[1]), y: y(last[2]) }] : [];
    })
    .sort((p, q) => p.y - q.y);
  for (let i = 1; i < ends.length; i++) ends[i]!.y = Math.max(ends[i]!.y, ends[i - 1]!.y + 14);
  const yAxis = ticks.map((t) => `<line class="grid" x1="${m.l}" x2="${W - m.r}" y1="${n(y(t))}" y2="${n(y(t))}"/><text class="tick" x="${m.l - 6}" y="${n(y(t) + 4)}" text-anchor="end">${boundName(t)}</text>`).join("");
  const xAxis = [0, 0.25, 0.5, 0.75, 1]
    .map((k) => `<text class="tick" x="${n(x(k * xMax))}" y="${H - m.b + 16}" text-anchor="${k === 0 ? "start" : "middle"}">${k === 0 ? "0" : f.rps(Math.round(k * xMax))}</text>`)
    .join("");
  return `<figure class="latchart chartcard"><svg viewBox="0 0 ${W} ${H}" aria-hidden="true" focusable="false">${yAxis}${xAxis}
<text class="tick axis" x="${n((m.l + W - m.r) / 2)}" y="${H - 4}" text-anchor="middle">offered requests per second</text>
${context.join("")}${riv ? line(riv, "rival", true) : ""}${cel ? line(cel, "me", true) : ""}
${ends.map((e) => `<text class="end ${e.cls}" x="${n(e.x + 8)}" y="${n(e.y + 4)}">${esc(e.name)}</text>`).join("")}</svg>
<figcaption class="sr-only">p99 response time against offered rate; every figure is in the table below.</figcaption></figure>`;
}

// ---- compare ----

export function findRow(a: XArch, id: string): XRow | undefined {
  return id.startsWith("c:") ? a.configs.find((r) => r.id === id.slice(2)) : a.servers.find((r) => r.id === id);
}

export const picks = (a: XArch, s: State): { id: string; row: XRow }[] =>
  s.vs.flatMap((id) => {
    const row = id === "celeris" ? undefined : findRow(a, id);
    return row ? [{ id, row }] : [];
  });

/** Over one card's workloads that both ran and that can be compared. */
export function headToHead(a: XArch, row: XRow, group: Group) {
  const t = { f: 0, l: 0, s: 0, n: 0 };
  for (const w of a.workloads.filter((x) => x.group === group)) {
    const c = row.cells[w.id];
    if (!c?.v) continue;
    t[c.v]++;
    t.n++;
  }
  return t;
}

/** The three fastest servers of the scope on the lead workload, to start a comparison from. */
const suggestions = (a: XArch, scope: Scope) => {
  const key = RANK_DEFAULT.find((id) => a.workloads.some((w) => w.id === id)) ?? a.workloads[0].id;
  return sortRows(a.servers.filter((r) => inScope(scope, { key: r.server, kind: r.kind, language: r.group })), key, false).slice(0, 3);
};

/** The head-to-head as a count, on one card of workloads. */
function summary(a: XArch, name: string, row: XRow, group: Group): string {
  // A library is shown beside Celeris and never counted.
  if (isLibrary(row)) return `<li class="h2h-card lib"><h3>Celeris and ${esc(name)}${libTag(row.kind)}</h3><p>Shown side by side, not counted.</p></li>`;
  const t = headToHead(a, row, group);
  const part = (n: number, cls: string, words: string) => `<span class="${cls}${n ? "" : " zero"}"><b>${n}</b> ${words}</span>`;
  return `<li class="h2h-card"><h3>Celeris and ${esc(name)}</h3>
${t.n ? `<p class="tally-small">${part(t.s, "n-a", "ahead")} ${part(t.l, "n-l", "level")} ${part(t.f, "n-b", "behind")}</p>` : `<p>Nothing to compare here.</p>`}</li>`;
}

function compare(a: XArch, s: State, columns: number): string {
  const chosen = picks(a, s);
  const full = chosen.length >= MAX_PICKS;
  // The server filters narrow what is offered here too.
  const pool = visibleRows(a, s).filter((r) => r.server !== "celeris");
  const options = languageChoices(a)
    .map((g) => {
      const rows = sortRows(pool.filter((r) => r.group === g.id), "name", false);
      return rows.length
        ? `<optgroup label="${esc(g.name)}">${rows.map((r) => `<option value="${esc(ref(r, s))}"${s.vs.includes(ref(r, s)) ? " disabled" : ""}>${esc(r.name)}${s.configs ? `, ${esc(r.cfg)}` : ""}</option>`).join("")}</optgroup>`
        : "";
    })
    .join("");
  const full_ = (r: XRow) => `${r.name}${r.cfg ? ` (${r.cfg})` : ""}`;
  const picker = `<div class="picker"><span class="chosen me">Celeris</span>${chosen
    .map((p) => `<button type="button" class="chosen" data-remove="${esc(p.id)}" data-k="rm:${esc(p.id)}">${esc(full_(p.row))} <span aria-hidden="true">×</span><span class="sr-only">remove</span></button>`)
    .join("")}
<label class="pick"><span class="sr-only">Add a server to compare</span><select data-add data-k="add"${full ? " disabled" : ""}><option value="">${full ? `${MAX_PICKS} of ${MAX_PICKS} added` : "Add a server…"}</option>${options}</select></label></div>`;

  if (!chosen.length) {
    return `${picker}<div class="b-empty"><p>Pick a server to put beside Celeris.</p>${suggestions(a, s.scope)
      .map((r) => `<button type="button" class="try" data-compare="${esc(r.id)}" data-k="try:${esc(r.id)}">${esc(r.name)}</button>`)
      .join(" ")}</div>`;
  }

  type Col = { row: XRow; name: string; me: boolean };
  const own: Col[] = [
    { row: celerisOf(a), name: "Celeris", me: true },
    ...(a.def ? [{ row: a.def, name: "Celeris default", me: true }] : []),
  ];
  const others: Col[] = chosen.map((p) => ({ row: p.row, name: full_(p.row), me: false }));
  // Never fewer than one chosen server in view.
  const sets = chunk(others, Math.max(1, columns - own.length));
  const cols = [...own, ...sets[Math.min(s.part, sets.length - 1)]];
  const cell = (c: XCell | undefined, col: Col, w: XWorkload) => {
    const at = `data-stop data-cell="${w.id}"${tip(`${col.name} · ${w.name}`, tipLines(c, col.me))}`;
    if (!c) return `<td ${at} class="x">${dash("not run")}</td>`;
    if (c.q === "dnf" && c.r == null) return `<td ${at} class="x">${dash("did not finish")}</td>`;
    return `<td ${at}${col.me ? ' class="me"' : isLibrary(col.row) ? ' class="lib"' : ""}><span class="c"><span class="v">${f.rps(c.r!)}${suspect(c)}</span>${col.me ? "" : cue(c)}</span><small>p99 ${msShort(c.p ?? null)}</small>${a.memoryScope === "workload" ? memoryLine(c) : ""}</td>`;
  };
  const head = (first: string) =>
    `<thead><tr><th scope="col">${first}</th>${cols.map((c) => `<th scope="col"${c.me ? ' class="me"' : isLibrary(c.row) ? ' class="lib"' : ""}>${esc(c.name)}${c.me ? "" : libTag(c.row.kind)}</th>`).join("")}</tr></thead>`;
  const cat = category(a, s);
  const tables = (cat === "all" ? a.categories.map((c) => c.id) : [cat])
    .map((id) => {
      const all = workloadsIn(a, id);
      // A row none of the chosen servers ran says nothing about the comparison: name it instead.
      const ran = all.filter((w) => others.some((o) => o.row.cells[w.id]));
      const body = ran
        .map((w) => {
          return `<tr data-row><th scope="row" data-stop><button type="button" class="nm" data-rank="${w.id}" data-k="cw:${w.id}">${esc(w.short)}</button>${mark(a, w, s.scope)}</th>${cols.map((c) => cell(c.row.cells[w.id], c, w)).join("")}</tr>`;
        })
        .join("");
      const table = ran.length
        ? `<table class="cmp" data-grid style="--cols:${cols.length}"><caption class="sr-only">${esc(catName(a, id))}: Celeris and ${esc(cols.filter((c) => !c.me).map((c) => c.name).join(", "))}, requests per second</caption>${head("Workload")}<tbody>${body}</tbody></table>`
        : "";
      return table ? `<section class="cat"><header><h2>${esc(catName(a, id))}</h2></header>${table}</section>` : "";
    })
    .join("");

  // Whole-run memory is one figure per server process: its own table, never in a workload row.
  const none = `<td class="x">${dash("not recorded")}</td>`;
  const memory =
    a.memoryScope === "run"
      ? `<section class="cat"><header><h2>Memory over the whole run</h2></header><table class="cmp" style="--cols:${cols.length}"><caption class="sr-only">Memory over the whole run</caption>${head("Figure")}
<tbody><tr><th scope="row">Peak</th>${cols.map((c) => (c.row.mem ? `<td${c.me ? ' class="me"' : ""}><span class="v">${f.mb(c.row.mem.p)}</span></td>` : none)).join("")}</tr>
<tr><th scope="row">Steady</th>${cols.map((c) => (c.row.mem?.s != null ? `<td${c.me ? ' class="me"' : ""}><span class="v">${f.mb(c.row.mem.s)}</span></td>` : none)).join("")}</tr>
<tr><th scope="row">Workloads run</th>${cols.map((c) => (c.row.mem ? `<td${c.me ? ' class="me"' : ""}><span class="v">${c.row.mem.w}</span></td>` : none)).join("")}</tr></tbody></table></section>`
      : "";

  const swap = switcher(s, sets.map((set) => set.map((c) => c.name).join(" · ")), "cmp");
  const group = groupShown(a, s);
  return `${picker}<p class="h2h-of">${GROUP_TITLES[group]}</p><ul class="h2h">${chosen.map((p) => summary(a, full_(p.row), p.row, group)).join("")}</ul><div class="viewhead">${unit()}</div>${swap}${tables}${memory}`;
}

// ---- servers ----

/** What the results file holds: some adapters record only a minimum, some nothing. */
export const recorded = (v: string) => (!v ? "–" : v.startsWith(">") ? v.replace(">=", "≥") : v);

function serversView(a: XArch, s: State): string {
  const filtered = sortRows(visibleRows(a, s), "name", false);
  const rows = [celerisOf(a), ...filtered];
  const run = a.memoryScope === "run";
  const workloads = (r: XRow) => Object.values(r.cells).filter((c) => c.r != null).length;
  const text = (v: string, label_: string) => (v ? `<td data-l="${label_}" class="code">${esc(recorded(v))}</td>` : `<td data-l="${label_}" class="x">${dash("not recorded")}</td>`);
  const row = (r: XRow, me: boolean, name: string, sub: string) =>
    `<tr${me ? ' class="me"' : isLibrary(r) ? ' class="lib"' : ""}><th scope="row">${me ? `<span class="nm">${esc(name)}</span>` : `<button type="button" class="nm" data-compare="${esc(ref(r, s))}" data-k="sv:${esc(r.id)}">${label(name)}</button>${libTag(r.kind)}`}${sub ? `<small>${esc(sub)}</small>` : ""}</th>${
      run
        ? r.mem
          ? `<td data-l="Peak, whole run">${f.mb(r.mem.p)}</td><td data-l="Steady">${r.mem.s != null ? f.mb(r.mem.s) : dash("not recorded")}</td>`
          : `<td data-l="Peak, whole run" class="x">${dash("not recorded")}</td><td data-l="Steady" class="x">${dash("not recorded")}</td>`
        : ""
    }${text(r.version, "Version")}${text(r.runtime, "Runtime")}<td data-l="Workloads">${workloads(r)}</td></tr>`;
  const body = rows.map((r, i) => {
    const me = i === 0;
    const cfg = me ? "" : s.configs ? `${r.lang}, ${r.cfg}` : r.lang;
    return row(r, me, r.name, cfg);
  });
  if (a.def) body.splice(1, 0, row(a.def, true, "Celeris", "default configuration"));
  return `${filtered.length ? "" : empty("No server matches these filters.", s)}
<table class="servers"><caption class="sr-only">Servers, versions and memory, ${f.archName(a.arch)}</caption><thead><tr><th scope="col">Server</th>${run ? '<th scope="col">Peak memory, whole run</th><th scope="col">Steady</th>' : ""}<th scope="col">Version</th><th scope="col">Runtime</th><th scope="col">Workloads run</th></tr></thead><tbody>${body.join("")}</tbody></table>`;
}

export function renderView(a: XArch, s: State, columns = MAX_COLUMNS, tips = true): string {
  withTips = tips;
  if (s.view === "rank") return rank(a, s);
  if (s.view === "latency") return latency(a, s, columns);
  if (s.view === "compare") return compare(a, s, columns);
  if (s.view === "servers") return serversView(a, s);
  return matrix(a, s, columns);
}
