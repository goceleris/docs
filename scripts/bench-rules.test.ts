/** The counting rule of the benchmarks and landing pages. */
import { describe, expect, test } from "bun:test";
import { join } from "node:path";
import { exclusionFor, standingFor, tally, verdictFor } from "../src/lib/bench/rules";
import { isDefaultConfig } from "../src/lib/bench/labels";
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
 * from the same files. This site counts two rows fewer on x86-64 (the repeated
 * 128-connection row and the link-limited POST) and one fewer on ARM64 (the
 * repeated row), so: put those rows back and the two derivations must agree.
 */
describe("published v1.5.8, run of 20260829", () => {
  const withSetAside = (m: ReturnType<typeof modelFor>) => {
    const t = { ...m.tally };
    for (const w of m.workloads) {
      const why = w.standing.excluded;
      if (why !== "duplicate" && why !== "link-limit") continue;
      t[verdictFor(w.standing.celeris!.rps, w.standing.rival!.rps)]++;
      t.counted++;
    }
    return t;
  };

  test("x86-64", () => {
    const m = modelFor("x86_64");
    expect(m.tally).toMatchObject({ ahead: 10, level: 7, behind: 1, counted: 18 });
    expect(m.workloads.find((w) => w.id === "post-4k")!.standing.excluded).toBe("link-limit");
    expect(m.workloads.find((w) => w.id === "get-simple-128c")!.standing.excluded).toBe("duplicate");
    expect(m.workloads.find((w) => w.id === "get-simple-1c")!.standing.verdict).not.toBeNull();
    expect(withSetAside(m)).toMatchObject({ ahead: 11, level: 8, behind: 1, counted: 20 });
  });

  test("arm64", () => {
    const m = modelFor("arm64");
    expect(m.tally).toMatchObject({ ahead: 9, level: 6, behind: 4, counted: 19 });
    expect(m.workloads.find((w) => w.id === "post-4k")!.standing.excluded).toBeNull();
    expect(withSetAside(m)).toMatchObject({ ahead: 10, level: 6, behind: 4, counted: 20 });
  });

  test("has no default configuration and only column-wide memory", () => {
    const m = modelFor("x86_64");
    expect(m.defaultTally).toBeNull();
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
    expect(m.tally).toEqual(plain.tally);
    expect(m.celerisConfigs).toBe(plain.celerisConfigs + 1);
    // A slower default no longer fills the link on POST 4 KiB, so that row can
    // separate it from the rival and counts for the default only.
    expect(m.defaultTally!.counted).toBe(m.tally.counted + 1);
    expect(m.workloads.find((x) => x.id === "post-4k")!.defaultStanding!.verdict).toBe("behind");
    expect(m.defaultTally!.behind).toBeGreaterThan(m.tally.behind);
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
