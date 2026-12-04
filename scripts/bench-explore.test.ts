/** The explorer's data, state and views, against the published v1.5.8 run of 2026-08-29. */
import { describe, expect, test } from "bun:test";
import { join } from "node:path";
import { loadCell } from "../src/lib/results/load";
import { aggregateVersionArch } from "../src/lib/results/aggregate";
import { buildAdapterMeta, buildScenarioMeta, serverName, LANGUAGES, CATEGORY_META } from "../src/lib/results/taxonomy";
import { buildArchModel } from "../src/lib/bench/model";
import { buildExplorerArch } from "../src/lib/bench/explore-data";
import { categoryOf, languageGroup } from "../src/lib/bench/labels";
import {
  MAX_PICKS,
  category,
  emptyState,
  groupShown,
  headToHead,
  pack,
  parseState,
  rankWorkload,
  renderView,
  setBars,
  sortRows,
  tipLines,
  toQuery,
  unpack,
  visibleRows,
  type State,
  type XArch,
} from "../src/lib/bench/explore";
import { ticks } from "../src/lib/bench/chart";

function explorer(arch: string): XArch {
  const root = join(process.cwd(), "results");
  const { cell } = loadCell(root, { version: "v1.5.8", date: "20260829", arch, runId: "run-1" }, { minDurationNs: 0 });
  const payload = aggregateVersionArch("v1.5.8", arch, [cell!], 0);
  const adapters: Record<string, ReturnType<typeof buildAdapterMeta>> = {};
  const scenarios: Record<string, ReturnType<typeof buildScenarioMeta>> = {};
  for (const sr of cell!.summary.benchmarks) {
    adapters[serverName(sr)] = buildAdapterMeta(sr);
    for (const s of Object.keys(sr.saturation_mode_rps ?? {})) scenarios[s] = buildScenarioMeta(s);
  }
  const reg = { schema_version: "competitors/1" as const, adapters, languages: LANGUAGES };
  const model = buildArchModel(payload, reg, { schema_version: "scenarios/1", scenarios, categories: CATEGORY_META });
  return buildExplorerArch(model, payload, reg);
}

const x86 = explorer("x86_64");
const arches = ["x86_64", "arm64"];
// Most tests are about everything the explorer can show; the scope has its own.
const state = (patch: Partial<State> = {}): State => ({ ...emptyState("x86_64"), scope: "all", ...patch });
const html = (patch: Partial<State> = {}) => renderView(x86, state(patch));

describe("the ranked list", () => {
  test("both bar drawings start at zero and end at the largest figure", () => {
    for (const bars of ["rails", "fields"] as const) {
      setBars(bars);
      const out = renderView(x86, state({ view: "rank", w: "get-json" }));
      const shares = [...out.matchAll(/--v:([0-9.]+);/g)].map((m) => Number(m[1]));
      expect(Math.max(...shares)).toBe(1);
      expect(Math.min(...shares)).toBeGreaterThan(0);
      expect(shares.length).toBe(x86.servers.length);
    }
    setBars("rails");
  });
});

