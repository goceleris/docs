// The checkable rules of the documentation style guide. Each finding names the
// rule it breaks. Applied to the pages listed in examples/claims.json.

const BANNED =
	/\b(simply|just|easy|easily|obviously|of course|basically|actually|really|very|quite|note that|worth noting|worth knowing|under the hood|by design|out of the box|first-class|battle-tested|footgun|gotcha|powerful|blazing|seamless(ly)?|robust|elegant|let's|in this (guide|section|page we))\b/i;
const HEDGE = /\b(might|typically|generally|usually|probably|perhaps|arguably|you may want)\b/i;
const HISTORY =
	/\b((before|since|as of|until|prior to|starting with|from) v\d|previously|used to (be|return|do)|in (older|earlier) (versions|releases))\b/i;
const IMPLEMENTATION = /celeris\/[\w/.-]+\.go|\.go:\d+|\binternal\/|celeris#\d+|\(#\d+\)/;
const CLOSERS = /^#{1,6}\s+(faq|frequently asked|common pitfalls|pitfalls|see also|summary|recap|conclusion|overview|introduction)\b/im;

export interface Finding {
	rule: string;
	line: number;
	text: string;
}

/** `issues`: true allows issue numbers anywhere, "limits" only under "Known limits". */
export function lintPage(markdown: string, allow: { history?: boolean; issues?: boolean | "limits" } = {}): Finding[] {
	const findings: Finding[] = [];
	const add = (rule: string, line: number, text: string) => findings.push({ rule, line, text: text.slice(0, 90) });

	const front = /^---\n([\s\S]*?)\n---\n/.exec(markdown);
	const description = /^description:\s*(.*)$/m.exec(front?.[1] ?? "")?.[1] ?? "";
	if (!description) add("description: a page has one", 1, "");
	else if (words(description) > 20 || sentences(description).length > 1) add("description: one sentence, 20 words at most", 1, description);

	const offset = front ? front[0].split("\n").length - 1 : 0;
	const lines = markdown.slice(front?.[0].length ?? 0).split("\n");
	const prose: { line: number; text: string }[] = []; // paragraphs and list items
	let fence = false;
	let current: { line: number; text: string } | null = null;
	let wordsSeen = 0;
	let firstCode = -1;
	let quotes = 0;
	let opening = "";
	let openingDone = false;
	let before = ""; // the last line that is not blank, outside code
	let heading = ""; // the current second-level heading

	lines.forEach((raw, i) => {
		const line = i + 1 + offset;
		if (raw.startsWith("```")) {
			if (!fence) {
				const [, lang = "", meta = ""] = /^```(\w*)\s*(.*)$/.exec(raw)!;
				if (!lang) add("code: every fence names its language", line, raw);
				if ((lang === "go" || lang === "text") && !meta.startsWith("file=")) add("code: Go and output blocks are included from a file", line, raw);
				if (firstCode < 0) firstCode = wordsSeen;
				openingDone = true;
				if (!before || /^(#|\||```|<!--)/.test(before)) add("code: a sentence comes before every block", line, raw);
			}
			before = "```";
			fence = !fence;
			current = null;
			return;
		}
		if (fence) return;
		if (/^`[^`]+` \{\{\w+\}\}$/.test(raw.trim())) return; // a status line: its words are linted as the snippet
		if (raw.startsWith("## ")) heading = raw.slice(3).trim();
		// Where a page may name issues, its warning may link the one that tracks it.
		const issuesHere = allow.issues === true || (allow.issues === "limits" && (heading === "Known limits" || raw.startsWith(">")));
		if (raw.trim()) before = raw;
		if (raw.startsWith("<!--")) return;
		if (raw.startsWith("|") && /`[A-Za-z_][\w.]*\([^`]*\w \*?\[?\]?\.{0,3}[A-Za-z][^`]*\)|`[^`]*\bfunc\(/.test(raw)) add("tables: members by name, no signatures", line, raw);
		if (CLOSERS.test(raw)) add("structure: no FAQ, pitfalls, see-also or recap section", line, raw);
		const visible = raw.replace(/`[^`]*`/g, "x").replace(/\]\([^)]*\)/g, "]");
		if (/\*\*|__\w/.test(visible)) add("emphasis: no bold", line, raw);
		if (/(^|[\s(])\*[^*\s][^*]*\*(?=[\s.,)]|$)|(^|\s)_[^_\s][^_]*_(?=[\s.,)]|$)/.test(visible)) add("emphasis: no italics", line, raw);
		if (/[—–]| -- /.test(visible)) add("punctuation: no dashes between clauses", line, raw);
		if (/;(\s|$)/.test(visible)) add("punctuation: no semicolons", line, raw);
		if (/\w!(\s|$)/.test(visible)) add("punctuation: no exclamation marks", line, raw);
		if (BANNED.test(visible)) add(`words: not "${BANNED.exec(visible)![0]}"`, line, raw);
		if (HEDGE.test(visible)) add(`words: no hedge "${HEDGE.exec(visible)![0]}"`, line, raw);
		if (!allow.history && HISTORY.test(visible)) add("history: reference text is in the present tense", line, raw);
		if (IMPLEMENTATION.test(issuesHere ? raw.replace(/celeris#\d+|\(#\d+\)/g, "") : raw)) add("implementation: no source paths or issue numbers", line, raw);
		if (raw.startsWith(">") && ++quotes > 1) add("notes: one per page at most", line, raw);

		if (raw.startsWith("#")) {
			openingDone = true;
			current = null;
		} else if (!raw.trim() || raw.startsWith("|")) {
			current = null;
		} else {
			wordsSeen += words(visible);
			if (!openingDone) opening += " " + visible;
			if (current && !/^(\s*[-*]|\s*\d+\.)\s/.test(raw)) current.text += " " + visible;
			else prose.push((current = { line, text: visible.replace(/^(\s*[-*]|\s*\d+\.|>)\s+/, "") }));
		}
	});

	if (words(opening) > 50 || sentences(opening).length > 2) add("opening: two sentences, 50 words at most, then code or a heading", offset + 1, opening.trim());
	if (firstCode < 0 || firstCode > 120) add("opening: the first code block comes within 120 words", offset + 1, `${firstCode} words`);
	for (const p of prose) {
		if (words(p.text) > 70 || sentences(p.text).length > 4) add("length: a paragraph has 4 sentences and 70 words at most", p.line, p.text);
		for (const s of sentences(p.text)) if (words(s) > 28) add("length: a sentence has 28 words at most", p.line, s);
	}
	const all = prose.map((p) => p.text).join(" ");
	const parens = (all.match(/\(/g) ?? []).length;
	if (parens > Math.max(1, Math.floor(words(all) * 0.0064))) add("punctuation: parentheses are rare (6 per 1,000 words)", offset + 1, `${parens} in ${words(all)} words`);
	return findings;
}

function words(text: string): number {
	return text.split(/\s+/).filter((w) => /[\w`]/.test(w)).length;
}

function sentences(text: string): string[] {
	return text
		.trim()
		.split(/(?<=[.?:])\s+(?=[A-Z`x[])/)
		.filter(Boolean);
}

/** Hand-written tables of options or defaults are not allowed outside generated blocks. */
export function handWrittenOptionTables(markdown: string): Finding[] {
	const outside = markdown.replace(/<!-- table: \S+ -->[\s\S]*?<!-- end table -->/g, (block) => block.replace(/[^\n]/g, ""));
	return outside.split("\n").flatMap((line, i) =>
		/^\|.*\b(Default|Field|Option)\b.*\|/.test(line) ? [{ rule: "tables: option and default tables are generated", line: i + 1, text: line }] : [],
	);
}
