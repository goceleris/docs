// bun run check:docs
//
// Checks the pages that have a file in examples/claims/ against the celeris commit
// that examples/go.mod pins:
//
//   style    the rules of the style guide that a script can test
//   include  every code block taken from a file resolves
//   versions the Go version a page states is the one the library needs
//   tables   generated tables equal the source
//   go       gofmt, vet for linux, darwin and windows
//   test     the example and behaviour tests, on Linux (Docker elsewhere)
//   claims   every registered sentence is on its page and its test passed
//
// Needs Go and Docker: for the servers the data pages are tested against, and
// on macOS or Windows for the Linux engines.
import { spawnSync } from "node:child_process";
import { existsSync, readdirSync, readFileSync } from "node:fs";
import { join, resolve } from "node:path";
import { checkDeploy } from "./docs-deploy";
import { expandIncludes, expandSnippets, parseMeta, readInclude } from "../src/lib/includes";
import { handWrittenOptionTables, lintPage } from "./docs-style";
import { startServices } from "./docs-services";
import { checkPhone } from "./docs-phone";

const ROOT = resolve(import.meta.dir, "..");
const EXAMPLES = join(ROOT, "examples");
const MODULE = "github.com/goceleris/docs/examples/";
const gomod = readFileSync(join(EXAMPLES, "go.mod"), "utf8");
const goVersion = /^go (\S+)$/m.exec(gomod)![1];
const celeris = /github\.com\/goceleris\/celeris (\S+)/.exec(gomod)![1];
const env = { ...process.env, GOTOOLCHAIN: `go${goVersion}` };

interface Claim {
	text: string;
	// The library pull request behind the sentence. Read by people only.
	pr?: number;
	tests?: string[];
	pin?: { file: string; line: string };
	// A line of an earlier release of the library, for a sentence about what
	// changed against it. The release is read from the module cache.
	before?: { version: string; file: string; line: string };
	// A test that shows a case where the sentence is false: a library defect.
	// It must pass, so that fixing the defect forces the mark to be removed.
	contradicted_by?: string;
}
// examples/claims/<page>.json lists the behaviour statements of one page.
// "bun run check:docs routing sse" checks only those pages.
const only = process.argv.slice(2);
const pages = readdirSync(join(EXAMPLES, "claims"))
	.filter((f) => f.endsWith(".json"))
	.map((f) => f.replace(/\.json$/, ""))
	.filter((name) => only.length === 0 || only.includes(name))
	.sort()
	.map((name) => ({
		name,
		list: JSON.parse(readFileSync(join(EXAMPLES, "claims", `${name}.json`), "utf8")) as Claim[],
		raw: readFileSync(join(ROOT, "src/content/docs", `${name}.md`), "utf8"),
		markdown: expandSnippets(readFileSync(join(ROOT, "src/content/docs", `${name}.md`), "utf8")),
	}));

let failed = 0;
function step(name: string, problems: string[], summary: string) {
	if (problems.length === 0) return console.log(`ok    ${name.padEnd(9)} ${summary}`);
	failed++;
	console.log(`FAIL  ${name}`);
	for (const p of problems) console.log(`      ${p.replaceAll("\n", "\n      ")}`);
}

function run(cmd: string, args: string[], extra: Record<string, string> = {}) {
	const r = spawnSync(cmd, args, { cwd: EXAMPLES, env: { ...env, ...extra }, encoding: "utf8", maxBuffer: 1 << 28 });
	return { code: r.status ?? 1, out: r.stdout ?? "", err: (r.stderr ?? "") + (r.error ? String(r.error) : "") };
}

console.log(`celeris ${celeris}, go ${goVersion}, pages: ${pages.map((p) => p.name).join(", ")}\n`);
// A replace line points the examples at a library that is not a release.
const replaced = /^replace github\.com\/goceleris\/celeris => (\S+)$/m.exec(gomod)?.[1];
if (replaced) {
	const label = join(EXAMPLES, replaced, "PROVISIONAL");
	const lines = existsSync(label) ? readFileSync(label, "utf8").trim().split("\n") : ["missing: " + label];
	console.log(`PROVISIONAL PIN: the library is ${lines.join("; ")}\n`);
}

