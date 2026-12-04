/**
 * The counting rule behind every "ahead / level / behind" on the site.
 *
 * Pure functions, no I/O: the benchmarks page and the landing page both call
 * this, so the site can only ever quote one set of counts.
 *
 *   - Comparison set: the chosen scope (SCOPES below).
 *   - Celeris is its best native-engine configuration; the std engine is out.
 *   - A row with no rival is not counted at all (no walkovers, docs#86).
 *   - A gap within LEVEL_BAND either way is "level", not a win.
 *   - Rows the load generator is known to mismeasure are shown, not counted.
 *   - A suspect Celeris result is never used to claim a lead.
 *   - A row the measurement cannot separate is not counted: both sides fill the
 *     network link or reach the publish tick, or the row repeats another exactly.
 */

/** A difference this small (either way) counts as level. */
export const LEVEL_BAND = 0.05;

/** loadgen release that fixed its HTTP/2 and connection-churn clients. */
export const LOADGEN_CLIENT_FIX = "v1.4.14";

/**
 * A server whose request bodies alone fill this share of the link is limited by
 * the link. A row is left out only when Celeris AND the best rival both are.
 */
export const LINK_LIMIT_SHARE = 0.8;

/**
 * WHO Celeris is compared with.
 *   go   Go web frameworks (the default)
 *   all  every server measured: frameworks, libraries and standard libraries,
 *        in any language
 * A server's kind (the framework / library / standard-library split of
 * lib/results/taxonomy) is a label and an explorer filter, never a scope.
 */
export const SCOPES = ["go", "all"] as const;
export type Scope = (typeof SCOPES)[number];
export const SCOPE_NAMES: Record<Scope, string> = { go: "Go frameworks", all: "All" };
/** An address's `scope=` value. "fw" is a scope the pages had for one round. */
export const scopeFrom = (v: string | null): Scope => (v === "all" || v === "fw" ? "all" : "go");

export function inScope(scope: Scope, server: { key: string; kind: string; language: string }): boolean {
  if (server.key === "celeris") return false;
  return scope === "all" || (server.kind === "framework" && server.language === "go");
}

/**
 * The hub-broadcast and SSE fan-out workloads are paced by the server's fixed
 * 1 ms publish tick: no server can pass 1,000 messages per client per second
 * (probatorium report/document.go, isFanoutBound). Returns that ceiling.
 */
export function tickCeiling(scenario: string): number | null {
  const m = /^(?:ws-hub-broadcast|sse-fanout)-(\d+)$/.exec(scenario);
  return m ? Number(m[1]) * 1000 : null;
}

/**
 * At or above this share of a ceiling nobody can pass, a server is within the
 * level band of it: when both sides are, the run cannot separate them. A side
 * further below is plainly behind, and the row counts.
 */
export const atCeiling = (rps: number, ceiling: number) => rps >= ceiling / (1 + LEVEL_BAND);

/**
 * Rows that are the same test under another name: probatorium's `get-simple`
 * drives "/" with 128 connections, exactly as `get-simple-128c` does.
 */
export const DUPLICATE_OF: Record<string, string> = { "get-simple-128c": "get-simple" };

export type Verdict = "ahead" | "level" | "behind";

export type ExclusionId = "no-rival" | "duplicate" | "link-limit" | "tick-limit" | "loadgen-h2" | "loadgen-churn" | "no-celeris";

export const EXCLUSION_TEXT: Record<ExclusionId, string> = {
  "no-rival": "Nothing in this comparison runs this workload",
  duplicate: "The same test as the 128-connection plain-text GET under HTTP requests, so it would be counted twice",
  "link-limit": "The network link is the limit for both Celeris and the fastest other server, so it cannot separate them",
  "tick-limit": "Celeris and the fastest other server both reach what the server's 1 ms publish tick allows (1,000 messages per client per second), so it cannot separate them",
  "loadgen-h2": `The load generator's HTTP/2 client had a defect, fixed in loadgen ${LOADGEN_CLIENT_FIX}`,
  "loadgen-churn": `The load generator's reconnecting client had a defect, fixed in loadgen ${LOADGEN_CLIENT_FIX}`,
  "no-celeris": "Celeris has no usable result on this workload",
};

