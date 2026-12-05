/**
 * What a result set contributes to the site. The result files record every cell;
 * two kinds are left out here, before anything is averaged, so no page, count or
 * download ever sees them (docs/benchmark-method.md).
 */

/** loadgen release that fixed its HTTP/2 and connection-churn clients. */
export const LOADGEN_CLIENT_FIX = "v1.4.14";

/** Numeric compare of "vX.Y.Z" strings; unknown versions sort as newest. */
export function versionBefore(a: string, b: string): boolean {
  const parse = (v: string) => /^v?(\d+)\.(\d+)\.(\d+)/.exec(v)?.slice(1).map(Number);
  const x = parse(a);
  const y = parse(b);
  if (!x || !y) return false;
  for (let i = 0; i < 3; i++) if (x[i] !== y[i]) return x[i] < y[i];
  return false;
}

/**
 * False for a figure measured with a load-generator client that was broken: the
 * HTTP/2 and reconnecting clients before LOADGEN_CLIENT_FIX. Decided run by run
 * from the version each run records; the files do not mark these cells.
 */
export function measurable(scenario: string, protocol: string, loadgenVersion: string): boolean {
  if (!versionBefore(loadgenVersion, LOADGEN_CLIENT_FIX)) return true;
  return protocol !== "h2c" && !scenario.startsWith("churn-");
}

/** What a run says about its use of the load generator. */
export interface ClientUse {
  loadgenHost: string;
  started: string;
  finished: string;
  exclusion?: { policy?: string; violations?: number; missing_timestamps?: number };
}

/**
 * True when both architectures drove from the one load generator at the same
 * time: the run overlaps one of the other architecture's on the same host and
 * does not record that the two took turns (policy `all`, nothing violated,
 * nothing unverifiable). A run with a verdict that is not clean counts as
 * shared whether or not its peer is published. Rated figures from such a run are
 * not published; the whole run, never single cells.
 */
export function sharedClient(run: ClientUse, peers: ClientUse[]): boolean {
  const x = run.exclusion;
  if (x) return !(x.policy === "all" && !x.violations && !x.missing_timestamps);
  const [from, to] = [Date.parse(run.started), Date.parse(run.finished)];
  return peers.some(
    (p) => p.loadgenHost === run.loadgenHost && from < Date.parse(p.finished) && Date.parse(p.started) < to,
  );
}

/** The latency bounds of a result file's `latency_at_slo`, in milliseconds. */
export const SLO_MS = [10, 50, 100, 500, 1000] as const;

/** The harness's default rated loads, as shares of the saturation rate. */
export const RATED_FRACTIONS = [0.25, 0.5, 0.75, 0.9] as const;

/**
 * A rated pass is published only when the harness kept it: `skipped` and
 * `not_run` are its marks for a pass with no usable result.
 */
export const passKept = (status: string | undefined) => !status || status === "ok";

/**
 * loadgen's paced (rated) mode drove every rate from one scheduler goroutine
 * until PACING_FIX, and its release note calls results above PACING_CEILING_RPS
 * from older versions not comparable. The result files mark nothing; with
 * DROP_AFFECTED_RATED those figures are not published, decided from the loadgen
 * version each run records, as the HTTP/2 and churn cells are.
 */
export const DROP_AFFECTED_RATED: boolean = true;
export const PACING_FIX = "v1.4.15";
export const PACING_CEILING_RPS = 80_000;

export function ratedPublished(targetRps: number, loadgenVersion: string, drop: boolean = DROP_AFFECTED_RATED): boolean {
  return !drop || !versionBefore(loadgenVersion, PACING_FIX) || targetRps <= PACING_CEILING_RPS;
}

/**
 * Rows that are the same test under another name: probatorium's `get-simple`
 * drives "/" with 128 connections, exactly as `get-simple-128c` does.
 */
export const DUPLICATE_OF: Record<string, string> = { "get-simple-128c": "get-simple" };
