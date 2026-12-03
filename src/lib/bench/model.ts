/**
 * The view model of the benchmarks page: one entry per framework per workload,
 * built from the aggregated payload of the newest published version. Nothing
 * here is typed in by hand: versions, dates, counts and figures all come from
 * the results tree.
 */
import type {
  CompetitorsRegistry,
  ScenarioRegistry,
  VersionPayload,
} from "../results/types";
import { familyOf, frameworkName, languageName, configName, workloadLabel, type FamilyId } from "./labels";
import { fastest, standingFor, tally, type Measured, type Standing, type Tally } from "./rules";

export type Kind = "celeris" | "framework" | "stdlib" | "lib";

export interface Result extends Measured {
  config: string;
  min: number;
  max: number;
  runs: number;
  /** p99 while the server is saturated (ms). Shown, never ranked. */
  p99ms: number | null;
}

export interface Entry {
  key: string;
  name: string;
  language: string;
  languageName: string;
  kind: Kind;
  /** The fastest configuration (for Celeris: fastest native engine). */
  best: Result;
  /** Every configuration measured on this workload, fastest first. */
  configs: Result[];
}

export interface Workload {
  id: string;
  name: string;
  what: string;
  family: FamilyId;
  protocol: string;
  /** One per framework, fastest first. */
  entries: Entry[];
  celeris: Entry | null;
  standing: Standing<Result>;
  rivalEntry: Entry | null;
  /** Request-body bits/s as a share of the link, when that is large. */
  linkShare: number | null;
}

export interface Server {
  key: string;
  name: string;
  languageName: string;
  language: string;
  kind: Kind;
  version: string;
  runtime: string;
  /** Workloads this framework ran. */
  workloads: number;
}

export interface Memory {
  key: string;
  name: string;
  kind: Kind;
  config: string;
  peakBytes: number;
  steadyBytes: number | null;
  /** True when the run recorded one figure for the whole server, not per workload. */
  wholeRun: boolean;
}

export interface ArchModel {
  arch: string;
  workloads: Workload[];
  tally: Tally;
  servers: Server[];
  memory: Memory[];
  serverCount: number;
  frameworkCount: number;
  celerisConfigs: number;
  /** The most configurations any other framework was entered in. */
  otherConfigsMax: number;
  runs: number;
  firstDate: string;
  lastDate: string;
  durations: number[];
  warmups: number[];
  loadgen: string[];
  fabric: string;
  linkBps: number;
}

export interface BenchModel {
  version: string;
  arches: ArchModel[];
}

const finite = (x: unknown): x is number => typeof x === "number" && Number.isFinite(x);

const median = (xs: number[]) => {
  const s = [...xs].sort((a, b) => a - b);
  return s[Math.floor(s.length / 2)];
};

/** Median of the second half of the per-second p99 series (skips the ramp). */
function p99AtLoad(p: VersionPayload, scenario: string, server: string): number | null {
  const series = p.timeseries?.[`${scenario}|${server}`]?.p99_ms?.mean ?? [];
  const back = series.slice(Math.floor(series.length / 2)).filter((v) => finite(v) && v > 0);
  return back.length ? median(back) : null;
}

/** Request body size implied by the scenario id, used only for the link note. */
function bodyBytes(id: string): number {
  const m = /^post-(\d+)k/.exec(id);
  return m ? Number(m[1]) * 1024 : 0;
}

const uniq = <T>(xs: T[]) => [...new Set(xs)];

