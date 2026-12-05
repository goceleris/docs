/**
 * The view model of the benchmarks page: one entry per framework per workload,
 * built from the aggregated payload of the newest published version. Nothing
 * here is typed in by hand: versions, dates, counts and figures all come from
 * the results tree.
 */
import { SLO_MS } from "../results/publish";
import type {
  CompetitorsRegistry,
  ScenarioMetrics,
  ScenarioRegistry,
  VersionPayload,
} from "../results/types";
import { GROUPS, familyOf, frameworkName, groupOf, languageName, configName, isDefaultConfig, workloadLabel, type FamilyId, type Group } from "./labels";
import { SCOPES, fastest, inScope, standingFor, tally, type Measured, type Scope, type Standing, type Tally } from "./rules";

export type Kind = "celeris" | "framework" | "stdlib" | "lib";

/**
 * Rated figures of one configuration: latency at fixed loads below saturation.
 * Shown, never counted. `loads` only exists where the results record each pass;
 * the other two are the summary every results file with rated runs carries.
 */
export interface Rated {
  loads: { fraction: number; rps: number; p99ms: number; p50ms: number | null; p999ms: number | null }[];
  /** For each of SLO_MS: the highest offered rate that stayed under it, or null. */
  under: (number | null)[];
  /** p99 at the top rated load, ms. */
  topP99ms: number | null;
}

export interface Result extends Measured {
  config: string;
  min: number;
  max: number;
  runs: number;
  /** p99 while the server is saturated (ms). Shown, never ranked. */
  p99ms: number | null;
  /** Null when the results have no rated pass for this cell. */
  rated: Rated | null;
  /** Memory during this workload's own window; null when the run has none. */
  memory: { peakBytes: number; steadyBytes: number | null } | null;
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
  /** The card it is counted on. */
  group: Group;
  protocol: string;
  /** One per framework, fastest first. */
  entries: Entry[];
  celeris: Entry | null;
  /** Celeris in its default configuration, null when the run has none. */
  defaultResult: Result | null;
  /** The counting rule applied once per comparison scope. */
  scopes: Record<Scope, ScopeStanding>;
}

export interface ScopeStanding {
  standing: Standing<Result>;
  /** The same rule for the default configuration alone; null without a default run. */
  defaultStanding: Standing<Result> | null;
  /** The fastest web framework of the scope on this workload. */
  rivalEntry: Entry | null;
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
  /** Workloads the measured configuration ran. */
  workloads: number;
}

export interface ArchModel {
  arch: string;
  version: string;
  workloads: Workload[];
  /** One count per card and scope. There is no count across cards. */
  tallies: Record<Group, Record<Scope, Tally>>;
  /** Null when the result set has no default-configuration run. */
  defaultTallies: Record<Group, Record<Scope, Tally>> | null;
  defaultMemory: Memory | null;
  /**
   * What the memory figures of this result set are. "workload": per scenario
   * (on each Result). "run": one high-water mark per server process for its
   * whole run (the `memory` list). The two are never shown together.
   */
  memoryScope: "workload" | "run";
  servers: Server[];
  memory: Memory[];
  serverCount: number;
  frameworkCount: number;
  celerisConfigs: number;
  /** The most configurations any other framework was entered in. */
  otherConfigsMax: number;
  runs: number;
  /** Run dates, oldest first, without repeats. */
  dates: string[];
  firstDate: string;
  lastDate: string;
  durations: number[];
  warmups: number[];
  loadgen: string[];
  /** How many of the runs have rated passes. */
  ratedRuns: number;
  fabric: string;
  linkBps: number;
}

export interface BenchModel {
  version: string;
  arches: ArchModel[];
}

/**
 * The workload the page and the landing lead with, in order of preference:
 * fixed in advance (an ordinary JSON API call), never picked by who wins it.
 */
export const LEAD_WORKLOADS = ["get-json", "get-simple", "get-simple-1024c"];

const finite = (x: unknown): x is number => typeof x === "number" && Number.isFinite(x);

const median = (xs: number[]) => {
  const s = [...xs].sort((a, b) => a - b);
  return s[Math.floor(s.length / 2)];
};

function ratedOf(m: ScenarioMetrics): Rated | null {
  const ms = (ns: number | null | undefined) => (finite(ns) ? ns / 1e6 : null);
  const loads = (m.rated_loads ?? []).map((l) => ({ fraction: l.fraction, rps: l.rps, p99ms: l.p99_ns / 1e6, p50ms: ms(l.p50_ns), p999ms: ms(l.p999_ns) }));
  const under = SLO_MS.map((bound) => m.latency_at_slo?.[String(bound)]?.mean ?? null);
  const topP99ms = ms(m.rated_p99_ns?.mean);
  return loads.length || topP99ms != null || under.some((x) => x != null) ? { loads, under, topP99ms } : null;
}

