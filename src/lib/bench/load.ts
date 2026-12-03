/** Build-time reader: the newest published version, every architecture it has. */
import { readFileSync } from "node:fs";
import { join } from "node:path";
import manifest from "../../data/generated/manifest.json";
import competitors from "../../data/generated/competitors.json";
import scenarios from "../../data/generated/scenarios.json";
import type { CompetitorsRegistry, Manifest, ScenarioRegistry, VersionPayload } from "../results/types";
import { buildArchModel, type BenchModel } from "./model";

export function loadBench(): BenchModel | null {
  const m = manifest as Manifest;
  const version = m.versions.find((v) => v.version === m.default?.version);
  if (!version || !version.arches.length) return null;
  const arches = version.arches.map((a) => {
    const payload = JSON.parse(
      readFileSync(join(process.cwd(), "public", "data", "v", version.version, `${a.arch}.json`), "utf8"),
    ) as VersionPayload;
    return buildArchModel(payload, competitors as CompetitorsRegistry, scenarios as ScenarioRegistry);
  });
  return { version: version.version, arches };
}
