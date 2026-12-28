/**
 * Data-layer tests (`bun test`). Covers aggregation/averaging semantics, status
 * gating, time-series combination, taxonomy derivation, comparators, and loading
 * the real preserved sample cell. Mirrors the rigor of the deleted selftest.mjs.
 */
import { test, expect, describe } from "bun:test";
import { existsSync, mkdtempSync, mkdirSync, copyFileSync, writeFileSync, readFileSync, rmSync } from "node:fs";
import { join } from "node:path";
import { tmpdir } from "node:os";
import { aggregateVersionArch } from "../src/lib/results/aggregate";
import { DROP_AFFECTED_RATED, ratedPublished } from "../src/lib/results/publish";
import {
  scenarioCategory,
  scenarioProtocol,
  buildScenarioMeta,
  buildAdapterMeta,
} from "../src/lib/results/taxonomy";
import { versionCmpDesc, runCmp, listVersions, listRuns } from "../src/lib/results/walk";
import { isSmoke, loadCell } from "../src/lib/results/load";
import type { LoadedCell, RawServerResult, RawTimeseries } from "../src/lib/results/types";

function cell(benchmarks: RawServerResult[], opts: Partial<LoadedCell> = {}): LoadedCell {
  return {
    version: "v1.0.0",
    date: "20260101",
    arch: "x86_64",
    runId: "run-1",
    dir: "",
    summary: {
      schema_version: "5.4",
      host_arch_pair: "linux/amd64",
      benchmark_config: { duration: 120e9, warmup: 30e9, loadgen_version: "v1.4.8" },
      benchmarks,
    },
    env: { schema_version: "env/1", environment: { fabric: "3-host LACP 20G" } },
    timeseries: null,
    durationNs: 120e9,
    smoke: false,
    ...opts,
  };
}

function srv(name: string, rps: Record<string, number>, extra: Partial<RawServerResult> = {}): RawServerResult {
  return {
    name,
    category: name.startsWith("celeris") ? "celeris" : "go-net-http",
    language: "go",
    saturation_mode_rps: rps,
    ...extra,
  };
}

