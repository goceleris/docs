/** The counting rule of the benchmarks and landing pages. */
import { describe, expect, test } from "bun:test";
import { join } from "node:path";
import { SCOPES, atCeiling, exclusionFor, inScope, standingFor, tickCeiling, tally, verdictFor } from "../src/lib/bench/rules";
import { BETA, GROUPS, groupOf, isDefaultConfig } from "../src/lib/bench/labels";
import type { RawServerResult } from "../src/lib/results/types";
import { loadCell } from "../src/lib/results/load";
import { aggregateVersionArch } from "../src/lib/results/aggregate";
import { buildAdapterMeta, buildScenarioMeta, serverName, LANGUAGES, CATEGORY_META } from "../src/lib/results/taxonomy";
import { buildArchModel } from "../src/lib/bench/model";

const r = (id: string, rps: number, suspect = false) => ({ id, rps, suspect });
const base = { scenario: "get-json", protocol: "h1", loadgenVersions: ["v1.4.14"] };

describe("standing", () => {
  test("a row with no rival is not counted (no walkovers)", () => {
    const s = standingFor({ ...base, celeris: [r("celeris", 100)], rivals: [] });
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
    const only = standingFor({ ...base, celeris: [r("c", 200, true)], rivals: [r("g", 100)] });
    expect(only.verdict).toBeNull();
    const mixed = standingFor({ ...base, celeris: [r("c", 200, true), r("d", 90)], rivals: [r("g", 100)] });
    expect(mixed.verdict).toBe("behind");
  });

  test("a row both sides fill the link on is not counted; one side alone is", () => {
    const share = (x: { rps: number }) => x.rps / 100;
    const both = standingFor({ ...base, celeris: [r("c", 91)], rivals: [r("g", 90)], linkShare: share });
    expect(both.excluded).toBe("link-limit");
    const one = standingFor({ ...base, celeris: [r("c", 91)], rivals: [r("g", 45)], linkShare: share });
    expect(one.verdict).toBe("ahead");
  });

  test("a repeated row is not counted", () => {
    const s = standingFor({ ...base, celeris: [r("c", 200)], rivals: [r("g", 100)], duplicate: true });
    expect(s.excluded).toBe("duplicate");
  });

  test("two scopes: Go frameworks, and all; Celeris is never its own rival", () => {
    const gin = { key: "gin", kind: "framework", language: "go" };
    const axum = { key: "axum", kind: "framework", language: "rust" };
    const gnet = { key: "gnet", kind: "lib", language: "go" };
    expect([...SCOPES]).toEqual(["go", "all"]);
    expect(SCOPES.map((k) => inScope(k, gin))).toEqual([true, true]);
    expect(SCOPES.map((k) => inScope(k, axum))).toEqual([false, true]);
    expect(SCOPES.map((k) => inScope(k, gnet))).toEqual([false, true]);
    expect(SCOPES.map((k) => inScope(k, { key: "celeris", kind: "celeris", language: "go" }))).toEqual([false, false]);
  });

  test("the publish tick: 1,000 per client per second, reached within the level band", () => {
    expect(tickCeiling("sse-fanout-128")).toBe(128_000);
    expect(tickCeiling("ws-hub-broadcast-1024")).toBe(1_024_000);
    expect(tickCeiling("ws-echo")).toBeNull();
    expect(atCeiling(122_000, 128_000)).toBe(true);
    expect(atCeiling(121_000, 128_000)).toBe(false);
    const s = standingFor({ ...base, scenario: "sse-fanout-128", celeris: [r("c", 126_000)], rivals: [r("g", 128_000)] });
    expect(s.excluded).toBe("tick-limit");
    const one = standingFor({ ...base, scenario: "sse-fanout-128", celeris: [r("c", 22_000)], rivals: [r("g", 128_000)] });
    expect(one.verdict).toBe("behind");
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

  test("HTTP/2 and churn rows are left out only before the loadgen fix", () => {
    expect(exclusionFor("get-json-h2", "h2c", ["v1.4.13"])).toBe("loadgen-h2");
    expect(exclusionFor("churn-close", "h1", ["v1.4.13"])).toBe("loadgen-churn");
    expect(exclusionFor("get-json-h2", "h2c", ["v1.4.14"])).toBeNull();
    expect(exclusionFor("churn-close", "h1", ["v1.5.0"])).toBeNull();
    expect(exclusionFor("get-json", "h1", ["v1.4.13"])).toBeNull();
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
 * from the same files, against Go frameworks. This site counts two rows fewer
 * on x86-64 (the repeated 128-connection row and the link-limited POST) and one
 * fewer on ARM64 (the repeated row), so: put those rows back and the two
 * derivations must agree.
 */
describe("published v1.5.8, run of 20260829", () => {
  const models = { x86_64: modelFor("x86_64"), arm64: modelFor("arm64") };

  /** Every card added up, for the cross-check against the release's own page. */
  const total = (m: ReturnType<typeof modelFor>) =>
    GROUPS.reduce(
      (t, g) => {
        for (const k of Object.keys(t) as (keyof typeof t)[]) t[k] += m.tallies[g].go[k];
        return t;
      },
      { ahead: 0, level: 0, behind: 0, counted: 0, excluded: 0 },
    );

  const withSetAside = (m: ReturnType<typeof modelFor>) => {
    const t = total(m);
    for (const w of m.workloads) {
      const st = w.scopes.go.standing;
      if (st.excluded !== "duplicate" && st.excluded !== "link-limit") continue;
      t[verdictFor(st.celeris!.rps, st.rival!.rps)]++;
      t.counted++;
    }
    return t;
  };

  test("against Go frameworks, x86-64", () => {
    const m = models.x86_64;
    const of = (id: string) => m.workloads.find((w) => w.id === id)!.scopes.go.standing;
    expect(total(m)).toMatchObject({ ahead: 10, level: 7, behind: 1, counted: 18 });
    expect(of("post-4k").excluded).toBe("link-limit");
    expect(of("get-simple-128c").excluded).toBe("duplicate");
    expect(of("get-simple-1c").verdict).not.toBeNull();
    expect(withSetAside(m)).toMatchObject({ ahead: 11, level: 8, behind: 1, counted: 20 });
  });

  test("against Go frameworks, ARM64", () => {
    const m = models.arm64;
    expect(total(m)).toMatchObject({ ahead: 9, level: 6, behind: 4, counted: 19 });
    expect(m.workloads.find((w) => w.id === "post-4k")!.scopes.go.standing.excluded).toBeNull();
    expect(withSetAside(m)).toMatchObject({ ahead: 10, level: 6, behind: 4, counted: 20 });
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

  test("each card, counted", () => {
    const show = (m: ReturnType<typeof modelFor>) =>
      (["core", "data", "realtime"] as const).flatMap((g) =>
        SCOPES.map((k) => `${g} ${k} ${m.tallies[g][k].ahead}/${m.tallies[g][k].level}/${m.tallies[g][k].behind} of ${m.tallies[g][k].counted}`),
      );
    expect(show(models.x86_64)).toEqual([
      "core go 7/0/0 of 7",
      "core all 3/4/0 of 7",
      "data go 3/7/1 of 11",
      "data all 3/7/1 of 11",
      "realtime go 0/0/0 of 0",
      "realtime all 0/0/4 of 4",
    ]);
    expect(show(models.arm64)).toEqual([
      "core go 8/0/0 of 8",
      "core all 3/5/0 of 8",
      "data go 1/6/4 of 11",
      "data all 1/6/4 of 11",
      "realtime go 0/0/0 of 0",
      "realtime all 0/0/5 of 5",
    ]);
  });

  test("a fan-out row is left out only when both sides reach the tick", () => {
    const at = (arch: "x86_64" | "arm64", id: string) => models[arch].workloads.find((w) => w.id === id)!.scopes.all.standing;
    expect(at("arm64", "ws-hub-broadcast-1024").verdict).toBe("behind");
    expect(at("arm64", "sse-fanout-128").verdict).toBe("behind");
    expect(at("x86_64", "sse-fanout-1024").excluded).toBe("tick-limit");
    expect(at("x86_64", "sse-fanout-1024").celeris!.rps).toBeGreaterThan(970_000);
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
    // A slower default no longer fills the link on POST 4 KiB, so that row can
    // separate it from the rival and counts for the default only.
    expect(m.defaultTallies!.core.go.counted).toBe(m.tallies.core.go.counted + 1);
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
