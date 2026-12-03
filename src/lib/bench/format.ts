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

export function runSummary(a: ArchModel): string {
  const dur = a.durations.join(" or ");
  const n = a.runs === 1 ? "1 run" : `mean of ${a.runs} runs`;
  return `${n}, ${dur} s each, ${dateRange(a)}`;
}

export const VERDICT_WORD: Record<Verdict, string> = { ahead: "Ahead", level: "Level", behind: "Behind" };
export const VERDICT_MARK: Record<Verdict, string> = { ahead: "▲", level: "＝", behind: "▼" };

/** The limits of the data, generated from what the run recorded. */
export function limits(a: ArchModel): string[] {
  const out = [
    `Throughput is the saturation rate: how many requests per second a server answered when pushed as hard as the load generator could.`,
    `Each framework is shown at its fastest tested configuration. Celeris was entered in ${a.celerisConfigs} native-engine configurations and no other framework in more than ${a.otherConfigsMax}, which favours Celeris.`,
    `Differences within 5% are treated as level.`,
    `Latency is the 99th percentile while the server is saturated. It rises with load, and the latency passes of this load generator have a known limit (loadgen issue 102), so no ranking by latency is made.`,
  ];
  if (a.runs === 1) out.push(`This architecture has a single run, so there is no run-to-run spread.`);
  out.push(memoryNote(a));
  return out;
}

/** What a memory figure stands for in this result set (it depends on the schema). */
export function memoryNote(a: ArchModel): string {
  return a.memory.some((m) => m.wholeRun)
    ? "Memory was recorded once per server for its whole run, not per workload."
    : "Memory is the median across the workloads each server ran.";
}
