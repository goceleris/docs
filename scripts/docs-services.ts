// Starts the servers the data pages are tested against, in Docker: Redis
// (single, a three-node cluster and a sentinel), PostgreSQL and two memcached
// servers in one container: seven containers, so that the check, with its
// test container, stays within eight.
// "bun scripts/docs-services.ts" starts them, prints the environment the tests
// read, and waits for Ctrl-C.
import { spawnSync } from "node:child_process";

const IMAGES = { redis: "redis:7-alpine", postgres: "postgres:17-alpine", memcached: "memcached:1.6-alpine" };

export interface Services {
	/** For tests that run on this machine. */
	host: Record<string, string>;
	/** For tests that run in a container on `network`. */
	container: Record<string, string>;
	network: string;
	stop(): void;
}

function docker(...args: string[]): string {
	const r = spawnSync("docker", args, { encoding: "utf8" });
	if (r.status !== 0) throw new Error(`docker ${args.join(" ")}: ${r.stderr || r.error}`);
	return r.stdout.trim();
}

function until(what: string, ready: () => boolean) {
	for (let i = 0; i < 150; i++) {
		if (ready()) return;
		Bun.sleepSync(200);
	}
	throw new Error(`${what} did not become ready`);
}

export function startServices(): Services {
	const prefix = `docscheck-${process.pid}`;
	const containers: string[] = [];
	docker("network", "create", prefix);
	const stop = () => {
		if (containers.length) spawnSync("docker", ["rm", "-f", "-v", ...containers.splice(0)]);
		spawnSync("docker", ["network", "rm", prefix]);
	};

	try {
		const run = (name: string, image: string, port: number | number[], command: string[] = [], env: string[] = []) => {
			const full = `${prefix}-${name}`;
			containers.push(full);
			const ports = [port].flat().flatMap((p) => ["-p", `127.0.0.1::${p}`]);
			docker("run", "-d", "--name", full, "--network", prefix, ...ports, ...env.flatMap((e) => ["-e", e]), image, ...command);
			return full;
		};
		const answers = (name: string, ...command: string[]) => () => spawnSync("docker", ["exec", name, ...command]).status === 0;

		const redis = run("redis", IMAGES.redis, 6379);
		const postgres = run("postgres", IMAGES.postgres, 5432, [], ["POSTGRES_PASSWORD=docs", "POSTGRES_DB=docs"]);
		// Two memcached servers, on 11211 and 11212 of one container.
		const mc = run("memcached", IMAGES.memcached, [11211, 11212], ["sh", "-c", "memcached -p 11211 & exec memcached -p 11212"]);
		const nodes = [1, 2, 3].map((i) => run(`cluster-${i}`, IMAGES.redis, 6379, ["redis-server", "--cluster-enabled", "yes"]));

		until("redis", answers(redis, "redis-cli", "ping"));
		// Twice: the first start of the image restarts the server once.
		until("postgres", answers(postgres, "pg_isready", "-h", "127.0.0.1", "-U", "postgres"));
		for (const node of nodes) until(node, answers(node, "redis-cli", "ping"));

		const ip = (name: string) => docker("inspect", "-f", "{{range .NetworkSettings.Networks}}{{.IPAddress}}{{end}}", name);
		docker("exec", nodes[0], "redis-cli", "--cluster", "create", ...nodes.map((n) => `${ip(n)}:6379`), "--cluster-replicas", "0", "--cluster-yes");
		until("the cluster", () => spawnSync("docker", ["exec", nodes[0], "redis-cli", "cluster", "info"], { encoding: "utf8" }).stdout.includes("cluster_state:ok"));

		const sentinel = run("sentinel", IMAGES.redis, 26379, [
			"sh",
			"-c",
			`echo "sentinel monitor primary ${ip(redis)} 6379 1" > /tmp/sentinel.conf && exec redis-sentinel /tmp/sentinel.conf`,
		]);
		until("sentinel", answers(sentinel, "redis-cli", "-p", "26379", "ping"));

		const published = (name: string, port: number) => docker("port", name, `${port}/tcp`).split("\n")[0];
		const dsn = (address: string) => `postgres://postgres:docs@${address}/docs?sslmode=disable`;
		// Addresses the containers and, on a Linux machine, the host can reach.
		const direct = {
			DOCS_REDIS: `${ip(redis)}:6379`,
			DOCS_POSTGRES: dsn(`${ip(postgres)}:5432`),
			DOCS_MEMCACHED: `${ip(mc)}:11211`,
			DOCS_MEMCACHED2: `${ip(mc)}:11212`,
			DOCS_REDIS_CLUSTER: nodes.map((n) => `${ip(n)}:6379`).join(","),
			DOCS_REDIS_SENTINEL: `${ip(sentinel)}:26379`,
		};
		// Elsewhere only published ports are reachable, so no cluster or sentinel.
		const viaPorts = {
			DOCS_REDIS: published(redis, 6379),
			DOCS_POSTGRES: dsn(published(postgres, 5432)),
			DOCS_MEMCACHED: published(mc, 11211),
			DOCS_MEMCACHED2: published(mc, 11212),
		};
		return { host: process.platform === "linux" ? direct : viaPorts, container: direct, network: prefix, stop };
	} catch (e) {
		stop();
		throw e;
	}
}

if (import.meta.main) {
	const services = startServices();
	for (const [name, value] of Object.entries(services.host)) console.log(`export ${name}='${value}'`);
	process.on("SIGINT", () => {
		services.stop();
		process.exit(0);
	});
	setInterval(() => {}, 1 << 30);
}
