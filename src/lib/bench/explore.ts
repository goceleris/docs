/**
 * The explorer: state, URL, filtering and the four views, as pure functions.
 * The page calls them at build time for its first view and the browser calls
 * the same ones on every change, so there is one renderer and no framework.
 * Nothing here may import server-only code.
 */
import * as f from "./format";
import { languageGroupName, languageGroupOrder } from "./labels";
import { SCOPES, SCOPE_NAMES, inScope, type ExclusionId, type Scope, type Tally } from "./rules";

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
  n?: "loadgen" | "link" | "tick" | "suspect";
  q?: "suspect" | "dnf";
  /** Per-scenario peak and steady memory, when the results publish them. */
  m?: [number, number | null];
}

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
  what: string;
  /** Why this workload is left out of the count, per comparison scope; "" when it counts. */
  why: Record<Scope, ExclusionId | "">;
  /** It repeats another workload exactly. */
  dup?: boolean;
  link?: number;
}

export interface XArch {
  arch: string;
  version: string;
  runs: string;
  setup: string;
  memoryScope: "workload" | "run";
  memoryNote: string;
  runCount: number;
  celerisConfigs: number;
  tallies: Record<Scope, Tally>;
  defaultTallies: Record<Scope, Tally> | null;
  defaultMeans: string;
  reasons: Record<string, string>;
  categories: { id: string; name: string }[];
  workloads: XWorkload[];
  /** One row per server, Celeris included. */
  servers: XRow[];
  /** One row per configuration (the default one apart). */
  configs: XRow[];
  def: XRow | null;
  configCount: number;
}

// ---- the packed form built into the page ----

/** [rps, p99, verdict, gap, flags, peak, steady]; 0 for a workload the row did not run. */
type PackedCell = 0 | (number | string | null)[];
type PackedRow = Omit<XRow, "cells" | "pick"> & { c?: PackedCell[]; k?: number[] };
export type PackedArch = Omit<XArch, "servers" | "configs" | "def"> & {
  servers: PackedRow[];
  configs: PackedRow[];
  def: PackedRow | null;
};

const packCell = (c: XCell | undefined): PackedCell => {
  if (!c) return 0;
  const out = [c.r ?? null, c.p ?? null, c.v ?? c.n ?? "", c.d ?? null, c.q ?? "", ...(c.m ?? [])];
  while (out.length && (out[out.length - 1] === "" || out[out.length - 1] === null)) out.pop();
  return out;
};

