/**
 * The counting rule behind every "ahead / level / behind" on the site.
 *
 * Pure functions, no I/O: the benchmarks page and the landing page both call
 * this, so the site can only ever quote one set of counts. The rule:
 *
 *   - On each workload Celeris is compared with the fastest other web framework
 *     of the chosen scope; within LEVEL_BAND either way is level.
 *   - Libraries and standard libraries are shown and never counted.
 *   - Every server is at its fastest tested configuration.
 *
 * Which framework is which is in lib/results/kinds; which cells a result set
 * publishes at all is in lib/results/publish.
 */

/** A difference this small (either way) counts as level. */
export const LEVEL_BAND = 0.05;

/**
 * WHO Celeris is compared with.
 *   go   Go web frameworks (the default)
 *   all  every web framework measured, in any language
 */
export const SCOPES = ["go", "all"] as const;
export type Scope = (typeof SCOPES)[number];
export const SCOPE_NAMES: Record<Scope, string> = { go: "Go frameworks", all: "All frameworks" };
/** An address's `scope=` value. "fw" is a scope the pages had for one round. */
export const scopeFrom = (v: string | null): Scope => (v === "all" || v === "fw" ? "all" : "go");

type Compared = { key: string; kind: string; language: string };

/** On screen in this scope: libraries included, Celeris apart. */
export function inView(scope: Scope, server: Compared): boolean {
  if (server.key === "celeris") return false;
  return scope === "all" || server.language === "go";
}

/** Can be the rival, and so can be counted: a web framework of the scope. */
export function inScope(scope: Scope, server: Compared): boolean {
  return inView(scope, server) && server.kind === "framework";
}

export type Verdict = "ahead" | "level" | "behind";

export type ExclusionId = "no-rival" | "no-celeris";

export const EXCLUSION_TEXT: Record<ExclusionId, string> = {
  "no-rival": "No other web framework in this comparison runs this workload",
  "no-celeris": "Celeris has no usable result on this workload",
};

export interface Measured {
  id: string;
  rps: number;
  suspect: boolean;
}

export function verdictFor(celeris: number, rival: number, band = LEVEL_BAND): Verdict {
  if (celeris > rival * (1 + band)) return "ahead";
  if (rival > celeris * (1 + band)) return "behind";
  return "level";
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

/** `rivals` are the results of the frameworks of one scope (inScope). */
export function standingFor<T extends Measured>(args: { celeris: T[]; rivals: T[] }): Standing<T> {
  const celeris = fastest(args.celeris);
  // A rival is never discounted for being suspect: that would favour Celeris.
  let rival: T | null = null;
  for (const r of args.rivals) if (!rival || r.rps > rival.rps) rival = r;
  const lead = celeris && rival && rival.rps > 0 ? celeris.rps / rival.rps - 1 : null;
  // A suspect Celeris result is never used to claim anything.
  const excluded: ExclusionId | null = !rival ? "no-rival" : !celeris || celeris.suspect ? "no-celeris" : null;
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
  /** Workloads shown but not counted: nothing to compare. */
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
