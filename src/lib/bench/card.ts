/**
 * What one count card says: one group of workloads, one scope, one
 * architecture. The story page, the landing page and the tests all read the
 * counts from here or from the model's tallies, so there is one set of numbers.
 */
import { categoryOf, fullShortName, workloadOrder, type Group } from "./labels";
import type { ArchModel, Workload } from "./model";
import type { Scope, Tally, Verdict } from "./rules";

export interface CardRow {
  id: string;
  name: string;
  short: string;
  verdict: Verdict;
  /** Celeris over the fastest rival, minus one. */
  lead: number;
  celeris: number;
  rival: number;
  rivalName: string;
}

export interface Card {
  group: Group;
  scope: Scope;
  tally: Tally;
  /** Counted workloads, ahead first, largest lead first. */
  rows: CardRow[];
  /** Celeris's figure on every workload of the group it ran, counted or not. */
  alone: { id: string; name: string; short: string; celeris: number }[];
  /** True when no server of the scope ran any workload of the group. */
  unrivalled: boolean;
}

const CATEGORY_WORDS: Record<string, string> = {
  plain: "plain HTTP",
  concurrency: "concurrency",
  h2: "HTTP/2",
  tls: "TLS",
  postgres: "PostgreSQL",
  redis: "Redis",
  memcached: "memcached",
  sessions: "sessions",
};

export const andList = (xs: string[], last = "and") =>
  xs.length > 1 ? `${xs.slice(0, -1).join(", ")} ${last} ${xs[xs.length - 1]}` : xs.join("");

/** "plain HTTP and concurrency": the kinds of workload a card counted. */
export const covered = (card: Card) => {
  const seen = new Set<string>(card.rows.map((r) => categoryOf(r.id)));
  return andList(Object.entries(CATEGORY_WORDS).flatMap(([id, words]) => (seen.has(id) ? [words] : [])));
};

export function cardFor(a: ArchModel, group: Group, scope: Scope): Card {
  const workloads: Workload[] = a.workloads
    .filter((w) => w.group === group)
    .sort((x, y) => workloadOrder(x.id) - workloadOrder(y.id) || x.id.localeCompare(y.id));
  const rows: CardRow[] = workloads
    .flatMap((w) => {
      const { standing, rivalEntry } = w.scopes[scope];
      if (!standing.verdict) return [];
      return [
        {
          id: w.id,
          name: w.name,
          short: fullShortName(w.id),
          verdict: standing.verdict,
          lead: standing.lead!,
          celeris: standing.celeris!.rps,
          rival: standing.rival!.rps,
          rivalName: rivalEntry!.name,
        },
      ];
    })
    .sort((x, y) => y.lead - x.lead);
  return {
    group,
    scope,
    tally: a.tallies[group][scope],
    rows,
    alone: workloads.flatMap((w) => (w.celeris ? [{ id: w.id, name: w.name, short: fullShortName(w.id), celeris: w.celeris.best.rps }] : [])),
    unrivalled: workloads.every((w) => !w.scopes[scope].standing.rival),
  };
}

/**
 * The one axis of the "fields" treatment: Celeris as a share of the fastest
 * other server, where 1 is level. It ends at 200% or the next half above the
 * largest share anywhere, so it never moves when a reader switches.
 */
export function shareAxis(cards: Card[]): number {
  const top = Math.max(0, ...cards.flatMap((c) => c.rows.map((r) => 1 + r.lead)));
  return Math.max(2, Math.ceil((top + 0.05) / 0.5) * 0.5);
}
