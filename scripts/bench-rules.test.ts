/** The counting rule of the benchmarks and landing pages. */
import { describe, expect, test } from "bun:test";
import { join } from "node:path";
import { readFileSync } from "node:fs";
import { SCOPES, inScope, inView, standingFor, tally, verdictFor } from "../src/lib/bench/rules";
import { DUPLICATE_OF, measurable } from "../src/lib/results/publish";
import { SERVER_CLASSES } from "../src/lib/results/kinds";
import { cardFor } from "../src/lib/bench/card";
import { BETA, GROUPS, groupOf, isDefaultConfig } from "../src/lib/bench/labels";
import type { RawServerResult } from "../src/lib/results/types";
import { loadCell } from "../src/lib/results/load";
import { aggregateVersionArch } from "../src/lib/results/aggregate";
import { buildAdapterMeta, buildScenarioMeta, serverName, LANGUAGES, CATEGORY_META } from "../src/lib/results/taxonomy";
import { buildArchModel } from "../src/lib/bench/model";

const r = (id: string, rps: number, suspect = false) => ({ id, rps, suspect });

describe("standing", () => {
  test("a row with no rival is not counted (no walkovers)", () => {
    const s = standingFor({ celeris: [r("celeris", 100)], rivals: [] });
    expect(s.verdict).toBeNull();
    expect(s.excluded).toBe("no-rival");
    expect(tally([s])).toEqual({ ahead: 0, level: 0, behind: 0, counted: 0, excluded: 1 });
  });

  test("a gap within 5% is level", () => {
    expect(verdictFor(104, 100)).toBe("level");
    expect(verdictFor(100, 104)).toBe("level");
    expect(verdictFor(106, 100)).toBe("ahead");
    expect(verdictFor(100, 106)).toBe("behind");
  });

  test("a suspect Celeris result cannot claim a lead", () => {
    const only = standingFor({ celeris: [r("c", 200, true)], rivals: [r("g", 100)] });
    expect(only.verdict).toBeNull();
    const mixed = standingFor({ celeris: [r("c", 200, true), r("d", 90)], rivals: [r("g", 100)] });
    expect(mixed.verdict).toBe("behind");
  });

  test("only a web framework can be the rival; libraries are on screen and never counted", () => {
    const gin = { key: "gin", kind: "framework", language: "go" };
    const axum = { key: "axum", kind: "framework", language: "rust" };
    const gnet = { key: "gnet", kind: "lib", language: "go" };
    const std = { key: "stdhttp", kind: "stdlib", language: "go" };
    const hyper = { key: "hyper", kind: "lib", language: "rust" };
    const celeris = { key: "celeris", kind: "celeris", language: "go" };
    expect([...SCOPES]).toEqual(["go", "all"]);
    expect(SCOPES.map((k) => inScope(k, gin))).toEqual([true, true]);
    expect(SCOPES.map((k) => inScope(k, axum))).toEqual([false, true]);
    for (const lib of [gnet, std, hyper, celeris]) expect(SCOPES.map((k) => inScope(k, lib))).toEqual([false, false]);
    expect(SCOPES.map((k) => inView(k, gnet))).toEqual([true, true]);
    expect(SCOPES.map((k) => inView(k, hyper))).toEqual([false, true]);
    expect(SCOPES.map((k) => inView(k, celeris))).toEqual([false, false]);
  });

  test("a workload is counted on one card; sessions are a database client", () => {
    expect(["get-json", "get-simple-1c", "get-json-h2", "churn-close"].map(groupOf)).toEqual(["core", "core", "core", "core"]);
    expect(["driver-pg-read", "driver-redis-get", "driver-mc-set", "driver-session-rw"].map(groupOf)).toEqual(["data", "data", "data", "data"]);
    expect(["ws-echo", "sse-fanout-128"].map(groupOf)).toEqual(["realtime", "realtime"]);
    expect(groupOf("upload-new-thing")).toBe("other");
    // Whether real-time ships as beta is the owner's decision, not yet made.
    expect(BETA.realtime).toBe(false);
  });

  test("the default column is recognised by the word default", () => {
    expect(isDefaultConfig("celeris-default")).toBe(true);
    expect(isDefaultConfig("celeris-default-h1")).toBe(true);
    expect(isDefaultConfig("celeris-adaptive-h1-async")).toBe(false);
    expect(isDefaultConfig("celeris-defaults-off")).toBe(false);
  });

  test("HTTP/2 and reconnecting-client cells are published only from the loadgen fix on", () => {
    expect(measurable("get-json-h2", "h2c", "v1.4.13")).toBe(false);
    expect(measurable("churn-close", "h1", "v1.4.13")).toBe(false);
    expect(measurable("get-json-h2", "h2c", "v1.4.14")).toBe(true);
    expect(measurable("churn-close", "h1", "v1.5.0")).toBe(true);
    expect(measurable("get-json", "h1", "v1.4.13")).toBe(true);
    expect(DUPLICATE_OF["get-simple-128c"]).toBe("get-simple");
  });
});