step(
	"style",
	pages.flatMap((p) => [...lintPage(p.raw, { history: p.name === "upgrading", issues: p.name === "known-limits" || (["graceful-shutdown", "memcached-behavior", "postgres-types", "redis-replies"].includes(p.name) && "limits") }), ...handWrittenOptionTables(p.markdown)].map((f) => `${p.name}.md:${f.line} ${f.rule}: ${f.text}`)).concat(
		readdirSync(join(ROOT, "src/snippets")).flatMap((f) => lintPage(`---\ndescription: A snippet.\n---\n\n${expandSnippets(`\`a/name\` {{${f.replace(/\.txt$/, "")}}}`)}\n`).filter((x) => !x.rule.startsWith("opening: the first code block")).map((x) => `snippets/${f}: ${x.rule}: ${x.text}`)),
	),
	"no findings",
);

let includes = 0;
const unresolved: string[] = [];
const wide: string[] = [];
const unlinked: string[] = [];
for (const p of pages) {
	for (const [, meta] of p.markdown.matchAll(/^```\w+[ \t]+(file=.*)$/gm)) {
		const include = parseMeta(meta)!;
		try {
			const shown = readInclude(include.file, include.region);
			includes++;
			for (const l of shown.split("\n")) if (l.length > 80) wide.push(`${p.name}.md, ${include.file}: ${l.length} columns: ${l.trim().slice(0, 60)}`);
			// A page whose code imports a driver or a middleware says so and links
			// to the package's reference.
			if (include.file.endsWith(".go")) {
				const source = readFileSync(join(EXAMPLES, include.file), "utf8");
				for (const [, pkg] of source.matchAll(/"github\.com\/goceleris\/celeris\/((?:driver|middleware)\/[\w/]+)"/g)) {
					const own = pkg.split("/").pop()!;
					if (!shown.includes(`${own}.`)) continue; // this block does not use it
					const markdown = expandIncludes(p.markdown);
					if (!markdown.includes(`github.com/goceleris/celeris/${pkg}`)) unlinked.push(`${p.name}.md uses ${pkg} and does not show its import path`);
				}
				if (/celeris\/(driver|middleware)\//.test(source) && !p.markdown.includes("](https://pkg.go.dev/github.com/goceleris/celeris/")) unlinked.push(`${p.name}.md has no link to the API reference`);
			}
		} catch (e) {
			unresolved.push(`${p.name}.md: ${(e as Error).message}`);
		}
	}
}
process.chdir(ROOT);
step("include", unresolved, `${includes} blocks come from files under examples/`);
step("columns", [...new Set(wide)], "shown code is 80 columns at most");
step("imports", [...new Set(unlinked)], "driver and middleware pages show the import path and link the reference");

const moduleDir = run("go", ["list", "-m", "-f", "{{.Dir}}", "github.com/goceleris/celeris"]).out.trim();
const libraryGo = moduleDir ? /^go (\S+)$/m.exec(readFileSync(join(moduleDir, "go.mod"), "utf8"))![1] : "unknown";
step(
	"versions",
	[
		...(libraryGo === goVersion ? [] : [`examples/go.mod says go ${goVersion}, celeris needs ${libraryGo}`]),
		...pages.flatMap((p) =>
			[...p.markdown.matchAll(/\bGo (\d+\.\d+(\.\d+)?)/g)].filter((m) => m[1] !== libraryGo).map((m) => `${p.name}.md says "${m[0]}", celeris needs ${libraryGo}`),
		),
	],
	`pages and library agree on Go ${libraryGo}`,
);

const tables = run("go", ["run", "./cmd/docsgen", "-check"]);
step("tables", tables.code ? [tables.err.trim()] : [], tables.out.trim());

const build: string[] = [];
const fmt = run("gofmt", ["-l", "."]);
if (fmt.out.trim()) build.push(`gofmt: ${fmt.out.trim()}`);
for (const GOOS of ["linux", "darwin", "windows"]) {
	const vet = run("go", ["vet", "./..."], { GOOS });
	if (vet.code) build.push(`GOOS=${GOOS} go vet:\n${vet.err.trim()}`);
}
step("go", build, "gofmt clean, vet passes for linux, darwin and windows");