describe("aggregation", () => {
  test("averages saturation rps across runs with spread + counts", () => {
    const cells = [
      cell([srv("celeris-iouring-h1-async", { "get-json": 100 })]),
      cell([srv("celeris-iouring-h1-async", { "get-json": 200 })]),
      cell([srv("celeris-iouring-h1-async", { "get-json": 300 })]),
    ];
    const p = aggregateVersionArch("v1.0.0", "x86_64", cells, 0);
    const m = p.servers["celeris-iouring-h1-async"].scenarios["get-json"].saturation_rps!;
    expect(m.mean).toBe(200);
    expect(m.min).toBe(100);
    expect(m.max).toBe(300);
    expect(m.n).toBe(3);
    expect(m.stddev).toBe(82); // population stddev of [100,200,300] ≈ 81.6
    expect(p.servers["celeris-iouring-h1-async"].scenarios["get-json"].status).toBe("ok");
  });

  test("status gating: not_applicable excluded, dnf counted, suspect included", () => {
    const cells = [
      cell([srv("x", { s: 100 }, { cell_statuses: { s: "ok" } })]),
      cell([srv("x", { s: 999 }, { cell_statuses: { s: "not_applicable" } })]),
      cell([srv("x", { s: 50 }, { cell_statuses: { s: "dnf" } })]),
      cell([srv("x", { s: 140 }, { cell_statuses: { s: "suspect" } })]),
    ];
    const sc = aggregateVersionArch("v1.0.0", "x86_64", cells, 0).servers["x"].scenarios["s"];
    // mean over ok(100) + suspect(140) = 120; na & dnf excluded from value
    expect(sc.saturation_rps!.mean).toBe(120);
    expect(sc.saturation_rps!.n).toBe(2);
    expect(sc.saturation_rps!.n_dnf).toBe(1);
    expect(sc.saturation_rps!.n_suspect).toBe(1);
    expect(sc.status).toBe("suspect");
  });

  test("all-not_applicable yields status not_applicable and no value", () => {
    const cells = [cell([srv("x", {}, { cell_statuses: { s: "not_applicable" } })])];
    const sc = aggregateVersionArch("v1.0.0", "x86_64", cells, 0).servers["x"].scenarios["s"];
    expect(sc.saturation_rps).toBeUndefined();
    expect(sc.status).toBe("not_applicable");
  });

  test("latency_at_slo averaged per SLO key independently", () => {
    const cells = [
      cell([srv("x", { s: 1 }, { latency_at_slo: { s: { "10": 100, "1000": 400 } } })]),
      cell([srv("x", { s: 1 }, { latency_at_slo: { s: { "1000": 600 } } })]),
    ];
    const slo = aggregateVersionArch("v1.0.0", "x86_64", cells, 0).servers["x"].scenarios["s"].latency_at_slo!;
    expect(slo["10"]).toEqual({ mean: 100, n: 1 });
    expect(slo["1000"]).toEqual({ mean: 500, n: 2 });
  });

  test("headline picks per-scenario winner + best celeris", () => {
    const cells = [
      cell([
        srv("celeris-iouring-h1-async", { "get-json": 500 }),
        srv("celeris-epoll-h1-sync", { "get-json": 400 }),
        srv("fasthttp-h1", { "get-json": 600 }),
      ]),
    ];
    const h = aggregateVersionArch("v1.0.0", "x86_64", cells, 0).headline;
    expect(h.top_by_scenario["get-json"]).toEqual({ server: "fasthttp-h1", mean_rps: 600 });
    expect(h.celeris.saturation_rps["get-json"]).toEqual({ server: "celeris-iouring-h1-async", mean: 500 });
  });

  test("combines time-series across runs into a binned cross-run band", () => {
    const mkTs = (rpsBase: number): RawTimeseries => ({
      schema_version: "timeseries/1",
      scenarios: [
        {
          scenario: "get-json",
          server: "celeris-iouring-h1-async",
          runs: [
            {
              run: 1,
              samples: [1, 2, 3, 4].map((t) => ({ t_s: t, rps: rpsBase + t, p99_ms: 1.0, errors: 0 })),
            },
          ],
          band: null,
        },
      ],
    });
    const cells = [
      cell([srv("celeris-iouring-h1-async", { "get-json": 100 })], { timeseries: mkTs(100) }),
      cell([srv("celeris-iouring-h1-async", { "get-json": 100 })], { timeseries: mkTs(200) }),
    ];
    const p = aggregateVersionArch("v1.0.0", "x86_64", cells, 0);
    const ts = p.timeseries["get-json|celeris-iouring-h1-async"];
    expect(ts).toBeDefined();
    expect(ts.n_runs).toBe(2);
    expect(ts.window_s).toBe(4);
    expect(ts.t_grid.length).toBe(4);
    expect(p.meta.has_timeseries).toBe(true);
  });

  test("empty input yields a valid empty payload", () => {
    const p = aggregateVersionArch("v1.0.0", "x86_64", [], 0);
    expect(Object.keys(p.servers).length).toBe(0);
    expect(p.headline.scenarios.length).toBe(0);
    expect(p.meta.adapters).toBe(0);
  });
});

