// @ts-check
import { defineConfig, fontProviders } from "astro/config";
import mdx from "@astrojs/mdx";
import preact from "@astrojs/preact";
import sitemap from "@astrojs/sitemap";
import { satteri } from "@astrojs/markdown-satteri";
import { parseMeta, readInclude } from "./src/lib/includes.ts";

// Canonical site URL drives sitemap, canonical links and Open Graph absolute
// URLs. Overridable via the SITE_URL env var (e.g. for preview deployments).
const SITE_URL = process.env.SITE_URL || "https://goceleris.dev";

// Fills code fences that name a file under examples/ (see src/lib/includes.ts).
const includeExamples = {
  name: "include-examples",
  /**
   * @param {{ meta?: string | null, value: string }} node
   * @param {{ setProperty(node: object, key: "value", value: string): void }} ctx
   */
  code(node, ctx) {
    const include = parseMeta(node.meta);
    if (!include) return;
    if (node.value.trim()) throw new Error(`docs include: the fence for ${include.file} is not empty`);
    ctx.setProperty(node, "value", readInclude(include.file, include.region));
  },
};

// Names the column of the cells a stacked table (see docs.css) would otherwise
// leave unexplained: every cell but the first and the description.
const labelCells = {
  name: "label-table-cells",
  element: {
    filter: ["table"],
    /**
     * @param {any} table
     * @param {any} ctx
     */
    visit(table, ctx) {
      const elements = (node) => (node.children ?? []).filter((c) => c.type === "element");
      const rows = elements(table).flatMap((section) => elements(section).map((row) => [section.tagName, row]));
      const headers = rows.filter(([section]) => section === "thead").flatMap(([, row]) => elements(row).map((th) => ctx.textContent(th)));
      for (const [section, row] of rows) {
        if (section !== "tbody") continue;
        elements(row).forEach((cell, i) => {
          if (i > 0 && headers[i] && !["What it does", "Description"].includes(headers[i])) {
            ctx.setProperty(cell, "dataLabel", headers[i]);
          }
        });
      }
    },
  },
};

// https://astro.build/config
export default defineConfig({
  site: SITE_URL,
  output: "static",
  trailingSlash: "ignore",
  // Prefetch internal links on hover/focus (and on touchstart for tap devices)
  // so the next page's HTML is already in cache by the time the user clicks.
  // Combined with the immutable caching of shared /_astro/* assets, navigation
  // only needs the new page's HTML — which is then already prefetched.
  prefetch: {
    prefetchAll: true,
    defaultStrategy: "hover",
  },
  integrations: [
    mdx(),
    preact({ compat: false }),
    sitemap(),
  ],
  // Self-hosted, subset, woff2 — emitted at build time with metric-override
  // fallbacks (zero runtime JS, no third-party request). Exposed as CSS vars
  // consumed by --font-sans / --font-mono in tokens.css.
  // Top-level `fonts` since Astro 6 — graduated out of `experimental`.
  fonts: [
    {
      provider: fontProviders.google(),
      name: "Inter",
      cssVariable: "--font-inter",
      weights: [400, 600],
      styles: ["normal"],
      subsets: ["latin"],
      fallbacks: ["system-ui", "sans-serif"],
    },
    {
      provider: fontProviders.google(),
      name: "JetBrains Mono",
      cssVariable: "--font-jetbrains-mono",
      weights: [400, 500],
      styles: ["normal"],
      subsets: ["latin"],
      fallbacks: ["ui-monospace", "monospace"],
    },
  ],
  markdown: {
    processor: satteri({ mdastPlugins: [includeExamples], hastPlugins: [labelCells] }),
    // Dual syntax themes: github-dark by default (the dark shell), github-light
    // under [data-theme="light"]. defaultColor:"dark" makes the dark theme the
    // inline default; CSS swaps to the light vars in light mode. Shiki runs at
    // build time, so highlighted code ships as plain HTML (zero client JS).
    shikiConfig: {
      themes: {
        dark: "github-dark-default",
        light: "github-light-default",
      },
      defaultColor: "dark",
      wrap: false,
    },
  },
  vite: {
    build: {
      // The dashboard island is the only meaningful JS bundle; keep chunks lean.
      assetsInlineLimit: 2048,
    },
  },
});