/** The published run of 2026-08-29 on its own, with an optional edit of the raw rows. */
function modelFor(arch: string, mutate?: (rows: RawServerResult[]) => RawServerResult[]) {
  const root = join(process.cwd(), "results");
  const { cell } = loadCell(root, { version: "v1.5.8", date: "20260829", arch, runId: "run-1" }, { minDurationNs: 0 });
  if (mutate) cell!.summary.benchmarks = mutate(structuredClone(cell!.summary.benchmarks));
  const payload = aggregateVersionArch("v1.5.8", arch, [cell!], 0);
  const adapters: Record<string, ReturnType<typeof buildAdapterMeta>> = {};
  const scenarios: Record<string, ReturnType<typeof buildScenarioMeta>> = {};
  for (const sr of cell!.summary.benchmarks) {
    adapters[serverName(sr)] = buildAdapterMeta(sr);
    for (const s of Object.keys(sr.saturation_mode_rps ?? {})) scenarios[s] = buildScenarioMeta(s);
  }
  return buildArchModel(
    payload,
    { schema_version: "competitors/1", adapters, languages: LANGUAGES },
    { schema_version: "scenarios/1", scenarios, categories: CATEGORY_META },
  );
}

/**
 * The release's results page derives 11/8/1 (x86-64) and 10/6/4 (ARM64) of 20
 * from the same files, against Go frameworks. This site publishes the repeated
 * 128-connection row once, so it counts 19: put that row back, read from the raw
 * file, and the two derivations must agree.
 */
