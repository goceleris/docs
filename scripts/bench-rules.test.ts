/** The counting rule of the benchmarks and landing pages. */
import { describe, expect, test } from "bun:test";
import { join } from "node:path";
import { exclusionFor, standingFor, tally, verdictFor } from "../src/lib/bench/rules";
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

  test("HTTP/2 and churn rows are left out only before the loadgen fix", () => {
    expect(exclusionFor("get-json-h2", "h2c", ["v1.4.13"])).toBe("loadgen-h2");
    expect(exclusionFor("churn-close", "h1", ["v1.4.13"])).toBe("loadgen-churn");
    expect(exclusionFor("get-json-h2", "h2c", ["v1.4.14"])).toBeNull();
    expect(exclusionFor("churn-close", "h1", ["v1.5.0"])).toBeNull();
    expect(exclusionFor("get-json", "h1", ["v1.4.13"])).toBeNull();
  });
});

/**
 * The published v1.5.8 run of 2026-08-29, on its own. The counts are the ones
 * the release's results page derives independently from the same files with the
 * same rule: 11/8/1 on x86-64 and 10/6/4 on arm64, of 20 workloads.
 */
describe("published v1.5.8, run of 20260829", () => {
  const root = join(process.cwd(), "results");
  const modelFor = (arch: string) => {
    const { cell } = loadCell(root, { version: "v1.5.8", date: "20260829", arch, runId: "run-1" }, { minDurationNs: 0 });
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
  };

  test("x86-64", () => {
    expect(modelFor("x86_64").tally).toMatchObject({ ahead: 11, level: 8, behind: 1, counted: 20 });
  });

  test("arm64", () => {
    expect(modelFor("arm64").tally).toMatchObject({ ahead: 10, level: 6, behind: 4, counted: 20 });
  });
});