// Tests. Names that passed on Linux, as "package.Test".
const passed = new Set<string>();
const engines = new Map<string, number>();
function test(label: string, cmd: string, args: string[], record: boolean) {
	const r = run(cmd, args);
	const problems: string[] = [];
	const output = new Map<string, string>();
	let count = 0;
	for (const line of r.out.split("\n")) {
		if (!line.startsWith("{")) continue;
		const event = JSON.parse(line) as { Action: string; Package?: string; Test?: string; Output?: string };
		if (!event.Test) {
			// A package that dies (out of memory, a timeout) fails with no test event.
			const pkg = event.Package?.replace(MODULE, "") ?? "";
			if (event.Output) output.set(pkg, ((output.get(pkg) ?? "") + event.Output).slice(-1500));
			if (event.Action === "fail" && !problems.some((p) => p.startsWith(`${pkg}.`))) problems.push(`${pkg} (the package)\n${output.get(pkg) ?? ""}`.trim());
			continue;
		}
		const id = `${event.Package?.replace(MODULE, "")}.${event.Test}`;
		if (event.Output && /_test\.go:\d+/.test(event.Output)) output.set(id, (output.get(id) ?? "") + event.Output.trim() + "\n");
		if (event.Action === "fail") problems.push(`${id}\n${output.get(id) ?? ""}`.trim());
		if (event.Action === "pass") {
			count++;
			if (record && !event.Test.includes("/")) passed.add(id);
			const engine = /\/(std|epoll|io_uring|adaptive)(\/|$)/.exec(event.Test)?.[1];
			if (engine) engines.set(engine, (engines.get(engine) ?? 0) + 1);
		}
	}
	if (r.code && problems.length === 0) problems.push(r.err.trim() || r.out.slice(-2000));
	const ran = [...engines].map(([e, n]) => `${e} ${n}`).join(", ");
	engines.clear();
	step(label, problems, `${count} passed (by engine: ${ran})`);
}

const goTest = ["test", "-count=1", "-p=1", "-json", "./..."];
const services = startServices();
try {
	Object.assign(env, services.host);
	if (process.platform === "linux") {
		test("test", "go", goTest, true);
	} else {
		test("test host", "go", goTest, false);
		const modcache = run("go", ["env", "GOMODCACHE"]).out.trim();
		test(
			"test linux",
			"docker",
			[
				"run", "--rm", "--name", `docscheck-${process.pid}-test`, "--memory", "3g", "--cpus", "4", "--security-opt", "seccomp=unconfined", "--network", services.network,
				...Object.entries(services.container).flatMap(([k, v]) => ["-e", `${k}=${v}`]),
				"-v", `${ROOT}:/repo:ro`, "-v", `${modcache}:/go/pkg/mod`, "-w", "/repo/examples", `golang:${goVersion}`, "go", ...goTest.map((a) => (a === "-p=1" ? "-p=4" : a)),
			],
			true,
		);
	}
} finally {
	services.stop();
}

// The settings of a container decide what io_uring and GOMAXPROCS do, so the
// tests of examples/container run in one container for each setting, one at a
// time and after the services have stopped.
const mod = run("go", ["env", "GOMODCACHE"]).out.trim();
const unconfined = ["--security-opt", "seccomp=unconfined"];
for (const [name, flags] of [
	["default", []],
	["unconfined", unconfined],
	["memlock", [...unconfined, "--ulimit", "memlock=65536:65536"]],
	["unlimited", [...unconfined, "--ulimit", "memlock=-1:-1"]],
	["cpus", [...unconfined, "--cpus=2"]],
] as [string, string[]][]) {
	test(
		`container ${name}`,
		"docker",
		["run", "--rm", "--name", `docscheck-${process.pid}-mode-${name}`, "--memory", "3g", ...(name === "cpus" ? [] : ["--cpus", "4"]), ...flags, "-e", `DOCS_CONTAINER=${name}`, "-v", `${ROOT}:/repo:ro`, "-v", `${mod}:/go/pkg/mod`, "-w", "/repo/examples", `golang:${goVersion}`, "go", "test", "-count=1", "-json", "./container/"],
		true,
	);
}

// The deployment page's files, run: the image, nginx, the systemd unit.
const deployed = checkDeploy(ROOT);
step("deploy", deployed.problems, "the image answers and stops on SIGTERM, nginx forwards, the unit verifies");
for (const name of deployed.passed) passed.add(name);

// The built pages on a phone: no sideways scroll of the page and no clipped
// table cell. Needs Chrome, which the CI runners have.
const wrong = await checkPhone(ROOT, pages.map((p) => p.name));
step("phone", wrong, `${pages.length} pages at 390 px: no sideways scroll, no clipped cell`);

// The source of an earlier release of the library: the module cache has it, or
// go mod download fetches it (a fresh CI runner has no cache).
const releases = new Map<string, string>();
function releaseDir(version: string): string {
	if (!releases.has(version)) {
		const r = run("go", ["mod", "download", "-json", `github.com/goceleris/celeris@${version}`]);
		let dir = "";
		try {
			dir = (JSON.parse(r.out) as { Dir?: string }).Dir ?? "";
		} catch {}
		releases.set(version, dir && existsSync(dir) ? dir : "");
	}
	return releases.get(version)!;
}