export interface Measured {
  id: string;
  rps: number;
  suspect: boolean;
}

/** Numeric compare of "vX.Y.Z" strings; unknown versions sort as newest. */
export function versionBefore(a: string, b: string): boolean {
  const parse = (v: string) => /^v?(\d+)\.(\d+)\.(\d+)/.exec(v)?.slice(1).map(Number);
  const x = parse(a);
  const y = parse(b);
  if (!x || !y) return false;
  for (let i = 0; i < 3; i++) if (x[i] !== y[i]) return x[i] < y[i];
  return false;
}

export function verdictFor(celeris: number, rival: number, band = LEVEL_BAND): Verdict {
  if (celeris > rival * (1 + band)) return "ahead";
  if (rival > celeris * (1 + band)) return "behind";
  return "level";
}

export function exclusionFor(
  scenario: string,
  protocol: string,
  loadgenVersions: string[],
): "loadgen-h2" | "loadgen-churn" | null {
  const affected = loadgenVersions.some((v) => versionBefore(v, LOADGEN_CLIENT_FIX));
  if (!affected) return null;
  if (protocol === "h2c") return "loadgen-h2";
  if (scenario.startsWith("churn-")) return "loadgen-churn";
  return null;
}

/** Fastest result, preferring results that are not flagged suspect. */
export function fastest<T extends Measured>(results: T[]): T | null {
  const clean = results.filter((r) => !r.suspect);
  const pool = clean.length ? clean : results;
  let best: T | null = null;
  for (const r of pool) if (!best || r.rps > best.rps) best = r;
  return best;
}

export interface Standing<T extends Measured> {
  verdict: Verdict | null;
  excluded: ExclusionId | null;
  celeris: T | null;
  rival: T | null;
  /** celeris / rival - 1, null without both sides. */
  lead: number | null;
}

export function standingFor<T extends Measured>(args: {
  scenario: string;
  protocol: string;
  loadgenVersions: string[];
  celeris: T[];
  rivals: T[];
  /** Share of the link a result's request bodies fill; 0 when not applicable. */
  linkShare?: (r: T) => number;
  /** True when the row this one repeats is present in the same result set. */
  duplicate?: boolean;
}): Standing<T> {
  const ceiling = tickCeiling(args.scenario);
  const celeris = fastest(args.celeris);
  // A rival is never discounted for being suspect: that would favour Celeris.
  let rival: T | null = null;
  for (const r of args.rivals) if (!rival || r.rps > rival.rps) rival = r;
  const lead = celeris && rival && rival.rps > 0 ? celeris.rps / rival.rps - 1 : null;

  let excluded: ExclusionId | null = null;
  if (!rival) excluded = "no-rival";
  else if (!celeris) excluded = "no-celeris";
  else if (args.duplicate) excluded = "duplicate";
  else excluded = exclusionFor(args.scenario, args.protocol, args.loadgenVersions);
  const share = args.linkShare;
  if (!excluded && share && share(celeris!) >= LINK_LIMIT_SHARE && share(rival!) >= LINK_LIMIT_SHARE) {
    excluded = "link-limit";
  }
  if (!excluded && ceiling && atCeiling(celeris!.rps, ceiling) && atCeiling(rival!.rps, ceiling)) {
    excluded = "tick-limit";
  }
  if (!excluded && celeris!.suspect) excluded = "no-celeris";

  return {
    verdict: excluded ? null : verdictFor(celeris!.rps, rival!.rps),
    excluded,
    celeris,
    rival,
    lead,
  };
}

export interface Tally {
  ahead: number;
  level: number;
  behind: number;
  counted: number;
  /** Workloads shown but left out of the count. */
  excluded: number;
}

export function tally(standings: { verdict: Verdict | null }[]): Tally {
  const t: Tally = { ahead: 0, level: 0, behind: 0, counted: 0, excluded: 0 };
  for (const s of standings) {
    if (!s.verdict) {
      t.excluded++;
      continue;
    }
    t[s.verdict]++;
    t.counted++;
  }
  return t;
}
