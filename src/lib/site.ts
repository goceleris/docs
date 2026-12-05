/** Build-time helpers for static pages (landing, etc.). */
import { readFileSync } from "node:fs";
import { join } from "node:path";
import manifest from "../data/generated/manifest.json";
import competitors from "../data/generated/competitors.json";
import scenarios from "../data/generated/scenarios.json";
import { buildArchModel } from "./bench/model";
import type { CompetitorsRegistry, Manifest, ScenarioRegistry, VersionPayload } from "./results/types";

export const SITE_URL = process.env.SITE_URL || "https://goceleris.dev";

export interface HeroStat {
  version: string;
  peakRps: number;
  peakScenario: string;
  totalAdapters: number;
  /** HTTP-server workloads where Celeris is more than 5% ahead of every Go web framework, and of how many counted. */
  goAhead: number;
  goCounted: number;
  /** Of those counted: within 5%, and more than 5% behind. */
  goLevel: number;
  goBehind: number;
  /** Median throughput lead over the next-fastest full Go framework, where Celeris wins. */
  goWinMarginPct: number | null;
  /** Maximum such lead (for an "up to +X%" stat). */
  goMaxMarginPct: number | null;
  /** Scenario where the maximum lead occurs. */
  goMaxMarginScenario: string;
}

/** Pull a headline stat from the default version's payload, or null when no data. */
export function heroStat(): HeroStat | null {
  const m = manifest as Manifest;
  if (!m.default) return null;
  const { version, arch } = m.default;
  try {
    const p = JSON.parse(
      readFileSync(join(process.cwd(), "public", "data", "v", version, `${arch}.json`), "utf8"),
    ) as VersionPayload;

    const reg = competitors as CompetitorsRegistry;

    // Celeris' absolute peak throughput across scenarios (a capability number).
    let peak = { rps: 0, scn: "" };
    for (const [scn, v] of Object.entries(p.headline.celeris.saturation_rps)) {
      if (v.mean > peak.rps) peak = { rps: v.mean, scn };
    }

    // Competitive standing among Go web frameworks (the pill says so): the HTTP-server
    // card of the benchmarks page, so the site quotes one count.
    const arched = buildArchModel(p, reg, scenarios as ScenarioRegistry);
    const goMargins = arched.workloads
      .filter((w) => w.group === "core" && w.scopes.go.standing.verdict === "ahead")
      .map((w) => ({ pct: w.scopes.go.standing.lead! * 100, scn: w.id }));
    goMargins.sort((a, b) => a.pct - b.pct);
    const medianMargin = goMargins.length ? goMargins[Math.floor(goMargins.length / 2)].pct : null;
    const maxMargin = goMargins.length ? goMargins[goMargins.length - 1] : null;

    return {
      version,
      peakRps: Math.round(peak.rps),
      peakScenario: peak.scn,
      totalAdapters: p.meta.adapters,
      goAhead: arched.tallies.core.go.ahead,
      goCounted: arched.tallies.core.go.counted,
      goLevel: arched.tallies.core.go.level,
      goBehind: arched.tallies.core.go.behind,
      goWinMarginPct: medianMargin != null ? Math.round(medianMargin) : null,
      goMaxMarginPct: maxMargin ? Math.round(maxMargin.pct) : null,
      goMaxMarginScenario: maxMargin?.scn ?? "",
    };
  } catch {
    return null;
  }
}

export interface HeroBar {
  /** Display label, e.g. "Celeris", "Actix Web", "net/http". */
  name: string;
  rps: number;
  isCeleris: boolean;
  /** Celeris in its default configuration (only when the run has it). */
  isDefault: boolean;
  lang: string;
  /** "lib" or "stdlib" when the server is not a web framework, "" otherwise. */
  lib: string;
  /** p99 at full load (ms). Shown beside the throughput order, never ranked. */
  p99: number | null;
}

export interface HeroChart {
  /** Workload name, e.g. "Plain-text GET, 1,024 connections". */
  workload: string;
  arch: string;
  celerisConfigs: number;
  hasDefault: boolean;
  /** Fastest first. */
  bars: HeroBar[];
}

/** How many of the fastest other servers the landing chart always shows. */
const HERO_FASTEST = 6;

/**
 * The landing chart: one workload where Celeris leads the Go web frameworks.
 * The rows are not hand-picked: Celeris, the fastest other servers of any kind
 * or language, the fastest other Go web framework and net/http. Everything
 * comes from the default version's payload; null when there is no data.
 */
export function heroBars(): HeroChart | null {
  const m = manifest as Manifest;
  if (!m.default) return null;
  const { version, arch } = m.default;
  try {
    const p = JSON.parse(
      readFileSync(join(process.cwd(), "public", "data", "v", version, `${arch}.json`), "utf8"),
    ) as VersionPayload;
    const a = buildArchModel(p, competitors as CompetitorsRegistry, scenarios as ScenarioRegistry);

    // Among the counted workloads Celeris is ahead on, the one with its highest rate.
    const w = a.workloads
      .filter((x) => x.group === "core" && x.scopes.go.standing.verdict === "ahead" && x.entries.some((e) => e.key === "stdhttp"))
      .sort((x, y) => y.scopes.go.standing.celeris!.rps - x.scopes.go.standing.celeris!.rps)[0];
    if (!w || !w.celeris) return null;

    const others = w.entries.filter((e) => e.key !== "celeris");
    const keep = new Set(others.slice(0, HERO_FASTEST).map((e) => e.key));
    const goFramework = others.find((e) => e.language === "go" && e.kind === "framework");
    if (goFramework) keep.add(goFramework.key);
    keep.add("stdhttp");

    const bars: HeroBar[] = w.entries
      .filter((e) => e.key === "celeris" || keep.has(e.key))
      .map((e) => ({
        name: e.name,
        lang: e.languageName,
        lib: e.kind === "lib" || e.kind === "stdlib" ? e.kind : "",
        rps: Math.round(e.best.rps),
        p99: e.best.p99ms,
        isCeleris: e.key === "celeris",
        isDefault: false,
      }));
    if (w.defaultResult) {
      bars.push({
        name: "Celeris default",
        lang: "",
        lib: "",
        rps: Math.round(w.defaultResult.rps),
        p99: w.defaultResult.p99ms,
        isCeleris: true,
        isDefault: true,
      });
    }
    bars.sort((x, y) => y.rps - x.rps);

    return { workload: w.name, arch, celerisConfigs: a.celerisConfigs, hasDefault: !!w.defaultResult, bars };
  } catch {
    return null;
  }
}

export function fmtMs(ms: number): string {
  if (ms >= 100) return `${Math.round(ms)} ms`;
  if (ms >= 10) return `${ms.toFixed(0)} ms`;
  return `${ms.toFixed(1)} ms`;
}

export function fmtRpsShort(n: number): string {
  if (n >= 1_000_000) return `${(n / 1_000_000).toFixed(2)}M`;
  if (n >= 1_000) return `${Math.round(n / 1_000)}k`;
  return `${n}`;
}