export function buildArchModel(
  p: VersionPayload,
  reg: CompetitorsRegistry,
  scenarios: ScenarioRegistry,
): ArchModel {
  const adapter = (id: string) => reg.adapters[id];
  const isCeleris = (id: string) => adapter(id)?.is_celeris ?? id.startsWith("celeris");
  const keyOf = (id: string) => (isCeleris(id) ? "celeris" : adapter(id)?.framework || id);
  const kindOf = (id: string): Kind => {
    if (isCeleris(id)) return "celeris";
    const k = adapter(id)?.kind;
    return k === "lib" || k === "stdlib" ? k : "framework";
  };
  const isStd = (id: string) => id === "celeris-std-h1";

  const loadgen = uniq(p.meta.runs.map((r) => r.loadgen_version).filter(Boolean));
  const linkBps = p.meta.fabric_line_rate_bps;

  const workloads: Workload[] = p.headline.scenarios.map((id) => {
    const meta = scenarios.scenarios[id];
    const label = workloadLabel(id, meta?.display_name ?? id);
    const protocol = meta?.protocol ?? "h1";

    const byFramework = new Map<string, { ids: string[]; configs: Result[] }>();
    for (const [serverId, server] of Object.entries(p.servers)) {
      const m = server.scenarios[id];
      const sat = m?.saturation_rps;
      if (!sat) continue;
      const key = keyOf(serverId);
      const group = byFramework.get(key) ?? { ids: [], configs: [] };
      group.ids.push(serverId);
      group.configs.push({
        id: serverId,
        rps: sat.mean,
        suspect: m.status === "suspect",
        config: configName(isCeleris(serverId), adapter(serverId)?.engine ?? "", serverId),
        min: sat.min,
        max: sat.max,
        runs: sat.n,
        p99ms: p99AtLoad(p, id, serverId),
      });
      byFramework.set(key, group);
    }

    const entries: Entry[] = [];
    for (const [key, g] of byFramework) {
      g.configs.sort((a, b) => b.rps - a.rps);
      const eligible = key === "celeris" ? g.configs.filter((c) => !isStd(c.id)) : g.configs;
      const best = fastest(eligible);
      if (!best) continue;
      const first = adapter(best.id);
      const language = key === "celeris" ? "go" : first?.language ?? "";
      // A framework counts as a library only if every configuration is one.
      const kinds = g.ids.map(kindOf);
      const kind: Kind = kinds.includes("framework") ? "framework" : kinds[0];
      entries.push({
        key,
        name: frameworkName(key),
        language,
        languageName: languageName(language),
        kind,
        best,
        configs: g.configs,
      });
    }
    entries.sort((a, b) => b.best.rps - a.best.rps);

    const celeris = entries.find((e) => e.key === "celeris") ?? null;
    const goFrameworks = entries.filter((e) => e.kind === "framework" && e.language === "go");
    const standing = standingFor<Result>({
      scenario: id,
      protocol,
      loadgenVersions: loadgen,
      celeris: celeris ? celeris.configs.filter((c) => !isStd(c.id)) : [],
      rivals: goFrameworks.flatMap((e) => e.configs),
    });
    const rivalEntry = standing.rival
      ? goFrameworks.find((e) => e.configs.some((c) => c.id === standing.rival!.id)) ?? null
      : null;

    const share = linkBps && entries.length ? (entries[0].best.rps * bodyBytes(id) * 8) / linkBps : 0;

    return {
      id,
      name: label.name,
      what: label.what,
      family: familyOf(meta?.category ?? ""),
      protocol,
      entries,
      celeris,
      standing,
      rivalEntry,
      linkShare: share >= 0.8 ? share : null,
    };
  });

  const servers = new Map<string, Server>();
  for (const w of workloads) {
    for (const e of w.entries) {
      let s = servers.get(e.key);
      if (!s) {
        const a = adapter(e.best.id);
        s = {
          key: e.key,
          name: e.name,
          language: e.language,
          languageName: e.languageName,
          kind: e.kind,
          version: a?.framework_version ?? "",
          runtime: a?.language_version ?? "",
          workloads: 0,
        };
        servers.set(e.key, s);
      }
      s.workloads++;
    }
  }

  // Memory. Older result schemas stamp one whole-run figure on every scenario of
  // a server; show it once and say so.
  const memory: Memory[] = [];
  for (const server of servers.values()) {
    const ids = Object.keys(p.servers).filter((id) => keyOf(id) === server.key && !(server.key === "celeris" && isStd(id)));
    const candidates = ids.flatMap((id) => {
      const rows = Object.values(p.servers[id].scenarios).flatMap((m) => (m.resources?.peak_rss_bytes ? [m.resources] : []));
      if (!rows.length) return [];
      const peaks = rows.map((r) => r.peak_rss_bytes!.mean);
      const steadies = rows.flatMap((r) => (r.steady_rss_bytes ? [r.steady_rss_bytes.mean] : []));
      return [{
        id,
        peak: median(peaks),
        steady: steadies.length ? median(steadies) : null,
        wholeRun: uniq(peaks).length === 1,
        rows: rows.length,
      }];
    });
    if (!candidates.length) continue;
    // The configuration that ran the most workloads represents the framework.
    candidates.sort((a, b) => b.rows - a.rows || a.id.localeCompare(b.id));
    const c = candidates[0];
    memory.push({
      key: server.key,
      name: server.name,
      kind: server.kind,
      config: configName(isCeleris(c.id), adapter(c.id)?.engine ?? "", c.id),
      peakBytes: c.peak,
      steadyBytes: c.steady,
      wholeRun: c.wholeRun,
    });
  }
  memory.sort((a, b) => a.peakBytes - b.peakBytes);

  const otherConfigs = new Map<string, number>();
  for (const id of Object.keys(p.servers)) {
    if (!isCeleris(id)) otherConfigs.set(keyOf(id), (otherConfigs.get(keyOf(id)) ?? 0) + 1);
  }
  const dates = [...p.meta.dates].sort();
  return {
    arch: p.arch,
    workloads,
    tally: tally(workloads.map((w) => w.standing)),
    servers: [...servers.values()].sort((a, b) => a.name.localeCompare(b.name)),
    memory,
    serverCount: p.meta.adapters,
    frameworkCount: servers.size,
    celerisConfigs: Object.keys(p.servers).filter((id) => isCeleris(id) && !isStd(id)).length,
    otherConfigsMax: Math.max(0, ...otherConfigs.values()),
    runs: p.meta.runs_included,
    firstDate: dates[0] ?? "",
    lastDate: dates[dates.length - 1] ?? "",
    durations: uniq(p.meta.runs.map((r) => r.duration_ns / 1e9)).sort((a, b) => a - b),
    warmups: uniq(p.meta.runs.map((r) => r.warmup_ns / 1e9)).sort((a, b) => a - b),
    loadgen,
    fabric: p.meta.fabric,
    linkBps,
  };
}