describe("published v1.5.8, run of 20260829", () => {
  const models = { x86_64: modelFor("x86_64"), arm64: modelFor("arm64") };
  const GO = ["chi", "echo", "fiber", "gin", "hertz", "iris"];

  /** Every card added up, for the cross-check against the release's own page. */
  const total = (m: ReturnType<typeof modelFor>) =>
    GROUPS.reduce(
      (t, g) => {
        for (const k of Object.keys(t) as (keyof typeof t)[]) t[k] += m.tallies[g].go[k];
        return t;
      },
      { ahead: 0, level: 0, behind: 0, counted: 0, excluded: 0 },
    );
  const withRepeated = (arch: "x86_64" | "arm64") => {
    const raw = JSON.parse(readFileSync(join(process.cwd(), "results", "v1.5.8", "20260829", arch, "summary.json"), "utf8")) as {
      benchmarks: (RawServerResult & { framework?: string })[];
    };
    const best = (keep: (r: RawServerResult & { framework?: string }) => boolean) =>
      Math.max(...raw.benchmarks.filter(keep).map((r) => r.saturation_mode_rps?.["get-simple-128c"] ?? 0));
    const t = total(models[arch]);
    t[verdictFor(best((r) => serverName(r).startsWith("celeris") && serverName(r) !== "celeris-std-h1"), best((r) => GO.includes(r.framework ?? "")))]++;
    t.counted++;
    return t;
  };

  test("against Go frameworks, x86-64", () => {
    const m = models.x86_64;
    expect(m.workloads.some((w) => w.id === "get-simple-128c")).toBe(false);
    expect(m.workloads.some((w) => w.protocol === "h2c" || w.id.startsWith("churn-"))).toBe(false);
    expect(total(m).counted).toBe(19);
    expect(withRepeated("x86_64")).toMatchObject({ ahead: 11, level: 8, behind: 1, counted: 20 });
  });

  test("against Go frameworks, ARM64", () => {
    expect(total(models.arm64).counted).toBe(19);
    expect(withRepeated("arm64")).toMatchObject({ ahead: 10, level: 6, behind: 4, counted: 20 });
  });

  test("the wider scope never gives a better verdict on a row both count", () => {
    const rank = { behind: 0, level: 1, ahead: 2 } as const;
    for (const m of Object.values(models)) {
      for (const w of m.workloads) {
        const a = w.scopes.go.standing;
        const b = w.scopes.all.standing;
        if (a.rival) expect(b.rival!.rps).toBeGreaterThanOrEqual(a.rival.rps);
        if (a.verdict && b.verdict) expect(rank[b.verdict]).toBeLessThanOrEqual(rank[a.verdict]);
      }
    }
  });

  test("a row where both sides hit the same limit is counted and comes out level", () => {
    const at = (arch: "x86_64" | "arm64", id: string) => models[arch].workloads.find((w) => w.id === id)!.scopes.all.standing;
    for (const [arch, id] of [["x86_64", "post-4k"], ["x86_64", "sse-fanout-1024"], ["x86_64", "ws-hub-broadcast-128"], ["arm64", "ws-hub-broadcast-128"]] as const) {
      expect(at(arch, id)).toMatchObject({ verdict: "level", excluded: null });
    }
    expect(at("arm64", "sse-fanout-128").verdict).toBe("behind");
  });

  /** Named here, so the test does not ask the site who is a library. */
  const LIBRARIES = new Set(["fasthttp", "gnet", "nbio", "gorilla", "stdhttp", "hyper", "bunraw", "netty"]);

  test("no library is ever the rival, on any workload, scope or card", () => {
    for (const m of Object.values(models)) {
      for (const k of SCOPES) {
        for (const w of m.workloads) {
          const { rivalEntry, standing } = w.scopes[k];
          if (rivalEntry) expect(LIBRARIES.has(rivalEntry.key), `${w.id} ${k} ${rivalEntry.key}`).toBe(false);
          if (standing.rival) expect(rivalEntry!.configs.map((c) => c.id)).toContain(standing.rival.id);
        }
        for (const g of GROUPS) {
          const card = cardFor(m, g, k);
          for (const row of card.rows) expect(m.servers.find((s) => s.name === row.rivalName)!.kind).toBe("framework");
          // The cards hold Celeris and framework rivals only: no library is on them.
          for (const s of m.servers.filter((s) => s.kind !== "framework" && s.key !== "celeris")) expect(JSON.stringify(card)).not.toContain(`"${s.name}"`);
        }
      }
    }
  });

  test("every compared server is classified, in its own words, in the page's table and the document", () => {
    const doc = readFileSync(join(process.cwd(), "docs", "benchmark-method.md"), "utf8");
    for (const m of Object.values(models)) {
      for (const s of m.servers.filter((s) => s.key !== "celeris")) {
        const c = SERVER_CLASSES[s.key]!;
        expect(c, s.key).toBeDefined();
        expect(s.kind === "framework").toBe(c.is === "framework");
        expect(LIBRARIES.has(s.key)).toBe(c.is !== "framework");
      }
    }
    for (const c of Object.values(SERVER_CLASSES)) {
      const row = doc.split("\n").find((l) => l.startsWith(`| ${c.name} |`));
      expect(row, c.name).toBeDefined();
      for (const part of [c.calls, c.source, c.is, c.note ?? ""]) expect(row).toContain(part);
    }
  });

  test("each card, counted", () => {
    const show = (m: ReturnType<typeof modelFor>) =>
      (["core", "data", "realtime"] as const).flatMap((g) =>
        SCOPES.map((k) => `${g} ${k} ${m.tallies[g][k].ahead}/${m.tallies[g][k].level}/${m.tallies[g][k].behind} of ${m.tallies[g][k].counted}`),
      );
    expect(show(models.x86_64)).toEqual([
      "core go 7/1/0 of 8",
      "core all 4/4/0 of 8",
      "data go 3/7/1 of 11",
      "data all 3/7/1 of 11",
      "realtime go 0/0/0 of 0",
      "realtime all 0/2/4 of 6",
    ]);
    expect(show(models.arm64)).toEqual([
      "core go 8/0/0 of 8",
      "core all 5/3/0 of 8",
      "data go 1/6/4 of 11",
      "data all 1/6/4 of 11",
      "realtime go 0/0/0 of 0",
      "realtime all 0/1/5 of 6",
    ]);
  });

  test("latency at rated load never moves a count", () => {
    for (const arch of ["x86_64", "arm64"] as const) {
      const without = modelFor(arch, (rows) => rows.map((r) => ({ ...r, latency_at_slo: undefined, rated_mode_p99_at_target_rps: undefined, rated_passes: undefined })));
      expect(without.tallies).toEqual(models[arch].tallies);
      expect(without.workloads.every((w) => w.entries.every((e) => e.configs.every((c) => c.rated === null)))).toBe(true);
      expect(models[arch].workloads.some((w) => w.celeris?.best.rated)).toBe(true);
      for (const group of GROUPS) for (const k of SCOPES) expect(cardFor(without, group, k)).toEqual(cardFor(models[arch], group, k));
    }
  });

  test("has no default configuration and only column-wide memory", () => {
    const m = models.x86_64;
    expect(m.defaultTallies).toBeNull();
    expect(m.workloads.every((w) => w.defaultResult === null)).toBe(true);
    expect(m.memoryScope).toBe("run");
    expect(m.memory.find((x) => x.key === "celeris")!.workloads).toBeGreaterThan(20);
  });
});

