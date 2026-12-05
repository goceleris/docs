/**
 * Nobody goes missing: for every architecture, workload and scope, a server
 * with a figure the set publishes is shown by the explorer, in the ranking and
 * in the matrix, and no library is ever counted. The expected sets are read from
 * the summary files directly, not through the code under test.
 */
import { describe, expect, test } from "bun:test";
import { readdirSync, readFileSync } from "node:fs";
import { join } from "node:path";
import { loadCell } from "../src/lib/results/load";
import { aggregateVersionArch } from "../src/lib/results/aggregate";
import { buildAdapterMeta, buildScenarioMeta, serverName, LANGUAGES, CATEGORY_META } from "../src/lib/results/taxonomy";
import { buildArchModel } from "../src/lib/bench/model";
import { buildExplorerArch } from "../src/lib/bench/explore-data";
import { emptyState, renderView, type State } from "../src/lib/bench/explore";
import { SCOPES, type Scope } from "../src/lib/bench/rules";

const VERSION = "v1.5.8";
const ARCHES = ["x86_64", "arm64"];
/** The Go web frameworks, named here so the test does not ask the site who they are. */
const GO_FRAMEWORKS = new Set(["chi", "echo", "fiber", "gin", "hertz", "iris"]);
/** Libraries and standard libraries, likewise. */
const LIBRARIES = new Set(["fasthttp", "gnet", "nbio", "gorilla", "stdhttp", "hyper", "bunraw", "netty"]);
const GO_LIBRARIES = new Set(["fasthttp", "gnet", "nbio", "gorilla", "stdhttp"]);

const root = join(process.cwd(), "results");
const dates = readdirSync(join(root, VERSION)).filter((d) => /^\d{8}$/.test(d)).sort();

interface Raw {
  name: string;
  framework?: string;
  saturation_mode_rps?: Record<string, number>;
  rated_mode_p99_at_target_rps?: Record<string, number>;
  latency_at_slo?: Record<string, Record<string, number>>;
}

/** workload -> servers, and workload -> configurations, that have a figure in any run. */
/** Both architectures drove from the one load generator at the same time (no run here records taking turns). */
function sharedRun(date: string, arch: string): boolean {
  const config = (d: string, a: string) => {
    try {
      return (JSON.parse(readFileSync(join(root, VERSION, d, a, "summary.json"), "utf8")) as { benchmark_config: { started_at: string; finished_at: string } }).benchmark_config;
    } catch {
      return null;
    }
  };
  const own = config(date, arch)!;
  return ARCHES.filter((a) => a !== arch).some((other) =>
    dates.some((d) => {
      const peer = config(d, other);
      return !!peer && own.started_at < peer.finished_at && peer.started_at < own.finished_at;
    }),
  );
}

function rawFigures(arch: string) {
  const servers = new Map<string, Set<string>>();
  const configs = new Map<string, Set<string>>();
  /** workload -> configurations with a published rated figure. */
  const rated = new Map<string, Set<string>>();
  for (const date of dates) {
    let text: string;
    try {
      text = readFileSync(join(root, VERSION, date, arch, "summary.json"), "utf8");
    } catch {
      continue;
    }
    const summary = JSON.parse(text) as { benchmarks: Raw[]; benchmark_config: { loadgen_version: string } };
    // loadgen before v1.4.14: its HTTP/2 and reconnecting clients were broken.
    const broken = /^v1\.4\.(\d|1[0-3])$/.test(summary.benchmark_config.loadgen_version);
    const shared = sharedRun(date, arch);
    for (const b of summary.benchmarks) {
      const server = b.name.startsWith("celeris") ? "celeris" : b.framework || b.name;
      for (const [workload, rps] of Object.entries(b.saturation_mode_rps ?? {})) {
        if (!(rps > 0)) continue;
        if (broken && (/-h2$/.test(workload) || workload.startsWith("churn-"))) continue;
        (servers.get(workload) ?? servers.set(workload, new Set()).get(workload)!).add(server);
        (configs.get(workload) ?? configs.set(workload, new Set()).get(workload)!).add(b.name);
        // Published only while the old load generator paced at or under 80k/s, the next rate up included.
        const under = (v: number) => !broken || v <= 80_000;
        const next = (v: number) => [0.25, 0.5, 0.75, 0.9].map((x) => x * rps).find((t) => t > v * 1.001) ?? 0;
        const top = (b.rated_mode_p99_at_target_rps?.[workload] ?? 0) > 0 && under(0.9 * rps);
        const ladder = Object.values(b.latency_at_slo?.[workload] ?? {}).some((v) => under(Math.max(v, next(v))));
        if (!shared && (top || ladder)) (rated.get(workload) ?? rated.set(workload, new Set()).get(workload)!).add(b.name);
      }
    }
  }
  // The 128-connection GET repeats get-simple: published once.
  if (servers.has("get-simple")) {
    servers.delete("get-simple-128c");
    configs.delete("get-simple-128c");
  }
  rated.delete("get-simple-128c");
  return { servers, configs, rated };
}

