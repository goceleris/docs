#!/usr/bin/env bun
/**
 * update-driver-matrix: rewrite examples/drivermatrix/*.json from a run of
 * celeris's driver matrices on Linux, at the commit examples/go.mod requires.
 * Needs Docker. After it: `go run ./cmd/docsgen` in examples/, and read the diff.
 */
import { spawnSync } from "node:child_process";
import { readFileSync } from "node:fs";
import { join } from "node:path";
import { startServices } from "./docs-services";

const ROOT = join(import.meta.dirname, "..");
const goVersion = /^go (\S+)/m.exec(readFileSync(join(ROOT, "examples", "go.mod"), "utf8"))![1];
const modcache = spawnSync("go", ["env", "GOMODCACHE"], { encoding: "utf8" }).stdout.trim();
const services = startServices();
let status = 1;
try {
	status = spawnSync(
		"docker",
		[
			"run", "--rm", "--name", `docscheck-${process.pid}-matrix`, "--memory", "3g", "--cpus", "4", "--security-opt", "seccomp=unconfined", "--network", services.network,
			...Object.entries(services.container).flatMap(([k, v]) => ["-e", `${k}=${v}`]),
			"-e", "MATRIX_OUT=/repo/examples/drivermatrix",
			"-v", `${ROOT}:/repo`, "-v", `${modcache}:/go/pkg/mod`, "-w", "/repo/examples", `golang:${goVersion}`,
			"go", "test", "-count=1", "-p=4", "./drivermatrix/",
		],
		{ stdio: "inherit" },
	).status ?? 1;
} finally {
	services.stop();
}
process.exit(status);
