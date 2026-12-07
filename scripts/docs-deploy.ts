// The deployment page's files, run for real: the Dockerfile builds an image that
// starts, answers, and stops on SIGTERM within the time the page states; the nginx
// location in front of it forwards the host and the client address as the page
// says; the systemd unit passes systemd-analyze verify. Needs Docker.
import { spawnSync } from "node:child_process";
import { cpSync, existsSync, mkdirSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import { join, resolve } from "node:path";

const sh = (cmd: string, args: string[], input?: string) => {
	const r = spawnSync(cmd, args, { encoding: "utf8", input, maxBuffer: 1 << 26 });
	return { code: r.status ?? 1, out: (r.stdout ?? "") + (r.stderr ?? ""), stdout: (r.stdout ?? "").trim() };
};

export function checkDeploy(root: string): { problems: string[]; passed: string[] } {
	const problems: string[] = [];
	const passed: string[] = [];
	const examples = join(root, "examples");
	const pid = process.pid;
	const image = `docs-deploy-check-${pid}`;
	const server = `docs-deploy-server-${pid}`;
	const proxy = `docs-deploy-nginx-${pid}`;
	const context = join(root, ".local", "image-context");
	const page = readFileSync(join(root, "src/content/docs/deployment.md"), "utf8");

	try {
		// The image context: the examples module, with the provisional library copied in.
		rmSync(context, { recursive: true, force: true });
		mkdirSync(context, { recursive: true });
		cpSync(examples, context, { recursive: true, filter: (src) => !/\/(\.git|node_modules)(\/|$)/.test(src) });
		const gomod = readFileSync(join(context, "go.mod"), "utf8");
		const replaced = /^replace github\.com\/goceleris\/celeris => (\S+)$/m.exec(gomod)?.[1];
		if (replaced) {
			cpSync(resolve(examples, replaced), join(context, "celeris"), { recursive: true });
			writeFileSync(join(context, "go.mod"), gomod.replace(/^(replace github\.com\/goceleris\/celeris =>) \S+$/m, "$1 ./celeris"));
		}
		cpSync(join(examples, "deployment/Dockerfile"), join(context, "Dockerfile"));
		cpSync(join(examples, "deployment/cmd/server"), join(context, "cmd/server"), { recursive: true }); // where a service keeps its main

		const build = sh("docker", ["build", "--progress=plain", "-t", image, context]);
		if (build.code !== 0) return { problems: [`docker build failed:\n${build.out.slice(-1500)}`], passed };

		// The server, with its published ports, and nginx in its network namespace.
		const run = sh("docker", ["run", "-d", "--name", server, "-e", "NOTICE=1s", "-e", "TRUSTED_PROXIES=127.0.0.0/8", "-p", "127.0.0.1::8080", "-p", "127.0.0.1::80", image]);
		if (run.code !== 0) return { problems: [`docker run failed:\n${run.out.slice(-800)}`], passed };
		const hostPort = (inner: string) => /:(\d+)$/m.exec(sh("docker", ["port", server, `${inner}/tcp`]).stdout)?.[1] ?? "0";
		const appPort = hostPort("8080");
		const curl = (args: string[]) => sh("curl", ["-s", "--max-time", "5", ...args]);

		let up = false;
		for (let i = 0; i < 60 && !up; i++) {
			up = curl(["-o", "/dev/null", "-w", "%{http_code}", `localhost:${appPort}/livez`]).stdout === "200";
			if (!up) spawnSync("sleep", ["0.5"]);
		}
		if (!up) return { problems: [`the image does not answer /livez:\n${sh("docker", ["logs", server]).out.slice(-800)}`], passed };
		const shown = readFileSync(join(examples, "deployment/output.txt"), "utf8").trim().split("\n").at(-1);
		const code = curl(["-o", "/dev/null", "-w", "%{http_code}", `localhost:${appPort}/livez`]).stdout;
		if (code !== shown) problems.push(`the curl of the page prints ${shown} and the image gave ${code}`);
		else passed.push("deploy.TestImageAnswers");

		// nginx with exactly the location block of the page.
		const location = /```nginx\n([\s\S]*?)```/.exec(page)?.[1];
		if (!location) problems.push("the page has no nginx block");
		else {
			const conf = join(context, "nginx.conf");
			writeFileSync(conf, `events {}\nhttp {\n${location}}\n`);
			const n = sh("docker", ["run", "-d", "--name", proxy, "--network", `container:${server}`, "-v", `${conf}:/etc/nginx/nginx.conf:ro`, "nginx:alpine"]);
			if (n.code !== 0) problems.push(`nginx did not start:\n${n.out.slice(-600)}`);
			else {
				const proxyPort = hostPort("80");
				let body = "";
				for (let i = 0; i < 30 && !body; i++) {
					body = curl(["-H", "Host: app.example", "-H", "X-Forwarded-For: 203.0.113.9", `localhost:${proxyPort}/whoami`]).stdout;
					if (!body) spawnSync("sleep", ["0.5"]);
				}
				// A second request, then the connections nginx holds to the server.
				curl(["-H", "Host: app.example", `localhost:${proxyPort}/whoami`]);
				const held = sh("docker", ["exec", proxy, "netstat", "-tn"]).stdout.split("\n").filter((l) => /127\.0\.0\.1:8080/.test(l) && /ESTABLISHED/.test(l));
				if (held.length === 0) problems.push("nginx holds no connection to the server after two requests: the upstream does not keep connections open");
				else passed.push("deploy.TestNginxKeepsConnections");
				const m = /^ip=(\S+) host=(\S+)$/.exec(body);
				if (!m) problems.push(`through nginx, /whoami answered ${JSON.stringify(body)}`);
				else {
					if (m[2] !== "app.example") problems.push(`nginx forwarded the host as ${m[2]}`);
					else passed.push("deploy.TestNginxForwardsHost");
					if (m[1] === "203.0.113.9") problems.push("an address a client put in X-Forwarded-For reached the handler as the client address");
					else if (!/^[0-9a-f.:]+$/.test(m[1])) problems.push(`ClientIP behind nginx is ${m[1]}`);
					else passed.push("deploy.TestNginxClientAddress");
				}
			}
		}

		// SIGTERM: the notice is 1 s here, and the page states how the stop goes.
		const began = Date.now();
		const stop = sh("docker", ["stop", "-t", "30", server]);
		const took = (Date.now() - began) / 1000;
		const exit = sh("docker", ["inspect", "-f", "{{.State.ExitCode}}", server]).stdout;
		if (stop.code !== 0 || exit !== "0" || took > 10) problems.push(`docker stop took ${took} s and the exit code was ${exit}`);
		else passed.push("deploy.TestImageStopsOnSIGTERM");
	} finally {
		sh("docker", ["rm", "-f", "-v", proxy, server]);
		sh("docker", ["rmi", "-f", image]);
		rmSync(context, { recursive: true, force: true });
	}

	// The unit file, with systemd's own tool.
	const unit = join(examples, "deployment/app.service");
	const verify = sh("docker", ["run", "--rm", "-v", `${unit}:/units/app.service:ro`, "debian:12-slim", "sh", "-c",
		"apt-get update -qq >/dev/null && apt-get install -y -qq systemd >/dev/null 2>&1 && useradd -m app && install -m 755 /bin/true /usr/local/bin/server && cp /units/app.service /etc/systemd/system/app.service && systemd-analyze verify /etc/systemd/system/app.service"]);
	if (verify.code !== 0 || /\.service:\d+:/.test(verify.out)) problems.push(`systemd-analyze verify:\n${verify.out.slice(-800)}`);
	else passed.push("deploy.TestUnitVerifies");
	return { problems, passed };
}