function cellsOf(arch: string, adapters: Record<string, ReturnType<typeof buildAdapterMeta>>, scenarios: Record<string, ReturnType<typeof buildScenarioMeta>>) {
  return dates.flatMap((date) => {
    let cell;
    try {
      cell = loadCell(root, { version: VERSION, date, arch, runId: "run-1" }, { minDurationNs: 0 }).cell;
    } catch {
      return [];
    }
    if (!cell) return [];
    for (const sr of cell.summary.benchmarks) {
      adapters[serverName(sr)] = buildAdapterMeta(sr);
      for (const s of Object.keys(sr.saturation_mode_rps ?? {})) scenarios[s] = buildScenarioMeta(s);
    }
    return [cell];
  });
}

function explorer(arch: string) {
  const adapters: Record<string, ReturnType<typeof buildAdapterMeta>> = {};
  const scenarios: Record<string, ReturnType<typeof buildScenarioMeta>> = {};
  const cells = cellsOf(arch, adapters, scenarios);
  const peers = ARCHES.filter((a) => a !== arch).flatMap((a) => cellsOf(a, {}, {}));
  const payload = aggregateVersionArch(VERSION, arch, cells, 0, undefined, peers);
  const reg = { schema_version: "competitors/1" as const, adapters, languages: LANGUAGES };
  const model = buildArchModel(payload, reg, { schema_version: "scenarios/1", scenarios, categories: CATEGORY_META });
  return buildExplorerArch(model, payload, reg);
}

const unescape = (s: string) => s.replace(/&amp;/g, "&");

/** Who the ranking lists. Celeris's row has no button; it is the pinned "me" row. */
function ranked(out: string): Set<string> {
  const ids = new Set([...out.matchAll(/data-k="rk:([^"]+)"/g)].map((m) => unescape(m[1]!)));
  if (/<li class="me"/.test(out)) ids.add("celeris");
  return ids;
}

/** workload -> who has a figure cell in the matrix. */
function tabled(out: string): Map<string, Set<string>> {
  const got = new Map<string, Set<string>>();
  for (const row of out.match(/<tr[^>]*data-row>[\s\S]*?<\/tr>/g) ?? []) {
    const id = row.startsWith('<tr class="me"') ? "celeris" : unescape(/data-k="row:[^:]+:([^"]+)"/.exec(row)?.[1] ?? "");
    for (const cell of row.matchAll(/<td data-stop data-cell="([^"]+)"[^>]*>(<span class="c"><span class="v">)?/g)) {
      if (cell[2]) (got.get(cell[1]!) ?? got.set(cell[1]!, new Set()).get(cell[1]!)!).add(id);
    }
  }
  return got;
}