describe("the data", () => {
  test("states the real counts", () => {
    expect(x86.servers.length).toBe(31);
    expect(x86.configCount).toBe(52);
    expect(x86.workloads.length).toBe(29);
    expect(x86.categories.map((c) => c.id)).toEqual(["plain", "concurrency", "h2", "postgres", "redis", "memcached", "sessions", "realtime"]);
    const per = Object.fromEntries(x86.categories.map((c) => [c.id, x86.workloads.filter((w) => w.cat === c.id).length]));
    expect(per).toEqual({ plain: 5, concurrency: 5, h2: 2, postgres: 4, redis: 3, memcached: 3, sessions: 1, realtime: 6 });
  });

  test("an unknown scenario lands in Other, not in a wrong category", () => {
    expect(categoryOf("upload-new-thing")).toBe("other");
    expect(categoryOf("get-new-h2")).toBe("h2");
    expect(languageGroup("cpp")).toBe(languageGroup("c"));
    expect(languageGroup("node")).toBe(languageGroup("bun"));
  });

  test("verdicts follow the counting rule", () => {
    const row = (id: string) => x86.servers.find((r) => r.id === id)!;
    expect(row("fiber").cells["get-json"].v).toBe("s");
    // The link limits both on POST 4 KiB; the loadgen defect covers HTTP/2: numbers, no verdict.
    expect(row("fiber").cells["post-4k"]).toMatchObject({ n: "link" });
    expect(row("fiber").cells["post-4k"].v).toBeUndefined();
    expect(row("hertz").cells["get-json-h2"].n).toBe("loadgen");
    // A server far below the link on the same row can still be told apart.
    expect(row("express").cells["post-4k"].v).toBe("s");
  });

  test("a server row is the best configuration, and Celeris never the std engine", () => {
    const cel = x86.servers.find((r) => r.id === "celeris")!;
    expect(Object.values(cel.pick!)).not.toContain("celeris-std-h1");
    const gin = x86.servers.find((r) => r.id === "gin")!;
    const own = x86.configs.filter((c) => c.server === "gin").map((c) => c.cells["get-json"]?.r ?? 0);
    expect(gin.cells["get-json"].r).toBe(Math.max(...own));
  });

  test("packing for the page loses nothing", () => {
    for (const arch of arches) {
      const a = explorer(arch);
      const back = unpack(JSON.parse(JSON.stringify(pack(a))));
      const strip = (x: XArch) => JSON.parse(JSON.stringify({ s: x.servers.map((r) => r.cells), c: x.configs.map((r) => r.cells) }));
      expect(strip(back)).toEqual(strip(a));
      expect(JSON.stringify(pack(a)).length).toBeLessThan(80_000);
    }
  });
});

describe("state in the URL", () => {
  test("round-trips", () => {
    const s = state({ arch: "arm64", scope: "all", view: "compare", cat: "redis", langs: ["go", "rust"], kinds: ["lib"], q: "a b&c", configs: true, vs: ["fiber", "c:gin-h2"], sort: "get-json", asc: true, p99: true });
    expect(parseState(toQuery(s, arches), arches)).toEqual(s);
    // The middle scope of one round reads as "all", so an old link still works.
    expect(parseState("?scope=fw", arches).scope).toBe("all");
    // Go frameworks is the default and is left out of the address.
    expect(toQuery(emptyState("x86_64"), arches)).toBe("");
    expect(parseState("", arches).scope).toBe("go");
    expect(toQuery(state(), arches)).toBe("?scope=all");
    expect(parseState("?scope=nonsense", arches).scope).toBe("go");
  });

  test("ignores nonsense and caps the comparison", () => {
    const s = parseState("?view=nope&arch=sparc&vs=a,b,c,d,e,a", arches);
    expect(s.view).toBe("matrix");
    expect(s.arch).toBe("x86_64");
    expect(s.vs.length).toBe(MAX_PICKS);
  });

  test("the matrix opens on one category, comparison on all", () => {
    expect(category(x86, state())).toBe("plain");
    expect(category(x86, state({ view: "compare" }))).toBe("all");
    expect(rankWorkload(x86, state({ view: "rank" })).id).toBe("get-json");
    expect(rankWorkload(x86, state({ view: "rank", cat: "redis" })).cat).toBe("redis");
  });
});

