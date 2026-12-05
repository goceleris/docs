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

/**
 * Rows that are the same test under another name: probatorium's `get-simple`
 * drives "/" with 128 connections, exactly as `get-simple-128c` does.
 */
export const DUPLICATE_OF: Record<string, string> = { "get-simple-128c": "get-simple" };
