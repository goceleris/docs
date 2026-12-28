/**
 * Detail on hover and focus for the benchmark pages: one floating element,
 * filled from `data-tip-title` and `data-tip` (lines split by "|"), and arrow
 * keys inside any `[data-grid]` so thousands of cells add no tab stops.
 *
 * It only repeats what is already readable (values are on the page, the cue is
 * in the accessible text), so it is hidden from assistive technology.
 */
export function detail(root: HTMLElement): void {
  const tip = document.createElement("div");
  tip.className = "b-tip";
  tip.setAttribute("aria-hidden", "true");
  tip.hidden = true;
  document.body.appendChild(tip);
  let on: HTMLElement | null = null;

  const hide = () => {
    on?.classList.remove("is-detailed");
    on = null;
    tip.hidden = true;
  };

  const show = (el: HTMLElement) => {
    if (on === el) return;
    hide();
    on = el;
    el.classList.add("is-detailed");
    const title = document.createElement("strong");
    title.textContent = el.dataset.tipTitle ?? "";
    const lines = (el.dataset.tip ?? "").split("|").filter(Boolean).map((text) => {
      const line = document.createElement("span");
      line.textContent = text;
      return line;
    });
    tip.replaceChildren(title, ...lines);
    tip.hidden = false;
    const at = el.getBoundingClientRect();
    const box = tip.getBoundingClientRect();
    const left = Math.min(Math.max(8, at.left + at.width / 2 - box.width / 2), innerWidth - box.width - 8);
    // Below the figure by preference: above it would cover the Celeris row being compared against.
    const below = at.bottom + 8;
    tip.style.left = `${left}px`;
    tip.style.top = `${below + box.height < innerHeight - 8 ? below : Math.max(8, at.top - box.height - 8)}px`;
  };

  const subject = (target: EventTarget | null): HTMLElement | null => {
    const el = target as HTMLElement | null;
    // A focused control inside a detailed element (a server's name in its row) shows the row's detail.
    return el?.closest?.<HTMLElement>("[data-tip]") ?? null;
  };

  root.addEventListener("pointerover", (e) => {
    const el = subject(e.target);
    if (el) show(el);
    else hide();
  });
  root.addEventListener("pointerleave", hide);
  root.addEventListener("focusin", (e) => {
    const el = subject(e.target);
    if (el && (e.target as HTMLElement).matches(":focus-visible")) show(el);
    else hide();
  });
  root.addEventListener("focusout", hide);
  addEventListener("scroll", hide, { passive: true });
  document.addEventListener("keydown", (e) => {
    if (e.key === "Escape") hide();
  });

  root.addEventListener("keydown", (e: KeyboardEvent) => {
    const step: Record<string, [number, number]> = { ArrowUp: [-1, 0], ArrowDown: [1, 0], ArrowLeft: [0, -1], ArrowRight: [0, 1] };
    const move = step[e.key];
    const here = e.target as HTMLElement;
    const grid = here.closest?.<HTMLElement>("[data-grid]");
    if (!move || !grid) return;
    const rows = [...grid.querySelectorAll<HTMLElement>("[data-row]")].filter((r) => r.offsetParent !== null);
    const r = rows.findIndex((row) => row.contains(here));
    if (r < 0) return;
    const stops = (row: HTMLElement) => [...row.querySelectorAll<HTMLElement>("[data-stop]")];
    const c = Math.max(0, stops(rows[r]).findIndex((s) => s === here || s.contains(here)));
    const row = rows[Math.min(rows.length - 1, Math.max(0, r + move[0]))];
    const cells = stops(row);
    const cell = cells[Math.min(cells.length - 1, Math.max(0, c + move[1]))];
    if (!cell) return;
    e.preventDefault();
    const target = cell.querySelector<HTMLElement>("button, a") ?? cell;
    if (target === cell && !cell.hasAttribute("tabindex")) cell.tabIndex = -1;
    target.focus();
  });
}
