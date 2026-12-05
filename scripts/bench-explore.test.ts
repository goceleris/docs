/** The explorer's data, state and views, against the published v1.5.8 run of 2026-08-29. */
import { describe, expect, test } from "bun:test";
import { join } from "node:path";
import { readFileSync } from "node:fs";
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
  rivalOn,
  sortRows,
  tipLines,
  toQuery,
  unpack,
  visibleRows,
  type State,
  type XArch,
  type XRow,
} from "../src/lib/bench/explore";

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
  test("bars start at zero, the largest fills the track, and every server has one", () => {
    const out = renderView(x86, state({ view: "rank", w: "get-json" }));
    const shares = [...out.matchAll(/--v:([0-9.]+);/g)].map((m) => Number(m[1]));
    expect(Math.max(...shares)).toBe(1);
    expect(Math.min(...shares)).toBeGreaterThan(0);
    expect(shares.length).toBe(x86.servers.filter((s) => s.cells["get-json"]).length);
  });

  test("Celeris's line crosses the rows only when something is above it", () => {
    // Beaten on WebSocket echo: the line says who ends past it.
    expect(renderView(x86, state({ view: "rank", w: "ws-echo" }))).toMatch(/class="ranks" data-grid style="--line:/);
    // First among Go frameworks: a line at the end of the plot would say nothing.
    expect(renderView(x86, state({ view: "rank", w: "get-json", scope: "go" }))).toMatch(/class="ranks" data-grid>/);
  });
});

describe("the data", () => {
  test("states the real counts", () => {
    expect(x86.servers.length).toBe(31);
    // Seven configurations ran only HTTP/2 under the broken client: not published.
    expect(x86.configCount).toBe(45);
    expect(x86.workloads.length).toBe(25);
    expect(x86.categories.map((c) => c.id)).toEqual(["plain", "concurrency", "postgres", "redis", "memcached", "sessions", "realtime"]);
    const per = Object.fromEntries(x86.categories.map((c) => [c.id, x86.workloads.filter((w) => w.cat === c.id).length]));
    expect(per).toEqual({ plain: 4, concurrency: 4, postgres: 4, redis: 3, memcached: 3, sessions: 1, realtime: 6 });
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
    // Both fill the link on POST 4 KiB: counted, and it comes out level.
    expect(row("fiber").cells["post-4k"].v).toBe("l");
    // Measured with a broken client: not published at all.
    expect(row("hertz").cells["get-json-h2"]).toBeUndefined();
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
      // Rated figures included: five bounds and the top p99 per measured cell.
      expect(JSON.stringify(pack(a)).length).toBeLessThan(140_000);
    }
  });
});