function unpackCell(v: PackedCell): XCell | undefined {
  if (!v) return undefined;
  const [r, p, verdict, d, q, peak, steady] = v;
  const c: XCell = {};
  if (typeof r === "number") c.r = r;
  if (r != null) c.p = typeof p === "number" ? p : null;
  if (verdict === "f" || verdict === "l" || verdict === "s") c.v = verdict;
  else if (verdict === "loadgen" || verdict === "link" || verdict === "tick" || verdict === "suspect") c.n = verdict;
  if (typeof d === "number") c.d = d;
  if (q === "suspect" || q === "dnf") c.q = q;
  if (typeof peak === "number") c.m = [peak, typeof steady === "number" ? steady : null];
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

export type View = "matrix" | "rank" | "compare" | "servers";
export const VIEWS: { id: View; name: string }[] = [
  { id: "matrix", name: "Matrix" },
  { id: "rank", name: "Ranking" },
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
  kinds: string[];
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
  kinds: [],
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
    scope: (SCOPES as readonly string[]).includes(p.get("scope") ?? "") ? (p.get("scope") as Scope) : "go",
    cat: p.get("cat") ?? "",
    langs: list(p.get("lang")),
    kinds: list(p.get("kind")),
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
  if (s.kinds.length) p.set("kind", s.kinds.join(","));
  if (s.q) p.set("q", s.q);
  if (s.configs) p.set("configs", "1");
  if (s.w && s.view === "rank") p.set("w", s.w);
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
/** Language, kind and search. */
const chips = (r: XRow, s: State) =>
  (!s.langs.length || s.langs.includes(r.group)) &&
  (!s.kinds.length || s.kinds.includes(r.kind)) &&
  (!s.q || `${r.name} ${r.cfg} ${r.lang}`.toLowerCase().includes(s.q.trim().toLowerCase()));

/**
 * The rows under the pinned Celeris row. The scope and the chips both narrow: a
 * contradiction shows nothing rather than overriding either. Celeris's own
 * configurations belong to every scope.
 */
export function visibleRows(a: XArch, s: State): XRow[] {
  const pool = s.configs ? a.configs : a.servers.filter((r) => r.id !== "celeris");
  return pool.filter(
    (r) => (r.server === "celeris" || inScope(s.scope, { key: r.server, kind: r.kind, language: r.group })) && chips(r, s),
  );
}

export function statusText(a: XArch, s: State): string {
  const n = visibleRows(a, s).length;
  if (s.view === "compare") {
    const offered = visibleRows(a, s).filter((r) => r.server !== "celeris").length;
    return `Comparing ${picks(a, s).length} of up to ${MAX_PICKS} servers with Celeris · ${offered} to choose from`;
  }
  const [shown, total, what] = s.configs
    ? [n + (a.def ? 1 : 0), a.configCount, "configurations"]
    : [n + 1, a.servers.length, "servers"];
  return `Showing ${shown} of ${total} ${what}, Celeris included · ${SCOPE_NAMES[s.scope]}`;
}

export const languageChoices = (a: XArch) =>
  [...new Set(a.servers.map((r) => r.group))]
    .sort((x, y) => languageGroupOrder(x) - languageGroupOrder(y) || x.localeCompare(y))
    .map((id) => ({ id, name: languageGroupName(id) }));

export const KIND_NAMES: Record<string, string> = {
  framework: "Web framework",
  lib: "Library",
  stdlib: "Standard library",
  runtime: "Runtime",
};
export const kindChoices = (a: XArch) =>
  ["framework", "lib", "stdlib", "runtime"]
    .filter((k) => a.servers.some((r) => r.kind === k))
    .map((id) => ({ id, name: KIND_NAMES[id] }));

// ---- shared pieces ----

export const esc = (v: string) =>
  v.replace(/[&<>"']/g, (c) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" })[c]!);

const MARKS: ExclusionId[] = ["no-rival", "duplicate", "link-limit", "tick-limit", "loadgen-h2", "loadgen-churn", "no-celeris"];
const usedMarks = (a: XArch, scope: Scope) => MARKS.filter((id) => a.workloads.some((w) => w.why[scope] === id));
const letter = (a: XArch, scope: Scope, id: ExclusionId) => String.fromCharCode(97 + usedMarks(a, scope).indexOf(id));
const mark = (a: XArch, w: XWorkload, scope: Scope) => {
  const why = w.why[scope];
  return why ? `<sup aria-hidden="true">${letter(a, scope, why)}</sup><span class="sr-only">, not counted: ${esc(a.reasons[why])}</span>` : "";
};

/** A server's name, allowed to wrap after a slash rather than mid-word. */
const label = (name: string) => esc(name).replace(/\//g, "/<wbr>");

const tag = (r: XRow) => `${r.lang}${r.kind === "lib" ? " library" : r.kind === "stdlib" ? " standard library" : ""}`;
const ref = (r: XRow, s: State) => (s.configs ? `c:${r.id}` : r.id);
const ordinal = (n: number) => {
  const t = n % 100;
  const u = n % 10;
  return `${n}${t > 10 && t < 14 ? "th" : u === 1 ? "st" : u === 2 ? "nd" : u === 3 ? "rd" : "th"}`;
};

/**
 * The cue in a server's cell speaks about Celeris, like the story page does:
 * ▲ Celeris is ahead of that server, ▼ Celeris is behind it. The key is the
 * server's standing: faster (f), level (l) or slower (s) than Celeris.
 */
const GLYPH: Record<Verdict3, [string, string]> = {
  f: ["▼", "Celeris behind"],
  l: ["≈", "level"],
  s: ["▲", "Celeris ahead"],
};
const WHY_NOT: Record<string, string> = {
  loadgen: "Not compared: the load generator had a defect here",
  link: "Not compared: the network link limits both",
  tick: "Not compared: both reach what the server's publish tick allows",
  suspect: "Not compared: the Celeris result is flagged suspect",
};

/**
 * Tint class from Celeris's side: "a" where Celeris is ahead of this server,
 * "b" where it is behind, three strengths by the size of the gap.
 */
export function tint(c: XCell | undefined): string {
  if (!c?.v) return "";
  if (c.v === "l") return "t-l";
  const gap = Math.abs(c.d!);
  return `t-${c.v === "s" ? "a" : "b"}${gap < 0.15 ? 1 : gap < 0.35 ? 2 : 3}`;
}

/** Celeris's lead over the cell's server; `d` is the server over Celeris. */
export const lead = (d: number) => 1 / (1 + d) - 1;
const gapText = (c: XCell) => (c.v === "l" ? f.pct(lead(c.d!)) : `${Math.abs(Math.round(lead(c.d!) * 100))}%`);

/** Shape, size of the gap and words: never colour alone. */
function cue(c: XCell): string {
  if (!c.v) return c.n ? `<span class="sr-only">, ${WHY_NOT[c.n]}</span>` : "";
  const [glyph, words] = GLYPH[c.v];
  return `<span class="cue v-${c.v}"><i aria-hidden="true">${glyph}</i>${gapText(c)}<span class="sr-only"> ${words}</span></span>`;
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

const suspect = (c: XCell) =>
  c.q === "suspect" ? `<span class="sus" aria-hidden="true">†</span><span class="sr-only">, flagged suspect</span>` : "";
const SUSPECT_NOTE = `<p class="hint"><span class="sus" aria-hidden="true">†</span> Flagged suspect by the harness: the run completed but went over its error budget.</p>`;
const memoryLine = (c: XCell) =>
  c.m ? `<small>peak ${f.bytes(c.m[0])}, steady ${f.bytes(c.m[1])}</small>` : `<small>memory not recorded</small>`;
/** Colour and glyph say the same thing, from Celeris's side. */
const legend = () =>
  `<p class="legend">${[
    ["k-a", "▲", "Celeris ahead"],
    ["k-b", "▼", "Celeris behind"],
    ["k-l", "≈", "Within 5%"],
  ]
    .map(([k, glyph, words]) => `<span class="key ${k}"><i aria-hidden="true">${glyph}</i> ${words}</span>`)
    .join("")}</p>`;
const noDefaultLine = (a: XArch) =>
  a.def ? "" : `<p class="defline">Celeris default configuration: not run in ${esc(a.version)}.</p>`;

function footnotes(a: XArch, shown: XWorkload[], scope: Scope): string {
  const ids = MARKS.filter((id) => shown.some((w) => w.why[scope] === id));
  const items = ids.map((id) => `<li><sup>${letter(a, scope, id)}</sup> Not counted. ${esc(a.reasons[id])}.</li>`);
  return items.length ? `<ul class="marks">${items.join("")}</ul>` : "";
}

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
  const wider = s.scope !== "all" ? `<button type="button" data-scope="all" data-k="widen">Compare with everything</button>` : "";
  const clear = s.langs.length || s.kinds.length || s.q ? `<button type="button" data-reset data-k="reset">Clear filters</button>` : "";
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

function matrixCell(c: XCell | undefined, s: State, w: XWorkload, who: string, me: boolean, quiet: boolean): string {
  // `me`: a Celeris row, which is the reference and carries no cue.
  const at = `data-stop data-cell="${w.id}"${tip(`${who} · ${w.name}`, tipLines(c, me))}`;
  if (!c) return `<td ${at} class="x">not run</td>`;
  if (c.q === "dnf" && c.r == null) return `<td ${at} class="x">did not finish</td>`;
  const p99 = s.p99 ? `<small>p99 ${f.ms(c.p ?? null)}</small>` : "";
  return `<td ${at} class="${me ? "" : tint(c)}"><span class="v">${f.rps(c.r!)}${quiet ? "" : suspect(c)}</span>${me ? "" : cue(c)}${p99}</td>`;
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
  // With every configuration listed, a name alone would not say which one is missing.
  const absent = [...new Set(rows.filter((r) => !ranOne(r)).map((r) => (s.configs ? `${r.name} (${r.cfg})` : r.name)))].sort((a, b) =>
    a.localeCompare(b),
  );
  const cel = celerisOf(a);
  // Where most of a column is flagged suspect, say it once on the column.
  const quiet = new Set(
    cols
      .filter((w) => {
        const cells = [cel, ...sorted].flatMap((r) => r.cells[w.id] ?? []);
        return cells.length > 3 && cells.filter((c) => c.q === "suspect").length * 2 > cells.length;
      })
      .map((w) => w.id),
  );
  const arrow = (k: string) => (k !== key ? "" : `<span class="dir" aria-hidden="true">${k === "name" ? (asc ? "↑" : "↓") : asc ? "↑" : "↓"}</span>`);
  const aria = (k: string) =>
    k !== key ? "" : ` aria-sort="${(k === "name" ? !asc : asc) ? "ascending" : "descending"}"`;
  const head = [
    `<th scope="col"${aria("name")}><button type="button" data-sort="name" data-k="sort:${id}:name">Server${arrow("name")}</button></th>`,
    ...cols.map(
      (w) =>
        `<th scope="col"${aria(w.id)}><button type="button" data-sort="${w.id}" data-k="sort:${w.id}" title="${esc(w.name)}">${esc(w.short)}${arrow(w.id)}</button>${mark(a, w, s.scope)}${quiet.has(w.id) ? `<span class="sus" aria-hidden="true">†</span><span class="sr-only">, most results flagged suspect</span>` : ""}</th>`,
    ),
  ].join("");

  let place = "";
  if (key !== "name" && cel.cells[key]?.r != null) {
    const above = sorted.filter((r) => r.server !== "celeris" && (r.cells[key]?.r ?? -1) > cel.cells[key].r!).length;
    const ran = sorted.filter((r) => r.server !== "celeris" && r.cells[key]?.r != null).length + 1;
    place = ` · ${ordinal(above + 1)} of ${ran}<span class="sr-only"> on ${esc(group.find((w) => w.id === key)!.short)}</span>`;
  }
  const own = (row: XRow, cls: string, who: string, sub: string) =>
    `<tr class="${cls}" data-row><th scope="row" data-stop tabindex="-1"><span class="nm">Celeris</span><small>${sub}</small></th>${cols.map((w) => matrixCell(row.cells[w.id], s, w, who, true, quiet.has(w.id))).join("")}</tr>`;
  const pinned =
    own(cel, "me", "Celeris", `best of ${a.celerisConfigs}${place}`) +
    (a.def ? own(a.def, "me def", "Celeris default", "default configuration") : "");

  const body = sorted
    .map(
      (r) =>
        `<tr data-row><th scope="row" data-stop><button type="button" class="nm" data-compare="${esc(ref(r, s))}" data-k="row:${id}:${esc(r.id)}" title="Compare ${esc(r.name)} with Celeris">${label(r.name)}</button><small>${esc(s.configs ? r.cfg : tag(r))}</small></th>${cols.map((w) => matrixCell(r.cells[w.id], s, w, s.configs ? `${r.name} (${r.cfg})` : r.name, r.server === "celeris", quiet.has(w.id))).join("")}</tr>`,
    )
    .join("");

  const rankLinks = cols
    .map((w) => `<button type="button" data-rank="${w.id}" data-k="rank:${w.id}">${esc(w.short)}</button>`)
    .join("");
  const hidden = key !== "name" && !cols.some((w) => w.id === key) ? group.find((w) => w.id === key) : undefined;

  return `<section class="cat"><header><h2${solo ? ' class="sr-only"' : ""}>${esc(title)}</h2>${switcher(s, parts.map((p) => (p.length > 1 ? `${p[0].short} – ${p[p.length - 1].short}` : p[0].short)), id)}</header>
${hidden ? `<p class="hint">Sorted by ${esc(hidden.short)}, in the other set of columns.</p>` : ""}
<table class="mx" data-grid style="--cols:${cols.length}"><caption class="sr-only">${esc(title)}, ${f.archName(a.arch)}: requests per second, servers down, workloads across. Arrow keys move between figures.</caption>
<thead><tr>${head}</tr></thead><tbody class="pin">${pinned}</tbody><tbody>${body || `<tr><td class="x" colspan="${cols.length + 1}">${absent.length ? "No other matching server ran these workloads." : "No other server matches these filters."}</td></tr>`}</tbody></table>
<footer>${absent.length ? `<p class="hint absent">Not run by ${absent.length} of these servers: ${esc(absent.join(", "))}.</p>` : ""}
<p class="ranklinks"><span>Ranking:</span>${rankLinks}</p></footer></section>`;
}

function matrix(a: XArch, s: State, columns: number): string {
  const cat = category(a, s);
  const rows = visibleRows(a, s);
  const cats = cat === "all" ? a.categories.map((c) => c.id) : [cat];
  const none = !rows.some((r) => cats.some((id) => workloadsIn(a, id).some((w) => r.cells[w.id])));
  const nothing = none
    ? empty(rows.length ? `No server in "${SCOPE_NAMES[s.scope]}" runs these workloads. Celeris is shown below.` : "No server matches these filters. Celeris is still shown below.", s)
    : "";
  const tables = cats.map((id) => matrixTable(a, s, workloadsIn(a, id), columns, rows, catName(a, id), id, cats.length === 1)).join("");
  const shown = workloadsIn(a, cat);
  const anySuspect = shown.some((w) => [celerisOf(a), ...rows].some((r) => r.cells[w.id]?.q === "suspect"));
  return `<div class="viewhead">${legend()}</div>${nothing}${tables}${noDefaultLine(a)}<p class="hint">Requests per second, higher is better. Select a column heading to sort, a server to compare it with Celeris. ▲ ▼ and % are Celeris's lead over that server.</p>${footnotes(a, shown, s.scope)}${anySuspect ? SUSPECT_NOTE : ""}`;
}

// ---- rank one workload ----

export function rankWorkload(a: XArch, s: State): XWorkload {
  const pool = workloadsIn(a, category(a, s));
  return (
    pool.find((w) => w.id === s.w) ??
    RANK_DEFAULT.map((id) => pool.find((w) => w.id === id)).find(Boolean) ??
    pool[0]
  );
}

/** A round step so that about four gridlines cover the data, starting at zero. */
export function scale(max: number): { top: number; ticks: number[] } {
  const rough = max / 5;
  const unit = 10 ** Math.floor(Math.log10(rough || 1));
  const step = [1, 2, 2.5, 5, 10].map((m) => m * unit).find((v) => v >= rough)!;
  const count = Math.max(1, Math.ceil(max / step - 1e-9));
  return { top: step * count, ticks: Array.from({ length: count + 1 }, (_, i) => i * step) };
}

const tickText = (v: number) => (v === 0 ? "0" : v >= 1e6 ? `${+(v / 1e6).toFixed(2)}M` : v >= 1000 ? `${+(v / 1000).toFixed(1)}k` : `${v}`);

function rank(a: XArch, s: State): string {
  const cat = category(a, s);
  const w = rankWorkload(a, s);
  const menu = (cls: string, key: string) =>
    `<label class="pick ${cls}"><span>Workload</span><select data-workload data-k="${key}">${a.categories
      .map(
        (c) =>
          `<optgroup label="${esc(c.name)}">${workloadsIn(a, c.id)
            .map((x) => `<option value="${x.id}"${x.id === w.id ? " selected" : ""}>${esc(x.name)}</option>`)
            .join("")}</optgroup>`,
      )
      .join("")}</select></label>`;
  const chooser =
    cat === "all"
      ? menu("always", "workload")
      : `<div class="seg wl" role="group" aria-label="Workload">${workloadsIn(a, cat)
          .map((x) => `<button type="button" data-rank="${x.id}" data-k="w:${x.id}" aria-pressed="${x.id === w.id}">${esc(x.short)}</button>`)
          .join("")}</div>${menu("narrow", "workload-narrow")}`;

  const cel = celerisOf(a);
  const filtered = visibleRows(a, s);
  const rows = [cel, ...filtered];
  const ran = sortRows(rows.filter((r) => r.cells[w.id]?.r != null), w.id, false);
  const d = a.def?.cells[w.id];
  const axis = scale(Math.max(...ran.map((r) => r.cells[w.id].r!), d?.r ?? 0, 1));
  const celCell = cel.cells[w.id];
  const celPlace = ran.indexOf(cel) + 1;
  const width = (v: number) => ((v / axis.top) * 100).toFixed(2);

  const line = (r: XRow, c: XCell, n: string, me: boolean, title: string, sub: string, cls = me ? "me" : "") =>
    `<li class="${cls}" data-row${tip(`${title} · ${w.name}`, tipLines(c, me || r.server === "celeris"))}>
<span class="n">${n}</span><span class="who" data-stop>${me ? `<span class="nm">${esc(title)}</span>` : `<button type="button" class="nm" data-compare="${esc(ref(r, s))}" data-k="rk:${esc(r.id)}">${label(title)}</button>`}<small>${esc(sub)}</small></span>
<span class="bar" aria-hidden="true"><i style="width:${width(c.r!)}%"></i></span>
<span class="rps">${f.rps(c.r!)}${suspect(c)}</span><span class="vs ${me || r.server === "celeris" ? "" : tint(c)}">${me || r.server === "celeris" ? "" : cue(c)}</span><span class="p99">p99 ${f.ms(c.p ?? null)}</span>${a.memoryScope === "workload" ? `<span class="mem">${memoryLine(c)}</span>` : ""}</li>`;

  const items = ran.map((r, i) => {
    const me = r === cel;
    const picked = r.pick?.[w.id];
    const cfg = picked ? a.configs.find((c) => c.id === picked)?.cfg ?? "" : r.cfg;
    return line(r, r.cells[w.id], String(i + 1), me, r.name, me ? `best of ${a.celerisConfigs}: ${cfg}` : `${tag(r)}${cfg ? `, ${cfg}` : ""}`);
  });
  // The default configuration sits where it falls and takes no place in the ranking.
  if (a.def && d?.r != null) {
    const at = ran.findIndex((r) => r.cells[w.id].r! < d.r!);
    items.splice(at < 0 ? items.length : at, 0, line(a.def, d, "–", true, "Celeris", "default configuration", "me def"));
  }

  const missing = (q: boolean) => [...new Set(rows.filter((r) => (q ? r.cells[w.id]?.q === "dnf" : !r.cells[w.id])).map((r) => r.name))];
  const notes = [
    w.what ? `${w.what}.` : "",
    w.why[s.scope] ? `Not counted: ${a.reasons[w.why[s.scope] as ExclusionId]}.` : "",
    w.link ? `Bodies sent by the load generator for the fastest result alone fill about ${w.link}% of the network link.` : "",
  ].join(" ");
  const stats =
    celCell?.r != null
      ? `<div class="rankstats"><p><b>${f.rps(celCell.r)}</b><span>Celeris, requests per second</span></p><p><b>${ordinal(celPlace)}</b><span>of ${ran.length} servers shown</span></p></div>`
      : `<p class="hint">Celeris did not run this workload.</p>`;
  const noDefault = a.def ? (d?.r == null ? `<p class="defline">Celeris default configuration: did not run this workload.</p>` : "") : noDefaultLine(a);

  return `${chooser}<div class="rankhead"><div><h2>${esc(w.name)}</h2><p class="hint">${esc(notes)}</p></div>${stats}</div>${noDefault}
${ran.length > 1 ? "" : empty(`No server in "${SCOPE_NAMES[s.scope]}" matching the filters ran this workload. Only Celeris is shown.`, s)}
<div class="chartcard">${legend()}<div class="axis" aria-hidden="true">${axis.ticks.map((t) => `<span style="left:${width(t)}%">${tickText(t)}</span>`).join("")}</div>
<ol class="ranks" data-grid style="--step:${width(axis.ticks[1] ?? axis.top)}%">${items.join("")}</ol></div>
${missing(false).length ? `<p class="hint">Not run by: ${esc(missing(false).join(", "))}.</p>` : ""}
${missing(true).length ? `<p class="hint">Did not finish: ${esc(missing(true).join(", "))}.</p>` : ""}
${ran.some((r) => r.cells[w.id].q === "suspect") ? SUSPECT_NOTE : ""}
<p class="hint">Bars start at zero. ▲ ▼ and % are Celeris's lead over that server. p99 is the 99th-percentile response time at full load: shown, never ranked.</p>`;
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

/** Over the workloads both ran that can be compared, repeated rows left out. */
export function headToHead(a: XArch, row: XRow) {
  const t = { f: 0, l: 0, s: 0, n: 0 };
  for (const w of a.workloads) {
    const c = row.cells[w.id];
    if (!c?.v || w.dup) continue;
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

/** The head-to-head as a picture: a proportional bar and one mark per comparable workload. */
function summary(a: XArch, name: string, row: XRow): string {
  const t = headToHead(a, row);
  const part = (n: number, cls: string, words: string) => (n ? `<i class="${cls}" style="flex:${n}" title="${words}">${n}</i>` : "");
  const marks = a.workloads
    .flatMap((w) => {
      const c = row.cells[w.id];
      if (!c?.v || w.dup) return [];
      return [{ w, c }];
    })
    .sort((x, y) => x.c.d! - y.c.d!)
    .map(
      ({ w, c }) =>
        `<li><button type="button" class="${tint(c)}" data-rank="${w.id}" data-k="sm:${esc(row.id)}:${w.id}"${tip(`${name} · ${w.name}`, tipLines(c, false))}><span class="sr-only">${esc(w.name)}: Celeris ${c.v === "s" ? "ahead" : c.v === "f" ? "behind" : "level"}</span></button></li>`,
    )
    .join("");
  return `<li class="h2h-card"><h3>Celeris and ${esc(name)}</h3>
<div class="split" aria-hidden="true">${part(t.s, "k-a", "Celeris ahead")}${part(t.l, "k-l", "Level")}${part(t.f, "k-b", "Celeris behind")}</div>
<p>Celeris is ahead on <b>${t.s}</b>, level on <b>${t.l}</b>, behind on <b>${t.f}</b> of ${t.n} workloads that can be compared.</p>
<ul class="strip" aria-label="Each comparable workload">${marks}</ul></li>`;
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
<label class="pick"><span class="sr-only">Add a server to compare</span><select data-add data-k="add"${full ? " disabled" : ""}><option value="">Add a server…</option>${options}</select></label></div>
<p class="hint">${full ? `${MAX_PICKS} is the most side by side. Remove one to add another.` : `Celeris is always first. Add up to ${MAX_PICKS} servers.`}</p>`;

  if (!chosen.length) {
    return `${picker}<div class="b-empty"><p>Pick a server to put beside Celeris, or start with one of these:</p>${suggestions(a, s.scope)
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
  const cell = (c: XCell | undefined, col: Col, w: XWorkload, max: number) => {
    const at = `data-stop data-cell="${w.id}"${tip(`${col.name} · ${w.name}`, tipLines(c, col.me))}`;
    if (!c) return `<td ${at} class="x">not run</td>`;
    if (c.q === "dnf" && c.r == null) return `<td ${at} class="x">did not finish</td>`;
    return `<td ${at} class="${col.me ? "me" : tint(c)}"><span class="v">${f.rps(c.r!)}${suspect(c)}</span>${col.me ? "" : cue(c)}<span class="mini" aria-hidden="true"><i style="width:${((c.r! / max) * 100).toFixed(1)}%"></i></span><small>p99 ${f.ms(c.p ?? null)}</small>${a.memoryScope === "workload" ? memoryLine(c) : ""}</td>`;
  };
  const head = (first: string) =>
    `<thead><tr><th scope="col">${first}</th>${cols.map((c) => `<th scope="col"${c.me ? ' class="me"' : ""}>${esc(c.name)}</th>`).join("")}</tr></thead>`;
  const cat = category(a, s);
  const tables = (cat === "all" ? a.categories.map((c) => c.id) : [cat])
    .map((id) => {
      const all = workloadsIn(a, id);
      // A row none of the chosen servers ran says nothing about the comparison: name it instead.
      const ran = all.filter((w) => others.some((o) => o.row.cells[w.id]));
      const skipped = all.filter((w) => !ran.includes(w));
      const body = ran
        .map((w) => {
          const max = Math.max(...[...own, ...others].map((c) => c.row.cells[w.id]?.r ?? 0), 1);
          return `<tr data-row><th scope="row" data-stop><button type="button" class="nm" data-rank="${w.id}" data-k="cw:${w.id}">${esc(w.short)}</button>${mark(a, w, s.scope)}</th>${cols.map((c) => cell(c.row.cells[w.id], c, w, max)).join("")}</tr>`;
        })
        .join("");
      const table = ran.length
        ? `<table class="cmp" data-grid style="--cols:${cols.length}"><caption class="sr-only">${esc(catName(a, id))}: Celeris and ${esc(cols.filter((c) => !c.me).map((c) => c.name).join(", "))}, requests per second</caption>${head("Workload")}<tbody>${body}</tbody></table>`
        : "";
      const note = skipped.length ? `<p class="hint">Not run by any of the chosen servers: ${esc(skipped.map((w) => w.short).join(", "))}.</p>` : "";
      return `<section class="cat"><header><h2>${esc(catName(a, id))}</h2></header>${table}${note}</section>`;
    })
    .join("");

  // Whole-run memory is one figure per server process: its own table, never in a workload row.
  const memory =
    a.memoryScope === "run"
      ? `<section class="cat"><header><h2>Memory over the whole run</h2></header><p class="hint">${esc(a.memoryNote)}${a.runCount > 1 ? ` Each figure is the mean of ${a.runCount} runs.` : ""}</p><table class="cmp" style="--cols:${cols.length}"><caption class="sr-only">Whole-run memory</caption>${head("Figure")}
<tbody><tr><th scope="row">Peak<small>whole-run high-water mark</small></th>${cols.map((c) => (c.row.mem ? `<td><span class="v">${f.bytes(c.row.mem.p)}</span></td>` : `<td class="x">not recorded</td>`)).join("")}</tr>
<tr><th scope="row">Workloads<small>in that run</small></th>${cols.map((c) => (c.row.mem ? `<td><span class="v">${c.row.mem.w}</span></td>` : `<td class="x">not recorded</td>`)).join("")}</tr>
<tr><th scope="row">Steady</th>${cols.map((c) => (c.row.mem ? `<td><span class="v">${f.bytes(c.row.mem.s)}</span></td>` : `<td class="x">not recorded</td>`)).join("")}</tr></tbody></table></section>`
      : `<p class="hint">${esc(a.memoryNote)}</p>`;

  const swap = switcher(s, sets.map((set) => set.map((c) => c.name).join(" · ")), "cmp");
  return `${picker}<ul class="h2h">${chosen.map((p) => summary(a, full_(p.row), p.row)).join("")}</ul><div class="viewhead">${legend()}${noDefaultLine(a)}</div>${swap}${tables}${memory}${footnotes(a, workloadsIn(a, cat), s.scope)}<p class="hint">▲ ▼ and % are Celeris's lead over that server. p99 is shown, never ranked.</p>`;
}

// ---- servers ----

/** Say what the results file holds: some adapters record only a minimum, some nothing. */
export const recorded = (v: string) =>
  !v ? "not recorded" : v.startsWith(">") ? `${v.replace(">=", "≥ ")} (minimum only)` : v;

function serversView(a: XArch, s: State): string {
  const filtered = sortRows(visibleRows(a, s), "name", false);
  const rows = [celerisOf(a), ...filtered];
  const run = a.memoryScope === "run";
  const workloads = (r: XRow) => Object.values(r.cells).filter((c) => c.r != null).length;
  const text = (v: string, label_: string) => {
    const shown = recorded(v);
    return `<td data-l="${label_}"${shown === "not recorded" ? ' class="x"' : ""}>${esc(shown)}</td>`;
  };
  const row = (r: XRow, me: boolean, name: string, sub: string) =>
    `<tr${me ? ' class="me"' : ""}><th scope="row">${me ? `<span class="nm">${esc(name)}</span>` : `<button type="button" class="nm" data-compare="${esc(ref(r, s))}" data-k="sv:${esc(r.id)}">${label(name)}</button>`}<small>${esc(sub)}</small></th>${
      run
        ? r.mem
          ? `<td data-l="Peak, whole run">${f.bytes(r.mem.p)}</td><td data-l="Steady">${f.bytes(r.mem.s)}</td>`
          : `<td data-l="Peak, whole run" class="x">not recorded</td><td data-l="Steady" class="x">not recorded</td>`
        : ""
    }${text(r.version, "Version")}${text(r.runtime, "Runtime")}<td data-l="Workloads">${workloads(r)}</td></tr>`;
  const body = rows.map((r, i) => {
    const me = i === 0;
    const cfg = me ? `best of ${a.celerisConfigs}${r.mem?.cfg ? `; memory: ${r.mem.cfg}` : ""}` : s.configs ? `${tag(r)}, ${r.cfg}` : `${tag(r)}${r.mem?.cfg && r.mem.cfg !== "HTTP/1" ? `; memory: ${r.mem.cfg}` : ""}`;
    return row(r, me, r.name, cfg);
  });
  if (a.def) body.splice(1, 0, row(a.def, true, "Celeris", "default configuration"));
  return `${filtered.length ? "" : empty("No server matches these filters. Only Celeris is shown.", s)}
<table class="servers"><caption class="sr-only">Servers, versions and memory, ${f.archName(a.arch)}</caption><thead><tr><th scope="col">Server</th>${run ? '<th scope="col">Peak memory<small>whole-run high-water mark</small></th><th scope="col">Steady</th>' : ""}<th scope="col">Version</th><th scope="col">Runtime</th><th scope="col">Workloads run</th></tr></thead><tbody>${body.join("")}</tbody></table>
<p class="hint">${esc(a.memoryNote)}${run && a.runCount > 1 ? ` Each figure is the mean of ${a.runCount} runs.` : ""}${run ? "" : " Open a workload for the figures."}</p>${noDefaultLine(a)}`;
}

export function renderView(a: XArch, s: State, columns = MAX_COLUMNS, tips = true): string {
  withTips = tips;
  if (s.view === "rank") return rank(a, s);
  if (s.view === "compare") return compare(a, s, columns);
  if (s.view === "servers") return serversView(a, s);
  return matrix(a, s, columns);
}
