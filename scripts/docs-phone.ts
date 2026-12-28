// Builds the site and opens each page at 390 px: the page must not scroll
// sideways, and no table cell may be wider than what shows of it. A code block
// may scroll inside itself.
import { spawnSync } from "node:child_process";
import { existsSync } from "node:fs";
import { join } from "node:path";
import { chromium } from "playwright-core";

export async function checkPhone(root: string, pages: string[]): Promise<string[]> {
	const build = spawnSync("bun", ["run", "build"], { cwd: root, encoding: "utf8" });
	if (build.status !== 0) return [`the site does not build:\n${build.stderr.slice(-1500)}`];

	const dist = join(root, "dist");
	const server = Bun.serve({
		hostname: "127.0.0.1",
		port: 0,
		fetch(request) {
			const path = join(dist, new URL(request.url).pathname);
			const file = path.endsWith("/") ? join(path, "index.html") : path;
			return existsSync(file) ? new Response(Bun.file(file)) : new Response("not found", { status: 404 });
		},
	});
	const browser = await chromium.launch({ channel: "chrome" });
	const problems: string[] = [];
	try {
		const context = await browser.newContext({ viewport: { width: 390, height: 844 }, isMobile: true, hasTouch: true });
		const tab = await context.newPage();
		for (const name of pages) {
			const response = await tab.goto(`http://127.0.0.1:${server.port}/docs/${name}/`, { waitUntil: "load" });
			if (!response?.ok()) {
				problems.push(`${name}: HTTP ${response?.status()}`);
				continue;
			}
			const found = await tab.evaluate(() => {
				const out: string[] = [];
				const width = document.documentElement.scrollWidth;
				if (width > 390) out.push(`the page is ${width} px wide`);
				for (const cell of document.querySelectorAll("article td, article th")) {
					const box = cell.getBoundingClientRect();
					if (box.width === 0) continue; // a hidden header
					if (box.right > 391 || cell.scrollWidth > cell.clientWidth + 1) out.push(`clipped cell: ${cell.textContent?.trim().slice(0, 50)}`);
				}
				return out.slice(0, 5);
			});
			problems.push(...found.map((f) => `${name}: ${f}`));
		}
	} finally {
		await browser.close();
		server.stop(true);
	}
	return problems;
}
