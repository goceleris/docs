// Pages show example code from files under examples/, which are compiled and
// tested. In a page, an empty fence names the file:
//
//   ```go file=routing/routing.go region=groups
//   ```
//
// A region is the text between "docs:start NAME" and "docs:end NAME" comment
// lines (// or #). A name may be marked more than once: the parts are joined.
// A missing file or region fails the build.
import { readFileSync } from "node:fs";
import { resolve, sep } from "node:path";

const ROOT = resolve(process.cwd(), "examples");
const MARKER = /^\s*(?:\/\/|#) docs:(start|end) ([\w-]+)\s*$/;

export function parseMeta(meta: string | null | undefined): { file: string; region?: string } | null {
	const file = /(?:^|\s)file=(\S+)/.exec(meta ?? "")?.[1];
	if (!file) return null;
	return { file, region: /(?:^|\s)region=(\S+)/.exec(meta ?? "")?.[1] };
}

export function readInclude(file: string, region?: string): string {
	const path = resolve(ROOT, file);
	if (!path.startsWith(ROOT + sep)) throw new Error(`docs include: ${file} is outside examples/`);
	let source: string;
	try {
		source = readFileSync(path, "utf8");
	} catch {
		throw new Error(`docs include: no file examples/${file}`);
	}
	const out: string[] = [];
	let open = false;
	let found = false;
	for (const line of source.replace(/\n$/, "").split("\n")) {
		const marker = MARKER.exec(line);
		if (marker) {
			if (marker[2] === region) {
				const start = marker[1] === "start";
				if (start === open) throw new Error(`docs include: unbalanced region "${region}" in examples/${file}`);
				open = start;
				found = true;
			}
			continue;
		}
		if (!region || open) out.push(line);
	}
	if (region && (!found || open || out.length === 0)) {
		throw new Error(`docs include: no region "${region}" in examples/${file}`);
	}
	// A blank line before a closing marker is not part of the snippet.
	while (out.length && !out[0].trim()) out.shift();
	while (out.length && !out[out.length - 1].trim()) out.pop();
	return dedent(out).join("\n");
}

// Remove the indentation the lines share, and show tabs as four spaces.
function dedent(lines: string[]): string[] {
	const widths = lines.filter((l) => l.trim()).map((l) => /^\t*/.exec(l)![0].length);
	const cut = widths.length ? Math.min(...widths) : 0;
	return lines.map((l) => l.slice(cut).replace(/^\t+/, (tabs) => "    ".repeat(tabs.length)));
}

// Words several pages share live in one file, src/snippets/<name>.txt, and a page
// writes {{name}} where they belong, or {{name argument}} when the text holds $1.
// It is one edit to change them.
const SNIPPETS = resolve(process.cwd(), "src/snippets");

export function snippet(name: string): string {
	try {
		return readFileSync(resolve(SNIPPETS, `${name}.txt`), "utf8").trim();
	} catch {
		throw new Error(`docs snippet: no file src/snippets/${name}.txt`);
	}
}

/** Fill every {{name}} and {{name argument}} of a Markdown source. */
export function expandSnippets(markdown: string): string {
	return markdown.replace(/\{\{(\w+)(?: ([^}]+))?\}\}/g, (_, name: string, argument?: string) => snippet(name).split("$1").join(argument ?? ""));
}

/** Fill every include fence of a Markdown source, for consumers of the raw text. */
export function expandIncludes(markdown: string): string {
	return expandSnippets(markdown).replace(/^```(\w+)[ \t]+(file=[^\n]*)\n```$/gm, (whole, lang: string, meta: string) => {
		const include = parseMeta(meta);
		return include ? "```" + lang + "\n" + readInclude(include.file, include.region) + "\n```" : whole;
	});
}