describe("taxonomy", () => {
  test("scenario category derivation", () => {
    expect(scenarioCategory("get-json")).toBe("static");
    expect(scenarioCategory("churn-close")).toBe("static");
    expect(scenarioCategory("get-json-1c")).toBe("concurrency");
    expect(scenarioCategory("get-simple-1024c")).toBe("concurrency");
    expect(scenarioCategory("auto-mix-111")).toBe("concurrency");
    expect(scenarioCategory("driver-pg-read")).toBe("driver");
    expect(scenarioCategory("ws-echo")).toBe("streaming");
    expect(scenarioCategory("sse-fanout-128")).toBe("streaming");
    expect(scenarioCategory("tls-get-json")).toBe("tls");
  });

  test("scenario protocol derivation", () => {
    expect(scenarioProtocol("get-json")).toBe("h1");
    expect(scenarioProtocol("get-json-64k-h2")).toBe("h2c");
    expect(scenarioProtocol("auto-mix-111")).toBe("mixed");
    expect(scenarioProtocol("tls-get-json")).toBe("tls");
  });

  test("driver scenario meta gets a readable display name", () => {
    const m = buildScenarioMeta("driver-pg-update-tx");
    expect(m.category).toBe("driver");
    expect(m.display_name).toBe("Postgres · update (tx)");
  });

  test("adapter meta flags celeris + assigns a color", () => {
    const a = buildAdapterMeta({ name: "celeris-iouring-h1-async", category: "celeris", language: "go", engine: "iouring-h1-async" });
    expect(a.is_celeris).toBe(true);
    expect(a.protocol).toBe("h1");
    expect(a.color).toMatch(/^#/);
    const b = buildAdapterMeta({ name: "axum", category: "rust-tower", language: "rust", engine: "h1" });
    expect(b.is_celeris).toBe(false);
    expect(b.language).toBe("rust");
  });
});

describe("comparators + smoke", () => {
  test("versionCmpDesc newest first; releases ahead of prereleases", () => {
    expect([...["v1.4.15", "v1.5.0", "v1.4.2"].sort(versionCmpDesc)]).toEqual(["v1.5.0", "v1.4.15", "v1.4.2"]);
    expect(versionCmpDesc("v1.5.0", "v1.5.0-rc1")).toBeLessThan(0);
  });
  test("runCmp orders numeric then variant", () => {
    expect(["run-2", "run-1-rated", "run-1", "run-10"].sort(runCmp)).toEqual([
      "run-1",
      "run-1-rated",
      "run-2",
      "run-10",
    ]);
  });
  test("isSmoke threshold", () => {
    expect(isSmoke(5e9, 30e9)).toBe(true);
    expect(isSmoke(120e9, 30e9)).toBe(false);
    expect(isSmoke(0, 30e9)).toBe(false);
  });
});

describe("loader (real preserved sample)", () => {
  const fixture = join(import.meta.dir, "..", "test", "fixtures", "sample-cell");

  test("loads + validates the real 31-adapter schema-5.3 sample", () => {
    if (!existsSync(join(fixture, "summary.json"))) return; // fixture optional
    const tmp = mkdtempSync(join(tmpdir(), "celeris-data-"));
    try {
      const cellDir = join(tmp, "results", "v1.4.15", "20260610", "x86_64");
      mkdirSync(cellDir, { recursive: true });
      for (const f of ["summary.json", "env.json", "timeseries.json.gz", "histograms.json.gz"]) {
        copyFileSync(join(fixture, f), join(cellDir, f));
      }
      const root = join(tmp, "results");
      expect(listVersions(root)).toEqual(["v1.4.15"]);
      expect(listRuns(root, "v1.4.15", "20260610", "x86_64")).toEqual(["run-1"]);
      const { cell: c, errors } = loadCell(
        root,
        { version: "v1.4.15", date: "20260610", arch: "x86_64", runId: "run-1" },
        { minDurationNs: 30e9 },
      );
      expect(errors).toEqual([]);
      expect(c).not.toBeNull();
      expect(c!.summary.benchmarks.length).toBe(31);
      expect(c!.timeseries).not.toBeNull();
      // It's a 5s smoke run.
      expect(c!.smoke).toBe(true);
      // Aggregate it anyway (include smoke) and confirm a celeris headline appears.
      const p = aggregateVersionArch("v1.4.15", "x86_64", [c!], 0);
      // One configuration ran only what its old load generator mismeasured.
      expect(p.meta.adapters).toBe(30);
      expect(Object.keys(p.headline.celeris.saturation_rps).length).toBeGreaterThan(0);
    } finally {
      rmSync(tmp, { recursive: true, force: true });
    }
  });

  test("multi-run averaging over a synthesized tree", () => {
    if (!existsSync(join(fixture, "summary.json"))) return;
    const tmp = mkdtempSync(join(tmpdir(), "celeris-multi-"));
    try {
      const base = JSON.parse(readFileSync(join(fixture, "summary.json"), "utf8"));
      const root = join(tmp, "results");
      for (const k of [1, 2, 3]) {
        // Multi-run publishes put every run in its own run-N/ subdir.
        const dir = join(root, "v1.4.15", "20260610", "x86_64", `run-${k}`);
        mkdirSync(dir, { recursive: true });
        // bump every saturation rps by k so the mean is predictable-ish
        const summary = JSON.parse(JSON.stringify(base));
        summary.benchmark_config.duration = 120e9; // full run, not smoke
        writeFileSync(join(dir, "summary.json"), JSON.stringify(summary));
        const env = JSON.parse(readFileSync(join(fixture, "env.json"), "utf8"));
        env.run_id = `run-${k}`;
        env.benchmark_config.duration = 120e9;
        writeFileSync(join(dir, "env.json"), JSON.stringify(env));
        copyFileSync(join(fixture, "timeseries.json.gz"), join(dir, "timeseries.json.gz"));
        copyFileSync(join(fixture, "histograms.json.gz"), join(dir, "histograms.json.gz"));
      }
      expect(listRuns(root, "v1.4.15", "20260610", "x86_64")).toEqual(["run-1", "run-2", "run-3"]);
      const cells = ["run-1", "run-2", "run-3"].map(
        (runId) =>
          loadCell(root, { version: "v1.4.15", date: "20260610", arch: "x86_64", runId }, { minDurationNs: 30e9 }).cell!,
      );
      expect(cells.every((c) => c && !c.smoke)).toBe(true);
      const p = aggregateVersionArch("v1.4.15", "x86_64", cells, 0);
      // any celeris scenario should now reflect n=3
      const cel = p.servers["celeris-iouring-h1-async"];
      const someScenario = Object.values(cel.scenarios).find((s) => s.saturation_rps);
      expect(someScenario?.saturation_rps?.n).toBe(3);
    } finally {
      rmSync(tmp, { recursive: true, force: true });
    }
  });
});

describe("baseline rows of our own earlier release", () => {
  const rows = (extra: RawServerResult[]): RawServerResult[] => [
    srv("celeris-epoll-h1-sync", { "get-json": 300 }),
    srv("fiber", { "get-json": 200 }),
    ...extra,
  ];
  const baseline: RawServerResult = {
    name: "baseline-celeris-v1511-epoll-h1-sync",
    category: "celeris-baseline",
    framework: "celeris-baseline",
    framework_version: "v1.5.11",
    language: "go",
    saturation_mode_rps: { "get-json": 900 },
  };

  function load(benchmarks: RawServerResult[]): LoadedCell {
    const tmp = mkdtempSync(join(tmpdir(), "celeris-baseline-"));
    try {
      const dir = join(tmp, "results", "v1.6.0", "20261227", "x86_64");
      mkdirSync(dir, { recursive: true });
      writeFileSync(
        join(dir, "summary.json"),
        JSON.stringify({
          schema_version: "5.4",
          host_arch_pair: "linux/amd64",
          benchmark_config: { duration: 120e9, warmup: 30e9 },
          benchmarks,
        }),
      );
      const { cell } = loadCell(
        join(tmp, "results"),
        { version: "v1.6.0", date: "20261227", arch: "x86_64", runId: "run-1" },
        { minDurationNs: 30e9 },
      );
      return cell!;
    } finally {
      rmSync(tmp, { recursive: true, force: true });
    }
  }

  test("a baseline row changes no rank, count or headline", () => {
    const without = aggregateVersionArch("v1.6.0", "x86_64", [load(rows([]))], 0);
    const withRow = aggregateVersionArch("v1.6.0", "x86_64", [load(rows([baseline]))], 0);
    expect(Object.keys(withRow.servers)).toEqual(Object.keys(without.servers));
    expect(withRow.meta.adapters).toBe(without.meta.adapters);
    expect(withRow.headline).toEqual(without.headline);
    expect(withRow.headline.top_by_scenario["get-json"].server).toBe("celeris-epoll-h1-sync");
    expect(JSON.stringify(withRow)).not.toContain("baseline-celeris");
  });

  test("the row is gone from the loaded cell", () => {
    expect(load(rows([baseline])).summary.benchmarks.map((b) => b.name)).toEqual([
      "celeris-epoll-h1-sync",
      "fiber",
    ]);
  });
});

describe("publish gate (build-data --validate-only)", () => {
  const fixture = join(import.meta.dir, "..", "test", "fixtures", "sample-cell");
  const script = join(import.meta.dir, "build-data.ts");

  /** Lay the sample cell down at results/<version>/<date>/<arch>/ in a temp tree. */
  function tree(version: string, date: string, arch: string): { root: string; dir: string; tmp: string } {
    const tmp = mkdtempSync(join(tmpdir(), "celeris-gate-"));
    const root = join(tmp, "results");
    const dir = join(root, version, date, arch);
    mkdirSync(dir, { recursive: true });
    for (const f of ["summary.json", "env.json", "timeseries.json.gz", "histograms.json.gz"]) {
      copyFileSync(join(fixture, f), join(dir, f));
    }
    return { root, dir, tmp };
  }

  function validate(root: string): { code: number; stderr: string } {
    const p = Bun.spawnSync({
      cmd: ["bun", script, "--validate-only"],
      cwd: join(import.meta.dir, ".."),
      env: { ...process.env, RESULTS_ROOT: root },
    });
    return { code: p.exitCode, stderr: p.stderr.toString() };
  }

  test("accepts a well-formed cell and reports how many it examined", () => {
    if (!existsSync(join(fixture, "summary.json"))) return;
    const { root, tmp } = tree("v1.4.15", "20260610", "x86_64");
    try {
      const { code, stderr } = validate(root);
      expect(stderr).toContain("1 cell(s) examined");
      expect(stderr).toContain("0 validation error(s)");
      expect(code).toBe(0);
    } finally {
      rmSync(tmp, { recursive: true, force: true });
    }
  });

  test("rejects a summary with the wrong schema major", () => {
    if (!existsSync(join(fixture, "summary.json"))) return;
    const { root, dir, tmp } = tree("v1.4.15", "20260610", "x86_64");
    try {
      const summary = JSON.parse(readFileSync(join(dir, "summary.json"), "utf8"));
      summary.schema_version = "4.1";
      writeFileSync(join(dir, "summary.json"), JSON.stringify(summary));
      // Assert the injection landed before trusting the verdict.
      expect(JSON.parse(readFileSync(join(dir, "summary.json"), "utf8")).schema_version).toBe("4.1");
      const { code, stderr } = validate(root);
      expect(stderr).toContain("summary schema_version must be 5.x");
      expect(code).toBe(1);
    } finally {
      rmSync(tmp, { recursive: true, force: true });
    }
  });

  test("rejects unparseable JSON", () => {
    if (!existsSync(join(fixture, "summary.json"))) return;
    const { root, dir, tmp } = tree("v1.4.15", "20260610", "x86_64");
    try {
      writeFileSync(join(dir, "summary.json"), "{ truncated");
      expect(readFileSync(join(dir, "summary.json"), "utf8")).toBe("{ truncated");
      const { code, stderr } = validate(root);
      expect(stderr).toContain("summary.json parse failed");
      expect(code).toBe(1);
    } finally {
      rmSync(tmp, { recursive: true, force: true });
    }
  });

  test("rejects a cell whose env.json disagrees with its own path", () => {
    if (!existsSync(join(fixture, "summary.json"))) return;
    const { root, dir, tmp } = tree("v1.4.15", "20260610", "x86_64");
    try {
      const env = JSON.parse(readFileSync(join(dir, "env.json"), "utf8"));
      env.arch = "arm64"; // the mislabelled-cell corruption that had to be scrubbed by hand
      writeFileSync(join(dir, "env.json"), JSON.stringify(env));
      expect(JSON.parse(readFileSync(join(dir, "env.json"), "utf8")).arch).toBe("arm64");
      const { code, stderr } = validate(root);
      expect(stderr).toContain("env arch arm64 != path x86_64");
      expect(code).toBe(1);
    } finally {
      rmSync(tmp, { recursive: true, force: true });
    }
  });

  test("fails rather than passing when it examined no cells at all", () => {
    const tmp = mkdtempSync(join(tmpdir(), "celeris-gate-empty-"));
    try {
      const root = join(tmp, "results");
      mkdirSync(root, { recursive: true });
      const { code, stderr } = validate(root);
      expect(stderr).toContain("0 cell(s) examined");
      expect(stderr).toContain("FATAL validate-only examined 0 cells");
      expect(code).toBe(2);
    } finally {
      rmSync(tmp, { recursive: true, force: true });
    }
  });

  test("a malformed cell is still only a warning on the lenient build path", () => {
    if (!existsSync(join(fixture, "summary.json"))) return;
    const { root, dir, tmp } = tree("v1.4.15", "20260610", "x86_64");
    const out = mkdtempSync(join(tmpdir(), "celeris-gate-out-"));
    try {
      writeFileSync(join(dir, "summary.json"), "{ truncated");
      const p = Bun.spawnSync({
        cmd: ["bun", script],
        cwd: out, // emit into a throwaway cwd, never the repo
        env: { ...process.env, RESULTS_ROOT: root },
      });
      // This is the defect the gate exists for: the build tolerates it by design.
      expect(p.exitCode).toBe(0);
      expect(p.stderr.toString()).toContain("summary.json parse failed");
    } finally {
      rmSync(tmp, { recursive: true, force: true });
      rmSync(out, { recursive: true, force: true });
    }
  });
});

describe("what a result set publishes", () => {
  const rows = [srv("celeris-iouring-h1-async", { "get-json": 1, "get-json-h2": 2, "churn-close": 3, "get-simple": 4, "get-simple-128c": 5 }), srv("hyper-h2", { "get-json-h2": 6 })];
  const config = (loadgen_version: string) => {
    const c = cell(structuredClone(rows));
    c.summary.benchmark_config = { duration: 120e9, warmup: 30e9, loadgen_version };
    return c;
  };
  const published = (cells: LoadedCell[]) => {
    const p = aggregateVersionArch("v1.0.0", "x86_64", cells, 0);
    return { p, workloads: p.headline.scenarios.slice().sort(), celeris: p.servers["celeris-iouring-h1-async"].scenarios };
  };

  test("a broken client's cells and the repeated row are dropped, with a configuration that has nothing left", () => {
    const { p, workloads } = published([config("v1.4.13")]);
    expect(workloads).toEqual(["get-json", "get-simple"]);
    expect(Object.keys(p.servers)).toEqual(["celeris-iouring-h1-async"]);
    expect(p.meta.adapters).toBe(1);
  });

  test("from the loadgen fix on, HTTP/2 and churn are published", () => {
    const { p, workloads } = published([config("v1.4.14")]);
    expect(workloads).toEqual(["churn-close", "get-json", "get-json-h2", "get-simple"]);
    expect(Object.keys(p.servers)).toContain("hyper-h2");
  });

  test("run by run: an old run adds nothing to a newer one's HTTP/2 mean", () => {
    const old = config("v1.4.13");
    old.summary.benchmarks[0]!.saturation_mode_rps!["get-json-h2"] = 1000;
    const { celeris } = published([config("v1.4.14"), old]);
    expect(celeris["get-json-h2"]!.saturation_rps).toMatchObject({ mean: 2, n: 1 });
  });

  test("the 128-connection row stands when it has no twin", () => {
    const c = cell([srv("celeris-iouring-h1-async", { "get-simple-128c": 5 })]);
    expect(aggregateVersionArch("v1.0.0", "x86_64", [c], 0).headline.scenarios).toEqual(["get-simple-128c"]);
  });
});

describe("rated passes", () => {
  const pass = (fraction: number, p99: number, extra: Record<string, unknown> = {}) => ({ fraction, target_rps: fraction * 1000, p99, p50: p99 / 2, status: "ok", ...extra });
  const rows = (passes: unknown[]) => [srv("celeris-iouring-h1-async", { "get-json": 1000 }, { rated_passes: { "get-json": passes } } as never)];
  const loadsOf = (cells: LoadedCell[]) => aggregateVersionArch("v1.0.0", "x86_64", cells, 0).servers["celeris-iouring-h1-async"]!.scenarios["get-json"]!.rated_loads;

  test("one row per load, the mean of the kept passes; skipped and not_run are not published", () => {
    const loads = loadsOf([
      cell(rows([pass(0.5, 2e6), pass(0.9, 9e6, { status: "skipped" }), pass(0.25, 1e6, { status: undefined })])),
      cell(rows([pass(0.5, 4e6, { achieved_ratio: 0.9 }), pass(0.9, 0, { status: "not_run" })])),
    ])!;
    expect(loads.map((l) => [l.fraction, l.p99_ns, l.n])).toEqual([[0.25, 1e6, 1], [0.5, 3e6, 2]]);
  });

  test("an older record without a fraction is placed by its share of saturation", () => {
    const [load] = loadsOf([cell(rows([{ target_rps: 750, p99: 1e6 }]))])!;
    expect(load!.fraction).toBe(0.75);
  });

  test("figures above the pacing ceiling from an old load generator are not published", () => {
    expect(DROP_AFFECTED_RATED).toBe(true);
    expect(ratedPublished(500_000, "v1.4.13")).toBe(false);
    expect(ratedPublished(500_000, "v1.4.13", false)).toBe(true);
    expect(ratedPublished(80_000, "v1.4.13", true)).toBe(true);
    expect(ratedPublished(500_000, "v1.4.15", true)).toBe(true);
  });
});

describe("the published summary under the pacing rule", () => {
  const run = (loadgen_version: string, saturation: number, slo: Record<string, number>) => {
    const c = cell([srv("celeris-iouring-h1-async", { "get-json": saturation }, { latency_at_slo: { "get-json": slo }, rated_mode_p99_at_target_rps: { "get-json": 5e6 } })]);
    c.summary.benchmark_config = { duration: 120e9, warmup: 30e9, loadgen_version };
    return aggregateVersionArch("v1.0.0", "x86_64", [c], 0).servers["celeris-iouring-h1-async"]!.scenarios["get-json"]!;
  };

  test("a rate above the ceiling goes, and so does one whose failed next rate is above it", () => {
    // saturation 100k: the rates are 25k, 50k, 75k and 90k.
    const m = run("v1.4.13", 100_000, { "10": 50_000, "100": 75_000, "1000": 90_000 });
    expect(Object.fromEntries(Object.entries(m.latency_at_slo!).map(([k, v]) => [k, v.mean]))).toEqual({ "10": 50_000 });
    expect(m.rated_p99_ns).toBeUndefined();
  });

  test("a sweep wholly under the ceiling, or from the fixed load generator, is untouched", () => {
    expect(Object.keys(run("v1.4.13", 80_000, { "10": 60_000, "1000": 72_000 }).latency_at_slo!)).toEqual(["10", "1000"]);
    const fixed = run("v1.4.15", 1_000_000, { "10": 500_000, "1000": 900_000 });
    expect(Object.keys(fixed.latency_at_slo!)).toEqual(["10", "1000"]);
    expect(fixed.rated_p99_ns!.mean).toBe(5e6);
  });
});

describe("a run that shared the load generator", () => {
  const runAt = (from: string, to: string, exclusion?: Record<string, unknown>) => {
    const c = cell([srv("celeris-iouring-h1-async", { "get-json": 1000 }, { latency_at_slo: { "get-json": { "10": 500 } }, rated_mode_p99_at_target_rps: { "get-json": 5e6 }, rated_passes: { "get-json": [{ fraction: 0.5, target_rps: 500, p99: 1e6 }] } } as never)]);
    c.summary.benchmark_config = { duration: 120e9, warmup: 30e9, loadgen_version: "v1.4.15", started_at: from, finished_at: to };
    c.env = { schema_version: "env/1", environment: { loadgen_host: "client", ...(exclusion ? { arch_exclusion: exclusion } : {}) } };
    return c;
  };
  const metricsOf = (cells: LoadedCell[], peers: LoadedCell[]) =>
    aggregateVersionArch("v1.0.0", "x86_64", cells, 0, undefined, peers).servers["celeris-iouring-h1-async"]!.scenarios["get-json"]!;
  const july = ["2026-07-16T00:00:00Z", "2026-07-17T00:00:00Z"] as const;
  const august = ["2026-08-29T14:00:00Z", "2026-09-01T11:00:00Z"] as const;

  test("loses every rated figure and keeps its throughput", () => {
    const m = metricsOf([runAt(...august)], [runAt(...august)]);
    expect([m.latency_at_slo, m.rated_p99_ns, m.rated_loads]).toEqual([undefined, undefined, undefined]);
    expect(m.saturation_rps!.mean).toBe(1000);
  });

  test("is dropped whole: the other run's figures stand alone", () => {
    const alone = runAt(...july);
    const m = metricsOf([alone, runAt(...august)], [runAt(...august)]);
    expect(m.rated_loads!.map((l) => l.n)).toEqual([1]);
    expect(m.saturation_rps!.n).toBe(2);
  });

  test("keeps them alone, or when the two architectures record that they took turns", () => {
    expect(metricsOf([runAt(...july)], [runAt(...august)]).rated_loads).toBeDefined();
    const turns = { policy: "all", violations: 0, missing_timestamps: 0 };
    expect(metricsOf([runAt(...august, turns)], [runAt(...august, turns)]).rated_loads).toBeDefined();
    for (const bad of [{ policy: "off" }, { policy: "heavy" }, { policy: "all", violations: 2 }]) {
      expect(metricsOf([runAt(...august, bad)], []).rated_loads).toBeUndefined();
    }
  });
});
