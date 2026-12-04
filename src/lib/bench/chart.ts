/**
 * The ranked list: one workload, one row per server. The explorer's ranking, the
 * story page's lead chart and the landing chart are all drawn by this, so there
 * is one bar on the site. Pure and shared by the build and the browser.
 *
 * Two treatments share the markup ("rails": the bar in its own column;
 * "fields": the bar behind the row's words); bench-charts.css draws them.
 */

export const TREATMENTS = ["rails", "fields"] as const;
export type Treatment = (typeof TREATMENTS)[number];

/** Round gridline values from zero up to the largest figure, never past it; at most four after zero. */
export function ticks(max: number): number[] {
  if (!(max > 0)) return [0];
  const unit = 10 ** Math.floor(Math.log10(max / 4));
  const step = [1, 2, 2.5, 5, 10].map((m) => m * unit).find((v) => Math.floor(max / v + 1e-9) <= 4)!;
  return Array.from({ length: Math.floor(max / step + 1e-9) + 1 }, (_, i) => i * step);
}

export interface Row {
  /** Classes of the row: "me" for Celeris, "me def" for its default configuration. */
  cls?: string;
  /** Extra attributes of the row, already escaped. */
  attrs?: string;
  rank?: string;
  /** The inside of the name cell. */
  who: string;
  /** The figure itself, for the bar's length. */
  value: number;
  /** The figure as printed (HTML). */
  shown: string;
  /** The lead cell's HTML. */
  lead?: string;
  /** "v-ahead" | "v-level" | "v-behind" */
  verdict?: string;
  p99?: string;
  after?: string;
}

export interface ListOptions {
  /** The largest value on the axis. */
  max: number;
  /** Column headings. */
  head: { who: string; value: string; lead?: string; p99?: string };
  /** Format of an axis tick. */
  tick: (v: number) => string;
  /** Celeris's value: the line the fields treatment draws, and its label. */
  line?: { value: number; label: string };
  rank?: boolean;
  /** Attributes of the list element. */
  listAttrs?: string;
}

const pc = (v: number) => `${(v * 100).toFixed(2)}%`;

export function barList(rows: Row[], o: ListOptions, treatment: Treatment): string {
  const max = Math.max(o.max, 1e-9);
  const at = ticks(max);
  const marks =
    treatment === "rails"
      ? at.map((v, i) => `<i class="tick${i === 0 ? " first" : v / max > 0.93 ? " end" : ""}" style="left:${pc(v / max)}">${o.tick(v)}</i>`).join("")
      : o.line
        ? `<i class="tick celeris${o.line.value / max > 0.9 ? " end" : ""}" style="left:${pc(o.line.value / max)}">${o.line.label}</i>`
        : "";
  const vars = [
    ...at.slice(1).map((v, i) => `--t${i + 1}:${pc(Math.min(v / max, 0.998))}`),
    o.line ? `--line:${pc(o.line.value / max)}` : "",
  ]
    .filter(Boolean)
    .join(";");
  const cols = (r: { rank?: string; lead?: string; p99?: string }, bar: string, who: string, value: string) =>
    `${o.rank === false ? "" : `<span class="n">${r.rank ?? ""}</span>`}${who}${bar}${value}${o.head.lead != null ? `<span class="vs">${r.lead ?? ""}</span>` : ""}${o.head.p99 != null ? `<span class="p99">${r.p99 ?? ""}</span>` : ""}`;
  const head = `<div class="blist-head" aria-hidden="true">${cols(
    { rank: "", lead: o.head.lead, p99: o.head.p99 },
    `<span class="bar">${marks}</span>`,
    `<span class="who">${o.head.who}</span>`,
    `<span class="rps">${o.head.value}</span>`,
  )}</div>`;
  const items = rows
    .map(
      (r, i) =>
        `<li class="${[r.cls, r.verdict].filter(Boolean).join(" ")}" style="--v:${(r.value / max).toFixed(4)};--i:${Math.min(i, 11)}" data-row${r.attrs ?? ""}>${cols(
          r,
          `<span class="bar" aria-hidden="true"><i></i></span>`,
          `<span class="who" data-stop>${r.who}</span>`,
          `<span class="rps">${r.shown}</span>`,
        )}${r.after ?? ""}</li>`,
    )
    .join("");
  return `<div class="blist${o.rank === false ? " no-rank" : ""}">${head}<ol class="ranks" data-grid style="${vars}"${o.listAttrs ?? ""}>${items}</ol></div>`;
}
