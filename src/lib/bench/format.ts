/** Number and date formatting shared by the page. */
import type { ArchModel } from "./model";
import type { Verdict } from "./rules";

/** Three significant figures: 1380785 -> "1.38M", 995123 -> "995k", 19321 -> "19.3k", 9500 -> "9.50k". */
export function rps(n: number): string {
  if (n >= 999_500) return `${(n / 1e6).toFixed(2)}M`;
  if (n >= 100_000) return `${Math.round(n / 1000)}k`;
  if (n >= 9_995) return `${(n / 1000).toFixed(1)}k`;
  if (n >= 1000) return `${(n / 1000).toFixed(2)}k`;
  return `${Math.round(n)}`;
}

export const cap = (s: string) => s.charAt(0).toUpperCase() + s.slice(1);

export const exact = (n: number) => Math.round(n).toLocaleString("en-US");

/** Signed percentage with a real minus sign. */
export function pct(ratio: number): string {
  const v = Math.round(ratio * 100);
  if (v === 0) return "0%";
  return `${v > 0 ? "+" : "−"}${Math.abs(v)}%`;
}

/**
 * Celeris's lead as it is printed beside a figure. A level result says so with
 * "≈" before its percentage; ahead and behind are told by sign and weight.
 */
export const leadText = (ratio: number, verdict: Verdict) => (verdict === "level" ? `≈\u2009${pct(ratio)}` : pct(ratio));

/** Memory in whole megabytes in tables, so a column never mixes units. */
export const mb = (n: number) => `${Math.round(n / 1e6).toLocaleString("en-US")} <span class="u">MB</span>`;

/** Milliseconds at one precision per column, set by the column's largest value. */
export const msDecimals = (max: number) => (max < 10 ? 2 : max < 100 ? 1 : 0);
export const msAt = (v: number | null, decimals: number) =>
  v == null ? `<span class="none" aria-hidden="true">–</span><span class="sr-only">not recorded</span>` : `${v.toFixed(decimals)}<span class="u"> ms</span>`;

export function ms(v: number | null): string {
  if (v == null) return "not recorded";
  if (v >= 100) return `${Math.round(v)} ms`;
  if (v >= 10) return `${v.toFixed(1)} ms`;
  return `${v.toFixed(2)} ms`;
}

export function bytes(n: number | null): string {
  if (n == null) return "not recorded";
  const mb = n / 1e6;
  if (mb >= 1000) return `${(mb / 1000).toFixed(2)} GB`;
  return `${Math.round(mb)} MB`;
}

const MONTHS = ["Jan", "Feb", "Mar", "Apr", "May", "Jun", "Jul", "Aug", "Sep", "Oct", "Nov", "Dec"];

/** "20260829" -> "29 Aug 2026". */
export function date(yyyymmdd: string): string {
  const m = /^(\d{4})(\d{2})(\d{2})$/.exec(yyyymmdd);
  return m ? `${Number(m[3])} ${MONTHS[Number(m[2]) - 1]} ${m[1]}` : yyyymmdd;
}

export function dateRange(a: ArchModel): string {
  return a.firstDate === a.lastDate ? date(a.lastDate) : `${date(a.firstDate)} to ${date(a.lastDate)}`;
}

export const archName = (arch: string) => (arch === "x86_64" ? "x86-64" : arch === "arm64" ? "ARM64" : arch);

/** The run dates themselves while they are few, else the span. */
export function runDates(a: ArchModel): string {
  if (!a.dates.length || a.dates.length > 6) return dateRange(a);
  const full = a.dates.map(date);
  const year = full[full.length - 1].slice(-4);
  const short = full.every((d) => d.endsWith(year)) ? full.map((d) => d.slice(0, -5)) : full;
  const list = short.length > 1 ? `${short.slice(0, -1).join(", ")} and ${short[short.length - 1]}` : short[0];
  return short === full ? list : `${list} ${year}`;
}

export function runSummary(a: ArchModel): string {
  const dur = a.durations.join(" or ");
  const n = a.runs === 1 ? "1 run" : `mean of ${a.runs} runs`;
  return `${n} (${runDates(a)}), ${dur} s each`;
}

/** What "default configuration" means, in one place. */
export const DEFAULT_MEANS = "celeris.New with only an address";

export const noDefaultRun = (a: ArchModel) =>
  `The published ${a.version} sets have no run of Celeris in its default configuration.`;

/** The definition of a per-scenario peak, worded as it is to be defended. */
export const PEAK_PER_SCENARIO =
  "Peak memory is the highest resident set size of the server process during the scenario's measured window, sampled once a second, including the rated runs that follow the saturation run; it is a per-scenario figure, not a high-water mark of the whole column.";

/** What a memory figure stands for in this result set. */
export function memoryNote(a: ArchModel): string {
  return a.memoryScope === "workload"
    ? PEAK_PER_SCENARIO
    : "The memory figures in these results are not per workload: each is the high-water mark of one server process over its whole run, which covers every workload it ran.";
}
