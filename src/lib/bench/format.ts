/** Number and date formatting shared by the page. */
import type { ArchModel } from "./model";
import type { Verdict } from "./rules";

/** 1380785 -> "1.38M", 995123 -> "995k", 19321 -> "19.3k". */
export function rps(n: number): string {
  if (n >= 999_500) return `${(n / 1e6).toFixed(2)}M`;
  if (n >= 100_000) return `${Math.round(n / 1000)}k`;
  if (n >= 1000) return `${(n / 1000).toFixed(1)}k`;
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

/** The line that goes next to every column-wide figure. */
export const wholeRunLine = (a: ArchModel, workloads: number) =>
  `High-water mark of one server process over its whole run of ${workloads} workloads, not a per-workload figure${a.runs > 1 ? `; mean of ${a.runs} runs` : ""}.`;

export const VERDICT_WORD: Record<Verdict, string> = { ahead: "Ahead", level: "Level", behind: "Behind" };
export const VERDICT_MARK: Record<Verdict, string> = { ahead: "▲", level: "＝", behind: "▼" };

/** The limits of the data, generated from what the run recorded. */
export function limits(a: ArchModel): string[] {
  const out = [
    `Throughput is the saturation rate: how many requests per second a server answered when pushed as hard as the load generator could.`,
    `"Best of its configurations" is the fastest of the ${a.celerisConfigs} native-engine configurations Celeris was entered in, picked workload by workload. Every other framework is also shown at its fastest, but none was entered in more than ${a.otherConfigsMax}, which favours Celeris.`,
    a.defaultTally
      ? `"Default configuration" is Celeris as a user gets it from ${DEFAULT_MEANS}.`
      : `${noDefaultRun(a)} Every Celeris figure here is therefore a best of several configurations, not what ${DEFAULT_MEANS} is shown to do.`,
    `Differences within 5% are treated as level.`,
    `Latency is the 99th percentile while the server is saturated. It rises with load, and the latency passes of this load generator have a known limit (loadgen issue 102), so no ranking by latency is made.`,
  ];
  if (a.runs === 1) out.push(`This architecture has a single run, so there is no run-to-run spread.`);
  out.push(memoryNote(a));
  return out;
}

/** What a memory figure stands for in this result set. */
export function memoryNote(a: ArchModel): string {
  return a.memoryScope === "workload"
    ? PEAK_PER_SCENARIO
    : "The memory figures in these results are not per workload: each is the high-water mark of one server process over its whole run, which covers every workload it ran.";
}