describe("filtering and views", () => {
  test("the scope narrows the rows, chips narrow further, and Celeris survives every filter", () => {
    const rows = (scope: State["scope"]) => visibleRows(x86, state({ scope })).map((r) => r.id).sort();
    expect(rows("go")).toEqual(["chi", "echo", "fiber", "gin", "hertz", "iris"]);
    for (const id of ["actix-web", "gnet", "lithium", "h2o", "hyper", "stdhttp"]) expect(rows("all")).toContain(id);
    expect(rows("all").length).toBe(x86.servers.length - 1);
    // A contradiction shows nothing rather than overriding either choice.
    expect(visibleRows(x86, state({ scope: "go", langs: ["rust"] }))).toEqual([]);
    expect(renderView(x86, state({ scope: "go", langs: ["rust"] }))).toContain('data-scope="all"');
    const nothing = state({ q: "no such server" });
    expect(visibleRows(x86, nothing)).toEqual([]);
    expect(renderView(x86, nothing)).toContain('<span class="nm">Celeris</span>');
    expect(visibleRows(x86, state({ langs: ["c"] })).map((r) => r.name).sort()).toEqual(["Drogon", "H2O", "Lithium"]);
  });

  test("every configuration can be listed", () => {
    expect(visibleRows(x86, state({ configs: true })).length).toBe(x86.configCount);
    // Celeris's own configurations belong to every scope.
    const go = visibleRows(x86, state({ configs: true, scope: "go" }));
    expect(go.filter((r) => r.server === "celeris").length).toBeGreaterThan(5);
    expect(go.every((r) => r.server === "celeris" || (r.group === "go" && r.kind === "framework"))).toBe(true);
  });

  test("sorting is by throughput or name; a workload not run goes last either way", () => {
    for (const asc of [false, true]) {
      const rows = sortRows(x86.servers, "driver-redis-get", asc);
      expect(rows[rows.length - 1].cells["driver-redis-get"]).toBeUndefined();
    }
    expect(html()).not.toContain("data-sort=\"p99");
  });

  test("no view renders a blank or a broken value", () => {
    for (const view of ["matrix", "rank", "compare", "servers"] as const) {
      const out = html({ view, cat: view === "matrix" ? "all" : "", vs: ["fiber", "gin", "actix-web"] });
      expect(out).not.toMatch(/undefined|NaN|\[object|<td><\/td>/);
    }
  });

  test("nothing on the surface hedges: no mark, footnote, tag or announcement of missing data", () => {
    // What a sighted reader sees: without the words for screen readers and the hover detail.
    const seen = (out: string) => out.replace(/<span class="sr-only">[\s\S]*?<\/span>/g, "").replace(/ (title|data-tip|data-tip-title|aria-label)="[^"]*"/g, "");
    for (const scope of ["go", "all"] as const) {
      for (const view of ["matrix", "rank", "compare", "servers"] as const) {
        for (const w of view === "rank" ? ["get-json", "churn-close", "post-4k", "ws-echo"] : [""]) {
          const out = seen(html({ scope, view, w, cat: "all", vs: ["fiber", "gin", "gnet"] }));
          expect(out).not.toMatch(/default configuration|not run|not recorded|did not finish|not counted|high-water|best of \d|suspect|<sup|†|minimum only|Within 5%/i);
        }
      }
    }
  });

  test("a figure that cannot be compared keeps the figure and shows a dash, with the reason on hover", () => {
    const out = html({ cat: "plain", q: "fiber" });
    expect(out).toMatch(/<span class="v">[\d.]+k<\/span><span class="cue none"><span aria-hidden="true">–<\/span>/);
    expect(out).toContain("Not compared: the network link limits both");
    expect(out).toContain("The network link is the limit");
  });

  test("no figure sits on a tint: level, ahead and behind are told in words, sign and weight", () => {
    const out = html({ cat: "all" });
    expect(out).not.toMatch(/class="t-[abl]/);
    expect(out).not.toMatch(/[▲▼]/);
    // Level says so with "≈"; ahead and behind carry their sign.
    expect(out).toMatch(/<span class="ld v-l">≈\u2009[+−]?\d+%/);
    expect(out).toMatch(/<span class="ld v-s">\+\d+%/);
    expect(out).toMatch(/<span class="ld v-f">−\d+%/);
  });

  test("hover detail gives the exact figure, the difference and p99", () => {
    const fiber = x86.servers.find((r) => r.id === "fiber")!;
    const lines = tipLines(fiber.cells["get-json"], false);
    expect(lines[0]).toBe(`${fiber.cells["get-json"]!.r!.toLocaleString("en-US")} requests per second`);
    expect(lines[1]).toContain("ahead of this server");
    expect(lines.join(" ")).toContain("p99");
  });

  test("gridlines are round values from zero, never past the largest figure", () => {
    expect(ticks(1_025_222)).toEqual([0, 250_000, 500_000, 750_000, 1_000_000]);
    for (const max of [7, 990, 19_700, 93_500, 1_380_785]) {
      const at = ticks(max);
      expect(at[0]).toBe(0);
      expect(at.length).toBeLessThanOrEqual(5);
      expect(at[at.length - 1]).toBeLessThanOrEqual(max);
      expect(at.length).toBeGreaterThanOrEqual(3);
    }
  });

  test("not-counted workloads carry their reason, spoken and on hover", () => {
    expect(html({ view: "rank", w: "churn-close" })).toContain("Not counted:");
    // No Go framework speaks WebSocket: say so once and offer the way to the rest.
    expect(html({ scope: "go", cat: "realtime" })).toContain("No Go framework runs these.");
    expect(html({ scope: "go", cat: "realtime" })).toContain('data-scope="all"');
    expect(html({ scope: "all", cat: "realtime" })).not.toContain("No Go framework");
    expect(html({ scope: "all", cat: "realtime" })).toContain("1 ms publish tick");
  });

  test("names are escaped", () => {
    const evil = { ...x86, servers: x86.servers.map((r) => (r.id === "gin" ? { ...r, name: '<img src=x onerror="1">' } : r)) };
    expect(renderView(evil, state())).not.toContain("<img");
  });

  test("head to head counts only what can be compared", () => {
    const fiber = x86.servers.find((r) => r.id === "fiber")!;
    for (const group of ["core", "data"] as const) {
      const t = headToHead(x86, fiber, group);
      expect(t.f + t.l + t.s).toBe(t.n);
      expect(t.n).toBeGreaterThan(0);
      expect(t.n).toBeLessThanOrEqual(x86.workloads.filter((w) => w.group === group).length);
    }
  });
});

describe("the count shown", () => {
  test("follows what is on screen and never mixes the parts", () => {
    expect(groupShown(x86, state())).toBe("core");
    expect(groupShown(x86, state({ cat: "redis" }))).toBe("data");
    expect(groupShown(x86, state({ cat: "sessions" }))).toBe("data");
    expect(groupShown(x86, state({ cat: "realtime" }))).toBe("realtime");
    expect(groupShown(x86, state({ cat: "all" }))).toBe("core");
    expect(groupShown(x86, state({ view: "rank", w: "ws-echo", cat: "all" }))).toBe("realtime");
    expect(groupShown(x86, state({ view: "servers", cat: "redis" }))).toBe("core");
  });
});

describe("narrow screens", () => {
  const tables = (out: string) => out.match(/<table class="(mx|cmp)"[\s\S]*?<\/table>/g) ?? [];
  const order = (t: string) => [...t.matchAll(/data-k="row:[^:]+:([^"]+)"/g)].map((m) => m[1]!);
  const columns = (t: string) => [...t.matchAll(/data-sort="([^"]+)"/g)].map((m) => m[1]!);

  test("one table per category, columns switched, rows never repeated and in one order", () => {
    for (const patch of [{ cat: "realtime" }, { cat: "plain", sort: "churn-close" }]) {
      const [first, second] = [0, 1].map((part) => renderView(x86, state({ ...patch, part }), 3));
      expect(tables(first!).length).toBe(1);
      expect(first).toContain('data-part="1"');
      expect(order(tables(second!)[0]!)).toEqual(order(tables(first!)[0]!));
      expect(columns(tables(second!)[0]!)).not.toEqual(columns(tables(first!)[0]!));
    }
    // A column set past the end shows the last one.
    expect(renderView(x86, state({ cat: "realtime", part: 9 }), 3)).toEqual(
      renderView(x86, state({ cat: "realtime", part: 1 }), 3).replace(/part=9/g, "part=1"),
    );
  });

  test("a comparison that does not fit switches servers and keeps Celeris", () => {
    const patch = { view: "compare" as const, cat: "redis", vs: ["fiber", "gin", "echo", "chi"] };
    for (const part of [0, 1]) {
      const [table] = tables(renderView(x86, state({ ...patch, part }), 3));
      expect(table).toContain(">Celeris</th>");
    }
    expect(renderView(x86, state(patch), 3)).toContain('data-part="1"');
  });

  test("Celeris's own configurations carry no faster-or-slower cue", () => {
    // Only Celeris rows are left, so the table body must hold no cue at all (the legend sits outside it).
    const out = renderView(x86, state({ configs: true, q: "celeris", scope: "go" }));
    expect(tables(out).length).toBe(1);
    expect(order(tables(out)[0]!).length).toBeGreaterThan(5);
    expect(tables(out)[0]).not.toMatch(/class="(cue|ld)/);
  });
});

describe("cues", () => {
  test("signs and percentages are Celeris's side, as on the story page", () => {
    const cell = x86.servers.find((r) => r.id === "fiber")!.cells["get-json"]!;
    const celeris = x86.servers.find((r) => r.id === "celeris")!.cells["get-json"]!;
    const ahead = Math.round((celeris.r! / cell.r! - 1) * 100);
    const out = renderView(x86, state({ q: "fiber" }));
    expect(out).toContain(`<span class="ld v-s">+${ahead}%<span class="sr-only"> Celeris ahead</span></span>`);
  });
});
