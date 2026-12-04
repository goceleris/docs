/**
 * The explorer: state, URL, filtering and the four views, as pure functions.
 * The page calls them at build time for its first view and the browser calls
 * the same ones on every change, so there is one renderer and no framework.
 * Nothing here may import server-only code.
 */
import * as f from "./format";
import { languageGroupName, languageGroupOrder } from "./labels";
import type { ExclusionId, Tally } from "./rules";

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
  n?: "loadgen" | "link" | "suspect";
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
  why?: ExclusionId;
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
  tally: Tally;
  defaultTally: Tally | null;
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
  else if (verdict === "loadgen" || verdict === "link" || verdict === "suspect") c.n = verdict;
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
  { id: "rank", name: "Rank one workload" },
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
}

export const emptyState = (arch: string): State => ({
  view: "matrix",
  arch,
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
});

const list = (v: string | null) => [...new Set((v ?? "").split(",").filter(Boolean))];

export function parseState(search: string, arches: string[]): State {
  const p = new URLSearchParams(search);
  const arch = p.get("arch") ?? "";
  const view = p.get("view") as View;
  return {
    view: VIEWS.some((v) => v.id === view) ? view : "matrix",
    arch: arches.includes(arch) ? arch : arches[0],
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
  };
}

export function toQuery(s: State, arches: string[]): string {
  const p = new URLSearchParams();
  if (s.arch !== arches[0]) p.set("arch", s.arch);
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
  const q = p.toString().replace(/%2C/g, ",").replace(/%3A/g, ":");
  return q ? `?${q}` : "";
}

export const isGoOnly = (s: State) =>
  s.langs.length === 1 && s.langs[0] === "go" && s.kinds.length === 1 && s.kinds[0] === "framework";

/** The category in force: matrix opens on the first one, the other views on all. */
export function category(a: XArch, s: State): string {
  const known = s.cat === "all" || a.categories.some((c) => c.id === s.cat);
  if (s.cat && known) return s.cat;
  return s.view === "matrix" ? a.categories[0]?.id ?? "all" : "all";
}

// ---- filtering ----

const celerisOf = (a: XArch) => a.servers.find((r) => r.id === "celeris")!;
const matches = (r: XRow, s: State) =>
  (!s.langs.length || s.langs.includes(r.group)) &&
  (!s.kinds.length || s.kinds.includes(r.kind)) &&
  (!s.q || `${r.name} ${r.cfg} ${r.lang}`.toLowerCase().includes(s.q.trim().toLowerCase()));

/** The rows under the pinned Celeris row that pass the server filters. */
export function visibleRows(a: XArch, s: State): XRow[] {
  const pool = s.configs ? a.configs : a.servers.filter((r) => r.id !== "celeris");
  return pool.filter((r) => matches(r, s));
}