describe("every server with a figure is shown", () => {
  for (const arch of ARCHES) {
    const data = explorer(arch);
    const raw = rawFigures(arch);
    const state = (patch: Partial<State>): State => ({ ...emptyState(arch), ...patch });
    const expected = (workload: string, scope: Scope) =>
      [...raw.servers.get(workload)!].filter((s) => s === "celeris" || scope === "all" || GO_FRAMEWORKS.has(s) || GO_LIBRARIES.has(s));

    test(`${arch}: the raw files name every workload the explorer has`, () => {
      expect(raw.servers.size).toBeGreaterThan(20);
      expect([...raw.servers.keys()].filter((w) => /-h2$|^churn-|-128c$/.test(w))).toEqual([]);
      expect(data.workloads.map((w) => w.id).sort()).toEqual([...raw.servers.keys()].sort());
    });

    for (const scope of SCOPES) {
      test(`${arch}, ${scope}: ranking`, () => {
        const missing: string[] = [];
        for (const workload of raw.servers.keys()) {
          const shown = ranked(renderView(data, state({ view: "rank", w: workload, scope, cat: "all" })));
          for (const s of expected(workload, scope)) if (!shown.has(s)) missing.push(`${workload}: ${s}`);
        }
        expect(missing).toEqual([]);
      });

      test(`${arch}, ${scope}: matrix, all categories`, () => {
        // Wide enough that no column is behind the column switcher.
        const shown = tabled(renderView(data, state({ scope, cat: "all" }), 99));
        const missing: string[] = [];
        for (const workload of raw.servers.keys()) {
          for (const s of expected(workload, scope)) if (!shown.get(workload)?.has(s)) missing.push(`${workload}: ${s}`);
        }
        expect(missing).toEqual([]);
      });
    }

    test(`${arch}: every configuration with a published rated figure has it in the latency view`, () => {
      // In v1.5.8 ARM64's only run shared the load generator: nothing rated is published for it.
      if (arch === "arm64") expect([raw.rated.size, data.configs.filter((c) => Object.values(c.cells).some((x) => x.u)).length]).toEqual([0, 0]);
      else expect(raw.rated.size).toBeGreaterThan(10);
      const missing: string[] = [];
      for (const [workload, ids] of raw.rated) {
        // A server's own row is its fastest configuration; the rest are listed one by one.
        const out = renderView(data, state({ view: "latency", w: workload, scope: "all", cat: "all", configs: true }), 99);
        const figured = new Set([...out.matchAll(/<tr[^>]*data-server="([^"]+)"[^>]*>[\s\S]*?<\/tr>/g)].filter((m) => /class="lat|class="held/.test(m[0])).map((m) => unescape(m[1]!)));
        for (const id of ids) if (!figured.has(id)) missing.push(`${workload}: ${id}`);
      }
      expect(missing).toEqual([]);
    });

    test(`${arch}: Libraries off removes every library and nothing else`, () => {
      for (const scope of SCOPES) {
        for (const workload of raw.servers.keys()) {
          const shown = ranked(renderView(data, state({ view: "rank", w: workload, scope, cat: "all", libs: false })));
          expect([...shown].sort()).toEqual(expected(workload, scope).filter((s) => !LIBRARIES.has(s)).sort());
        }
      }
    });

    test(`${arch}: no library is placed or counted`, () => {
      for (const scope of SCOPES) {
        for (const workload of raw.servers.keys()) {
          const out = renderView(data, state({ view: "rank", w: workload, scope, cat: "all" }));
          for (const li of out.match(/<li class="lib[\s\S]*?<\/li>/g) ?? []) expect(li).toContain('<span class="n"></span>');
          expect((out.match(/class="libtag"/g) ?? []).length).toBe(expected(workload, scope).filter((s) => LIBRARIES.has(s)).length);
        }
        for (const lib of expected("get-json", scope).filter((s) => LIBRARIES.has(s))) {
          const out = renderView(data, state({ view: "compare", vs: [lib], scope }));
          expect(out).toContain("Shown side by side, not counted.");
          expect(out).not.toContain("tally-small");
        }
        // A count can only come from frameworks: the explorer's equals the pages'.
        for (const group of ["core", "data", "realtime"] as const) {
          const t = data.tallies[group][scope];
          expect(t.ahead + t.level + t.behind).toBe(t.counted);
        }
      }
    });

    test(`${arch}, all: every configuration, listed separately`, () => {
      const missing: string[] = [];
      for (const [workload, ids] of raw.configs) {
        const shown = ranked(renderView(data, state({ view: "rank", w: workload, scope: "all", cat: "all", configs: true })));
        // Celeris's best configuration is the pinned row; the rest are listed.
        for (const id of ids) if (!id.startsWith("celeris") && !shown.has(id)) missing.push(`${workload}: ${id}`);
      }
      expect(missing).toEqual([]);
    });
  }
});
