/**
 * The two selectors of the benchmark pages, architecture and comparison scope,
 * are radio buttons so they work without JavaScript. This keeps the choice in
 * the address and carries it along every link marked `data-carry`.
 */
export function carrySwitches(): void {
  // The explorer keeps its own address and links.
  if (document.querySelector("main[data-owns-url]")) return;
  const radios = [...document.querySelectorAll<HTMLInputElement>(".switch input")];
  if (!radios.length) return;
  const params = new URLSearchParams(location.search);
  // "fw" was a scope for one round: it reads as "all".
  if (params.get("scope") === "fw") params.set("scope", "all");
  for (const r of radios) if (params.get(r.name) === r.value) r.checked = true;

  const apply = (address: boolean) => {
    // The first choice of each selector is the default and is left out of links.
    const chosen = radios.filter((r) => r.checked).map((r) => [r.name, r.dataset.idx === "0" ? "" : r.value] as const);
    const set = (u: URL) => {
      for (const [name, value] of chosen) {
        if (value) u.searchParams.set(name, value);
        else u.searchParams.delete(name);
      }
      return u.pathname + u.search + u.hash;
    };
    if (address) {
      const here = new URL(location.href);
      here.hash = "";
      history.replaceState(null, "", set(here));
    }
    for (const a of document.querySelectorAll<HTMLAnchorElement>("a[data-carry]")) a.href = set(new URL(a.href));
  };

  for (const r of radios) r.addEventListener("change", () => apply(true));
  apply(false);
}
