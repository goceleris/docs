/**
 * Nobody goes missing: for every architecture, workload and scope, a server
 * with a figure in the raw result files is shown by the explorer, in the
 * ranking and in the matrix. The expected sets are read from the summary files
 * directly, not through the code under test.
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

const root = join(process.cwd(), "results");
const dates = readdirSync(join(root, VERSION)).filter((d) => /^\d{8}$/.test(d)).sort();

interface Raw {
  name: string;
  framework?: string;
  saturation_mode_rps?: Record<string, number>;
}

/** workload -> servers, and workload -> configurations, that have a figure in any run. */
function rawFigures(arch: string) {
  const servers = new Map<string, Set<string>>();
  const configs = new Map<string, Set<string>>();
  for (const date of dates) {
    let text: string;
    try {
      text = readFileSync(join(root, VERSION, date, arch, "summary.json"), "utf8");
    } catch {
      continue;
    }
    for (const b of (JSON.parse(text) as { benchmarks: Raw[] }).benchmarks) {
      const server = b.name.startsWith("celeris") ? "celeris" : b.framework || b.name;
      for (const [workload, rps] of Object.entries(b.saturation_mode_rps ?? {})) {
        if (!(rps > 0)) continue;
        (servers.get(workload) ?? servers.set(workload, new Set()).get(workload)!).add(server);
        (configs.get(workload) ?? configs.set(workload, new Set()).get(workload)!).add(b.name);
      }
    }
  }
  return { servers, configs };
}

function explorer(arch: string) {
  const adapters: Record<string, ReturnType<typeof buildAdapterMeta>> = {};
  const scenarios: Record<string, ReturnType<typeof buildScenarioMeta>> = {};
  const cells = dates.flatMap((date) => {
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
  const payload = aggregateVersionArch(VERSION, arch, cells, 0);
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
      [...raw.servers.get(workload)!].filter((s) => s === "celeris" || scope === "all" || GO_FRAMEWORKS.has(s));

    test(`${arch}: the raw files name every workload the explorer has`, () => {
      expect(raw.servers.size).toBeGreaterThan(20);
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