const squeeze = (s: string) => s.replace(/\s+/g, " ");
// The landing page is not a docs page: it has its own claims file, checked here only.
const landing = {
	name: "landing",
	file: "src/pages/index.astro",
	list: JSON.parse(readFileSync(join(EXAMPLES, "landing", "claims.json"), "utf8")) as Claim[],
	markdown: readFileSync(join(ROOT, "src/pages/index.astro"), "utf8"),
};
// A pinned file that is missing is a broken claim to name, not a crash.
function readSource(path: string): string | null {
	try {
		return readFileSync(path, "utf8");
	} catch {
		return null;
	}
}
const broken: string[] = [];
let total = 0;
const defects: string[] = [];
for (const p of [...pages.map((q) => ({ ...q, file: `${q.name}.md` })), ...(only.length === 0 || only.includes("landing") ? [landing] : [])]) {
	for (const claim of p.list) {
		total++;
		const where = `${p.file} "${claim.text}"`;
		if (!squeeze(p.markdown).includes(squeeze(claim.text))) broken.push(`${where}: the page no longer says this`);
		if (!claim.tests?.length && !claim.pin && !claim.before) broken.push(`${where}: no test and no source line`);
		for (const t of claim.tests ?? []) if (!passed.has(t)) broken.push(`${where}: ${t} did not pass on Linux`);
		if (claim.contradicted_by) {
			defects.push(`${where}\n  false in the case ${claim.contradicted_by} shows`);
			if (!passed.has(claim.contradicted_by)) broken.push(`${where}: ${claim.contradicted_by} did not pass, so remove the mark or fix the test`);
		}
		if (claim.pin && moduleDir) {
			const source = readSource(join(moduleDir, claim.pin.file));
			if (source === null) broken.push(`${where}: ${claim.pin.file} is not in the pinned celeris, so the pin needs a new path`);
			else if (!source.includes(claim.pin.line)) broken.push(`${where}: ${claim.pin.file} no longer has "${claim.pin.line}"`);
		}
		if (claim.before) {
			const dir = releaseDir(claim.before.version);
			if (!dir) broken.push(`${where}: ${claim.before.version} cannot be downloaded (go mod download github.com/goceleris/celeris@${claim.before.version})`);
			else {
				const old = readSource(join(dir, claim.before.file));
				if (old === null) broken.push(`${where}: ${claim.before.version} has no file ${claim.before.file}`);
				else if (!old.includes(claim.before.line)) broken.push(`${where}: ${claim.before.version} ${claim.before.file} does not have "${claim.before.line}"`);
			}
		}
	}
}
step("claims", broken, `${total} statements, each with a passing test or a source line`);
if (defects.length) {
	console.log(`note  ${defects.length} of them are false in a known case (a library defect, not yet fixed):`);
	for (const d of defects) console.log(`      ${d.replaceAll("\n", "\n      ")}`);
}

// The driver tables come from celeris's matrix, not from the table celeris
// commits. From version 2 of that table (celeris#1553) the two must agree, so a
// difference fails the check. A version 1 table only gets a note.
const apartProblems: string[] = [];
for (const driver of ["postgres", "redis", "memcached"]) {
	const record = JSON.parse(readFileSync(join(EXAMPLES, "drivermatrix", `${driver}.json`), "utf8"));
	const apart: string[] = record.disagrees_with_supported_json ?? [];
	if (!apart.length) continue;
	if ((record.supported_json_version ?? 1) >= 2) apartProblems.push(`${driver}: supported.json differs from the matrix in ${apart.length} cells:\n${apart.join("\n")}`);
	else console.log(`note  ${driver}: celeris's supported.json differs from its own matrix in ${apart.length} cells (examples/drivermatrix/${driver}.json)`);
}
step("matrix", apartProblems, "the matrix agrees with celeris's supported.json for every driver");

// A page without a claims file is not checked at all.
if (only.length === 0) {
	const checked = new Set(pages.map((p) => `${p.name}.md`));
	const unchecked = readdirSync(join(ROOT, "src/content/docs")).filter((f) => f.endsWith(".md") && !checked.has(f));
	if (unchecked.length) console.log(`note  ${unchecked.length} pages have no claims file and are not checked: ${unchecked.map((f) => f.slice(0, -3)).sort().join(", ")}`);
}

console.log(failed ? `\n${failed} check(s) failed` : "\nall checks passed");
process.exit(failed ? 1 : 0);
