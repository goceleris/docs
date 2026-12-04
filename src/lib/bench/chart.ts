/**
 * The ranked list: one workload, one row per server. The explorer's ranking, the
 * story page's lead chart and the landing chart are all drawn by this, so there
 * is one bar on the site. Pure and shared by the build and the browser.
 */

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
  /** Celeris's value: one line through every row, left out when nothing is above it. */
  line?: number;
  rank?: boolean;
  /** Attributes of the list element. */
  listAttrs?: string;
}

const pc = (v: number) => `${(v * 100).toFixed(2)}%`;

export function barList(rows: Row[], o: ListOptions): string {
  const max = Math.max(o.max, 1e-9);
  const vars = o.line != null && o.line < max ? `--line:${pc(o.line / max)}` : "";
  const cols = (r: { rank?: string; lead?: string; p99?: string }, bar: string, who: string, value: string) =>
    `${o.rank === false ? "" : `<span class="n">${r.rank ?? ""}</span>`}${who}${bar}${value}${o.head.lead != null ? `<span class="vs">${r.lead ?? ""}</span>` : ""}${o.head.p99 != null ? `<span class="p99">${r.p99 ?? ""}</span>` : ""}`;
  const head = `<div class="blist-head" aria-hidden="true">${cols(
    { rank: "", lead: o.head.lead, p99: o.head.p99 },
    `<span class="bar"></span>`,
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
  return `<div class="blist${o.rank === false ? " no-rank" : ""}">${head}<ol class="ranks" data-grid${vars ? ` style="${vars}"` : ""}${o.listAttrs ?? ""}>${items}</ol></div>`;
}
