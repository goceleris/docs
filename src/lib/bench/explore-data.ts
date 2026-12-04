/**
 * Build-time: the compact data set behind the explorer. Every verdict and
 * exclusion is decided here, by the same rules as the story page; the browser
 * only filters, sorts and displays.
 */
import type { CompetitorsRegistry, VersionPayload } from "../results/types";
import * as f from "./format";
import {
  categoryOf,
  configName,
  isDefaultConfig,
  languageGroup,
  languageName,
  shortName,
  workloadOrder,
  CATEGORIES,
} from "./labels";
import type { ArchModel, Kind, Result } from "./model";
import { DUPLICATE_OF, EXCLUSION_TEXT, LEVEL_BAND, LINK_LIMIT_SHARE, SCOPES, atCeiling, exclusionFor, tickCeiling, type ExclusionId, type Scope } from "./rules";
import type { XArch, XCell, XRow } from "./explore";

const round2 = (n: number) => Math.round(n * 100) / 100;

export function buildExplorerArch(model: ArchModel, p: VersionPayload, reg: CompetitorsRegistry): XArch {
  const isCeleris = (id: string) => reg.adapters[id]?.is_celeris ?? id.startsWith("celeris");
  const serverKey = (id: string) => (isCeleris(id) ? "celeris" : reg.adapters[id]?.framework || id);
  const bytes = (id: string) => model.workloads.find((w) => w.id === id)?.bodyBytes ?? 0;
  const share = (id: string, rps: number) => (model.linkBps ? (rps * bytes(id) * 8) / model.linkBps : 0);

  /** A measured (or failed) result, judged against Celeris's best on that workload. */
  const cell = (scenario: string, r: Result): XCell => {
    const w = model.workloads.find((x) => x.id === scenario)!;
    const c: XCell = { r: Math.round(r.rps), p: r.p99ms == null ? null : round2(r.p99ms) };
    if (r.suspect) c.q = "suspect";
    if (r.memory) c.m = [Math.round(r.memory.peakBytes), r.memory.steadyBytes == null ? null : Math.round(r.memory.steadyBytes)];
    const cel = w.celeris?.best;
    if (!cel) return c;
    c.d = Math.round((r.rps / cel.rps - 1) * 1000) / 1000;
    const ceiling = tickCeiling(scenario);
    if (exclusionFor(scenario, w.protocol, model.loadgen)) c.n = "loadgen";
    else if (share(scenario, r.rps) >= LINK_LIMIT_SHARE && share(scenario, cel.rps) >= LINK_LIMIT_SHARE) c.n = "link";
    else if (ceiling && atCeiling(r.rps, ceiling) && atCeiling(cel.rps, ceiling)) c.n = "tick";
    else if (cel.suspect) c.n = "suspect";
    else c.v = r.rps > cel.rps * (1 + LEVEL_BAND) ? "f" : cel.rps > r.rps * (1 + LEVEL_BAND) ? "s" : "l";
    return c;
  };

  const workloads = [...model.workloads]
    .map((w) => ({
      id: w.id,
      name: w.name,
      short: shortName(w.id),
      cat: categoryOf(w.id),
      what: w.what,
      why: Object.fromEntries(SCOPES.map((k) => [k, w.scopes[k].standing.excluded ?? ""])) as Record<Scope, ExclusionId | "">,
      dup: p.headline.scenarios.includes(DUPLICATE_OF[w.id] ?? "") || undefined,
      link: w.linkShare ? Math.round(w.linkShare * 100) : undefined,
    }))
    .sort((a, b) => workloadOrder(a.id) - workloadOrder(b.id) || a.id.localeCompare(b.id));

  // Every configuration that was measured, with its own cells.
  const resultsById = new Map<string, Record<string, Result>>();
  for (const w of model.workloads) {
    for (const e of w.entries) {
      for (const c of e.configs) (resultsById.get(c.id) ?? resultsById.set(c.id, {}).get(c.id)!)[w.id] = c;
    }
  }
  const wholeRun = (id: string) => {
    if (model.memoryScope !== "run") return undefined;
    const rows = Object.values(p.servers[id]?.scenarios ?? {}).flatMap((m) =>
      m.resources?.peak_rss_bytes ? [m.resources] : [],
    );
    if (!rows.length) return undefined;
    const peaks = rows.map((r) => r.peak_rss_bytes!.mean).sort((a, b) => a - b);
    const steady = rows.flatMap((r) => (r.steady_rss_bytes ? [r.steady_rss_bytes.mean] : [])).sort((a, b) => a - b);
    return {
      p: Math.round(peaks[Math.floor(peaks.length / 2)]),
      s: steady.length ? Math.round(steady[Math.floor(steady.length / 2)]) : null,
      w: rows.length,
    };
  };

  const serverMeta = new Map(model.servers.map((s) => [s.key, s]));
  const configs: XRow[] = [];
  for (const id of Object.keys(p.servers).sort()) {
    const key = serverKey(id);
    const server = serverMeta.get(key);
    if (!server) continue;
    const meta = reg.adapters[id];
    const cells: Record<string, XCell> = {};
    for (const [scenario, r] of Object.entries(resultsById.get(id) ?? {})) cells[scenario] = cell(scenario, r);
    for (const [scenario, m] of Object.entries(p.servers[id].scenarios)) {
      if (!cells[scenario] && m.status === "dnf") cells[scenario] = { q: "dnf" };
    }
    const kind: Kind = key === "celeris" ? "framework" : meta?.kind === "lib" || meta?.kind === "stdlib" ? meta.kind : server.kind;
    const language = key === "celeris" ? "go" : meta?.language || server.language;
    configs.push({
      id,
      server: key,
      name: server.name,
      cfg: configName(key === "celeris", meta?.engine ?? "", id),
      group: languageGroup(language),
      lang: languageName(language),
      kind: kind === "celeris" ? "framework" : kind,
      version: meta?.framework_version ?? "",
      runtime: meta?.language_version ?? "",
      mem: wholeRun(id),
      cells,
    });
  }

  /** A server row shows, per workload, the configuration the rule picks. */
  const servers: XRow[] = model.servers.map((s) => {
    const own = configs.filter((c) => c.server === s.key);
    const pick: Record<string, string> = {};
    const cells: Record<string, XCell> = {};
    for (const w of model.workloads) {
      const entry = w.entries.find((e) => e.key === s.key);
      if (entry) pick[w.id] = entry.best.id;
      const from = own.find((c) => c.id === (entry?.best.id ?? "")) ?? own.find((c) => c.cells[w.id]?.q === "dnf");
      if (from) cells[w.id] = from.cells[w.id];
    }
    const mem = model.memory.find((m) => m.key === s.key);
    const kind = s.kind === "celeris" ? "framework" : s.kind;
    return {
      id: s.key,
      server: s.key,
      name: s.name,
      cfg: "",
      group: languageGroup(s.language),
      lang: s.languageName,
      kind,
      version: s.version,
      runtime: s.runtime,
      mem: mem ? { p: Math.round(mem.peakBytes), s: mem.steadyBytes == null ? null : Math.round(mem.steadyBytes), w: mem.workloads, cfg: mem.config } : undefined,
      cells,
      pick,
    };
  });

  const def = configs.find((c) => c.server === "celeris" && isDefaultConfig(c.id)) ?? null;
  const used = new Set(workloads.map((w) => w.cat));
  return {
    arch: model.arch,
    version: model.version,
    runs: f.runSummary(model),
    setup: `${model.fabric}, load generator ${model.loadgen.join(", ")}`,
    memoryScope: model.memoryScope,
    memoryNote: f.memoryNote(model),
    runCount: model.runs,
    celerisConfigs: model.celerisConfigs,
    tallies: model.tallies,
    defaultTallies: model.defaultTallies,
    defaultMeans: f.DEFAULT_MEANS,
    reasons: EXCLUSION_TEXT,
    categories: CATEGORIES.filter((c) => used.has(c.id)).map((c) => ({ id: c.id, name: c.name })),
    workloads,
    servers,
    configs: configs.filter((c) => c !== def),
    def: def ? { ...def, cfg: "default configuration" } : null,
    configCount: configs.length,
  };
}