describe("state in the URL", () => {
  test("round-trips", () => {
    const s = state({ arch: "arm64", scope: "all", view: "compare", cat: "redis", langs: ["go", "rust"], libs: false, q: "a b&c", configs: true, vs: ["fiber", "c:gin-h2"], sort: "get-json", asc: true, p99: true });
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
    expect(rows("go")).toEqual(["chi", "echo", "fasthttp", "fiber", "gin", "gnet", "gorilla", "hertz", "iris", "nbio", "stdhttp"]);
    expect(visibleRows(x86, state({ scope: "go", libs: false })).map((r) => r.id).sort()).toEqual(["chi", "echo", "fiber", "gin", "hertz", "iris"]);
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
    expect(go.every((r) => r.server === "celeris" || r.group === "go")).toBe(true);
  });

  test("sorting is by throughput or name; a workload not run goes last either way", () => {
    for (const asc of [false, true]) {
      const rows = sortRows(x86.servers, "driver-redis-get", asc);
      expect(rows[rows.length - 1].cells["driver-redis-get"]).toBeUndefined();
    }
    expect(html()).not.toContain("data-sort=\"p99");
  });

  test("no view renders a blank or a broken value", () => {
    for (const view of ["matrix", "rank", "latency", "compare", "servers"] as const) {
      const out = html({ view, cat: view === "matrix" ? "all" : "", vs: ["fiber", "gin", "actix-web"] });
      expect(out).not.toMatch(/undefined|NaN|\[object|<td><\/td>/);
    }
  });

  test("nothing on the surface hedges: no mark, footnote, tag or announcement of missing data", () => {
    // What a sighted reader sees: without the words for screen readers and the hover detail.
    const seen = (out: string) => out.replace(/<span class="sr-only">[\s\S]*?<\/span>/g, "").replace(/ (title|data-tip|data-tip-title|aria-label)="[^"]*"/g, "");
    for (const scope of ["go", "all"] as const) {
      for (const view of ["matrix", "rank", "compare", "servers"] as const) {
        for (const w of view === "rank" ? ["get-json", "post-4k", "ws-echo"] : [""]) {
          const out = seen(html({ scope, view, w, cat: "all", vs: ["fiber", "gin", "actix-web"] }));
          expect(out).not.toMatch(/default configuration|not run|not recorded|did not finish|not counted|high-water|best of \d|suspect|<sup|†|minimum only|Within 5%/i);
        }
      }
    }
  });

  test("the matrix prints one figure per cell, tinted at rest; the lead comes with hover and focus", () => {
    const out = html({ cat: "plain", q: "fiber" });
    expect(out).toMatch(/<td data-stop data-cell="get-json"[^>]* data-v="s"><span class="c"><span class="v">[\d.]+[kM]</);
    const css = readFileSync(join(process.cwd(), "src", "styles", "bench-charts.css"), "utf8");
    expect(css).toContain(".viz .mx td .c .ld { opacity: 0; }");
    // The tint needs no pointer, skips library rows, and a key names it.
    for (const v of ["s", "l", "f"]) expect(css).toContain(`.viz .mx tbody tr[data-row]:not(.lib) td[data-v="${v}"] {`);
    expect(out).toContain('<span class="key s">ahead</span>');
    expect(css).toMatch(/td:is\(:hover, :focus[^)]*\) \.c \.ld \{ opacity: 1; \}/);
  });

  test("level, ahead and behind are told in words and sign too, never by tint alone", () => {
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

  test("a workload no framework runs says so, spoken, and libraries still show", () => {
    const go = html({ scope: "go", cat: "realtime" });
    expect(go).toContain("not counted: No other web framework in this comparison runs this workload");
    expect(go).toContain('class="libtag"');
    expect(html({ scope: "go", cat: "realtime", libs: false })).toContain("No server in view runs these.");
    expect(html({ scope: "all", cat: "realtime" })).not.toContain("not counted:");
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

describe("latency at rated load", () => {
  const table = (patch: Partial<State> = {}) => html({ view: "latency", w: "get-simple-1c", ...patch });
  // JSON GET and the like run above the pacing ceiling in v1.5.8: nothing of theirs is published.
  const order = (out: string) => [...out.matchAll(/data-server="([^"]+)"/g)].map((m) => m[1]!);

  test("Celeris and the framework rival lead, the rest keep throughput order; nothing is ranked or judged", () => {
    const out = table();
    const ids = order(out);
    expect(ids[0]).toBe("celeris");
    expect(ids[1]).toBe(rivalOn(x86, "all", "get-simple-1c")!.id);
    expect(out).toContain(">framework rival</em>");
    const rps = ids.slice(2).map((id) => x86.servers.find((r) => r.id === id)!.cells["get-simple-1c"]!.r!);
    expect(rps).toEqual([...rps].sort((a, b) => b - a));
    expect(out).not.toMatch(/class="(ld|cue|n)[ "]|rankstats|\d(st|nd|rd|th) of|data-v=/);
  });

  test("the rival is the framework the count uses, never a library, whatever is filtered", () => {
    for (const scope of ["go", "all"] as const) {
      const rival = rivalOn(x86, scope, "get-simple-1c")!;
      expect(rival.kind).toBe("framework");
      expect(table({ scope, libs: false, q: "zzz" })).toContain(`data-server="${rival.id}"`);
    }
  });

  test("a published summary shows the five bounds and the top p99, and draws no curve", () => {
    const out = table();
    expect([...out.matchAll(/<th scope="col">(?:<span class="pre">under <\/span>)?([^<]+)<\/th>/g)].map((m) => m[1])).toEqual(["Server", "10 ms", "50 ms", "100 ms", "500 ms", "1 s", "p99, top load"]);
    expect(out).not.toContain("<svg");
    expect(out).toContain('class="libtag">library</em>');
  });

  test("recorded passes show p99 at each load, with the curve", () => {
    // Server rows are packed as references to a configuration, so the figures go on those.
    const add = (r: XRow): XRow => {
      const c = r.cells["get-simple-1c"];
      if (!c?.u) return r;
      const l = [0.25, 0.5, 0.75, 0.9].map((fr, i) => [fr, Math.round(c.r! * fr), (i + 1) * 0.5, 0.2, 4] as [number, number, number, number, number]);
      return { ...r, cells: { ...r.cells, "get-simple-1c": { ...c, l: r.server === "gin" ? l.slice(0, 3) : l } } };
    };
    const withLoads: XArch = { ...x86, servers: x86.servers.map(add), configs: x86.configs.map(add) };
    const out = renderView(withLoads, state({ view: "latency", w: "get-simple-1c" }));
    expect(out).toContain("<svg");
    expect(out).toContain('<g class="me" data-series="celeris">');
    expect(out).toContain(`<g class="rival" data-series="${rivalOn(x86, "all", "get-simple-1c")!.id}">`);
    expect(out).toMatch(/<g class="ctx lib" data-series="gnet">/);
    expect([...out.matchAll(/<th scope="col">([^<]+)<\/th>/g)].map((m) => m[1])).toEqual(["Server", "25%", "50%", "75%", "90%"]);
    // A load with no kept pass is a dash, not a figure.
    expect(out).toMatch(/data-server="gin"[^]*?data-cell="0.9"[^>]*class="x"/);
    expect(unpack(JSON.parse(JSON.stringify(pack(withLoads)))).servers.map((r) => r.cells["get-simple-1c"]?.l)).toEqual(withLoads.servers.map((r) => r.cells["get-simple-1c"]?.l));
  });

  test("figures the old load generator paced above its ceiling are not there, and nothing claims they were", () => {
    const out = html({ view: "latency", w: "get-json" });
    expect(x86.servers.find((r) => r.id === "celeris")!.cells["get-json"]!.u ?? []).toEqual([]);
    expect(out).not.toContain("No rated load kept");
    const some = table();
    expect(some).not.toContain("No rated load kept");
  });

  test("with no workload asked for, the view opens on one that has figures for the pair", () => {
    for (const scope of ["go", "all"] as const) {
      const w = rankWorkload(x86, state({ view: "latency", scope, cat: "all" })).id;
      expect(x86.servers.find((r) => r.id === "celeris")!.cells[w]!.u).toBeDefined();
      expect(rivalOn(x86, scope, w)!.cells[w]!.u).toBeDefined();
    }
    expect(rankWorkload(x86, state({ view: "latency", w: "get-json", cat: "all" })).id).toBe("get-json");
  });

  test("the address carries the view and the workload", () => {
    const s = state({ view: "latency", w: "driver-redis-get" });
    expect(parseState(toQuery(s, arches), arches)).toEqual(s);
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
    for (const patch of [{ cat: "realtime" }, { cat: "plain", sort: "get-json" }]) {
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