/** Median of the second half of the per-second p99 series (skips the ramp). */
function p99AtLoad(p: VersionPayload, scenario: string, server: string): number | null {
  const series = p.timeseries?.[`${scenario}|${server}`]?.p99_ms?.mean ?? [];
  const back = series.slice(Math.floor(series.length / 2)).filter((v) => finite(v) && v > 0);
  return back.length ? median(back) : null;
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
        rated: ratedOf(m),
        memory: m.window_resources?.peak_rss_bytes
          ? {
              peakBytes: m.window_resources.peak_rss_bytes.mean,
              steadyBytes: m.window_resources.steady_rss_bytes?.mean ?? null,
            }
          : null,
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
    const defaultResult = celeris?.configs.find((c) => isDefaultConfig(c.id)) ?? null;
    const standIn = (scope: Scope): ScopeStanding => {
      const rivalEntries = entries.filter((e) => inScope(scope, e));
      const rivals = rivalEntries.flatMap((e) => e.configs);
      const standing = standingFor<Result>({
        rivals,
        celeris: celeris ? celeris.configs.filter((c) => !isStd(c.id)) : [],
      });
      return {
        standing,
        defaultStanding: defaultResult ? standingFor<Result>({ rivals, celeris: [defaultResult] }) : null,
        rivalEntry: standing.rival
          ? rivalEntries.find((e) => e.configs.some((c) => c.id === standing.rival!.id)) ?? null
          : null,
      };
    };
    const scopes = { go: standIn("go"), all: standIn("all") };

    return {
      id,
      name: label.name,
      what: label.what,
      family: familyOf(meta?.category ?? ""),
      group: groupOf(id),
      protocol,
      entries,
      celeris,
      defaultResult,
      scopes,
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

  const memoryScope = workloads.some((w) => w.entries.some((e) => e.configs.some((c) => c.memory)))
    ? "workload"
    : "run";

  // Column-wide memory, used only without per-scenario figures: one number per
  // server for its whole run, stamped by the harness onto every scenario.
  const memoryOf = (id: string) => {
    const rows = Object.values(p.servers[id].scenarios).flatMap((m) => (m.resources?.peak_rss_bytes ? [m.resources] : []));
    if (!rows.length) return null;
    const peaks = rows.map((r) => r.peak_rss_bytes!.mean);
    const steadies = rows.flatMap((r) => (r.steady_rss_bytes ? [r.steady_rss_bytes.mean] : []));
    return {
      id,
      peak: median(peaks),
      steady: steadies.length ? median(steadies) : null,
      rows: rows.length,
    };
  };
  const toMemory = (server: Server, c: NonNullable<ReturnType<typeof memoryOf>>): Memory => ({
    key: server.key,
    name: server.name,
    kind: server.kind,
    config: configName(isCeleris(c.id), adapter(c.id)?.engine ?? "", c.id),
    peakBytes: c.peak,
    steadyBytes: c.steady,
    workloads: c.rows,
  });
  const memory: Memory[] = [];
  let defaultMemory: Memory | null = null;
  for (const server of servers.values()) {
    const ids = Object.keys(p.servers).filter((id) => keyOf(id) === server.key && !(server.key === "celeris" && isStd(id)));
    const all = ids.flatMap((id) => memoryOf(id) ?? []);
    const isDefault = (c: { id: string }) => server.key === "celeris" && isDefaultConfig(c.id);
    const fallback = all.find(isDefault);
    if (fallback) defaultMemory = toMemory(server, fallback);
    // The configuration that ran the most workloads represents the framework.
    const candidates = all.filter((c) => !isDefault(c));
    if (!candidates.length) continue;
    candidates.sort((a, b) => b.rows - a.rows || a.id.localeCompare(b.id));
    memory.push(toMemory(server, candidates[0]));
  }
  memory.sort((a, b) => a.peakBytes - b.peakBytes);
  if (memoryScope === "workload") {
    memory.length = 0;
    defaultMemory = null;
  }

  const otherConfigs = new Map<string, number>();
  for (const id of Object.keys(p.servers)) {
    if (!isCeleris(id)) otherConfigs.set(keyOf(id), (otherConfigs.get(keyOf(id)) ?? 0) + 1);
  }
  const dates = [...p.meta.dates].sort();
  const hasDefault = workloads.some((w) => w.defaultResult);
  const perScope = <T>(of: (scope: Scope) => T) => Object.fromEntries(SCOPES.map((k) => [k, of(k)])) as Record<Scope, T>;
  const perGroup = <T>(of: (rows: Workload[]) => T) =>
    Object.fromEntries(GROUPS.map((g) => [g, of(workloads.filter((w) => w.group === g))])) as Record<Group, T>;
  return {
    arch: p.arch,
    version: p.version,
    workloads,
    tallies: perGroup((rows) => perScope((k) => tally(rows.map((w) => w.scopes[k].standing)))),
    defaultTallies: hasDefault
      ? perGroup((rows) => perScope((k) => tally(rows.map((w) => w.scopes[k].defaultStanding ?? { verdict: null }))))
      : null,
    defaultMemory,
    memoryScope,
    servers: [...servers.values()].sort((a, b) => a.name.localeCompare(b.name)),
    memory,
    serverCount: p.meta.adapters,
    frameworkCount: servers.size,
    celerisConfigs: Object.keys(p.servers).filter((id) => isCeleris(id) && !isStd(id)).length,
    otherConfigsMax: Math.max(0, ...otherConfigs.values()),
    runs: p.meta.runs_included,
    dates,
    firstDate: dates[0] ?? "",
    lastDate: dates[dates.length - 1] ?? "",
    durations: uniq(p.meta.runs.map((r) => r.duration_ns / 1e9)).sort((a, b) => a - b),
    warmups: uniq(p.meta.runs.map((r) => r.warmup_ns / 1e9)).sort((a, b) => a - b),
    loadgen,
    ratedRuns: p.meta.runs.filter((r) => r.rated).length,
    fabric: p.meta.fabric,
    linkBps,
  };
}