/** A made-up newer shape, built from the real rows only to exercise the code paths. */
describe("a result set with a default configuration and per-scenario memory", () => {
  const SLOWDOWN = 0.5;
  const withDefault = (rows: RawServerResult[]) => {
    const src = rows.find((r) => r.name === "celeris-adaptive-auto+upg-async")!;
    const def = structuredClone(src);
    def.name = "celeris-default";
    for (const k of Object.keys(def.saturation_mode_rps!)) def.saturation_mode_rps![k] *= SLOWDOWN;
    for (const r of [...rows, def]) {
      r.scenario_resources = Object.fromEntries(
        Object.keys(r.saturation_mode_rps ?? {}).map((s) => [s, { summary: { peak_rss_bytes: 7e7, steady_rss_bytes: 6e7 } }]),
      );
    }
    return [...rows, def];
  };

  test("the default row is found, tallied on its own and never replaces the best", () => {
    const plain = modelFor("x86_64");
    const m = modelFor("x86_64", withDefault);
    expect(m.tallies).toEqual(plain.tallies);
    expect(m.celerisConfigs).toBe(plain.celerisConfigs + 1);
    expect(m.defaultTallies!.core.go.counted).toBe(m.tallies.core.go.counted);
    expect(m.workloads.find((x) => x.id === "post-4k")!.scopes.go.defaultStanding!.verdict).toBe("behind");
    expect(m.defaultTallies!.core.go.behind).toBeGreaterThan(m.tallies.core.go.behind);
    const w = m.workloads.find((x) => x.id === "get-json")!;
    expect(w.defaultResult!.rps).toBeLessThan(w.celeris!.best.rps);
    expect(w.defaultResult!.config).toBe("default configuration");
  });

  test("per-scenario memory is used and the column-wide list is dropped", () => {
    const m = modelFor("x86_64", withDefault);
    expect(m.memoryScope).toBe("workload");
    expect(m.memory).toEqual([]);
    expect(m.defaultMemory).toBeNull();
    const w = m.workloads.find((x) => x.id === "get-json")!;
    expect(w.celeris!.best.memory).toEqual({ peakBytes: 7e7, steadyBytes: 6e7 });
  });

  test("a server with no per-scenario figure gets none, not its column-wide one", () => {
    const m = modelFor("x86_64", (rows) => {
      const out = withDefault(rows);
      delete out.find((r) => r.name === "fiber-h1")!.scenario_resources;
      return out;
    });
    const fiber = m.workloads.find((x) => x.id === "get-json")!.entries.find((e) => e.key === "fiber")!;
    expect(fiber.best.memory).toBeNull();
  });
});