export function statusText(a: XArch, s: State): string {
  const n = visibleRows(a, s).length;
  if (s.view === "compare") {
    const offered = visibleRows(a, s).filter((r) => r.server !== "celeris").length;
    return `Comparing Celeris with ${picks(a, s).length} of at most ${MAX_PICKS} servers. The filters leave ${offered} to choose from.`;
  }
  const [shown, total, what] = s.configs
    ? [n + (a.def ? 1 : 0), a.configCount, "configurations"]
    : [n + 1, a.servers.length, "servers"];
  return `Showing ${shown} of ${total} ${what}. Celeris is always shown.`;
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

const MARKS: ExclusionId[] = ["no-rival", "duplicate", "link-limit", "loadgen-h2", "loadgen-churn", "no-celeris"];
const usedMarks = (a: XArch) => MARKS.filter((id) => a.workloads.some((w) => w.why === id));
const letter = (a: XArch, id: ExclusionId) => String.fromCharCode(97 + usedMarks(a).indexOf(id));
const mark = (a: XArch, w: XWorkload) =>
  w.why ? `<sup aria-hidden="true">${letter(a, w.why)}</sup><span class="sr-only">, not counted: ${esc(a.reasons[w.why])}</span>` : "";

/** A server's name, allowed to wrap after a slash rather than mid-word. */
const label = (name: string) => esc(name).replace(/\//g, "/<wbr>");

const tag = (r: XRow) => `${r.lang}${r.kind === "lib" ? " library" : r.kind === "stdlib" ? " standard library" : ""}`;
const ref = (r: XRow, s: State) => (s.configs ? `c:${r.id}` : r.id);
const ordinal = (n: number) => {
  const t = n % 100;
  const u = n % 10;
  return `${n}${t > 10 && t < 14 ? "th" : u === 1 ? "st" : u === 2 ? "nd" : u === 3 ? "rd" : "th"}`;
};

const CUE: Record<Verdict3, [string, string]> = {
  f: ["▲", "faster than Celeris"],
  l: ["≈", "level with Celeris"],
  s: ["▼", "slower than Celeris"],
};
const WHY_NOT: Record<string, string> = {
  loadgen: "not compared: load generator defect",
  link: "not compared: the network link limits both",
  suspect: "not compared: the Celeris result is suspect",
};

/** Shape, size of the gap and words: never colour alone. */
function cue(c: XCell): string {
  if (!c.v) return c.n ? `<span class="sr-only">, ${WHY_NOT[c.n]}</span>` : "";
  const [glyph, words] = CUE[c.v];
  const pct = c.v === "l" ? f.pct(c.d!) : `${Math.abs(Math.round(c.d! * 100))}%`;
  return `<span class="cue v-${c.v}"><i aria-hidden="true">${glyph}</i>${pct}<span class="sr-only"> ${words}</span></span>`;
}

const suspect = (c: XCell) => (c.q === "suspect" ? `<small class="warn">suspect</small>` : "");
const memoryLine = (c: XCell) =>
  c.m ? `<small>peak ${f.bytes(c.m[0])}, steady ${f.bytes(c.m[1])}</small>` : `<small>memory not recorded</small>`;
const legend = () =>
  `<p class="legend"><span class="cue v-f"><i aria-hidden="true">▲</i> faster than Celeris</span> <span class="cue v-l"><i aria-hidden="true">≈</i> within 5%</span> <span class="cue v-s"><i aria-hidden="true">▼</i> slower than Celeris</span></p>`;

function footnotes(a: XArch, shown: XWorkload[]): string {
  const ids = MARKS.filter((id) => shown.some((w) => w.why === id));
  const items = ids.map((id) => `<li><sup>${letter(a, id)}</sup> Not counted. ${esc(a.reasons[id])}.</li>`);
  return items.length ? `<ul class="marks">${items.join("")}</ul>` : "";
}

const workloadsIn = (a: XArch, cat: string) => (cat === "all" ? a.workloads : a.workloads.filter((w) => w.cat === cat));
const chunk = <T>(xs: T[], n: number) => Array.from({ length: Math.ceil(xs.length / n) }, (_, i) => xs.slice(i * n, i * n + n));
const catName = (a: XArch, id: string) => a.categories.find((c) => c.id === id)?.name ?? id;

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

function matrixCell(c: XCell | undefined, s: State, me: boolean): string {
  // `me`: a Celeris row, which is the reference and carries no cue.
  if (!c) return `<td class="x">not run</td>`;
  if (c.q === "dnf") return `<td class="x">did not finish</td>`;
  const p99 = s.p99 ? `<small>p99 ${f.ms(c.p ?? null)}</small>` : "";
  return `<td>${f.rps(c.r!)}${me ? "" : cue(c)}${suspect(c)}${p99}</td>`;
}

/**
 * One table of a category. The sort column and the rows belong to the whole
 * category (`group`), so a category split over several tables keeps one order.
 */
function matrixTable(a: XArch, s: State, cols: XWorkload[], group: XWorkload[], rows: XRow[], title: string, last: boolean): string {
  const key = s.sort === "name" || group.some((w) => w.id === s.sort) ? s.sort : group[0].id;
  const asc = key === s.sort && s.asc;
  const ranOne = (r: XRow) => group.some((w) => r.cells[w.id]);
  const sorted = sortRows(rows.filter(ranOne), key, asc);
  // With every configuration listed, a name alone would not say which one is missing.
  const absent = [...new Set(rows.filter((r) => !ranOne(r)).map((r) => (s.configs ? `${r.name} (${r.cfg})` : r.name)))].sort((a, b) =>
    a.localeCompare(b),
  );
  const arrow = (k: string) => (k !== key ? "" : `<span class="dir" aria-hidden="true">${k === "name" ? (asc ? "↑" : "↓") : asc ? "↑" : "↓"}</span>`);
  const aria = (k: string) =>
    k !== key ? "" : ` aria-sort="${(k === "name" ? !asc : asc) ? "ascending" : "descending"}"`;
  const head = [
    `<th scope="col"${aria("name")}><button type="button" data-sort="name" data-k="sort:${cols[0].id}:name">Server${arrow("name")}</button></th>`,
    ...cols.map(
      (w) =>
        `<th scope="col"${aria(w.id)}><button type="button" data-sort="${w.id}" data-k="sort:${w.id}" title="${esc(w.name)}">${esc(w.short)}${arrow(w.id)}</button>${mark(a, w)}</th>`,
    ),
  ].join("");

  const cel = celerisOf(a);
  let place = "";
  if (key !== "name" && cel.cells[key]?.r != null) {
    const above = sorted.filter((r) => r.server !== "celeris" && (r.cells[key]?.r ?? -1) > cel.cells[key].r!).length;
    const ran = sorted.filter((r) => r.server !== "celeris" && r.cells[key]?.r != null).length + 1;
    place = ` · ${ordinal(above + 1)} of ${ran} on ${esc(group.find((w) => w.id === key)!.short)}`;
  }
  const pinned =
    `<tr class="me"><th scope="row"><span class="nm">Celeris</span><small>best of ${a.celerisConfigs}${place}</small></th>${cols.map((w) => matrixCell(cel.cells[w.id], s, true)).join("")}</tr>` +
    (a.def
      ? `<tr class="me def"><th scope="row"><span class="nm">Celeris</span><small>default configuration</small></th>${cols.map((w) => matrixCell(a.def!.cells[w.id], s, true)).join("")}</tr>`
      : `<tr class="me def"><th scope="row"><span class="nm">Celeris</span><small>default configuration</small></th><td class="x" colspan="${cols.length}">not run in ${esc(a.version)}</td></tr>`);

  const body = sorted
    .map(
      (r) =>
        `<tr><th scope="row"><button type="button" class="nm" data-compare="${esc(ref(r, s))}" data-k="row:${cols[0].id}:${esc(r.id)}" title="Compare ${esc(r.name)} with Celeris">${label(r.name)}</button><small>${esc(s.configs ? r.cfg : tag(r))}</small></th>${cols.map((w) => matrixCell(r.cells[w.id], s, r.server === "celeris")).join("")}</tr>`,
    )
    .join("");

  const rankLinks = cols
    .map((w) => `<button type="button" data-rank="${w.id}" data-k="rank:${w.id}">${esc(w.short)}</button>`)
    .join("");

  return `<section><h2>${esc(title)}</h2>
<table class="mx" style="--cols:${cols.length}"><caption class="sr-only">${esc(title)}, ${f.archName(a.arch)}: requests per second, servers down, workloads across</caption>
<thead><tr>${head}</tr></thead><tbody class="pin">${pinned}</tbody><tbody>${body || `<tr><td class="x" colspan="${cols.length + 1}">${absent.length ? "No other matching server ran these workloads." : "No other server matches these filters."}</td></tr>`}</tbody></table>
${last && absent.length ? `<p class="hint absent">Ran none of these (${absent.length}): ${esc(absent.join(", "))}.</p>` : ""}
<p class="ranklinks"><span>Rank one:</span>${rankLinks}</p></section>`;
}

function matrix(a: XArch, s: State, columns: number): string {
  const cat = category(a, s);
  const rows = visibleRows(a, s);
  const cats = cat === "all" ? a.categories.map((c) => c.id) : [cat];
  const tables = cats.flatMap((id) => {
    const group = workloadsIn(a, id);
    const parts = chunk(group, columns);
    return parts.map((cols, i) =>
      matrixTable(
        a,
        s,
        cols,
        group,
        rows,
        parts.length > 1 ? `${catName(a, id)} (${i + 1} of ${parts.length})` : catName(a, id),
        i === parts.length - 1,
      ),
    );
  });
  return `${legend()}<p class="hint">Requests per second, higher is better. Select a column heading to sort, a server to compare it with Celeris.</p>${tables.join("")}${footnotes(a, workloadsIn(a, cat))}`;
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

function rank(a: XArch, s: State): string {
  const cat = category(a, s);
  const w = rankWorkload(a, s);
  const chooser =
    cat === "all"
      ? `<label class="pick">Workload <select data-workload data-k="workload">${a.categories
          .map(
            (c) =>
              `<optgroup label="${esc(c.name)}">${workloadsIn(a, c.id)
                .map((x) => `<option value="${x.id}"${x.id === w.id ? " selected" : ""}>${esc(x.name)}</option>`)
                .join("")}</optgroup>`,
          )
          .join("")}</select></label>`
      : `<div class="chips sub" role="group" aria-label="Workload">${workloadsIn(a, cat)
          .map((x) => `<button type="button" data-rank="${x.id}" data-k="w:${x.id}" aria-pressed="${x.id === w.id}">${esc(x.short)}</button>`)
          .join("")}</div>`;

  const cel = celerisOf(a);
  const rows = [cel, ...visibleRows(a, s)];
  const ran = sortRows(rows.filter((r) => r.cells[w.id]?.r != null), w.id, false);
  const max = Math.max(...ran.map((r) => r.cells[w.id].r!), a.def?.cells[w.id]?.r ?? 0, 1);
  const celCell = cel.cells[w.id];
  const celPlace = ran.indexOf(cel) + 1;

  const line = (r: XRow, c: XCell, n: string, me: boolean, title: string, sub: string) => `<li class="${me ? "me" : ""}">
<span class="n">${n}</span><span class="who">${me ? `<span class="nm">${esc(title)}</span>` : `<button type="button" class="nm" data-compare="${esc(ref(r, s))}" data-k="rk:${esc(r.id)}">${label(title)}</button>`}<small>${esc(sub)}</small></span>
<span class="bar" aria-hidden="true"><i style="width:${((c.r! / max) * 100).toFixed(1)}%"></i></span>
<span class="rps">${f.rps(c.r!)}${suspect(c)}</span><span class="vs">${me || r.server === "celeris" ? "" : cue(c)}</span><span class="p99">p99 ${f.ms(c.p ?? null)}</span>${a.memoryScope === "workload" ? `<span class="mem">${memoryLine(c)}</span>` : ""}</li>`;

  const items = ran.map((r, i) => {
    const me = r === cel;
    const picked = r.pick?.[w.id];
    const cfg = picked ? a.configs.find((c) => c.id === picked)?.cfg ?? "" : r.cfg;
    return line(r, r.cells[w.id], String(i + 1), me, r.name, me ? `best of ${a.celerisConfigs}: ${cfg}` : `${tag(r)}${cfg ? `, ${cfg}` : ""}`);
  });

  // The default configuration sits where it falls and takes no place; without a run it says so under Celeris.
  const d = a.def?.cells[w.id];
  if (a.def && d?.r != null) {
    const at = ran.findIndex((r) => r.cells[w.id].r! < d.r!);
    items.splice(at < 0 ? items.length : at, 0, line(a.def, d, "–", true, "Celeris", "default configuration"));
  } else {
    items.splice(celPlace || 0, 0, `<li class="me gap"><span class="n">–</span><span class="who"><span class="nm">Celeris</span><small>default configuration</small></span><span class="none">not run in ${esc(a.version)}</span></li>`);
  }

  const missing = (q: boolean) => rows.filter((r) => (q ? r.cells[w.id]?.q === "dnf" : !r.cells[w.id])).map((r) => r.name);
  const notes = [
    w.what ? `${w.what}.` : "",
    w.why ? `Not counted: ${a.reasons[w.why]}.` : "",
    w.link ? `Bodies sent by the load generator for the fastest result alone fill about ${w.link}% of the network link.` : "",
  ].join(" ");

  return `${chooser}<h2>${esc(w.name)}</h2><p class="hint">${esc(notes)}</p>
<p class="sum">${celCell?.r != null ? `Celeris: <b>${f.rps(celCell.r)}</b> requests per second, <b>${ordinal(celPlace)} of ${ran.length}</b> shown.` : "Celeris did not run this workload."}</p>
${legend()}<ol class="ranks">${items.join("")}</ol>
${missing(false).length ? `<p class="hint">Did not run this workload: ${esc([...new Set(missing(false))].join(", "))}.</p>` : ""}
${missing(true).length ? `<p class="hint">Did not finish: ${esc([...new Set(missing(true))].join(", "))}.</p>` : ""}
<p class="hint">p99 is the 99th-percentile response time at full load: shown, never ranked.</p>`;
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
    if (!c?.v || w.why === "duplicate") continue;
    t[c.v]++;
    t.n++;
  }
  return t;
}

/** The three fastest Go web frameworks on the lead workload, to start a comparison from. */
const suggestions = (a: XArch) => {
  const key = RANK_DEFAULT.find((id) => a.workloads.some((w) => w.id === id)) ?? a.workloads[0].id;
  return sortRows(a.servers.filter((r) => r.id !== "celeris" && r.group === "go" && r.kind === "framework"), key, false).slice(0, 3);
};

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
<p class="hint">${full ? `${MAX_PICKS} is the most side by side. Remove one to add another.` : `Celeris is always first; add up to ${MAX_PICKS} servers.`}</p>`;

  if (!chosen.length) {
    return `${picker}<p>Pick a server to put beside Celeris, or start with: ${suggestions(a)
      .map((r) => `<button type="button" class="try" data-compare="${esc(r.id)}" data-k="try:${esc(r.id)}">${esc(r.name)}</button>`)
      .join(" ")}</p>`;
  }

  const summaries = chosen
    .map((p) => {
      const t = headToHead(a, p.row);
      return `<li><b>${esc(full_(p.row))}</b>: faster than Celeris on <span class="v-f">${t.f}</span>, level on ${t.l}, slower on <span class="v-s">${t.s}</span> of ${t.n} workloads that can be compared.</li>`;
    })
    .join("");

  type Col = { row: XRow; name: string; me: boolean };
  const own: Col[] = [
    { row: celerisOf(a), name: "Celeris", me: true },
    ...(a.def ? [{ row: a.def, name: "Celeris default", me: true }] : []),
  ];
  const others: Col[] = chosen.map((p) => ({ row: p.row, name: full_(p.row), me: false }));
  // Never fewer than one chosen server per table.
  const sets = chunk(others, Math.max(1, columns - own.length)).map((part) => [...own, ...part]);
  const cell = (c: XCell | undefined, me: boolean) => {
    if (!c) return `<td class="x">not run</td>`;
    if (c.q === "dnf") return `<td class="x">did not finish</td>`;
    return `<td>${f.rps(c.r!)}${me ? "" : cue(c)}${suspect(c)}<small>p99 ${f.ms(c.p ?? null)}</small>${a.memoryScope === "workload" ? memoryLine(c) : ""}</td>`;
  };
  const head = (cols: Col[], first: string) =>
    `<thead><tr><th scope="col">${first}</th>${cols.map((c) => `<th scope="col"${c.me ? ' class="me"' : ""}>${esc(c.name)}</th>`).join("")}</tr></thead>`;
  const cat = category(a, s);
  const tables = (cat === "all" ? a.categories.map((c) => c.id) : [cat])
    .map((id) => {
      const inner = sets
        .map((cols, i) => {
          const body = workloadsIn(a, id)
            .map(
              (w) =>
                `<tr><th scope="row"><button type="button" class="nm" data-rank="${w.id}" data-k="cw:${i}:${w.id}">${esc(w.short)}</button>${mark(a, w)}</th>${cols.map((c) => cell(c.row.cells[w.id], c.me)).join("")}</tr>`,
            )
            .join("");
          return `<table class="cmp" style="--cols:${cols.length}"><caption class="sr-only">${esc(catName(a, id))}: Celeris and ${esc(cols.filter((c) => !c.me).map((c) => c.name).join(", "))}, requests per second</caption>${head(cols, "Workload")}<tbody>${body}</tbody></table>`;
        })
        .join("");
      return `<section><h2>${esc(catName(a, id))}</h2>${inner}</section>`;
    })
    .join("");

  // Whole-run memory is one figure per server process: its own table, never in a workload row.
  const memory =
    a.memoryScope === "run"
      ? `<section><h2>Memory over the whole run</h2><p class="hint">${esc(a.memoryNote)}${a.runCount > 1 ? ` Each figure is the mean of ${a.runCount} runs.` : ""}</p>${sets
          .map(
            (cols) => `<table class="cmp" style="--cols:${cols.length}"><caption class="sr-only">Whole-run memory</caption>${head(cols, "Figure")}
<tbody><tr><th scope="row">Peak</th>${cols.map((c) => (c.row.mem ? `<td>${f.bytes(c.row.mem.p)}<small>${f.wholeRunLine(c.row.mem.w)}</small></td>` : `<td class="x">not recorded</td>`)).join("")}</tr>
<tr><th scope="row">Steady</th>${cols.map((c) => (c.row.mem ? `<td>${f.bytes(c.row.mem.s)}</td>` : `<td class="x">not recorded</td>`)).join("")}</tr></tbody></table>`,
          )
          .join("")}</section>`
      : `<p class="hint">${esc(a.memoryNote)}</p>`;

  const noDefault = a.def ? "" : `<p class="hint gapline">Celeris default configuration: not run in ${esc(a.version)}.</p>`;
  return `${picker}<ul class="h2h">${summaries}</ul>${noDefault}${legend()}${tables}${memory}${footnotes(a, workloadsIn(a, cat))}<p class="hint">p99 is shown, never ranked.</p>`;
}

// ---- servers ----

/** Say what the results file holds: some adapters record only a minimum, some nothing. */
export const recorded = (v: string) =>
  !v ? "not recorded" : v.startsWith(">") ? `${v.replace(">=", "≥ ")} (minimum only)` : v;

function serversView(a: XArch, s: State): string {
  const rows = [celerisOf(a), ...sortRows(visibleRows(a, s), "name", false)];
  const run = a.memoryScope === "run";
  const workloads = (r: XRow) => Object.values(r.cells).filter((c) => c.r != null).length;
  const row = (r: XRow, me: boolean, name: string, sub: string) =>
    `<tr${me ? ' class="me"' : ""}><th scope="row">${me ? `<span class="nm">${esc(name)}</span>` : `<button type="button" class="nm" data-compare="${esc(ref(r, s))}" data-k="sv:${esc(r.id)}">${label(name)}</button>`}<small>${esc(sub)}</small></th>${
      run
        ? r.mem
          ? `<td data-l="Peak">${f.bytes(r.mem.p)}<small>${f.wholeRunLine(r.mem.w)}</small></td><td data-l="Steady">${f.bytes(r.mem.s)}</td>`
          : `<td data-l="Peak" class="x">not recorded</td><td data-l="Steady" class="x">not recorded</td>`
        : ""
    }<td data-l="Version">${esc(recorded(r.version))}</td><td data-l="Runtime">${esc(recorded(r.runtime))}</td><td data-l="Workloads">${workloads(r)}</td></tr>`;
  const body = rows.map((r, i) => {
    const me = i === 0;
    const cfg = me ? `best of ${a.celerisConfigs}${r.mem?.cfg ? `; memory: ${r.mem.cfg}` : ""}` : s.configs ? `${tag(r)}, ${r.cfg}` : `${tag(r)}${r.mem?.cfg && r.mem.cfg !== "HTTP/1" ? `; memory: ${r.mem.cfg}` : ""}`;
    return row(r, me, r.name, cfg);
  });
  const def = a.def
    ? row(a.def, true, "Celeris", "default configuration")
    : `<tr class="me"><th scope="row"><span class="nm">Celeris</span><small>default configuration</small></th><td class="x" colspan="${run ? 5 : 3}">not run in ${esc(a.version)}</td></tr>`;
  body.splice(1, 0, def);
  return `<p class="hint">${esc(a.memoryNote)}${run && a.runCount > 1 ? ` Each figure is the mean of ${a.runCount} runs.` : ""}${run ? "" : " Open a workload for the figures."}</p>
<table class="servers"><caption class="sr-only">Servers, versions and memory, ${f.archName(a.arch)}</caption><thead><tr><th scope="col">Server</th>${run ? '<th scope="col">Peak memory</th><th scope="col">Steady</th>' : ""}<th scope="col">Version</th><th scope="col">Runtime</th><th scope="col">Workloads run</th></tr></thead><tbody>${body.join("")}</tbody></table>`;
}

export function renderView(a: XArch, s: State, columns = MAX_COLUMNS): string {
  if (s.view === "rank") return rank(a, s);
  if (s.view === "compare") return compare(a, s, columns);
  if (s.view === "servers") return serversView(a, s);
  return matrix(a, s, columns);
}
