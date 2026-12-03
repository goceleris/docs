/**
 * The counting rule behind every "ahead / level / behind" on the site.
 *
 * Pure functions, no I/O: the benchmarks page and the landing page both call
 * this, so the site can only ever quote one set of counts.
 *
 *   - Comparison set: Go web frameworks (not libraries, not net/http).
 *   - Celeris is its best native-engine configuration; the std engine is out.
 *   - A row with no rival is not counted at all (no walkovers, docs#86).
 *   - A gap within LEVEL_BAND either way is "level", not a win.
 *   - Rows the load generator is known to mismeasure are shown, not counted.
 *   - A suspect Celeris result is never used to claim a lead.
 */

/** A difference this small (either way) counts as level. */
export const LEVEL_BAND = 0.05;

/** loadgen release that fixed its HTTP/2 and connection-churn clients. */
export const LOADGEN_CLIENT_FIX = "v1.4.14";

export type Verdict = "ahead" | "level" | "behind";

export type ExclusionId = "no-rival" | "loadgen-h2" | "loadgen-churn" | "no-celeris";

export const EXCLUSION_TEXT: Record<ExclusionId, string> = {
  "no-rival": "No other Go web framework runs this workload",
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
}): Standing<T> {
  const celeris = fastest(args.celeris);
  // A rival is never discounted for being suspect: that would favour Celeris.
  let rival: T | null = null;
  for (const r of args.rivals) if (!rival || r.rps > rival.rps) rival = r;
  const lead = celeris && rival && rival.rps > 0 ? celeris.rps / rival.rps - 1 : null;

  let excluded: ExclusionId | null = null;
  if (!rival) excluded = "no-rival";
  else if (!celeris) excluded = "no-celeris";
  else excluded = exclusionFor(args.scenario, args.protocol, args.loadgenVersions);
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
