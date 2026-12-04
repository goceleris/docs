/** Build-time reader: the newest published version, every architecture it has. */
import { readFileSync } from "node:fs";
import { join } from "node:path";
import manifest from "../../data/generated/manifest.json";
import competitors from "../../data/generated/competitors.json";
import scenarios from "../../data/generated/scenarios.json";
import type { CompetitorsRegistry, Manifest, ScenarioRegistry, VersionPayload } from "../results/types";
import { buildArchModel, type BenchModel } from "./model";
import { buildExplorerArch } from "./explore-data";
import type { XArch } from "./explore";
import { limits } from "./format";

const payload = (version: string, arch: string) =>
  JSON.parse(readFileSync(join(process.cwd(), "public", "data", "v", version, `${arch}.json`), "utf8")) as VersionPayload;

export function loadBench(): BenchModel | null {
  const m = manifest as Manifest;
  const version = m.versions.find((v) => v.version === m.default?.version);
  if (!version || !version.arches.length) return null;
  const arches = version.arches.map((a) =>
    buildArchModel(payload(version.version, a.arch), competitors as CompetitorsRegistry, scenarios as ScenarioRegistry),
  );
  return { version: version.version, arches };
}

/** The explorer's data set for the newest published version, with each architecture's limits. */
export function loadExplorer(): { version: string; data: XArch[]; limits: string[][] } | null {
  const bench = loadBench();
  if (!bench) return null;
  const data = bench.arches.map((model) =>
    buildExplorerArch(model, payload(bench.version, model.arch), competitors as CompetitorsRegistry),
  );
  return { version: bench.version, data, limits: bench.arches.map(limits) };
}
